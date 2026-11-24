// SPDX-License-Identifier: Apache-2.0

// sitePage is the address of the page of the site at path, for a link to it from admin: the path itself where admin is
// beside the site, and the whole address where admin has one of its own, as the server wrote the site's into admin's
// page (admin.html) when it started.
export function sitePage(path: string): string {
  return (document.querySelector('meta[name="billcycle-site"]')?.getAttribute("content") ?? "") + path;
}
