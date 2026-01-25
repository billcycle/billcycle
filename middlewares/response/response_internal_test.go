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

package response

import (
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// A failure is logged on the request's own logger, which carries its request
// ID, and on the default logger when the request has none: a handler tested
// without the middleware chain, something else stored under the key, or no
// request at all. None of those may panic, as the failure would then go
// unlogged and unanswered.
func TestLoggerFrom(t *testing.T) {
	own := slog.New(slog.DiscardHandler)
	tests := []struct {
		name string
		set  any // what is stored under LoggerKey; nil for nothing
		want *slog.Logger
	}{
		{"the request's own", own, own},
		{"none installed", nil, slog.Default()},
		{"something that is not a logger", "billcycle", slog.Default()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			if tt.set != nil {
				c.Set(LoggerKey, tt.set)
			}
			if got := loggerFrom(c); got != tt.want {
				t.Fatalf("loggerFrom = %p, want %p", got, tt.want)
			}
		})
	}
	if got := loggerFrom(nil); got != slog.Default() {
		t.Fatalf("loggerFrom(nil) = %p, want the default %p", got, slog.Default())
	}
}
