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

package provider_test

import (
	"errors"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// A refusal reads as the provider's answer, which the log keeps, and is that
// answer to errors.Is, while its Why is kept for staff.
func TestRefusedError(t *testing.T) {
	answer := errors.New("paypal answered 422 UNPROCESSABLE_ENTITY")
	var err error = &provider.RefusedError{Why: "It is too old to refund.", Err: answer}
	var refused *provider.RefusedError
	if err.Error() != answer.Error() || !errors.Is(err, answer) || !errors.As(err, &refused) ||
		refused.Why != "It is too old to refund." {
		t.Errorf("the refusal reads %q, is its answer %v, says %+v", err, errors.Is(err, answer), refused)
	}
}
