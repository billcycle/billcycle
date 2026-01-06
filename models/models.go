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

// Package models holds the GORM structs, one per table: what a row is, and
// methods that read the row alone. There are no queries here; those belong to
// the services, which own the rules a query carries out.
//
// Every column is named with an explicit column tag, and every model says its
// table's name, so that a rename in Go never renames something in a database
// that already holds data. A column added to a table that has shipped goes at
// the end of its struct, in the order migrations add them.
package models
