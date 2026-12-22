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

// Package imports is Settings › Data's import: an import file uploaded,
// then read and counted, its dry run, the import itself and its undo. Each
// runs in the background, on the server that was asked, and the page
// follows it by asking for the import again, every second while it runs.
//
// An import is addressed by its ID (/admin/imports/7).
package imports

import (
	"time"

	"github.com/billcycle/billcycle/apierr"
	importsvc "github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves the imports.
type Handler struct {
	imports *importsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *importsvc.Service) *Handler {
	return &Handler{imports: s}
}

// dryRunRequest is a dry run's choices: the kinds of record the file holds
// that are left out, each with the kinds that need it, whether the earlier
// links of the invoices and quotes are left out too, and whether the
// people who had a login are invited to the portal as the import ends. A
// CSV file's are where each of its columns goes, by the key of a field or
// "" for none, all of them or none to take what their names matched, and
// whether a row whose record BillCycle holds updates it ("update") or is
// skipped.
type dryRunRequest struct {
	Leave      []string `json:"leave"`
	LeaveLinks bool     `json:"leave_links"`
	Invite     bool     `json:"invite"`
	Columns    []string `json:"columns"`
	Existing   string   `json:"existing"`
}

// runRequest is Import now: the key of the dry run it follows, which must
// be the last, of the same file and choices.
type runRequest struct {
	Key string `json:"key"`
}

// standingResponse is where importing stands, as the overview shows it.
type standingResponse struct {
	// Current is the import under way, from its upload until it is imported
	// or given up: null when there is none.
	Current *importResponse `json:"current"`
	// DryRun is the import whose dry run was the last, while what it came
	// to is kept: null when there is none.
	DryRun *importResponse `json:"dry_run"`
	// Last is the last import of all when it was imported, being undone or
	// undone: null otherwise.
	Last *importResponse `json:"last"`
}

// importResponse is an import as the page follows it.
type importResponse struct {
	ID uint64 `json:"id"`
	// Source is what it reads its records from, file or csv, and Holds the
	// kind of record a CSV file holds: "" for an import file.
	Source string `json:"source"`
	Holds  string `json:"holds"`
	// Status is where it stands: counting, counted, waiting, dry_running,
	// ready, problems, importing, imported, failed, cancelled, undoing or
	// undone.
	Status string `json:"status"`
	// Progress is how far its run has come.
	Progress progressResponse `json:"progress"`
	// FileName and ByteCount are the file's name as it was uploaded, and
	// its size; WrittenBy and WrittenAt what its manifest says wrote it, and
	// when: "" and null until it is read.
	FileName  string     `json:"file_name"`
	ByteCount int64      `json:"byte_count"`
	WrittenBy string     `json:"written_by"`
	WrittenAt *time.Time `json:"written_at"`
	// Found is what the file holds, kind by kind, once it is read; Leave
	// the kinds its last dry run left out, LeaveLinks whether it left the
	// earlier links out, and Invite whether it invites the people who had
	// a login.
	Found      []foundResponse `json:"found"`
	Leave      []string        `json:"leave"`
	LeaveLinks bool            `json:"leave_links"`
	Invite     bool            `json:"invite"`
	// Columns are a CSV file's columns, once it is read, each with what its
	// first row holds and where its name says it goes, and Fields the
	// custom fields a column can go to besides BillCycle's own; Matched is
	// where its last dry run sent each column, and Existing whether a row
	// whose record BillCycle holds updated it ("update") or was skipped
	// (""). All empty for an import file.
	Columns  []columnResponse `json:"columns"`
	Fields   []fieldResponse  `json:"fields"`
	Matched  []string         `json:"matched"`
	Existing string           `json:"existing"`
	// Targets are BillCycle's own fields a CSV file's column can go to, by
	// their keys, in the order the matching table offers them: empty for
	// an import file.
	Targets []string `json:"targets"`
	// Result is what its last dry run or its import came to, or the
	// problems that stopped its file being read: null before any of them.
	Result *resultResponse `json:"result"`
	// DryRunKey is the key Import now sends back, "" until a dry run went
	// through clean; DryRunAt, DryRunBy and DryRunMs when the last dry run
	// ended, who asked for it, and how long its write took.
	DryRunKey string     `json:"dry_run_key"`
	DryRunAt  *time.Time `json:"dry_run_at"`
	DryRunBy  string     `json:"dry_run_by"`
	DryRunMs  int64      `json:"dry_run_ms"`
	// StartedBy and CreatedAt are who uploaded the file, and when.
	StartedBy string    `json:"started_by"`
	CreatedAt time.Time `json:"created_at"`
	// ImportedAt, ImportedBy and TookMs are when it was imported, by whom
	// and how long it took; UndoneAt and UndoneBy when it was undone, and by
	// whom.
	ImportedAt *time.Time `json:"imported_at"`
	ImportedBy string     `json:"imported_by"`
	TookMs     int64      `json:"took_ms"`
	UndoneAt   *time.Time `json:"undone_at"`
	UndoneBy   string     `json:"undone_by"`
	// Problem is why its last run failed, in words: "" when none did.
	Problem string `json:"problem"`
	// Refusal is why an import imported can no longer be undone, as the end
	// of a sentence: "" while it can.
	Refusal string `json:"refusal"`
	// Bound is why Import now is refused for the time the dry run's write
	// took, on SQLite, in words: "" when it is not.
	Bound string `json:"bound"`
}

// columnResponse is a CSV file's column, as the matching table shows it:
// its name, what its first row holds ("" when nothing), and the field its
// name matched, by its key ("" for none).
type columnResponse struct {
	Name  string `json:"name"`
	First string `json:"first"`
	To    string `json:"to"`
}

// fieldResponse is a custom field a CSV file's column can go to: its key,
// "field:" and its ID, and its name.
type fieldResponse struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// progressResponse is how far a run has come: reading, checking, writing
// or undoing, and in the writing and the undoing, how many records of how
// many.
type progressResponse struct {
	Phase string `json:"phase"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// foundResponse is one kind of record the file holds: how many, the kinds
// it cannot come without, for invoices the first and last numbers, for
// invoices and quotes how many carry earlier links, and for customers how
// many of their people had a login.
type foundResponse struct {
	Kind   string   `json:"kind"`
	Count  int      `json:"count"`
	Needs  []string `json:"needs"`
	First  string   `json:"first"`
	Last   string   `json:"last"`
	Linked int      `json:"linked"`
	Logins int      `json:"logins"`
}

// resultResponse is what a dry run or an import came to.
type resultResponse struct {
	// Problems are what stop the import, with the number of those not
	// listed: none when nothing does.
	Problems     []problemResponse `json:"problems"`
	MoreProblems int               `json:"more_problems"`
	// Warnings are what is worth knowing before importing.
	Warnings []warningResponse `json:"warnings"`
	// Open is what the open invoices come to, by currency.
	Open []openResponse `json:"open"`
	// Brought is what the import brings, kind by kind.
	Brought []broughtResponse `json:"brought"`
	// Invited are the people who had a login the import invited to the
	// portal as it ended, and NotInvited those whose invitations failed.
	Invited    int `json:"invited"`
	NotInvited int `json:"not_invited"`
	// Updated, Unchanged and Skipped count the rows of a CSV file whose
	// records BillCycle holds already: those the row changes, those that
	// hold what the row says already, and those left as they are.
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Skipped   int `json:"skipped"`
}

// problemResponse is one problem: the member of the file, the line and the
// record's id it is in, where it is in one, and what it is.
type problemResponse struct {
	File string `json:"file"`
	Line int    `json:"line"`
	ID   string `json:"id"`
	Text string `json:"text"`
}

// warningResponse is one thing worth knowing, by its code, which the page
// words: how many records it is of, the values its words name, up to ten
// examples, and how many more there are.
type warningResponse struct {
	Code     string              `json:"code"`
	Count    int                 `json:"count"`
	Values   map[string]string   `json:"values"`
	Examples []map[string]string `json:"examples"`
	More     int                 `json:"more"`
}

// openResponse is what the open invoices in a currency come to, in its
// minor units, and how many they are.
type openResponse struct {
	Currency    string `json:"currency"`
	Outstanding int64  `json:"outstanding"`
	Count       int    `json:"count"`
}

// broughtResponse is how many records of a kind an import brings.
type broughtResponse struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

func newStandingResponse(l utils.Locale, st *importsvc.Standing) standingResponse {
	return standingResponse{
		Current: newImportResponse(l, st.Current), DryRun: newImportResponse(l, st.DryRun), Last: newImportResponse(l, st.Last),
	}
}

// newImportResponse is o as the page reads it, or nil for none.
func newImportResponse(l utils.Locale, o *importsvc.One) *importResponse {
	if o == nil {
		return nil
	}
	imp := o.Import
	out := &importResponse{
		ID: imp.ID, Source: imp.Source, Holds: imp.Holds, Status: imp.Status,
		Progress: progressResponse{Phase: o.Progress.Phase, Done: o.Progress.Done, Total: o.Progress.Total},
		FileName: imp.FileName, ByteCount: imp.ByteCount, WrittenBy: imp.WrittenBy, WrittenAt: imp.WrittenAt,
		Found: []foundResponse{}, Leave: []string{}, Result: newResultResponse(l, o.Result),
		DryRunKey: imp.DryRunKey, DryRunAt: imp.DryRunAt, DryRunBy: imp.DryRunBy, DryRunMs: imp.DryRunMs,
		StartedBy: imp.StartedBy, CreatedAt: imp.CreatedAt, ImportedAt: imp.ImportedAt, ImportedBy: imp.ImportedBy,
		TookMs: imp.TookMs, UndoneAt: imp.UndoneAt, UndoneBy: imp.UndoneBy, Problem: apierr.Retold(l, imp.Problem),
		Refusal: o.Refusal.In(l),
	}
	if o.Bound != nil {
		out.Bound = o.Bound(l)
	}
	for _, k := range o.Found.Kinds {
		needs := k.Needs
		if needs == nil {
			needs = []string{}
		}
		out.Found = append(out.Found, foundResponse{Kind: k.Kind, Count: k.Count, Needs: needs, First: k.First,
			Last: k.Last, Linked: k.Linked, Logins: k.Logins})
	}
	out.Leave, out.LeaveLinks = append(out.Leave, o.Choices.Leave...), o.Choices.LeaveLinks
	out.Invite = o.Choices.Invite
	out.Columns, out.Fields = []columnResponse{}, []fieldResponse{}
	for _, c := range o.Found.Columns {
		out.Columns = append(out.Columns, columnResponse{Name: c.Name, First: c.First, To: c.To})
	}
	for _, f := range o.Found.Fields {
		out.Fields = append(out.Fields, fieldResponse{Key: f.Key, Name: f.Name})
	}
	out.Matched, out.Existing = append([]string{}, o.Choices.Columns...), o.Choices.Existing
	out.Targets = importsvc.CSVTargets(imp.Holds)
	return out
}

// newResultResponse is r as the page reads it, or nil for none.
func newResultResponse(l utils.Locale, r *importsvc.Result) *resultResponse {
	if r == nil {
		return nil
	}
	out := &resultResponse{
		Problems: []problemResponse{}, MoreProblems: r.Problems.More, Warnings: []warningResponse{},
		Open: []openResponse{}, Brought: []broughtResponse{}, Invited: r.Invited, NotInvited: r.NotInvited,
		Updated: r.Updated, Unchanged: r.Unchanged, Skipped: r.Skipped,
	}
	for _, p := range r.Problems.List {
		out.Problems = append(out.Problems, problemResponse{File: p.File, Line: p.Line, ID: p.ID, Text: apierr.Retold(l, p.Text)})
	}
	for _, w := range r.Warnings {
		values, examples := w.Values, w.Examples
		if values == nil {
			values = map[string]string{}
		}
		if examples == nil {
			examples = []map[string]string{}
		}
		out.Warnings = append(out.Warnings, warningResponse{Code: w.Code, Count: w.Count, Values: values,
			Examples: examples, More: w.More})
	}
	for _, o := range r.Open {
		out.Open = append(out.Open, openResponse{Currency: o.Currency, Outstanding: o.Outstanding, Count: o.Count})
	}
	for _, b := range r.Brought {
		out.Brought = append(out.Brought, broughtResponse{Kind: b.Kind, Count: b.Count})
	}
	return out
}
