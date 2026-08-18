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

package importfile_test

import (
	"testing"

	"github.com/billcycle/billcycle/services/imports/importfile"
)

func TestMoney(t *testing.T) {
	for _, tc := range []struct {
		money    importfile.Money
		currency string
		minor    int64
		ok       bool
	}{
		{"1234.50", "USD", 123450, true},
		{"1234.5", "USD", 123450, true},
		{"1234", "USD", 123400, true},
		{"-10.00", "USD", -1000, true},
		{"0.00", "USD", 0, true},
		{"1234.500", "USD", 123450, true},
		{"1234.505", "USD", 0, false},
		{"1234", "JPY", 1234, true},
		{"1234.50", "JPY", 0, false},
		{"", "USD", 0, false},
		{"-", "USD", 0, false},
		{"1.", "USD", 0, false},
		{".5", "USD", 0, false},
		{"1,234.50", "USD", 0, false},
		{"1e3", "USD", 0, false},
		{"+5", "USD", 0, false},
		{"1234567890123456", "USD", 0, false},
		{"999999999999999", "USD", 99999999999999900, true},
	} {
		t.Run(string(tc.money)+" "+tc.currency, func(t *testing.T) {
			minor, ok := tc.money.Minor(tc.currency)
			if minor != tc.minor || ok != tc.ok {
				t.Errorf("Minor = %d, %v; want %d, %v", minor, ok, tc.minor, tc.ok)
			}
			if ok {
				if back, _ := importfile.MoneyOf(minor, tc.currency).Minor(tc.currency); back != minor {
					t.Errorf("MoneyOf(%d) reads as %d", minor, back)
				}
			}
		})
	}
}

func TestMoneyOf(t *testing.T) {
	for _, tc := range []struct {
		minor    int64
		currency string
		want     importfile.Money
	}{
		{123450, "USD", "1234.50"},
		{5, "USD", "0.05"},
		{0, "USD", "0.00"},
		{-1000, "USD", "-10.00"},
		{-5, "EUR", "-0.05"},
		{1234, "JPY", "1234"},
	} {
		if got := importfile.MoneyOf(tc.minor, tc.currency); got != tc.want {
			t.Errorf("MoneyOf(%d, %s) = %q, want %q", tc.minor, tc.currency, got, tc.want)
		}
	}
}

func TestQuantitiesAndPercentages(t *testing.T) {
	for _, tc := range []struct {
		written string
		qty     int64
		qtyOK   bool
		pct     int
		pctOK   bool
	}{
		{"1", 1000, true, 1000, true},
		{"1.5", 1500, true, 1500, true},
		{"0.125", 125, true, 125, true},
		{"6.25", 6250, true, 6250, true},
		{"100", 100000, true, 100000, true},
		{"100.001", 100001, true, 0, false},
		{"2.0005", 0, false, 0, false},
		{"-1", 0, false, 0, false},
		{"", 0, false, 0, false},
	} {
		t.Run(tc.written, func(t *testing.T) {
			if q, ok := importfile.Qty(tc.written).Thousandths(); q != tc.qty || ok != tc.qtyOK {
				t.Errorf("Qty = %d, %v; want %d, %v", q, ok, tc.qty, tc.qtyOK)
			}
			if p, ok := importfile.Pct(tc.written).Thousandths(); p != tc.pct || ok != tc.pctOK {
				t.Errorf("Pct = %d, %v; want %d, %v", p, ok, tc.pct, tc.pctOK)
			}
		})
	}
	for _, tc := range []struct {
		thousandths int64
		want        string
	}{{1500, "1.5"}, {2000, "2"}, {125, "0.125"}, {6250, "6.25"}, {0, "0"}} {
		if got := importfile.QtyOf(tc.thousandths); string(got) != tc.want {
			t.Errorf("QtyOf(%d) = %q, want %q", tc.thousandths, got, tc.want)
		}
		if got := importfile.PctOf(int(tc.thousandths)); string(got) != tc.want {
			t.Errorf("PctOf(%d) = %q, want %q", tc.thousandths, got, tc.want)
		}
	}
}

func TestDaysAndInstants(t *testing.T) {
	for _, tc := range []struct {
		written string
		day     bool
		instant bool
	}{
		{"2026-12-04", true, false},
		{"2026-02-30", false, false},
		{"2026-1-04", false, false},
		{"2026-12-04T10:15:00-05:00", false, true},
		{"2026-12-04T15:15:00Z", false, true},
		{"2026-12-04T10:15:00", false, false},
		{"2026-12-04 10:15:00-05:00", false, false},
	} {
		if got := importfile.IsDay(tc.written); got != tc.day {
			t.Errorf("IsDay(%q) = %v", tc.written, got)
		}
		if _, got := importfile.Instant(tc.written); got != tc.instant {
			t.Errorf("Instant(%q) = %v", tc.written, got)
		}
	}
}

func TestProblem(t *testing.T) {
	for _, tc := range []struct {
		problem importfile.Problem
		want    string
	}{
		{importfile.Problem{Text: "this is not a ZIP file."}, "This is not a ZIP file."},
		{importfile.Problem{Text: ""}, ""},
		{importfile.Problem{File: "manifest.json", Text: "it is not JSON."}, "manifest.json: it is not JSON."},
		{importfile.Problem{File: "invoices.jsonl", Line: 12, Text: "the line is not JSON."},
			"invoices.jsonl, line 12: the line is not JSON."},
		{importfile.Problem{File: "invoices.jsonl", Line: 12, ID: "inv-0012", Text: "total is missing."},
			"invoices.jsonl, line 12, inv-0012: total is missing."},
	} {
		if got := tc.problem.String(); got != tc.want {
			t.Errorf("String() = %q, want %q", got, tc.want)
		}
	}
	var ps importfile.Problems
	for range importfile.MaxProblems + 3 {
		ps.Add(importfile.Problem{Text: "wrong."})
	}
	if len(ps.List) != importfile.MaxProblems || ps.More != 3 || ps.Count() != importfile.MaxProblems+3 {
		t.Errorf("kept %d, more %d", len(ps.List), ps.More)
	}
}
