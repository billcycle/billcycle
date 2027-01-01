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
	"encoding/base32"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/services/twostep"
	"github.com/billcycle/billcycle/testsupport"
)

// twoStepSession is the part of a session's body that says how two-step
// sign-in stands for whoever is signed in.
type twoStepSession struct {
	Staff struct {
		Username           string `json:"username"`
		MustChoosePassword bool   `json:"must_choose_password"`
		TwoStep            struct {
			On              bool       `json:"on"`
			Since           *time.Time `json:"since"`
			By              string     `json:"by"`
			SetUp           bool       `json:"set_up"`
			BackupCodesLeft int        `json:"backup_codes_left"`
			Needs           string     `json:"needs"`
		} `json:"two_step"`
	} `json:"staff"`
}

// setUpBody is a set-up begun.
type setUpBody struct {
	Key         string   `json:"key"`
	QRCode      string   `json:"qr_code"`
	BackupCodes []string `json:"backup_codes"`
	SetUp       string   `json:"set_up"`
}

// appKey is the key a set-up gives the app, as typed into one.
func appKey(t *testing.T, begun setUpBody) []byte {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ReplaceAll(begun.Key, " ", ""))
	if err != nil {
		t.Fatalf("the key %q: %v", begun.Key, err)
	}
	return key
}

// notTheCode is six digits that are not key's code now, nor within a minute
// either side.
func notTheCode(key []byte) string {
	var near []string
	for at := -2; at <= 2; at++ {
		near = append(near, twostep.Code(key, time.Now().Add(time.Duration(at)*30*time.Second)))
	}
	for n := 0; ; n++ {
		if guess := fmt.Sprintf("%06d", n); !slices.Contains(near, guess) {
			return guess
		}
	}
}

// twoStepOn turns two-step sign-in on for all staff, as the Admin signed in
// with cookie.
func (a *api) twoStepOn(cookie *http.Cookie, on bool) {
	a.t.Helper()
	expect(a.t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/signin", cookie: cookie,
		body: map[string]any{"two_step": on}}), http.StatusOK, "")
}

// beginTwoStep begins setting two-step sign-in up in the session cookie is
// for.
func (a *api) beginTwoStep(cookie *http.Cookie) setUpBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/two-step/setups", cookie: cookie})
	expect(a.t, rec, http.StatusCreated, "")
	return decode[setUpBody](a.t, rec)
}

// finishTwoStep finishes a set-up with code.
func (a *api) finishTwoStep(cookie *http.Cookie, begun setUpBody, code string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.do(request{method: http.MethodPut, path: "/api/v1/admin/two-step", cookie: cookie,
		body: map[string]string{"set_up": begun.SetUp, "code": code}})
}

// typeCode types a code, from the app or a backup code, after the password.
func (a *api) typeCode(cookie *http.Cookie, path, code string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/" + path, cookie: cookie,
		body: map[string]string{"code": code}})
}

// The whole of two-step sign-in through the API: an Admin turns it on; a
// session opened before it goes on as it was and may set it up; each
// sign-in after it waits for the code, or for setting it up, and opens
// nothing else meanwhile; a backup code works once in place of a code; new
// backup codes and a new phone are set up from a session let in; and an
// Admin resets somebody's for a lost phone, signing them out.
func TestTwoStepSignInThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)

	// Off, there is nothing to set up.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/two-step/setups", cookie: sam}),
		http.StatusConflict, "conflict")
	a.twoStepOn(sam, true)

	// Sam's session, opened before, goes on as it was, and says it is on,
	// since when and by whom, and that Sam has not set it up.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	two := decode[twoStepSession](t, rec).Staff.TwoStep
	if !two.On || two.Since == nil || time.Since(*two.Since) > time.Minute || two.By != "Sam Ortiz" || two.SetUp || two.Needs != "" {
		t.Fatalf("Sam's session: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings/signin/facts", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if facts := decode[struct {
		TwoStep struct {
			SetUp int `json:"set_up"`
			Of    int `json:"of"`
		} `json:"two_step"`
	}](t, rec); facts.TwoStep.SetUp != 0 || facts.TwoStep.Of != 2 {
		t.Fatalf("facts: %s", rec.Body)
	}

	// Lee's password opens a session that may do nothing but set it up.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions",
		body: map[string]string{"username": "lchen", "password": leePassword}})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[twoStepSession](t, rec).Staff.TwoStep; got.Needs != staff.NeedsSetUp || got.SetUp {
		t.Fatalf("Lee's sign-in: %s", rec.Body)
	}
	leeCookie := sessionCookie(t, rec)
	for _, path := range []string{"/api/v1/admin/team", "/api/v1/admin/profile/sessions", "/api/v1/admin/home"} {
		rec := a.do(request{method: http.MethodGet, path: path, cookie: leeCookie})
		expect(t, rec, http.StatusForbidden, "two_step_required")
		if got := decode[errorBody](t, rec).Details["needs"]; got != staff.NeedsSetUp {
			t.Fatalf("%s: needs %v", path, got)
		}
	}
	expect(t, a.typeCode(leeCookie, "codes", "482 913"), http.StatusConflict, "conflict")

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/two-step/setups", cookie: leeCookie})
	expect(t, rec, http.StatusCreated, "")
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("a set-up's answer, with its key and backup codes, may be kept")
	}
	begun := decode[setUpBody](t, rec)
	if !strings.HasPrefix(begun.QRCode, "<svg") || len(begun.BackupCodes) != 10 || begun.SetUp == "" ||
		len(strings.ReplaceAll(begun.Key, " ", "")) != 32 {
		t.Fatalf("the set-up: %s", rec.Body)
	}
	key := appKey(t, begun)
	expect(t, a.finishTwoStep(leeCookie, begun, "12"), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.finishTwoStep(leeCookie, setUpBody{SetUp: "not one"}, "482913"), http.StatusConflict, "conflict")
	rec = a.finishTwoStep(leeCookie, begun, twostep.Code(key, time.Now()))
	expect(t, rec, http.StatusOK, "")
	if got := decode[twoStepSession](t, rec).Staff.TwoStep; got.Needs != "" || !got.SetUp || got.BackupCodesLeft != 10 {
		t.Fatalf("set up: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/team", cookie: leeCookie}), http.StatusOK, "")

	// The next sign-in waits for the code, which opens nothing else, nor
	// the first password or a set-up, meanwhile.
	leeCookie = a.signIn("lchen", leePassword, phoneUA)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: leeCookie})
	expect(t, rec, http.StatusOK, "")
	if got := decode[twoStepSession](t, rec).Staff.TwoStep; got.Needs != staff.NeedsCode {
		t.Fatalf("the next sign-in: %s", rec.Body)
	}
	for _, req := range []request{
		{method: http.MethodGet, path: "/api/v1/admin/team"},
		{method: http.MethodPut, path: "/api/v1/admin/first-password", body: map[string]string{"password": patPassword}},
		{method: http.MethodPost, path: "/api/v1/admin/two-step/setups"},
		{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations", body: map[string]string{"password": leePassword}},
	} {
		req.cookie = leeCookie
		rec := a.do(req)
		expect(t, rec, http.StatusForbidden, "two_step_required")
		if got := decode[errorBody](t, rec).Details["needs"]; got != staff.NeedsCode {
			t.Fatalf("%s %s: needs %v", req.method, req.path, got)
		}
	}

	// A wrong code is said to be, with the lock it counts towards, and the
	// session waits on.
	expect(t, a.typeCode(leeCookie, "codes", "not a code"), http.StatusUnprocessableEntity, "validation_failed")
	rec = a.typeCode(leeCookie, "codes", notTheCode(key))
	expect(t, rec, http.StatusUnauthorized, "two_step_code_wrong")
	if got := decode[errorBody](t, rec).Details; got["tries"] != float64(5) || got["minutes"] != float64(15) {
		t.Fatalf("a wrong code: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: leeCookie}), http.StatusOK, "")
	rec = a.typeCode(leeCookie, "codes", twostep.Code(key, time.Now().Add(30*time.Second)))
	expect(t, rec, http.StatusCreated, "")
	if got := decode[twoStepSession](t, rec).Staff.TwoStep; got.Needs != "" {
		t.Fatalf("after the code: %s", rec.Body)
	}
	if got := a.rows(&models.Staff{}, "id = ? AND failed_sign_ins = 0", lee.ID); got != 1 {
		t.Fatal("the code let the session in, and the wrong one before it still counts")
	}

	// A backup code works once in place of the code.
	other := a.signIn("lchen", leePassword, computerUA)
	expect(t, a.typeCode(other, "backup-codes", "not a code"), http.StatusUnprocessableEntity, "validation_failed")
	rec = a.typeCode(other, "backup-codes", begun.BackupCodes[0])
	expect(t, rec, http.StatusCreated, "")
	if got := decode[twoStepSession](t, rec).Staff.TwoStep; got.Needs != "" || got.BackupCodesLeft != 9 {
		t.Fatalf("after a backup code: %s", rec.Body)
	}
	again := a.signIn("lchen", leePassword, computerUA)
	expect(t, a.typeCode(again, "backup-codes", begun.BackupCodes[0]), http.StatusUnauthorized, "two_step_code_wrong")

	// From a session let in, ten new backup codes, and a new phone.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/two-step/backup-codes", cookie: leeCookie})
	expect(t, rec, http.StatusCreated, "")
	if codes := decode[struct {
		BackupCodes []string `json:"backup_codes"`
	}](t, rec).BackupCodes; len(codes) != 10 {
		t.Fatalf("new backup codes: %s", rec.Body)
	}
	newPhone := a.beginTwoStep(leeCookie)
	rec = a.finishTwoStep(leeCookie, newPhone, twostep.Code(appKey(t, newPhone), time.Now()))
	expect(t, rec, http.StatusOK, "")
	if got := decode[twoStepSession](t, rec).Staff.TwoStep; got.Needs != "" || got.BackupCodesLeft != 10 {
		t.Fatalf("after a new phone: %s", rec.Body)
	}

	// Sam sets it up from the session opened before it was on, and Team
	// shows who has.
	samPhone := a.beginTwoStep(sam)
	expect(t, a.finishTwoStep(sam, samPhone, twostep.Code(appKey(t, samPhone), time.Now())), http.StatusOK, "")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/team", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	for _, m := range decode[struct {
		Members []struct {
			Username string `json:"username"`
			TwoStep  bool   `json:"two_step"`
		} `json:"members"`
	}](t, rec).Members {
		if !m.TwoStep {
			t.Fatalf("%s has not set it up, says Team: %s", m.Username, rec.Body)
		}
	}

	// An Admin resets Lee's, for a lost phone: Lee is signed out
	// everywhere, and the next sign-in sets it up afresh. Nobody resets
	// their own.
	expect(t, a.do(request{method: http.MethodDelete, path: fmt.Sprintf("/api/v1/admin/team/%d/two-step", lee.ID), cookie: leeCookie}),
		http.StatusForbidden, "forbidden")
	rec = a.do(request{method: http.MethodDelete, path: fmt.Sprintf("/api/v1/admin/team/%d/two-step", lee.ID), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	reset := decode[struct {
		Member struct {
			TwoStep bool `json:"two_step"`
		} `json:"member"`
		SignedOut int `json:"signed_out"`
	}](t, rec)
	if reset.Member.TwoStep || reset.SignedOut != 4 {
		t.Fatalf("the reset: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: leeCookie}), http.StatusUnauthorized, "unauthorized")
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions",
		body: map[string]string{"username": "lchen", "password": leePassword}})
	if got := decode[twoStepSession](t, rec).Staff.TwoStep; got.Needs != staff.NeedsSetUp {
		t.Fatalf("after the reset: %s", rec.Body)
	}
	if a.rows(&models.BackupCode{}, "staff_id = ?", lee.ID) != 0 {
		t.Fatal("the reset left backup codes")
	}
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/admin/team/99999/two-step", cookie: sam}),
		http.StatusNotFound, "not_found")

	// Turned off, a session waiting for a set-up ends, as it was never let
	// in, and Sam's session ends nothing.
	waiting := sessionCookie(t, rec)
	a.twoStepOn(sam, false)
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/team", cookie: waiting}),
		http.StatusUnauthorized, "unauthorized")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/two-step/backup-codes", cookie: sam}),
		http.StatusConflict, "conflict")
}

// Wrong codes lock the account as wrong passwords do, and the trail records
// it; a session opened with a temporary password types the code first, and
// then chooses its password.
func TestTwoStepAndTheLock(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	pat := a.member("pmoss", "Pat Moss", models.RoleStaff, patPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	a.twoStepOn(sam, true)
	keys := map[string][]byte{}
	for _, who := range []struct{ username, password string }{{"lchen", leePassword}, {"pmoss", patPassword}} {
		cookie := a.signIn(who.username, who.password, computerUA)
		begun := a.beginTwoStep(cookie)
		keys[who.username] = appKey(t, begun)
		expect(t, a.finishTwoStep(cookie, begun, twostep.Code(keys[who.username], time.Now())), http.StatusOK, "")
	}

	lee := a.signIn("lchen", leePassword, computerUA)
	for range 4 {
		expect(t, a.typeCode(lee, "codes", notTheCode(keys["lchen"])), http.StatusUnauthorized, "two_step_code_wrong")
	}
	expect(t, a.typeCode(lee, "codes", notTheCode(keys["lchen"])), http.StatusLocked, "account_locked")
	expect(t, a.typeCode(lee, "codes", twostep.Code(keys["lchen"], time.Now().Add(30*time.Second))), http.StatusLocked,
		"account_locked")
	if a.rows(&models.Activity{}, "action = ?", staff.ActionLocked) != 1 {
		t.Fatal("the lock was not recorded")
	}

	// Pat's temporary password is followed by the code, and then by a
	// password of Pat's own.
	rec := a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/team/%d/temporary-password", pat.ID), cookie: sam})
	expect(t, rec, http.StatusCreated, "")
	temporary := decode[struct {
		TemporaryPassword string `json:"temporary_password"`
	}](t, rec).TemporaryPassword
	patCookie := a.signIn("pmoss", temporary, phoneUA)
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/first-password", cookie: patCookie,
		body: map[string]string{"password": kimPassword}}), http.StatusForbidden, "two_step_required")
	rec = a.typeCode(patCookie, "codes", twostep.Code(keys["pmoss"], time.Now().Add(30*time.Second)))
	expect(t, rec, http.StatusCreated, "")
	if got := decode[twoStepSession](t, rec).Staff; !got.MustChoosePassword || got.TwoStep.Needs != "" {
		t.Fatalf("after the code: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/team", cookie: patCookie}), http.StatusForbidden,
		"password_change_required")
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/first-password", cookie: patCookie,
		body: map[string]string{"password": kimPassword}}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: patCookie}), http.StatusOK, "")
}

// Each two-step endpoint answers a database that fails with a 500, saying
// nothing of why: as it takes the step, and as it reads the session it
// answers with once the step is taken. A body that is not an object, and an
// ID that is not a number, are the client's to mend.
func TestTwoStepWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	a.twoStepOn(sam, true)
	leeCookie := a.signIn("lchen", leePassword, computerUA)
	begun := a.beginTwoStep(leeCookie)
	key := appKey(t, begun)
	expect(t, a.finishTwoStep(leeCookie, begun, twostep.Code(key, time.Now())), http.StatusOK, "")
	next := twostep.Code(key, time.Now().Add(30*time.Second))

	for _, req := range []request{
		{method: http.MethodPost, path: "/api/v1/admin/sessions/current/codes", body: "not an object"},
		{method: http.MethodPost, path: "/api/v1/admin/sessions/current/backup-codes", body: "not an object"},
		{method: http.MethodPut, path: "/api/v1/admin/two-step", body: "not an object"},
	} {
		req.cookie = a.signIn("lchen", leePassword, phoneUA)
		if req.method == http.MethodPut {
			req.cookie = sam
		}
		expect(t, a.do(req), http.StatusUnprocessableEntity, "validation_failed")
	}
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/admin/team/lee/two-step", cookie: sam}),
		http.StatusBadRequest, "bad_request")

	backupCodes := testsupport.Fault{Op: testsupport.Query, Table: "backup_codes"}
	// finish is the body that finishes a set-up of Sam's, begun afresh.
	finish := func(t *testing.T) any {
		samPhone := a.beginTwoStep(sam)
		return map[string]string{"set_up": samPhone.SetUp, "code": twostep.Code(appKey(t, samPhone), time.Now())}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		req   request
		body  func(t *testing.T) any
	}{
		{"the session", backupCodes, request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: leeCookie}, nil},
		{"a code", trail, request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/codes",
			body: map[string]string{"code": next}}, nil},
		{"the session after a code", backupCodes, request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/codes",
			body: map[string]string{"code": next}}, nil},
		{"a backup code", trail, request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/backup-codes",
			body: map[string]string{"code": begun.BackupCodes[0]}}, nil},
		{"the session after a backup code", testsupport.Fault{Op: testsupport.Query, Table: "backup_codes", After: 1},
			request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/backup-codes",
				body: map[string]string{"code": begun.BackupCodes[1]}}, nil},
		{"a set-up finished", trail, request{method: http.MethodPut, path: "/api/v1/admin/two-step", cookie: sam}, finish},
		{"the session after a set-up", backupCodes, request{method: http.MethodPut, path: "/api/v1/admin/two-step", cookie: sam}, finish},
		{"new backup codes", trail, request{method: http.MethodPost, path: "/api/v1/admin/two-step/backup-codes", cookie: leeCookie}, nil},
		{"a reset", trail, request{method: http.MethodDelete, path: fmt.Sprintf("/api/v1/admin/team/%d/two-step", lee.ID), cookie: sam}, nil},
		{"the facts", testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 2},
			request{method: http.MethodGet, path: "/api/v1/admin/settings/signin/facts", cookie: sam}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := tt.req
			if req.cookie == nil {
				// A session of Lee's of its own, waiting for the code.
				req.cookie = a.signIn("lchen", leePassword, phoneUA)
			}
			if tt.body != nil {
				req.body = tt.body(t)
			}
			var rec *httptest.ResponseRecorder
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, tt.fault)
				rec = a.do(req)
			})
			failed(t, rec)
		})
	}
}
