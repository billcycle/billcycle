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

package documents

import (
	"strconv"

	"github.com/billcycle/billcycle/utils"
)

// DepositLine is the line a quote's deposit invoice bills it with, in lang
// (English when there is no catalog for it): what it is, the quote's title
// and the word deposit ("Wholesale portal, deposit"), or for a quote of no
// title the quote's number; and under it, how much of the quote it is ("50%
// of the one-time total of QUO-2026-0093"). What it is titles the invoice
// too, as the deposit is all it bills.
func (s *Service) DepositLine(lang, title string, percent int, number string) (what, details string) {
	w := s.wordsIn(utils.Locale(lang))
	what = w.t("deposit.untitled", "number", number)
	if title != "" {
		what = w.t("deposit.line", "title", title)
	}
	return what, w.t("deposit.details", "percent", strconv.Itoa(percent), "number", number)
}
