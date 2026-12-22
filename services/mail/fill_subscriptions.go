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

package mail

// subscriptionFills read the params of a subscription's emails, to its
// customer and to staff.
var subscriptionFills = map[string]fillFunc{
	TemplateSubscriptionSkipped:        fillSubscriptionSkipped,
	TemplateSubscriptionEnded:          fillSubscriptionEnded,
	TemplateSubscriptionCancelled:      fillSubscriptionCancelled,
	TemplateSubscriptionAmount:         fillSubscriptionAmount,
	TemplateSubscriptionCancelledStaff: fillSubscriptionCancelledStaff,
	TemplateSubscriptionChange:         fillSubscriptionChange,
}

func fillSubscriptionSkipped(f *fill) {
	f.copyText("subscription.name", "name", "subscription.month", "month", "subscription.skipped", "skipped",
		"subscription.next", "next")
	f.why("why.subscription")
}

func fillSubscriptionEnded(f *fill) {
	f.copyText("subscription.name", "name", "subscription.last_invoice", "last", "subscription.ended", "ended")
	if f.is("last") {
		f.why("why.subscription")
	} else {
		f.why("why.subscription_ended")
	}
}

// fillCancelled reads what both emails about a cancelled subscription say
// of it: what it was, why, and the invoice still to pay.
func fillCancelled(f *fill) {
	f.set("subscription.amount", f.every("amount"))
	f.copyText("subscription.name", "name", "subscription.cancelled_by", "by", "subscription.reason", "reason", "subscription.ends", "ends", "subscription.ends_short", "ends_short",
		"subscription.owed_number", "owed_number", "subscription.owed_amount", "owed_amount",
		"subscription.owed_due", "owed_due")
	f.copyIs("subscription.owed", "owed")
}

func fillSubscriptionCancelled(f *fill) {
	fillCancelled(f)
	f.copyText("subscription.cancelled", "cancelled", "subscription.ends_long", "ends_long",
		"subscription.last_month", "last_month", "subscription.owed_due_long", "owed_due_long",
		"subscription.keep_url", "link")
	f.why("why.subscription_cancelled")
}

func fillSubscriptionAmount(f *fill) {
	f.set("subscription.amount", f.every("amount"))
	f.set("subscription.before", f.every("before"))
	f.copyText("subscription.name", "name", "subscription.next", "next")
	f.why("why.subscription")
}

// fillSubscriptionCancelledStaff says, at its foot, where it was sent: to
// the address Settings › Customer portal names, when it went there, or to
// each Admin and member of Billing, as it goes while there is none.
func fillSubscriptionCancelledStaff(f *fill) {
	fillCancelled(f)
	f.copyText("subscription.when", "when", "subscription.ends_full", "ends_full",
		"subscription.next_month", "next_month", "subscription.admin_url", "link")
	if at := f.text("told_at"); at != "" {
		f.why("why.subscription_cancelled_at", "address", at)
		return
	}
	f.why("why.subscription_cancelled_staff")
}

func fillSubscriptionChange(f *fill) {
	f.set("subscription.amount", f.every("amount"))
	f.copyText("subscription.name", "name", "change.by", "by", "change.email", "email", "change.from", "from",
		"subscription.admin_url", "link")
	// What they asked for by its name, which an email queued before the
	// names were the catalog's has in words already.
	what := f.text("what")
	if words, ok := f.c.words["change."+what]; ok {
		what = words
	}
	f.set("change.what", what)
	f.set("email.message", paragraphsHTML(f.p["more"], ""))
	f.why("why.subscription_change")
}
