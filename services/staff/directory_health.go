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

package staff

import (
	"context"
	"sync"
	"time"

	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/services/settings"
)

const (
	// HealthEvery is how often the directory is asked how it does, at most:
	// every settings page shows the dot beside Staff sign-in, and Settings ›
	// Server asks again every minute on its own.
	HealthEvery = time.Minute
	// HealthLeftAlone is how long it is not asked after it refused the bind
	// account. Many a directory locks out an account that comes with a wrong
	// password again and again, and then it refuses the right one too.
	HealthLeftAlone = 15 * time.Minute
)

// DirectoryHealth is how the saved directory does, for the dot beside Staff
// sign-in and Settings › Server's Directory row.
type DirectoryHealth struct {
	directory.Health
	// Unusable is why the saved settings cannot be used at all, which they
	// were checked as they were saved not to be; "" while they can.
	Unusable string
	// AskedAt is when the directory was asked, and Next when it is asked
	// again at the soonest.
	AskedAt, Next time.Time
}

// watch remembers what the directory last said of its health, and for which
// settings, so that it is asked at most as often as HealthEvery says.
type watch struct {
	mu    sync.Mutex
	asked [7]string
	was   DirectoryHealth
}

// DirectoryHealth is how the directory does, and false while it is off. It
// is asked again once a minute is up, at once when fresh, as Settings ›
// Server's Check now asks, and at once for settings changed since; but with
// the settings it refused the bind account for, never sooner than 15
// minutes after. Whoever comes while it is being asked waits for the same
// answer.
func (s *Service) DirectoryHealth(ctx context.Context, fresh bool) (DirectoryHealth, bool) {
	p := s.policy()
	if !p.Directory {
		return DirectoryHealth{}, false
	}
	s.watch.mu.Lock()
	defer s.watch.mu.Unlock()
	now, in := s.now(), directoryOf(p)
	was := s.watch.was
	if s.watch.asked == in && !was.AskedAt.IsZero() && now.Before(was.Next) && (!fresh || was.RefusedAccount()) {
		return was, true
	}
	h := DirectoryHealth{AskedAt: now}
	if d, err := directory.New(p.DirectorySettings(), s.log); err != nil {
		h.Unusable = err.Error()
	} else {
		// The answer is for whoever asks next as well, so it is not given
		// up with this request: the directory's own wait bounds it.
		h.Health = d.Health(context.WithoutCancel(ctx))
	}
	s.remember(in, h)
	return s.watch.was, true
}

// toldHealth is what the check before a save found the directory of these
// settings to say, which is as good as asking it again: the dot beside Staff
// sign-in says it at once, and the directory is not asked again within the
// minute.
func (s *Service) toldHealth(v settings.SignIn, trial directory.Trial) {
	s.watch.mu.Lock()
	defer s.watch.mu.Unlock()
	s.remember(directoryOf(v), DirectoryHealth{Health: trial.Health(), AskedAt: s.now()})
}

// remember keeps h, as asked of the settings in, until it is asked again.
// It runs under the watch's lock.
func (s *Service) remember(in [7]string, h DirectoryHealth) {
	h.Next = h.AskedAt.Add(HealthEvery)
	if h.RefusedAccount() {
		h.Next = h.AskedAt.Add(HealthLeftAlone)
	}
	s.watch.asked, s.watch.was = in, h
}
