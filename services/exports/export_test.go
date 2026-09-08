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

package exports

import "context"

// OpenFile is the file of the export with id, to read as a download reads
// it, for the tests outside the package.
func OpenFile(ctx context.Context, s *Service, id uint64) (*File, error) {
	e, err := s.One(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.file(ctx, e)
}
