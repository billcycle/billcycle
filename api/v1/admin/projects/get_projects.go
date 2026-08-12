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

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	projsvc "github.com/billcycle/billcycle/services/projects"
)

// getProjects lists the projects, those under way first, each by the day it
// is due, with the time logged on each. status is active or done, or left
// out for every project; customer is a customer's slug; lead is the ID of
// who leads them; q is found in a project's name or its customer's. With
// the page come the tabs' counts, with the same customer, lead and search;
// the figures, whatever the filters, the team's time this week among them;
// and what the filters offer.
func (h *Handler) getProjects(c *gin.Context) {
	limit, offset := response.PageParams(c)
	o := projsvc.ListOptions{
		Status: c.Query("status"), Customer: c.Query("customer"), Query: c.Query("q"), Limit: limit, Offset: offset,
	}
	// A lead that is not an ID is no filter, as a page number that is not a
	// number is the first page.
	if lead := response.QueryInt(c, "lead", 0); lead > 0 {
		o.Lead = uint64(lead)
	}
	ctx := c.Request.Context()
	list, total, err := h.projects.List(ctx, o)
	if err != nil {
		response.Fail(c, err)
		return
	}
	counts, err := h.projects.Counts(ctx, o)
	if err != nil {
		response.Fail(c, err)
		return
	}
	figures, err := h.projects.Figures(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	filters, err := h.projects.Filters(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items, err := h.newProjectResponses(ctx, list)
	if err != nil {
		response.Fail(c, err)
		return
	}
	week, err := h.time.ThisWeek(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := projectsResponse{
		Page:   response.Page[projectResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		Counts: countsResponse{All: counts.All, Active: counts.Active, Done: counts.Done},
		Figures: figuresResponse{
			Currency: figures.Currency, All: figures.All, Active: figures.Active, Internal: figures.Internal,
			ToInvoice: newSumResponses(figures.ToInvoice), WeekMinutes: week.Minutes, WeekBillable: week.Billable,
			Time: timeToInvoiceResponse{
				Minutes: figures.Time.Minutes, Amounts: newSumResponses(figures.Time.Amounts),
				Drafted: newSumResponses(figures.Time.Drafted),
			},
		},
		Filters: filtersResponse{
			Customers: make([]customerRef, 0, len(filters.Customers)), Leads: make([]personRef, 0, len(filters.Leads)),
		},
	}
	if n := figures.Next; n != nil {
		out.Figures.Next = &nextResponse{On: n.On, ProjectID: n.ProjectID}
	}
	for i := range filters.Customers {
		out.Filters.Customers = append(out.Filters.Customers, *newCustomerRef(&filters.Customers[i]))
	}
	for i := range filters.Leads {
		out.Filters.Leads = append(out.Filters.Leads, *newPersonRef(&filters.Leads[i]))
	}
	response.OK(c, out)
}
