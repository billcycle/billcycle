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

package subscriptions

import "context"

// Look is one look of the worker (Run), for the tests to make at the time
// they set, without waiting on its ticker.
func (s *Service) Look(ctx context.Context) { s.look(ctx) }

// RunOne makes the next run of the subscription with id when it is due on
// or before through, as a pass does, for a test to make one twice.
func (s *Service) RunOne(ctx context.Context, id uint64, through string) (sent, made bool, err error) {
	return s.run(ctx, id, through)
}

// ResumeOne resumes the subscription with id when it is still paused and its
// pause ends by through, as a pass does, for a test to find it resumed
// already.
func (s *Service) ResumeOne(ctx context.Context, id uint64, through string) error {
	return s.resumeOne(ctx, id, through)
}

// EndOne ends the subscription with id when it is still cancelled and the day
// it runs to is before through, as a pass does, for a test to find it kept or
// ended already.
func (s *Service) EndOne(ctx context.Context, id uint64, through string) error {
	return s.endOne(ctx, id, through)
}
