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

// Package files is the files staff uploaded as records, downloaded: the
// proof of an approval given for a customer, and the copy of a customer's
// tax exemption certificate. The brand's pictures are not among them: they
// are served to anybody at /brand/.
package files

import (
	filesvc "github.com/billcycle/billcycle/services/files"
)

// Handler serves the files.
type Handler struct {
	files *filesvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *filesvc.Service) *Handler {
	return &Handler{files: s}
}
