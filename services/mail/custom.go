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

package mail

import (
	"context"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
)

// The business's own fields join an email's variables where Settings ›
// Custom fields has In emails ticked, as {{<record>.<variable>}}:
// {{invoice.po_number}}. They are read as the email is written, from its
// customer and the document it is about, so that it says what they held
// then, as the rest of it does. A field named as one of BillCycle's own
// variables leaves BillCycle's as it is.

// documentRecords are the record whose fields an email's document has, by
// the document's kind: a receipt's are its payment's.
var documentRecords = map[string]string{
	models.LinkInvoice: models.FieldOnInvoice,
	models.LinkQuote:   models.FieldOnQuote,
	models.LinkReceipt: models.FieldOnPayment,
}

// custom is each field with In emails ticked that m's kind can say, on its
// customer and on the document it is about, by variable, as a document
// prints it, read through tx.
func (r *Renderer) custom(ctx context.Context, tx *gorm.DB, m Message) (map[string]string, error) {
	k, _ := kindOf(m.Template)
	ids := map[string]uint64{}
	if m.CustomerID != nil {
		ids[models.FieldOnCustomer] = *m.CustomerID
	}
	if m.Document != nil {
		if on, ok := documentRecords[m.Document.Kind]; ok {
			ids[on] = m.Document.ID
		}
	}
	for on := range ids {
		if !slices.Contains(k.Records, on) {
			delete(ids, on)
		}
	}
	held, err := customfields.InEmails(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	c, format := r.catalog(language(m.Language)), r.current().General.DateFormat
	out := make(map[string]string, len(held))
	for _, h := range held {
		out[h.RecordKind+"."+h.VarName] = customValue(c, format, h)
	}
	return out, nil
}

// customValue is what a field holds as a document prints it: a date as the
// business writes its days, a number with every digit typed, yes or no in
// words, several choices joined by commas, and anything else as it was typed.
func customValue(c catalog, dateFormat string, h customfields.Held) string {
	switch h.Kind {
	case models.FieldNumber:
		return c.locale.Typed(h.Value)
	case models.FieldDate:
		return c.locale.Day(dateFormat, h.Value)
	case models.FieldYesNo:
		if h.Value == models.FieldYes {
			return c.t("fields.yes")
		}
		return c.t("fields.no")
	case models.FieldSeveralOf:
		return c.commas(models.FieldChoices(h.Kind, h.Value))
	}
	return h.Value
}

// Writing is a saved template that writes variable, a custom field's
// ({{invoice.po_number}}), read through tx: its kind and language, the first
// of Kinds' order; or "" when none does. A template that names it as a
// section ({{#invoice.po_number}}) writes it too. Where a custom field is
// named as one of a kind's own variables, the name in its template is the
// kind's, and not the field's to answer for.
func (s *Templates) Writing(ctx context.Context, tx *gorm.DB, variable string) (kind, lang string, err error) {
	var rows []models.EmailTemplate
	if err := tx.WithContext(ctx).Order("language").Find(&rows).Error; err != nil {
		return "", "", fmt.Errorf("read the email templates: %w", err)
	}
	for _, k := range Kinds {
		if _, own := k.Vocabulary()[variable]; own {
			continue
		}
		for _, row := range rows {
			if row.Kind == k.Name && names(row)[variable] {
				return row.Kind, row.Language, nil
			}
		}
	}
	return "", "", nil
}

// names are the names of every variable and section the saved template row
// writes, in its subject and its HTML, Outlook's conditional comments
// included. It was parsed when it was saved, and the language has not
// changed since: what it could not parse it would not have saved.
func names(row models.EmailTemplate) map[string]bool {
	found := map[string]bool{}
	nodes, _ := parse(PartSubject, row.Subject, 1)
	named(nodes, found)
	outer, lifted := lift(row.HTML)
	nodes, _ = parse(PartHTML, outer, 1)
	named(nodes, found)
	for _, c := range lifted {
		inner, _ := parse(PartHTML, c.inside, c.line)
		named(inner, found)
	}
	return found
}

// named adds the name of every variable and section in nodes to found.
func named(nodes []*node, found map[string]bool) {
	for _, n := range nodes {
		switch n.kind {
		case varNode:
			found[n.name] = true
		case sectionNode, invertedNode:
			found[n.name] = true
			named(n.children, found)
		}
	}
}
