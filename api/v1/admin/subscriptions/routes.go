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

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the subscriptions. see may read the list and each
// subscription; write may work the editor out, and make and change them.
func RegisterRoutes(see, write *gin.RouterGroup, h *Handler) {
	see.GET("/subscriptions", h.getSubscriptions)
	see.GET("/subscriptions/:id", h.getSubscription)
	write.POST("/subscriptions", h.postSubscription)
	write.POST("/subscriptions/work-out", h.postWorkOut)
	write.PUT("/subscriptions/:id", h.putSubscription)
}
