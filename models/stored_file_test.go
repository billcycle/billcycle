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

import (
	"slices"
	"testing"
)

// The brand's pictures are shown to anybody; a proof and a certificate are
// the customer's business, and something that is no purpose is neither.
func TestIsBrandPicture(t *testing.T) {
	tests := []struct {
		purpose string
		want    bool
	}{
		{FileLogo, true},
		{FileLogoDark, true},
		{FileIcon, true},
		{FileQuoteProof, false},
		{FileTaxCertificate, false},
		{"", false},
		{"favicon", false},
	}
	for _, tt := range tests {
		t.Run(tt.purpose, func(t *testing.T) {
			if got := IsBrandPicture(tt.purpose); got != tt.want {
				t.Errorf("IsBrandPicture(%q) = %v, want %v", tt.purpose, got, tt.want)
			}
		})
	}
}

// Every purpose is listed once, the brand's pictures first.
func TestFilePurposes(t *testing.T) {
	got := FilePurposes()
	want := []string{FileLogo, FileLogoDark, FileIcon, FileQuoteProof, FileTaxCertificate}
	if !slices.Equal(got, want) {
		t.Errorf("FilePurposes() = %v, want %v", got, want)
	}
	if (StoredFile{}).TableName() != "stored_files" {
		t.Errorf("TableName() = %q", (StoredFile{}).TableName())
	}
}
