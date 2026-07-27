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

package autopay

import "github.com/gin-gonic/gin"

// RegisterRoutes adds a customer's autopay: see may read it, which whoever
// sees the subscriptions it pays may, and change may turn it on or off, which
// is the account owners' to do while Settings › Customer portal lets
// customers do it, and never staff viewing the portal as them, who agree to
// nothing for the customer.
func RegisterRoutes(see, change *gin.RouterGroup, h *Handler) {
	see.GET("/autopay", h.getAutopay)
	change.PUT("/autopay", h.putAutopay)
	change.DELETE("/autopay", h.deleteAutopay)
}
