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

package emails

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/mail"
)

// getEmails lists the emails, the newest first. status is queued (the
// Outbox), failed (the failures nobody has dealt with yet), or left out for
// every one (Sent); template is a kind, given once for each kind listed, as
// the reminders before and after the due date are; q is found in the
// subject, the address, the name it went to or the customer's; since is the
// earliest an email was queued, such as 2026-11-07T05:00:00Z, which the page
// works out in the business's time zone. With the page come each tab's count
// and whether the outbox is held; sent_since, a time as since is, is the
// earliest an email Sent counts was queued, as its When filter chooses,
// which the page gives on every tab so that Sent's count is the same
// wherever it is read.
func (h *Handler) getEmails(c *gin.Context) {
	limit, offset := response.PageParams(c)
	opts := mail.ListOptions{
		Status: c.Query("status"), Templates: c.QueryArray("template"), Query: c.Query("q"), Limit: limit, Offset: offset,
	}
	since, err := timeParam(c, "since")
	if err != nil {
		response.Fail(c, err)
		return
	}
	sentSince, err := timeParam(c, "sent_since")
	if err != nil {
		response.Fail(c, err)
		return
	}
	opts.Since = since
	ctx := c.Request.Context()
	list, total, err := h.mail.List(ctx, opts)
	if err != nil {
		response.Fail(c, err)
		return
	}
	counts, err := h.mail.Counts(ctx, sentSince)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]emailResponse, 0, len(list))
	for i := range list {
		items = append(items, newEmailResponse(response.Locale(c), &list[i]))
	}
	response.OK(c, emailsResponse{
		Page:   response.Page[emailResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		Counts: countsResponse{All: counts.All, Queued: counts.Queued, Failed: counts.Failed},
		Held:   h.mail.Held(),
	})
}

// timeParam is the time the query parameter name gives, such as
// 2026-12-07T05:00:00Z; zero when it is left out.
func timeParam(c *gin.Context, name string) (time.Time, error) {
	raw := c.Query(name)
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, apierr.BadRequest("%s must be a time such as 2026-12-07T05:00:00Z, got %q", name, raw).Wrap(err)
	}
	return t, nil
}
