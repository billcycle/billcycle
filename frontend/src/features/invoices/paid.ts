// SPDX-License-Identifier: Apache-2.0
// What payments have done to an invoice, as the pages that show one tell it.

// Owing is what an invoice's standing and its sums say of what is owed on it.
interface Owing {
  status: string;
  total: number;
  balance: number;
}

// partPaid is whether an invoice is due, not yet late, and payments have paid some of it but not all: the drawing badges
// and stamps it Part paid, in due's colours. One overdue stays Overdue however much of it is paid, since that it is late
// is what matters most about it.
export const partPaid = (inv: Owing): boolean => inv.status === "due" && inv.balance > 0 && inv.balance < inv.total;

// stamped is the kit's own status for where an invoice stands, which its badge and its stamp take their colour from:
// due, overdue and paid have one, and part paid takes due's; a draft and a void invoice are drawn in the plain frame.
export const stamped = (status: string): "due" | "overdue" | "paid" | undefined =>
  status === "due" || status === "overdue" || status === "paid" ? status : undefined;
