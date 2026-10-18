// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package directory

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"syscall"

	"github.com/go-ldap/ldap/v3"
)

// What can come of looking for somebody.
var (
	errNobody  = errors.New("nobody has that username")
	errSeveral = errors.New("more than one person has that username")
)

// conversation is what is said to one server over one connection. It ends
// with its context: the library that speaks for us knows of none, and would
// wait for ever.
type conversation struct {
	*Directory

	server *server
	ctx    context.Context
	ldap   *ldap.Conn
}

// reach connects to a server and has everything that is said encrypted from
// the first: in TLS from the first byte at an ldaps:// address, and after
// StartTLS at an ldap:// one. The connection is closed when the context
// ends.
func (d *Directory) reach(ctx context.Context, s *server) (*conversation, error) {
	conn, err := d.dial(ctx, "tcp", net.JoinHostPort(s.host, s.port))
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { _ = conn.Close() })

	c := &conversation{Directory: d, server: s, ctx: ctx}
	if !s.encrypted {
		if err := startTLS(conn); err != nil {
			if isAnswer(err) {
				err = unencrypted{err}
			}
			return nil, c.why(fmt.Errorf("StartTLS: %w", err))
		}
	}
	encrypted := tls.Client(conn, s.trust)
	if err := encrypted.HandshakeContext(ctx); err != nil {
		// Not every way that TLS fails has a type of its own to tell it by.
		if strings.Contains(err.Error(), "tls: ") {
			err = unencrypted{err}
		}
		return nil, c.why(err)
	}
	c.ldap = ldap.NewConn(&messages{Conn: encrypted, raw: conn, left: largest}, true)
	c.ldap.Start()
	return c, nil
}

// unencrypted is a server that answered, and would not encrypt, or not as it
// should.
type unencrypted struct{ error }

func (u unencrypted) Unwrap() error { return u.error }

// guard keeps the directory from being looked for where none can be: at a
// link-local address, where a cloud keeps what is only for its own
// computers, and their keys among it; at a multicast one; or at an
// unspecified one, which is this computer by another name. The Test shows
// what a server says, so a server that is not a directory would have its
// words shown to whoever can change the settings. This computer itself, and
// the private networks that directories are mostly on, are allowed.
func guard(_, address string, _ syscall.RawConn) error {
	at, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if ip := at.Addr().Unmap(); ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() {
		return fmt.Errorf("%s is not an address that a directory can be at", ip)
	}
	return nil
}

// end hangs up without a word (messages.Close): a server that does not
// listen any more would keep us waiting.
func (c *conversation) end() { _ = c.ldap.Close() }

// why is what a request failed of. The library only knows that the
// connection was closed.
func (c *conversation) why(err error) error {
	if err != nil && c.ctx.Err() != nil {
		return c.ctx.Err()
	}
	return err
}

// introduce has the bind account be let in.
func (c *conversation) introduce() error {
	return c.bind(c.account, c.password)
}

// bind asks the directory to let somebody in.
func (c *conversation) bind(dn, password string) error {
	return c.why(c.ldap.Bind(dn, password))
}

// hasBase looks whether the base DN is there to look for people under. A
// directory that has none answers that there is no such object.
func (c *conversation) hasBase() error {
	_, err := c.ldap.Search(ldap.NewSearchRequest(c.baseDN, ldap.ScopeBaseObject, ldap.NeverDerefAliases,
		1, int(c.wait.Seconds()), false, "(objectClass=*)", []string{noAttributes}, nil))
	return c.why(err)
}

// noAttributes asks for an entry without any of its attributes (RFC 4511,
// 4.5.1.8).
const noAttributes = "1.1"

// find looks for the one person that a name belongs to.
func (c *conversation) find(name string) (*ldap.Entry, error) {
	const most = 2 // One more than there should be, which is enough to see that there are.
	found, err := c.ldap.Search(ldap.NewSearchRequest(c.baseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		most, int(c.wait.Seconds()), false, c.finds(name), reads, nil))
	switch {
	case ldap.IsErrorWithCode(err, ldap.LDAPResultSizeLimitExceeded):
		return nil, errSeveral
	case err != nil:
		return nil, c.why(err)
	case len(found.Entries) == 0:
		return nil, errNobody
	case len(found.Entries) > 1:
		return nil, errSeveral
	case strings.TrimSpace(found.Entries[0].DN) == "":
		// As nobody in particular, a directory lets anybody in with any
		// password.
		return nil, errors.New("it does not say who it found")
	}
	return found.Entries[0], nil
}
