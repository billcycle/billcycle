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

package directory

import (
	"context"
	"net"
	"time"
)

// DialWith has the directory be reached in another way than over the
// network.
func (d *Directory) DialWith(dial func(ctx context.Context, network, address string) (net.Conn, error)) {
	d.dial = dial
}

// WaitFor gives each server another time to answer in than its ten seconds.
func (d *Directory) WaitFor(wait time.Duration) { d.wait = wait }

// Guard is the one that the directory is dialled through.
var Guard = guard

// Able are the roles, from the one that can do the most.
var Able = able
