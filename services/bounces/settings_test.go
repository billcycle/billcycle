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

package bounces

import (
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/settings"
)

func TestMailboxFor(t *testing.T) {
	m := settings.Mail{
		SMTPTimeout: 20 * time.Second, IMAPHost: "imap.fjord.example", IMAPPort: 993, IMAPSecurity: "tls",
		IMAPUsername: "bounces@fjord.example", IMAPPassword: "correct horse", IMAPFolder: "INBOX",
	}
	if box := MailboxFor(m); box != nil {
		t.Errorf("read from %+v, with reading them off", box)
	}
	m.Bounces = true
	want := Mailbox{Host: "imap.fjord.example", Port: 993, Security: "tls", Username: "bounces@fjord.example",
		Password: "correct horse", Folder: "INBOX", Timeout: 20 * time.Second}
	if box := MailboxFor(m); box == nil || *box != want {
		t.Errorf("read from %+v", box)
	}
}
