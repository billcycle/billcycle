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

package customers

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares/response"
)

// getChoices is what the customer form offers, as the settings stand: a
// member of staff who adds customers may not be one who reads the settings.
func (h *Handler) getChoices(c *gin.Context) {
	ch := h.customers.Choices()
	saving := make(map[string]savingResponse, len(ch.Currencies))
	for _, currency := range ch.Currencies {
		s := h.payments.SavesIn(currency)
		saving[currency] = savingResponse{Ways: s.Ways, Autopay: s.Autopay}
	}
	response.OK(c, choicesResponse{
		Currencies: ch.Currencies, Choose: ch.Choose, Currency: ch.Currency,
		Languages: ch.Languages, Language: ch.Language, Terms: ch.Terms, TermsDays: ch.TermsDays,
		Countries: ch.Countries, USRegions: ch.USRegions, AskCertificate: ch.AskCertificate,
		Reminders: remindersResponse{Before: ch.RemindBefore, After: ch.RemindAfter},
		LateFee:   sheet.NewLateFeeRule(ch.LateFee),
		CardFee:   newFeeResponse(ch.CardFee), PayPalFee: newFeeResponse(ch.PayPalFee),
		Invite: ch.Invite, Saving: saving,
	})
}
