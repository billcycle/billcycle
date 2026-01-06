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

import "time"

// Setting is one setting an Admin changed from its default, under its whole
// name: its section's and its own, joined by a dot ("server.log_level").
//
// A setting at its default has no row, so the table is also the list of what
// was changed, and a default that improves in a later release reaches every
// installation that never changed it.
type Setting struct {
	Name string `gorm:"column:name;primaryKey;size:96"`
	// Value is the setting as text, the way services/settings writes it.
	Value     string    `gorm:"column:value;type:text;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
	// UpdatedBy is who changed it, as a name to show: the trail outlives the
	// person, so it is not a key.
	UpdatedBy string `gorm:"column:updated_by;size:255;not null"`
}

// TableName is the settings table.
func (Setting) TableName() string { return "settings" }
