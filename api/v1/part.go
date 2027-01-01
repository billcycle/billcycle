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

package v1

// Part is which of BillCycle's two sides a listener serves: both, at one
// address, or one of them each where admin has an address of its own.
type Part int

const (
	// Both is the site and admin beside each other.
	Both Part = iota
	// SiteOnly is what customers use, and what a payment provider calls.
	SiteOnly
	// AdminOnly is what staff use.
	AdminOnly
)

// Site reports whether the part has the site in it.
func (p Part) Site() bool { return p != AdminOnly }

// Admin reports whether the part has admin in it.
func (p Part) Admin() bool { return p != SiteOnly }
