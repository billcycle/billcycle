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

package v1_test

import (
	"net/http"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// devAutopay makes autopay's tries due today, on the development server,
// whatever the hour.
const devAutopay = "/api/v1/admin/dev/autopay"

// autopayPassBody is what a pass of autopay came to.
type autopayPassBody struct {
	Tried    int `json:"tried"`
	Charged  int `json:"charged"`
	Declined int `json:"declined"`
	Told     int `json:"told"`
}

// The development server makes autopay's tries when asked, as the morning's
// pass would, for whoever may charge a saved card, and says what it came to;
// one that meets trouble says so. A Viewer may not ask.
func TestChargingAutopayNow(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)

	expect(t, a.do(request{method: http.MethodPost, path: devAutopay, cookie: kim}), http.StatusForbidden, "forbidden")
	rec := a.do(request{method: http.MethodPost, path: devAutopay, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[autopayPassBody](t, rec); got != (autopayPassBody{}) {
		t.Errorf("the pass came to %+v", got)
	}

	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	expect(t, a.do(request{method: http.MethodPost, path: devAutopay, cookie: sam}), http.StatusInternalServerError,
		"internal_error")
}
