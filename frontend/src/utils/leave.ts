// SPDX-License-Identifier: Apache-2.0

// leaveFor goes to an address outside this page's router, as a new page: from admin to the portal, or back. The
// browser's location is given, so that a test can give one of its own, as the real one cannot be stood in for.
export function leaveFor(address: string, location: Pick<Location, "assign"> = window.location): void {
  location.assign(address);
}

// replaceWith goes to an address outside this page's router in this page's place, so that Back passes over it: a page
// that only sends the browser on, as a receipt's link does to the receipt's PDF.
export function replaceWith(address: string, location: Pick<Location, "replace"> = window.location): void {
  location.replace(address);
}
