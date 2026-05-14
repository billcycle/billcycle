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

package settings

import (
	"math"

	"github.com/billcycle/billcycle/models"
)

// Rule is the late fee's rule an invoice sent now is sent under, as l sets
// it: its percent in thousandths of one, the smallest fee, and when fees
// come. It is nil while late fees are off, when none is.
func (l LateFees) Rule() *models.SentLateFee {
	if !l.AddFees {
		return nil
	}
	return &models.SentLateFee{
		Rate: int(math.Round(l.FeePercent * 1000)), Smallest: int64(l.FeeLeast),
		After: l.FeeAfter, Every: l.FeeEvery, Most: l.FeeMost,
	}
}
