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

package projects

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the projects. see may read the list, each project and
// the projects of one customer; manage may open the project window on what
// it offers, start a project and change one, marking it done or under way
// again, and add, change and remove its tasks; and bill may read a
// project's time not invoiced yet and draft an invoice of it, or of one of
// a fixed price's milestones.
//
// A project's ID is a number, so it is never the word beside it here.
func RegisterRoutes(see, manage, bill *gin.RouterGroup, h *Handler) {
	see.GET("/projects", h.getProjects)
	see.GET("/projects/:id", h.getProject)
	see.GET("/customers/:slug/projects", h.getCustomerProjects)
	manage.GET("/projects/choices", h.getChoices)
	manage.POST("/projects", h.postProject)
	manage.PUT("/projects/:id", h.putProject)
	manage.POST("/projects/:id/tasks", h.postTask)
	manage.PUT("/projects/:id/tasks/:task", h.putTask)
	manage.DELETE("/projects/:id/tasks/:task", h.deleteTask)
	bill.GET("/projects/:id/unbilled", h.getProjectUnbilled)
	bill.POST("/projects/:id/invoices", h.postProjectInvoice)
	bill.POST("/projects/:id/milestones/:milestone/invoices", h.postMilestoneInvoice)
}
