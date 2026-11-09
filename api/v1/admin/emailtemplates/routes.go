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

package emailtemplates

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the email templates. see may read them, and preview
// one as it is typed, which changes nothing; billing may save one, reset
// it, and send one as a test, which is an email. The password reset's takes
// more, which depends on the kind the request names (Handler.mayChange).
func RegisterRoutes(see, billing *gin.RouterGroup, h *Handler) {
	see.GET("/email-templates", h.getEmailTemplates)
	see.GET("/email-templates/:kind", h.getEmailTemplate)
	see.GET("/email-templates/:kind/samples", h.getEmailTemplateSamples)
	see.POST("/email-templates/:kind/previews", h.postEmailTemplatePreview)
	billing.PUT("/email-templates/:kind/:language", h.putEmailTemplate)
	billing.DELETE("/email-templates/:kind/:language", h.deleteEmailTemplate)
	billing.POST("/email-templates/:kind/tests", h.postEmailTemplateTest)
}
