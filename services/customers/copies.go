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
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/files"
)

// errNoFiles is a copy of a certificate asked of a service that has no files
// to keep it in.
var errNoFiles = errors.New("keep the copy of the certificate: the service has no files")

// UploadCopy keeps data, a file called name, as a copy of an exempt
// customer's certificate, a PDF or a picture, as staff attach it on their
// form, new or saved. It stays unkept until the customer is saved naming it
// (Input.Copy), which keeps it.
func (s *Service) UploadCopy(ctx context.Context, by audit.Actor, name string, data []byte,
) (*models.StoredFile, error) {
	if s.files == nil {
		return nil, errNoFiles
	}
	return s.files.Put(ctx, files.Upload{Purpose: models.FileTaxCertificate, Name: name, Data: data, By: by})
}

// Copy is the copy of c's certificate kept, without its bytes, which their
// form names; nil for none.
func (s *Service) Copy(ctx context.Context, c *models.Customer) (*models.StoredFile, error) {
	if c.ExemptionCopyID == nil {
		return nil, nil
	}
	if s.files == nil {
		return nil, errNoFiles
	}
	return s.files.Info(ctx, *c.ExemptionCopyID)
}

// keepCopy keeps the copy of c's certificate through tx, which saves c, when
// it names one other than had, the one it named before: a customer is never
// saved naming a copy that is not kept, nor one uploaded for anything else.
func (s *Service) keepCopy(ctx context.Context, tx *gorm.DB, c *models.Customer, had *uint64) error {
	id := c.ExemptionCopyID
	if id == nil || sameFile(id, had) {
		return nil
	}
	if s.files == nil {
		return errNoFiles
	}
	return s.files.Keep(ctx, tx, models.FileTaxCertificate, *id)
}
