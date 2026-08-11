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

package timekeeping

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the time. Whoever logs time reads the team's week and
// any day of it, and the window's choices; logs time, and changes and
// removes it; and starts and stops a timer. Whose time and whose timer each
// may touch is the service's to say, as it turns on the entry.
//
// An entry's ID is a number, so it is never the word beside it here.
func RegisterRoutes(log *gin.RouterGroup, h *Handler) {
	log.GET("/time", h.getTime)
	log.GET("/time/choices", h.getChoices)
	log.GET("/time/days/:date", h.getDay)
	log.POST("/time", h.postTime)
	log.PUT("/time/:id", h.putTime)
	log.DELETE("/time/:id", h.deleteTime)
	log.GET("/timers", h.getTimers)
	log.POST("/timers", h.postTimer)
	log.DELETE("/timers/:id", h.deleteTimer)
}
