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

package models

import "time"

// PortalSession is one browser signed in to the portal, as one of a
// customer's people.
//
// As with a staff session, the cookie holds a random token and the row only
// its hash, so a copy of the database cannot be used to sign in. A session
// ends at ExpiresAt, which each use moves on (services/portal): one in use
// stays signed in, and one left alone ends. It ends sooner when the settings
// now keep a device signed in for less than they did when it was last used.
//
// It has no foreign key to customers, as staff sessions have none to staff:
// a customer is never deleted, and an archived one's sessions end when they
// are next used.
//
// A session with a ViewerID is a member of staff viewing the portal as the
// contact sees it (View as customer): it may change nothing, ends an hour
// after it starts however it is used, and is none of the contact's own, so
// it is not among the places they are signed in, nor a visit of theirs.
type PortalSession struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_portal_sessions_customer_id"`
	// TokenHash is the SHA-256 of the cookie's token, in hex.
	TokenHash  string    `gorm:"column:token_hash;size:64;not null;uniqueIndex:idx_portal_sessions_token_hash"`
	CreatedAt  time.Time `gorm:"column:created_at;not null"`
	LastSeenAt time.Time `gorm:"column:last_seen_at;not null"`
	ExpiresAt  time.Time `gorm:"column:expires_at;not null;index:idx_portal_sessions_expires_at"`
	// IPAddress and UserAgent are where it signed in from, for the list of
	// places the person is signed in.
	IPAddress string `gorm:"column:ip_address;size:45;not null"`
	UserAgent string `gorm:"column:user_agent;size:255;not null"`
	// ViewerID is the member of staff viewing the portal as the contact sees
	// it, or nil for the person's own session.
	ViewerID *uint64 `gorm:"column:viewer_id"`
	// PersonID is who is signed in (models.Person), and CustomerID the
	// customer of theirs that is open. 0, the column's default, is nobody:
	// a session that names nobody ends when it is next used.
	PersonID uint64 `gorm:"column:person_id;not null;default:0;index:idx_portal_sessions_person_id"`
	// Remember is whether the person ticked "Keep me signed in on this
	// device" as they signed in: such a session lasts as long as Settings ›
	// Customer portal keeps a device signed in, and one on a device nobody
	// ticked as their own a few hours, its cookie ending with the browser
	// (services/portal). Staff's views are never remembered.
	Remember bool `gorm:"column:remember;not null;default:false"`
}

// TableName is the portal sessions table.
func (PortalSession) TableName() string { return "portal_sessions" }

// Why a sign-in link was sent (SignInLink.Purpose).
const (
	// SignInAsked is a link a person asked for on the sign-in page.
	SignInAsked = "asked"
	// SignInSent is a link staff sent the contact from the customer's form,
	// most often with the customer on the phone, waiting for it.
	SignInSent = "sent"
	// SignInInvited is the invitation emailed to a new customer's contact
	// when the customer is added, which they did not ask for and may open
	// days later.
	SignInInvited = "invited"
	// SignInAutopay is a link staff sent the contact to turn autopay on
	// themselves, which opens the subscription it was sent from (Opens).
	SignInAutopay = "autopay"
)

// SignInLink is a link emailed to one of a customer's people that signs
// them in to its portal.
//
// The link holds a random token and the row only its hash, so a copy of the
// database opens nothing; the link itself is kept only sealed in the
// outbox, until its email is done with. It works once, before ExpiresAt.
// The row is kept a while after, so that a link that has run out can say so
// and fill in the address to send a new one to, rather than open nothing.
type SignInLink struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_sign_in_links_customer_id"`
	// TokenHash is the SHA-256 of the link's token, in hex.
	TokenHash string `gorm:"column:token_hash;size:64;not null;uniqueIndex:idx_sign_in_links_token_hash"`
	// Email is the address it was sent to.
	Email string `gorm:"column:email;size:254;not null"`
	// Purpose is why it was sent: one of the SignIn constants.
	Purpose string `gorm:"column:purpose;size:16;not null"`
	// Opens is the page of the portal the link leads to once it has signed
	// the person in, as its path ("/subscriptions/7"), or "" for the
	// overview, where every other link leads.
	Opens     string    `gorm:"column:opens;size:255;not null;default:''"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	ExpiresAt time.Time `gorm:"column:expires_at;not null;index:idx_sign_in_links_expires_at"`
	// UsedAt is when it signed somebody in: it works once.
	UsedAt *time.Time `gorm:"column:used_at"`
	// PersonID is who it signs in (models.Person), and CustomerID the
	// customer it opens. 0, the column's default, is nobody: a link that
	// names nobody opens nothing.
	PersonID uint64 `gorm:"column:person_id;not null;default:0;index:idx_sign_in_links_person_id"`
	// Remember is whether the person who asked for it ticked "Keep me
	// signed in on this device": the session it starts is remembered
	// (PortalSession.Remember). A link nobody asked for on the sign-in
	// page, such as an invitation or one staff sent, never is.
	Remember bool `gorm:"column:remember;not null;default:false"`
}

// TableName is the sign-in links table.
func (SignInLink) TableName() string { return "sign_in_links" }
