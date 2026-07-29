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

// portalFills read the params of the emails that sign a customer's contact
// in to the portal.
var portalFills = map[string]fillFunc{
	TemplateSignInLink:   fillSignInLink,
	TemplatePortalInvite: fillPortalInvite,
}

func fillSignInLink(f *fill) {
	f.copyText("portal.signin_url", "link", "portal.minutes", "minutes", "staff.name", "by")
	if f.is("by") {
		f.why("why.signin_sent", "by", f.text("by"))
	} else {
		f.why("why.signin_asked")
	}
}

func fillPortalInvite(f *fill) {
	f.copyText("portal.signin_url", "link", "portal.days", "days", "portal.by", "by")
	f.copyIs("portal.added", "added", "portal.passwords", "passwords")
	switch {
	case f.is("added"):
		f.why("why.invite_added", "by", f.text("by"))
	case f.is("by"):
		f.why("why.invite_by", "by", f.text("by"))
	default:
		f.why("why.invite")
	}
}
