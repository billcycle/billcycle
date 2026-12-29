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

//go:build conformance

// Package conformance asks the world outside whether what BillCycle says of it
// still holds. None of it is part of the suite, as a change is not to be
// stopped by what somebody else had to say that morning: make conformance runs
// it, and GitHub once a week.
//
//	databases_test.go  which versions of the databases are still looked after
package conformance
