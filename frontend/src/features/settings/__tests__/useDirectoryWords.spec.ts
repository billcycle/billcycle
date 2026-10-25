// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { groupName, serverHost, serverName } from "@/features/settings/composables/useDirectoryWords";

describe("a directory's server, by name", () => {
  it.each([
    ["ldaps://dc1.example.com:636", "dc1", "dc1.example.com"],
    ["ldap://10.0.4.12", "10.0.4.12", "10.0.4.12"],
    ["ldaps://[2001:db8::12]:636", "[2001:db8::12]", "[2001:db8::12]"],
    // What is no address, or names no server, is said as it was typed.
    ["dc3.example.com", "dc3", "dc3.example.com"],
    ["ldaps://", "ldaps://", "ldaps://"],
  ])("calls %s %s, and %s in full", (address, name, host) => {
    expect(serverName(address)).toBe(name);
    expect(serverHost(address)).toBe(host);
  });
});

describe("a directory's group, by name", () => {
  it.each([
    ["CN=BillCycle Admins,OU=Groups,DC=example,DC=com", "BillCycle Admins"],
    ["cn=Admins\\, Owners,ou=groups,dc=example,dc=com", "Admins, Owners"],
    ["Accounting", "Accounting"],
    // One whose first value is nothing goes by its whole DN.
    ["CN=,OU=Groups,DC=example,DC=com", "CN=,OU=Groups,DC=example,DC=com"],
  ])("calls %s %s", (dn, name) => {
    expect(groupName(dn)).toBe(name);
  });
});
