// SPDX-License-Identifier: Apache-2.0
// A list read whole, a page at a time, as an export reads what a list shows across every page of it.

// PAGE is how many an export reads at a time: the most the server sends in one page.
export const PAGE = 500;

// everyPage is every item of a list, read PAGE at a time through read, which reads the page at an offset, until the
// list's total is read. Something added while it reads moves the rest a place along, so an item can come twice: given
// key, each is kept once, where it first came. A list with no key of its own keeps each as it comes.
export async function everyPage<T>(
  read: (limit: number, offset: number) => Promise<{ items: T[]; total: number }>,
  key?: (item: T) => string | number,
): Promise<T[]> {
  const kept = new Map<string | number, T>();
  const all: T[] = [];
  for (let at = 0, total = 1; at < total; at += PAGE) {
    const got = await read(PAGE, at);
    total = got.items.length > 0 ? got.total : 0;
    for (const item of got.items) {
      if (!key) {
        all.push(item);
      } else if (!kept.has(key(item))) {
        kept.set(key(item), item);
      }
    }
  }
  return key ? [...kept.values()] : all;
}
