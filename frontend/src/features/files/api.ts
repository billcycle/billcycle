// SPDX-License-Identifier: Apache-2.0
// The calls about the files staff upload as records (api/v1/admin/files): the proof of an approval given for a
// customer, and the copy of a customer's tax exemption certificate. Each is uploaded where it is chosen, by the call of
// the page it belongs to; once kept, it is downloaded here.

import { apiURL } from "@/api/http";

// fileURL is where staff download the kept file with id, as an attachment of the type it was found to be, under the
// name it was uploaded with.
export function fileURL(id: number): string {
  return apiURL(`/admin/files/${id}`);
}
