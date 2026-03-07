// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";

import { leaveFor } from "@/utils/leave";

describe("leaveFor", () => {
  it("goes to the address as a new page", () => {
    const assign = vi.fn();
    leaveFor("/invoices/INV-2026-0001", { assign });
    expect(assign).toHaveBeenCalledWith("/invoices/INV-2026-0001");
  });
});
