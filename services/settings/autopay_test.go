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

package settings

import (
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
)

// Autopay charges on one of the days offered, emails one of the few days
// before, tries again up to six times, each from 1 to 60 days after the first
// try and later than the one before, and does one of two things after the
// last; a card's customer is reminded on one of the days offered, or never,
// and the agreement is at most 2000 characters. No tries again at all is
// allowed: a charge is then tried once. Anything else is refused, said in
// words by what it is called.
func TestWhatAutopayDoes(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Autopay)
		setting string // "" when it passes
		says    string
	}{
		{"as first start leaves it", func(*Autopay) {}, "", ""},
		{"every customer on the due date, told a week before", func(a *Autopay) {
			a.ChargeOn, a.EmailBefore, a.EmailBeforeDays = "due", true, 7
		}, "", ""},
		{"on the issue date, in capitals", func(a *Autopay) { a.ChargeOn = " Issued " }, "", ""},
		{"tried once", func(a *Autopay) { a.RetryDays = "" }, "", ""},
		{"six tries again, the last two months on", func(a *Autopay) { a.RetryDays = "1,2,3,7,14,60" }, "", ""},
		{"spaces and empty boxes", func(a *Autopay) { a.RetryDays = " 3, , 07 ,14 " }, "", ""},
		{"kept due, the subscription paused", func(a *Autopay) {
			a.AfterLast, a.PauseSubscription = "keep_due", true
		}, "", ""},
		{"no expiry reminder", func(a *Autopay) { a.ExpiryReminder = 0 }, "", ""},
		{"an agreement of 2000 characters", func(a *Autopay) { a.Agreement = strings.Repeat("a", 2000) }, "", ""},
		{"an agreement of 2001", func(a *Autopay) { a.Agreement = strings.Repeat("a", 2001) }, "agreement",
			"What the customer agrees to is at most 2000 characters."},
		{"on a whim", func(a *Autopay) { a.ChargeOn = "whenever" }, "charge_on",
			"When to charge must be one of: customer, issued, due."},
		{"two days before", func(a *Autopay) { a.EmailBeforeDays = 2 }, "email_before_days",
			"How long before a charge the email goes must be one of: 1, 3, 7."},
		{"seven tries again", func(a *Autopay) { a.RetryDays = "1,2,3,4,5,6,7" }, "retry_days",
			"The days to try again are 6 at most."},
		{"a word", func(a *Autopay) { a.RetryDays = "3,a week" }, "retry_days",
			"The days to try again are whole numbers of days, from 1 to 60."},
		{"the day of the first try", func(a *Autopay) { a.RetryDays = "0,7" }, "retry_days",
			"The days to try again are whole numbers of days, from 1 to 60."},
		{"more than two months on", func(a *Autopay) { a.RetryDays = "3,61" }, "retry_days",
			"The days to try again are whole numbers of days, from 1 to 60."},
		{"falling", func(a *Autopay) { a.RetryDays = "14,7" }, "retry_days",
			"The days to try again must rise, each later than the one before."},
		{"the same day twice", func(a *Autopay) { a.RetryDays = "7,7" }, "retry_days",
			"The days to try again must rise, each later than the one before."},
		{"written off", func(a *Autopay) { a.AfterLast = "write_off" }, "after_last",
			"What happens after the last try must be one of: keep_due, uncollectible."},
		{"a week before a card runs out", func(a *Autopay) { a.ExpiryReminder = 7 }, "expiry_reminder",
			"When a card's customer is reminded must be one of: 0, 14, 30, 60."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.Autopay)
			v = tidy(v)
			err := check(SectionAutopay, v)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting || e.Message != tt.says {
				t.Fatalf("check = %v, want %s refused saying %q", err, tt.setting, tt.says)
			}
		})
	}
}

// A first start lets staff turn autopay on with a support code, charges bank
// accounts too, on the day each customer chooses, emails nobody before a
// charge, tries again 3, 7 and 14 days after the first try, emailing the
// customer each time, marks the invoice uncollectible after the last and
// tells staff, and reminds a card's customer 30 days before it runs out. What
// a form sends is kept tidied: the agreement without the spaces around it,
// the choices in lower case, the days as plain whole numbers.
func TestAutopayAsFirstStartLeavesIt(t *testing.T) {
	a := defaults().Autopay
	if !a.SupportCode || a.Agreement != "" || !a.BankAccounts || a.ChargeOn != "customer" || a.EmailBefore ||
		a.EmailBeforeDays != 3 || a.RetryDays != "3,7,14" || !slices.Equal(a.Retries(), []int{3, 7, 14}) ||
		!a.EmailFailed || a.AfterLast != "uncollectible" || a.PauseSubscription || !a.TellStaff || a.ExpiryReminder != 30 {
		t.Errorf("first start = %+v", a)
	}
	s := newService(t, openDB(t), Options{})
	saved, err := s.Save(t.Context(), edit(SectionAutopay, map[string]any{
		"support_code": false, "agreement": "  I agree.\n\n  ", "bank_accounts": false, "charge_on": " DUE ",
		"email_before": true, "email_before_days": 1, "retry_days": " 2, ,010 ,", "email_failed": false,
		"after_last": "Keep_Due", "pause_subscription": true, "tell_staff": false, "expiry_reminder": 60,
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := saved.Values.Autopay
	want := Autopay{
		Agreement: "I agree.", ChargeOn: "due", EmailBefore: true, EmailBeforeDays: 1, RetryDays: "2,10",
		AfterLast: "keep_due", PauseSubscription: true, ExpiryReminder: 60,
	}
	if got != want || !slices.Equal(got.Retries(), []int{2, 10}) || len(saved.Changed) != 12 {
		t.Errorf("saved = %+v, changed %v", got, saved.Changed)
	}
	for whole, want := range map[string]string{
		"autopay.charge_on": "customer,issued,due", "autopay.email_before_days": "1,3,7",
		"autopay.after_last": "keep_due,uncollectible", "autopay.expiry_reminder": "0,14,30,60",
	} {
		if got := strings.Join(choices[whole], ","); got != want {
			t.Errorf("choices for %s = %s, want %s", whole, got, want)
		}
	}
}

// Retries gives the days that are days, and nothing for an empty list; an
// item no check would have let through is left out alone.
func TestTheDaysToTryAgain(t *testing.T) {
	for list, want := range map[string][]int{
		"":           nil,
		"3,7,14":     {3, 7, 14},
		"3,soon,14":  {3, 14},
		"0,-2,30":    {30},
		" 1 , 2 ,  ": {1, 2},
	} {
		if got := (Autopay{RetryDays: list}).Retries(); !slices.Equal(got, want) {
			t.Errorf("Retries of %q = %v, want %v", list, got, want)
		}
	}
}
