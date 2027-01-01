// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";

import { leaveFor, replaceWith } from "@/utils/leave";

describe("leaveFor", () => {
  it("goes to the address as a new page", () => {
    const assign = vi.fn();
    leaveFor("/invoices/INV-2026-0001", { assign });
    expect(assign).toHaveBeenCalledWith("/invoices/INV-2026-0001");
  });
});

describe("replaceWith", () => {
  it("goes to the address in this page's place", () => {
    const replace = vi.fn();
    replaceWith("/api/v1/receipt-links/1-abc/pdf", { replace });
    expect(replace).toHaveBeenCalledWith("/api/v1/receipt-links/1-abc/pdf");
  });
});
