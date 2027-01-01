// SPDX-License-Identifier: Apache-2.0

type Fields = Record<string, unknown>;
const copy = (v: unknown): unknown => (v === undefined ? v : JSON.parse(JSON.stringify(v)));

// Take puts an answer, or a part of one, in the form it was made for (keepTyped), and gives the names of the fields that
// kept what was typed in them.
export type Take<F> = (answer: Partial<F>) => string[];

// keepTyped is how a form takes what the server answers without writing over what is typed in the meantime. It is
// called as something is asked for, a save or a read that fills the form in, and gives what takes the answer: each
// field that holds what it held then takes what the answer says of it, and one changed since keeps what it holds, which
// is still to be saved. A field the answer does not name is left as it is.
//
// A list, such as an invoice's lines, is one field. records names the fields that are records of fields themselves, as
// the business's own fields on a customer are, by variable: each of those is taken by itself, and named after both
// ("values.po_number").
//
// A form that more than one answer fills in can hand it each of them: what a field was last given counts as what it
// held.
export function keepTyped<F extends object>(form: F, ...records: (keyof F & string)[]): Take<F> {
  const then = copy(form) as Fields;
  return (answer) => {
    const [here, said] = [form as Fields, { ...answer } as Fields];
    const own = records
      .filter((name) => name in said)
      .flatMap((name) => {
        const inner = take(here[name] as Fields, then[name] as Fields, said[name] as Fields);
        delete said[name];
        return inner.map((field) => `${name}.${field}`);
      });
    return [...take(here, then, said), ...own];
  };
}

function take(form: Fields, then: Fields, answer: Fields): string[] {
  return Object.keys(answer).filter((name) => {
    const typed = JSON.stringify(form[name]) !== JSON.stringify(then[name]);
    if (!typed) {
      form[name] = answer[name];
      then[name] = copy(answer[name]);
    }
    return typed;
  });
}
