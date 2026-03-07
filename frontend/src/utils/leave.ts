// SPDX-License-Identifier: Apache-2.0

// leaveFor goes to an address outside this page's router, as a new page: from admin to the portal, or back. The
// browser's location is given, so that a test can give one of its own, as the real one cannot be stood in for.
export function leaveFor(address: string, location: Pick<Location, "assign"> = window.location): void {
  location.assign(address);
}
