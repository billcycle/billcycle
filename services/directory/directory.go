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

// Package directory signs staff in with the password they have in their
// directory: Active Directory, or another LDAP directory. A bind account of
// BillCycle's own looks them up, and the directory is then asked to let them
// in with what they typed. It alone says whether a password is right:
// BillCycle checks it with the directory and never keeps it.
//
// A directory is a server and at most one backup, tried in order, from the
// first, at every sign-in, until one answers; each is given ten seconds.
// Nothing is ever said to one unencrypted. An ldaps:// server is spoken to
// in TLS from the first byte, and an ldap:// one is always asked for
// StartTLS before anything else, so that neither the bind account's
// password nor anybody's is ever sent in the clear, whatever its address
// says.
package directory

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"

	"github.com/billcycle/billcycle/apierr"
)

// Settings say where a directory is and what it is like, as Settings ›
// Staff sign-in has them.
type Settings struct {
	// Servers are tried in order: a server, and at most one backup. Each is
	// ldaps://host, on port 636 unless another is given, or ldap://host, on
	// 389, which StartTLS always makes private.
	Servers []string
	// Authority is the certificate, or a bundle of them, in PEM, of an
	// authority of the business's own that signed the servers' certificates.
	// It is trusted beside the public authorities, which are all there is
	// without it. A server's certificate is always checked, and must be for
	// the name the server is given by.
	Authority string
	// BindDN and BindPassword are the account that looks people up.
	BindDN, BindPassword string
	// Base is where people are looked for, such as dc=example,dc=com.
	Base string
	// Filter finds a person, {username} standing for what they typed. Empty
	// is one that finds them in Active Directory and in OpenLDAP alike.
	Filter string
	// Groups are the directory's groups that give a role here, in the order
	// that the page lists them. Two can give one role.
	Groups []Group
}

// Group is a group in the directory, and the role that its people have
// here: one of the models.Role constants.
type Group struct {
	Role, DN string
}

// The settings, as Settings › Staff sign-in names them, which an error
// about one of them names in its details.
const (
	settingServers      = "directory_servers"
	settingAuthority    = "directory_ca"
	settingBindDN       = "bind_dn"
	settingBindPassword = "bind_password"
	settingBase         = "base_dn"
	settingFilter       = "user_filter"
	settingGroups       = "directory_groups"
)

const (
	// placeholder stands in a filter for what somebody typed.
	placeholder = "{username}"
	// usualFind finds somebody by the name that Active Directory, OpenLDAP
	// and most others know them by.
	usualFind = "(&(objectClass=person)(|(sAMAccountName={username})(userPrincipalName={username})(uid={username})))"
	// mostServers are a server and its backup.
	mostServers = 2
	// wait is what each server is given to answer, from reaching it to the
	// last thing it is asked: a server that has not answered by then is
	// taken for one that does not.
	wait = 10 * time.Second
	// longestTyped is the most bytes of a name or a password that are sent
	// on: more is nobody's.
	longestTyped = 1024
)

// Directory is one to ask. Nothing is asked of it before somebody signs in.
type Directory struct {
	dial    func(ctx context.Context, network, address string) (net.Conn, error)
	servers []*server
	wait    time.Duration

	baseDN, account, password, filter string
	groups                            []Group

	log *slog.Logger
}

// server is one of a directory's servers.
type server struct {
	address    string // as the settings give it
	host, port string
	encrypted  bool // from the first byte, as at an address with ldaps://
	trust      *tls.Config
}

// New checks settings, without asking the directory anything. What is wrong
// with them is a validation error naming the setting.
func New(s Settings, log *slog.Logger) (*Directory, error) {
	d := &Directory{
		dial:     (&net.Dialer{Control: guard}).DialContext,
		wait:     wait,
		baseDN:   strings.TrimSpace(s.Base),
		account:  strings.TrimSpace(s.BindDN),
		password: s.BindPassword,
		filter:   cmp.Or(strings.TrimSpace(s.Filter), usualFind),
		log:      log.With("component", "directory"),
	}
	switch {
	case len(s.Servers) == 0:
		return nil, invalid(settingServers, "Give the directory's server, such as ldaps://dc1.example.com.")
	case len(s.Servers) > mostServers:
		return nil, invalid(settingServers, "Give a server and one backup at most.")
	}
	trusted, err := trust(s.Authority)
	if err != nil {
		return nil, invalid(settingAuthority, "This is not a certificate in PEM: one begins with -----BEGIN CERTIFICATE-----.")
	}
	for i, address := range s.Servers {
		at, ok := serverAt(address, trusted)
		if !ok {
			return nil, invalidLine(settingServers, i, "%q is not a server: write it as ldaps://dc1.example.com, or as "+
				"ldap://dc1.example.com for one that StartTLS makes private.", strings.TrimSpace(address))
		}
		d.servers = append(d.servers, at)
	}
	if d.account == "" {
		return nil, invalid(settingBindDN, "Give the bind account that looks people up, such as "+
			"cn=billcycle,ou=service,dc=example,dc=com.")
	}
	if d.password == "" {
		return nil, invalid(settingBindPassword, "Give the bind account's password. Without one, a directory lets it in as nobody.")
	}
	if _, err := ldap.ParseDN(d.baseDN); err != nil || d.baseDN == "" {
		return nil, invalid(settingBase, "Give the base DN to look for people under, such as dc=example,dc=com.")
	}
	if !strings.Contains(d.filter, placeholder) {
		return nil, invalid(settingFilter, "The user filter needs %s where the username that somebody types goes.", placeholder)
	}
	if _, err := ldap.CompileFilter(d.finds("somebody")); err != nil {
		return nil, invalid(settingFilter, "The user filter is not one a directory understands: %s.", answer(err))
	}
	if err := d.readGroups(s.Groups); err != nil {
		return nil, err
	}
	return d, nil
}

// readGroups checks the groups that give a role: each a role and a DN, and
// no group twice, since it could not give two roles.
func (d *Directory) readGroups(groups []Group) error {
	var seen []*ldap.DN
	for i, g := range groups {
		g.DN = strings.TrimSpace(g.DN)
		dn, err := ldap.ParseDN(g.DN)
		switch {
		case !slices.Contains(able, g.Role):
			return invalidLine(settingGroups, i, "Give each group the role it gives: Admin, Billing, Staff or Viewer.")
		case err != nil || len(dn.RDNs) == 0:
			return invalidLine(settingGroups, i, "%q is not a group's DN, such as cn=billcycle-admins,ou=groups,dc=example,dc=com.", g.DN)
		case slices.ContainsFunc(seen, dn.EqualFold):
			return invalidLine(settingGroups, i, "%s is given twice. Give each group once, with the role it gives.", g.DN)
		}
		seen = append(seen, dn)
		d.groups = append(d.groups, g)
	}
	return nil
}

// serverAt reads a server's address: ldaps:// or ldap://, a host, and
// perhaps a port, with nothing else, since anything else would be
// somebody's mistake.
func serverAt(address string, trusted *tls.Config) (*server, bool) {
	at, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (at.Scheme != "ldaps" && at.Scheme != "ldap") || at.Hostname() == "" || at.User != nil ||
		strings.Trim(at.Path, "/") != "" || at.RawQuery != "" || at.Fragment != "" {
		return nil, false
	}
	s := &server{address: strings.TrimSpace(address), host: at.Hostname(), port: at.Port(), encrypted: at.Scheme == "ldaps"}
	s.trust = trusted.Clone()
	s.trust.ServerName = s.host
	if s.port == "" {
		s.port = "389"
		if s.encrypted {
			s.port = "636"
		}
	}
	return s, true
}

// trust is which certificates a server can show: those signed by an
// authority that this computer trusts, and those signed by the business's
// own. A server's certificate is always checked, and there is no setting
// that has it not be: a directory that anybody in between could stand in
// for would be told every password.
func trust(authority string) (*tls.Config, error) {
	config := &tls.Config{MinVersion: tls.VersionTLS12}
	if strings.TrimSpace(authority) == "" {
		return config, nil
	}
	roots, _ := x509.SystemCertPool()
	config.RootCAs = cmp.Or(roots, x509.NewCertPool())
	if !config.RootCAs.AppendCertsFromPEM([]byte(authority)) {
		return nil, errors.New("there is no certificate in it")
	}
	return config, nil
}

// invalid is a setting that cannot work, named for the page to show it at.
func invalid(setting, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"setting": setting})
}

// invalidLine is one line of a setting that has a line for each server or
// group, counted from 1.
func invalidLine(setting string, i int, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"setting": setting, "line": i + 1})
}

// finds is the filter for a name. What means something in a filter means
// nothing in the name (RFC 4515), so that nobody can type their way to
// somebody else.
func (d *Directory) finds(name string) string {
	return strings.ReplaceAll(d.filter, placeholder, ldap.EscapeFilter(name))
}

// SignIn is whoever has a name and a password in the directory, asked at the
// first of its servers that answers, with the role that their groups give.
// Somebody in none of the groups has no Role, and nothing else wrong with
// them: it is for the caller to keep them out, and to end what they had.
//
// Once the directory has said whom it knows by the name, and before it is
// asked about their password, allow is given who that is, nil for nobody, and
// may refuse them. What it refuses with is the answer then, and the directory
// hears nothing of the password, which leaves its own count of wrong ones
// alone. Their Role is not known yet. allow is asked once before any answer
// that the two do not match, and its context ends when the directory is
// waited for no longer.
//
// A wrong password, and a name that nobody has, are the one answer that a
// username and password do not match. Active Directory's reasons for keeping
// out somebody whose password is right are said to them, since only they
// can have typed it. A directory that cannot be asked is unavailable, which
// says nothing about anybody; whoever closed the page meanwhile says nothing
// about the directory, so that stays what it is, context.Canceled.
func (d *Directory) SignIn(ctx context.Context, name, password string,
	allow func(ctx context.Context, found *Person) error,
) (Person, error) {
	if err := typed(name, password); err != nil {
		return Person{}, cmp.Or(allow(ctx, nil), wrongPassword(err))
	}
	return d.withEntry(ctx, name, func(conn *conversation, entry *ldap.Entry, err error) error {
		var found *Person
		if err == nil {
			who := personOf(entry, name)
			found = &who
		}
		switch refused := allow(conn.ctx, found); {
		case errors.Is(refused, context.DeadlineExceeded):
			// The time that the directory is given ran out first.
			return unavailable(fmt.Errorf("wait to ask %s about them: %w", conn.server.host, refused))
		case refused != nil:
			return refused
		}
		if err != nil {
			// The directory is asked to let in nobody at all, because with
			// a name that somebody has it is asked once more. Without that,
			// a quicker no would tell who is there.
			_ = conn.bind("cn="+rand.Text()+","+d.baseDN, rand.Text())
			return wrongPassword(err)
		}
		if err := conn.bind(entry.DN, password); err != nil {
			return d.turnedAway(conn, err, password)
		}
		if err := conn.introduceAgain(); err != nil {
			return unavailable(fmt.Errorf("sign in again at %s with the bind account: %w", conn.server.host, without(err, d.password)))
		}
		return nil
	})
}

// Find is whoever has a name in the directory, for somebody else than them,
// with the role that their groups give.
func (d *Directory) Find(ctx context.Context, name string) (Person, error) {
	if err := typed(name, "none"); err != nil {
		return Person{}, nobody(err)
	}
	return d.withEntry(ctx, name, func(_ *conversation, _ *ldap.Entry, err error) error {
		if err != nil {
			return nobody(err)
		}
		return nil
	})
}

// withEntry looks for the one person with a name at the first server that
// answers, and has them, or errNobody, looked at further there.
//
// A server that does not answer, by the time it is given, by encrypting as
// it should, or by saying it is too busy, is passed over for the next. One
// that answers is believed: the backup holds the same directory, so it
// would refuse the bind account, or find the same people, alike, and asking
// it as well would only count a wrong password twice.
func (d *Directory) withEntry(ctx context.Context, name string, look func(*conversation, *ldap.Entry, error) error) (Person, error) {
	var missed []error
	for _, s := range d.servers {
		person, err := d.withEntryAt(ctx, s, name, look)
		gone := unanswered{}
		if !errors.As(err, &gone) {
			return person, err
		}
		missed = append(missed, err)
		if ctx.Err() != nil {
			break
		}
		d.log.Warn("a directory server did not answer", "server", s.address, "error", brief(gone.error))
	}
	return Person{}, unavailable(errors.Join(missed...))
}

func (d *Directory) withEntryAt(ctx context.Context, s *server, name string, look func(*conversation, *ldap.Entry, error) error) (Person, error) {
	ctx, cancel := context.WithTimeout(ctx, d.wait)
	defer cancel()

	conn, err := d.reach(ctx, s)
	if err != nil {
		return Person{}, unanswered{fmt.Errorf("reach %s: %w", s.address, err)}
	}
	defer conn.end()
	if err := conn.introduce(); err != nil {
		err = fmt.Errorf("sign in at %s with the bind account: %w", s.host, without(err, d.password))
		if !isAnswer(err) {
			return Person{}, unanswered{err}
		}
		d.log.Error("the directory refused the bind account", "server", s.address, "error", brief(err))
		return Person{}, unavailable(err)
	}
	entry, err := conn.find(name)
	switch {
	case errors.Is(err, errSeveral):
		d.log.Warn("the user filter finds more than one person for a username", "server", s.address)
		return Person{}, several(err)
	case err != nil && !errors.Is(err, errNobody):
		err = fmt.Errorf("look for them at %s: %w", s.host, without(err, name))
		if !isAnswer(err) {
			return Person{}, unanswered{err}
		}
		d.log.Error("the directory would not look for somebody", "server", s.address, "error", brief(err))
		return Person{}, unavailable(err)
	}
	if err := look(conn, entry, err); err != nil {
		return Person{}, err
	}
	person := personOf(entry, name)
	if _, err := conn.sortInto(&person, entry); err != nil {
		err = fmt.Errorf("ask %s which groups they are in: %w", s.host, err)
		d.log.Error("the directory would not say who is in a group", "server", s.address, "error", brief(err))
		return Person{}, unavailable(err)
	}
	if person.Role == "" {
		d.log.Info("somebody is in no group that gives a role", "server", s.address, "dn", person.DN)
	}
	return person, nil
}

// unanswered is a server that could not be asked, so that the next is.
type unanswered struct{ error }

func (u unanswered) Unwrap() error { return u.error }

// isAnswer reports whether err is the directory's own answer: a result it
// sent, other than that it is too busy or not there to answer, which is to
// say to ask another server. What the library says of the connection is no
// answer.
func isAnswer(err error) bool {
	var answer *ldap.Error
	return errors.As(err, &answer) && answer.ResultCode < ldap.ErrorNetwork &&
		answer.ResultCode != ldap.LDAPResultBusy && answer.ResultCode != ldap.LDAPResultUnavailable
}

// typed refuses what nobody has as a name or a password, before the
// directory sees it. Without a password it would let anybody in as nobody,
// and call that a success (RFC 4513, 5.1.2). A zero byte is where some
// programs think that a text is over.
func typed(name, password string) error {
	for _, text := range []string{name, password} {
		if text == "" || len(text) > longestTyped || strings.ContainsRune(text, 0) {
			return errors.New("the name or the password is empty, or cannot be one")
		}
	}
	return nil
}

// turnedAway is what somebody is told whom the directory did not let in.
func (d *Directory) turnedAway(conn *conversation, err error, password string) error {
	why := activeDirectory[subCode(err)].toThem
	switch cause := without(err, password); {
	case !ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials):
		// It is busy, or unwilling, or gone, which is not to say that the
		// password is wrong.
		return unavailable(fmt.Errorf("sign them in at %s: %w", conn.server.host, cause))
	case why != "":
		d.log.Info("the directory keeps somebody out", "server", conn.server.address, "reason", subCode(err))
		return keptOut(why, cause)
	default:
		return wrongPassword(cause)
	}
}

// The answers to somebody signing in, each with the cause for the log, in
// no more words than anybody reads there.

// wrongPassword is the answer to a name that nobody has as well, since told
// apart the two would say who has an account. Its words are those of a
// password kept here that is wrong, so the sign-in page answers both alike.
func wrongPassword(cause error) error {
	return apierr.InvalidCredentials("That username and password do not match. Check both and try again.").Wrap(brief(cause))
}

// keptOut is somebody whom the directory knows and does not let in for now.
// It said so when it had seen the right password, so this is no guess, and
// they can be told why.
func keptOut(why apierr.Phrase, cause error) error {
	return apierr.Forbidden("%s", why).Wrap(brief(cause))
}

// unavailable is a directory that could not be asked, which says nothing
// about anybody: the words are the same for every name.
func unavailable(cause error) error {
	if errors.Is(cause, context.Canceled) {
		return cause
	}
	return apierr.Unavailable("The directory is not answering. Try again in a while.").Wrap(brief(cause))
}

// several is a filter that finds more than one person for a name, which
// signs nobody in: whoever is meant cannot be told from the others.
func several(cause error) error {
	return apierr.Unavailable("The directory knows more than one person by that username. Ask an Admin.").Wrap(brief(cause))
}

// nobody is a name nobody has, for whoever looked somebody up.
func nobody(cause error) error {
	return apierr.NotFound("The directory knows nobody by that username.").Wrap(brief(cause))
}

// InNoGroup is the answer to somebody whose password the directory took,
// who is in none of the groups that give a role. It is said only to them: a
// stranger is told that the username and password do not match.
func InNoGroup() error {
	return apierr.Forbidden("Your directory account is in no group that can use BillCycle. Ask an Admin.")
}
