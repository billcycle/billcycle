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

package portal

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	billmail "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/ratelimit"
	"github.com/billcycle/billcycle/utils"
)

// AskLink emails a link to sign in to the person whose address email is,
// when there is one and they may sign in for a customer that is not
// archived: the link opens the first such customer by name, and keeps the
// device that opens it signed in when they ticked it as their own
// (remember). The answer is
// the same whether a link was sent or not, so the sign-in page says nothing
// of who is a customer; what was done goes to the log.
//
// The bounds are counted before the person is looked for, so they too
// answer alike for an address nobody has. Making a link and queuing its email
// takes a moment that finding nobody does not, so the answer is given as
// long after it was asked for either way (utils.Evenly): the time it takes
// says no more than its words do.
func (s *Service) AskLink(ctx context.Context, email string, remember bool, client Client) error {
	email = strings.TrimSpace(email)
	switch {
	case email == "":
		return apierr.Validation("Type your email address.").WithDetails(map[string]any{"field": "email"})
	case len(email) > maxEmail || !utils.IsEmailAddress(email):
		return apierr.Validation("That is not an email address. Check it and try again.").
			WithDetails(map[string]any{"field": "email"})
	}
	if client.IP != "" && !s.limits.Take("portal-link:addr:"+ratelimit.Network(client.IP), linksPerNetwork, linkWindow) {
		return apierr.RateLimited("Too many sign-in links have been asked for from your network. Try again in a few minutes.")
	}
	return utils.Evenly(ctx, s.wait, func() error { return s.askLink(ctx, email, remember) })
}

// askLink sends the link asked for to email, where there is somebody to
// send one to (AskLink).
func (s *Service) askLink(ctx context.Context, email string, remember bool) error {
	key := utils.FoldEmail(email)
	if !s.limits.Take("portal-link:email:"+key, linksPerAddress, linkWindow) {
		s.log.Warn("sign-in link not sent: asked for too often", "email", email)
		return nil
	}
	p, err := people.Find(ctx, s.db, key)
	if err != nil {
		return err
	}
	if p == nil {
		s.log.Info("sign-in link asked for, and not sent", "email", email, "why", "nobody has the address")
		return nil
	}
	m, c, why, err := opening(ctx, s.db, p)
	if err != nil {
		return err
	}
	if why != "" {
		s.log.Info("sign-in link asked for, and not sent", "email", email, "why", why)
		return nil
	}
	return s.sendLink(ctx, &m.Person, c, remember)
}

// sendLink makes the link person p asked for to sign in to customer c, kept
// signed in on the device that opens it when they ticked it as their own
// (remember), and queues the email that carries it, in one transaction, so
// that there is never a link without its email, or an email with a link that
// does not work.
func (s *Service) sendLink(ctx context.Context, p *models.Person, c *models.Customer, remember bool) error {
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return s.queueLink(ctx, tx, p, c, models.SignInAsked, "", nil, remember, s.now())
	})
	if err != nil {
		return err
	}
	s.log.Info("sign-in link queued", "customer", c.Slug, "person", p.ID, "purpose", models.SignInAsked)
	return nil
}

// linkTo is the page of the portal a link opens once it has signed its
// person in (models.SignInLink.Opens), as its path, and what the link's
// email says of it, as the template's params.
type linkTo struct {
	path   string
	params map[string]any
}

// queueLink makes a link in tx for person p to sign in to customer c, and
// queues the email that carries it to them, for purpose (one of the
// models.SignIn constants), sent by the member of staff named by, or by
// nobody for a link the person asked for. to is the page it opens, or nil
// for the overview; remember is whether the person who asked for it ticked
// "Keep me signed in on this device", which a link nobody asked for on the
// sign-in page never is.
//
// A link asked for or sent from the customer's form is the sign-in email,
// which says who sent it, and works for as long as the settings say
// (LinkFor); an invitation is an email of its own, and works for InviteFor,
// saying a password can be added while Settings › Customer portal takes one;
// and a link to turn autopay on is one of its own too, which works as long
// as a sign-in link, as staff send it to a customer who asked for it. Each
// email expires with its link: a link that ran out before the email could go
// is not sent at all.
func (s *Service) queueLink(ctx context.Context, tx *gorm.DB, p *models.Person, c *models.Customer,
	purpose, by string, to *linkTo, remember bool, now time.Time) error {
	if s.mailer == nil {
		return errors.New("send a sign-in link: the service has no mailer")
	}
	token := utils.NewToken()
	lasts, template := s.LinkFor(), billmail.TemplateSignInLink
	params := map[string]any{"customer": c.Name, "first": utils.FirstName(p.Named()), "link": s.linkURL + "#" + token, "by": by}
	switch purpose {
	case models.SignInInvited:
		lasts, template = InviteFor, billmail.TemplatePortalInvite
		params["days"] = int(InviteFor / (24 * time.Hour))
		params["passwords"] = s.rules().Passwords
	case models.SignInAutopay:
		template = billmail.TemplateAutopayLink
		params["minutes"] = int(lasts / time.Minute)
	default:
		params["minutes"] = int(lasts / time.Minute)
	}
	opens := ""
	if to != nil {
		opens = to.path
		for k, v := range to.params {
			params[k] = v
		}
	}
	expires := now.Add(lasts)
	if err := tx.WithContext(ctx).Create(&models.SignInLink{
		CustomerID: c.ID, PersonID: p.ID, TokenHash: utils.HashToken(token), Email: p.Email, Purpose: purpose,
		Opens: opens, CreatedAt: now, ExpiresAt: expires, Remember: remember,
	}).Error; err != nil {
		return fmt.Errorf("make a sign-in link: %w", err)
	}
	id := c.ID
	return s.mailer.Queue(ctx, tx, billmail.Message{
		Template:   template,
		Language:   c.Language,
		To:         mail.Address{Name: p.Named(), Address: p.Email},
		CustomerID: &id,
		Params:     params,
		Expires:    &expires,
	})
}

// LinkCheck is whom a sign-in link is for, as the page it opens says it
// before anybody is signed in with it: the person, the address the link was
// sent to, and the customer it opens, or that they choose one first, as
// SignedIn says it.
type LinkCheck struct {
	Person   models.Person
	Email    string
	Customer models.Customer
	Choose   bool
	// Asked is whether it was asked for on the sign-in page, rather than
	// sent: by staff, or to invite somebody.
	Asked bool
	// Same is whether the browser that opened it is signed in as that person
	// already.
	Same bool
}

// CheckLink says whom the link token came in is for, where as is who is
// signed in, or nil for nobody. The page the link opens says it, and waits
// for a press, unless the browser is theirs already or asked for the link:
// links are passed on, and signing in with one replaces whoever was signed
// in there. Staff viewing the portal as somebody are not that person.
//
// It changes nothing, and the link still works after. One that would sign
// nobody in is refused just as SignInWithLink refuses it, and a token that
// was never a link's counts against the network just as it does there.
func (s *Service) CheckLink(ctx context.Context, token string, as *Principal, client Client) (*LinkCheck, error) {
	var out *LinkCheck
	err := s.withLink(token, client, func() error {
		l, err := s.workingLink(ctx, s.db, token, false, s.now())
		if err != nil {
			return err
		}
		out = &LinkCheck{
			Person: l.member.Person, Email: l.Email, Customer: *l.customer, Choose: l.choose,
			Asked: l.Purpose == models.SignInAsked, Same: as != nil && !as.Viewing() && as.Person.ID == l.PersonID,
		}
		return nil
	})
	return out, err
}

// SignInWithLink signs in with the link token came in, which then works no
// more, and starts a session for its person, on the customer it was sent
// for: with them to choose one, for a link asked for on the sign-in page by
// somebody who may sign in for two customers or more. The session is kept
// signed in on this device when the person who asked for the link ticked
// it as their own.
//
// A link that ran out, or was used, says so, with the address it went to,
// for the page to send a new one to in one click: whoever has the link had
// the email. A link runs out at the end it was made with, or sooner when the
// settings now give sign-in links less time from when it was made
// (linkEnds). A token that was never a link's says only that the link does
// not work, and counts against the network as a wrong password does: no
// guesser finds a link, but one trying is slowed as one trying passwords
// is. So does a link to a customer archived since, or one for a person no
// longer the customer's, such as a contact whose address was changed, whose
// new one is not for the link's holder to learn.
func (s *Service) SignInWithLink(ctx context.Context, token string, client Client) (*SignedIn, error) {
	var out *SignedIn
	err := s.withLink(token, client, func() error {
		now := s.now()
		return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
			// Locked, so that two pages opening one link at once sign in once
			// between them.
			l, err := s.workingLink(ctx, tx, token, true, now)
			if err != nil {
				return err
			}
			if err := tx.WithContext(ctx).Model(&models.SignInLink{}).Where("id = ?", l.ID).Update("used_at", now).Error; err != nil {
				return fmt.Errorf("spend the sign-in link: %w", err)
			}
			in, err := s.start(ctx, tx, l.member, l.customer, client, l.Remember, now)
			if err != nil {
				return err
			}
			in.Opens, in.Choose = l.Opens, l.choose
			out = in
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("signed in to the portal", "customer", out.Customer.Slug, "person", out.Person.ID, "with", "a link")
	return out, nil
}

// errNoLink is a token that was never a link's, counted against the network
// it came from once whatever looked for it is over (withLink).
var errNoLink = errors.New("no sign-in link has this token")

// withLink does do with a sign-in link's token, unless the network has sent
// too many that were never a link's, and counts one more when do finds it
// was never one (errNoLink), or when nobody need look to know.
func (s *Service) withLink(token string, client Client, do func() error) error {
	if err := s.tooManyFrom(client); err != nil {
		return err
	}
	err := errNoLink
	if token != "" && len(token) <= maxToken {
		err = do()
	}
	if errors.Is(err, errNoLink) {
		s.countFrom(client)
		return s.linkExpired("", "")
	}
	return err
}

// signInLink is a sign-in link that works, with the place its person has at
// the customer it opens, and whether they choose a customer first
// (SignedIn.Choose).
type signInLink struct {
	models.SignInLink
	member   *models.Member
	customer *models.Customer
	choose   bool
}

// workingLink is the sign-in link token came in, read through q, or the
// answer for one that signs nobody in, which is errNoLink for a token that
// was never a link's. With lock, the link and its customer stay as they were
// read until q's transaction is over.
func (s *Service) workingLink(ctx context.Context, q *gorm.DB, token string, lock bool, now time.Time) (*signInLink, error) {
	read := func() *gorm.DB {
		if lock {
			return db.LockForUpdate(q.WithContext(ctx))
		}
		return q.WithContext(ctx)
	}
	out := &signInLink{}
	err := read().Where("token_hash = ?", utils.HashToken(token)).First(&out.SignInLink).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, errNoLink
	case err != nil:
		return nil, fmt.Errorf("read the sign-in link: %w", err)
	}
	if out.customer, err = customerWith(read(), out.CustomerID); err != nil {
		return nil, err
	}
	if out.customer == nil || out.customer.Archived() {
		return nil, s.linkExpired("", "")
	}
	if out.member, err = people.At(ctx, q, out.CustomerID, out.PersonID); err != nil {
		return nil, err
	}
	// One whose role here no longer lets them sign in, made Email only
	// since, is answered as one no longer the customer's.
	if m := out.member; m == nil || utils.FoldEmail(out.Email) != m.Person.EmailKey || !CanSignIn(m.Membership.Role) {
		return nil, s.linkExpired("", "")
	}
	if out.UsedAt != nil || !now.Before(s.linkEnds(&out.SignInLink)) {
		return nil, s.linkExpired(out.Email, out.Purpose)
	}
	if out.Purpose == models.SignInAsked {
		// Asked for on the sign-in page, which names no customer.
		all, _, err := signable(ctx, q, out.PersonID)
		if err != nil {
			return nil, err
		}
		out.choose = len(all) > 1
	}
	return out, nil
}

// linkEnds is when the sign-in link l stops working: at the end it was made
// with, or sooner when the settings now give sign-in links less time from
// when it was made. An invitation keeps its week, which no setting changes.
func (s *Service) linkEnds(l *models.SignInLink) time.Time {
	if l.Purpose == models.SignInInvited {
		return l.ExpiresAt
	}
	if by := l.CreatedAt.Add(s.LinkFor()); by.Before(l.ExpiresAt) {
		return by
	}
	return l.ExpiresAt
}

// linkExpired is the answer to a sign-in link that no longer works, with the
// address it went to when that may be said, or "", and why it was sent: an
// invitation says it was one, as it lasted days, not minutes.
func (s *Service) linkExpired(email, purpose string) error {
	e := apierr.SignInLinkExpired("That sign-in link has expired. A link works once, within %d minutes of being sent.",
		int(s.LinkFor()/time.Minute))
	details := map[string]any{}
	if purpose == models.SignInInvited {
		e = apierr.SignInLinkExpired("That invitation has expired. An invitation works once, within %d days of being sent.",
			int(InviteFor/(24*time.Hour)))
		details["invited"] = true
	}
	if email != "" {
		details["email"] = email
	}
	if len(details) > 0 {
		e = e.WithDetails(details)
	}
	return e
}
