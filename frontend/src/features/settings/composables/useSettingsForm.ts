// SPDX-License-Identifier: Apache-2.0
import {
  computed,
  reactive,
  ref,
  toValue,
  watch,
  type ComputedRef,
  type MaybeRefOrGetter,
  type Ref,
  type WritableComputedRef,
} from "vue";

import { ApiError, errorMessage } from "@/api/http";
import { useRecent } from "@/composables/useRecent";
import { useWhyNot } from "@/composables/useWhyNot";
import {
  getSettings,
  saveSection,
  type ChargeDays,
  type Changes,
  type ExpiringCard,
  type LastCode,
  type LateFeeFigures,
  type Health,
  type InUse,
  type PayPalInfo,
  type Pictures,
  type SectionName,
  type Setting,
  type Settings,
  type StripeInfo,
  type Value,
} from "@/features/settings/api";
import type { SentPaying } from "@/features/invoices/api";
import { useBusinessStore } from "@/stores/business";
import { keepTyped } from "@/utils/typed";

export interface SettingsForm {
  // ready is true once the settings have been read.
  ready: ComputedRef<boolean>;
  // loadError is what to tell the person of a read that failed.
  loadError: Ref<string>;
  // settings are the section's, as the server last said, by name.
  settings: ComputedRef<Record<string, Setting>>;
  // other is a setting of another section, as the server last said, for a page whose words follow it: who mail is
  // from is the business's own name until another is typed.
  other: (section: SectionName, name: string) => Setting | null;
  // values are what the form holds, by name: what was read, as the person changes it. A secret is null while the one
  // saved is kept, and text once it is being replaced, "" removing it.
  values: Record<string, Value | null>;
  // boxOf is the box of a setting that is typed as text and kept as something else, such as a percent, or the boxes of
  // one that is typed in several, such as a list of days. It holds what is typed, as it is typed, and the setting what
  // that reads as (read), which for what reads as nothing is the text itself, for the server to refuse. What changes
  // the setting otherwise, such as Reset, fills the box afresh (write), and so do Discard and a save, which leave each
  // as the page writes it: 25 typed is 25.00 saved.
  boxOf: <T>(
    name: string,
    write: (v: Value | null | undefined) => T,
    read: (typed: T) => Value,
  ) => WritableComputedRef<T>;
  // dirty are the settings whose value differs from what is saved, in the server's order.
  dirty: ComputedRef<string[]>;
  isDirty: (name: string) => boolean;
  // changes are what Save would send: each dirty setting's value.
  changes: ComputedRef<Changes>;
  // health is how the connected sections stand, as the server last said, for the side nav's dots.
  health: ComputedRef<Record<string, Health> | null>;
  // debugEndsAt is when debug logging goes back to the default level on its own, as the server last said (Settings ›
  // Server); null when it does not.
  debugEndsAt: ComputedRef<string | null>;
  // inUse is how many customers are billed in each currency and written to in each language, as the server last said
  // (Settings › General); null until the settings have been read.
  inUse: ComputedRef<InUse | null>;
  // stripe is where Stripe sends its payment events, and which, as the server last said (Settings › Payments); null
  // until the settings have been read.
  stripe: ComputedRef<StripeInfo | null>;
  // paypal is where PayPal sends its payment events, and which, and how many payments came through it this year
  // (Settings › Payments), and whether it takes payments, whether customers can save a PayPal account and how many
  // customers' autopay charges one (Settings › Autopay & retries), as the server last said; null until the settings
  // have been read.
  paypal: ComputedRef<PayPalInfo | null>;
  // online is whether payments are taken online now, as the server last said (Settings › Autopay & retries); false
  // until the settings have been read.
  online: ComputedRef<boolean>;
  // paying is how an invoice sent now in the business's currency says it can be paid online, as the server last said
  // (Settings › Invoices & quotes); null while it could not be, and until the settings have been read.
  paying: ComputedRef<SentPaying | null>;
  // expiring are the saved cards that stop working in the next two months, as the server last said (Settings ›
  // Autopay & retries); empty until the settings have been read.
  expiring: ComputedRef<ExpiringCard[]>;
  // lastCode is the last time staff turned autopay on with a support code, as the server last said (Settings › Autopay
  // & retries); null before the first, and until the settings have been read.
  lastCode: ComputedRef<LastCode | null>;
  // chargeDays is how many customers autopay charges on each day now, as the server last said (Settings › Autopay &
  // retries); null until the settings have been read.
  chargeDays: ComputedRef<ChargeDays | null>;
  // bankAutopay is how many customers' autopay charges a bank account now, as the server last said (Settings › Autopay
  // & retries); null until the settings have been read.
  bankAutopay: ComputedRef<number | null>;
  // lateFeeFigures are the late fees added this year, and the invoice the rule is worked out on, as the server last
  // said (Settings › Late fees); null until the settings have been read.
  lateFeeFigures: ComputedRef<LateFeeFigures | null>;
  // pictures are where the pictures Settings › Branding names are served, as the server last said; null until the
  // settings have been read.
  pictures: ComputedRef<Pictures | null>;
  // cleared are the secrets the last save removed because the server they were typed for changed.
  cleared: Ref<string[]>;
  // answered are the directory's servers that answered the last save, which tried them first (Settings › Staff
  // sign-in); empty for a save that tried none.
  answered: Ref<string[]>;
  busy: Ref<boolean>;
  // refused is what the server refused at the last save: the setting it named ("" for none), and why, and for a setting
  // with an item on each line, such as the directory's servers, the line counted from 1 (0 for none).
  refused: { setting: string; message: string; line: number };
  load: () => Promise<void>;
  // reset puts a setting's default in the form, as a change to save.
  reset: (name: string) => void;
  // discard puts back what is saved.
  discard: () => void;
  // save sends the settings that changed, and says whether they were saved. seen is whether what the server refuses can
  // be read where the page says it, as a window's open is for what is typed in it (useWhyNot).
  save: (seen?: MaybeRefOrGetter<boolean>) => Promise<boolean>;
}

// useSettingsForm is one section of the settings as a form. Every setting is read at once, as the server sends them,
// and the section's are copied into the form; what differs from what is saved is what Save sends, and the answer, every
// setting as it then stands, is copied in again. What is typed while the server is asked is not written over
// (keepTyped): it differs from what is saved, and is what the next Save sends. A secret is never sent to the page: the
// form holds null for it until the person replaces it. A change that needs the password typed lately asks for it and is
// sent again (useRecent).
export function useSettingsForm(section: SectionName): SettingsForm {
  const view = ref<Settings | null>(null);
  const loadError = ref("");
  const values = reactive<Record<string, Value | null>>({});
  const boxes = reactive<Record<string, unknown>>({});
  const writes = new Map<string, (v: Value | null | undefined) => unknown>();
  const cleared = ref<string[]>([]);
  const answered = ref<string[]>([]);
  const busy = ref(false);
  const refused = reactive({ setting: "", message: "", line: 0 });
  const { withRecent } = useRecent();
  // Whether what the last save asked for is refused with can be read, as save was told.
  let place: MaybeRefOrGetter<boolean> = true;
  const whyNot = useWhyNot(() => toValue(place));
  const business = useBusinessStore();

  const settings = computed<Record<string, Setting>>(() =>
    Object.fromEntries((view.value?.sections.find((s) => s.name === section)?.settings ?? []).map((s) => [s.name, s])),
  );
  const ready = computed(() => view.value !== null);

  // same says whether a setting in the form is what is saved. Text is compared without the spaces at its ends, which
  // the server does not keep. A secret is the same while it is kept, or while none is saved and none is typed; a
  // password is kept as typed, spaces and all.
  function same(s: Setting): boolean {
    const v = values[s.name];
    if (s.secret) {
      return v === null || (!s.set && v === "");
    }
    return typeof v === "string" && typeof s.value === "string" ? v.trim() === s.value.trim() : v === s.value;
  }
  const dirty = computed(() =>
    Object.values(settings.value)
      .filter((s) => !same(s))
      .map((s) => s.name),
  );
  const changes = computed<Changes>(() => Object.fromEntries(dirty.value.map((name) => [name, values[name] ?? null])));

  function boxOf<T>(
    name: string,
    write: (v: Value | null | undefined) => T,
    read: (typed: T) => Value,
  ): WritableComputedRef<T> {
    writes.set(name, write);
    watch(
      () => values[name],
      (v) => {
        if (!(name in boxes) || read(boxes[name] as T) !== v) {
          boxes[name] = write(v);
        }
      },
      { immediate: true },
    );
    return computed({
      get: () => boxes[name] as T,
      set: (typed) => {
        boxes[name] = typed;
        values[name] = read(typed);
      },
    });
  }

  // saved are the settings as the form holds them unchanged, and written their boxes as the page writes them.
  const saved = (): Record<string, Value | null> =>
    Object.fromEntries(Object.values(settings.value).map((s) => [s.name, s.secret ? (s.set ? null : "") : s.value]));
  const written = (): Record<string, unknown> =>
    Object.fromEntries([...writes].map(([name, write]) => [name, write(values[name])]));
  // mark remembers the form as it stands, as something is asked of the server or put back, and fill puts what is saved
  // in it, but for what has been typed since.
  let take = keepTyped(values);
  let takeWritten = keepTyped(boxes);
  function mark(): void {
    take = keepTyped(values);
    takeWritten = keepTyped(boxes);
  }
  function fill(): void {
    take(saved());
    takeWritten(written());
  }
  // ask is called as the settings are read or saved, and gives whether the answer counts, which is while nothing has
  // been asked since: a read that a save has overtaken says what stood before it.
  let asked = 0;
  function ask(): () => boolean {
    const mine = ++asked;
    mark();
    return () => mine === asked;
  }

  async function load(): Promise<void> {
    const counts = ask();
    try {
      const read = await getSettings();
      if (counts()) {
        view.value = read;
        loadError.value = "";
        fill();
      }
    } catch (e) {
      if (counts()) {
        loadError.value = errorMessage(e);
      }
    }
  }

  // What is put back is not typed, so a save on its way still fills it in with what that leaves.
  function discard(): void {
    Object.assign(values, saved());
    Object.assign(boxes, written());
    mark();
    Object.assign(refused, { setting: "", message: "", line: 0 });
  }

  async function save(seen: MaybeRefOrGetter<boolean> = true): Promise<boolean> {
    const sent = changes.value;
    ask();
    place = seen;
    busy.value = true;
    Object.assign(refused, { setting: "", message: "", line: 0 });
    try {
      const answer = await withRecent(() => saveSection(section, sent));
      const { health, in_use: inUse, expiring, late_fee_figures: fees, pictures, ...rest } = answer.settings;
      view.value = {
        ...rest,
        health: health ?? view.value?.health ?? {},
        in_use: inUse ?? view.value?.in_use ?? { currencies: {}, languages: {}, terms: {} },
        expiring: expiring ?? view.value?.expiring ?? [],
        late_fee_figures: fees ?? view.value?.late_fee_figures ?? { count: 0, totals: [], example: null },
        pictures: pictures ?? view.value?.pictures ?? { logo: "", logo_dark: "", icon: "" },
        // Null after a save is the last code used unread, or none ever: either way, the page keeps what it had.
        last_code: rest.last_code ?? view.value?.last_code ?? null,
        // So are the counts of the customers autopay charges, on each day and to a bank account, that a save could not
        // read.
        charge_days: rest.charge_days ?? view.value?.charge_days ?? null,
        bank_autopay: rest.bank_autopay ?? view.value?.bank_autopay ?? null,
        // A count of PayPal's payments, or of the customers autopay charges a PayPal account, that a save could not
        // read is null too, and the page keeps the one it had.
        paypal: {
          ...rest.paypal,
          payments: rest.paypal.payments ?? view.value?.paypal.payments ?? null,
          autopay: rest.paypal.autopay ?? view.value?.paypal.autopay ?? null,
        },
      };
      cleared.value = answer.cleared;
      answered.value = answer.answered ?? [];
      fill();
      // The business's name, how to reach it and its time zone are General's: the feet of pages say the first two, and
      // every time is written in the last.
      if (section === "general") {
        void business.refresh();
      }
      return true;
    } catch (e) {
      const named = e instanceof ApiError && typeof e.details.setting === "string" ? e.details.setting : "";
      const line = e instanceof ApiError && typeof e.details.line === "number" ? e.details.line : 0;
      Object.assign(refused, { setting: named, message: errorMessage(e), line });
      whyNot(e);
      return false;
    } finally {
      busy.value = false;
    }
  }

  return {
    ready,
    loadError,
    settings,
    other: (other, name) =>
      view.value?.sections.find((s) => s.name === other)?.settings.find((s) => s.name === name) ?? null,
    values,
    boxOf,
    dirty,
    isDirty: (name) => dirty.value.includes(name),
    changes,
    health: computed(() => view.value?.health ?? null),
    debugEndsAt: computed(() => view.value?.debug_ends_at ?? null),
    inUse: computed(() => view.value?.in_use ?? null),
    stripe: computed(() => view.value?.stripe ?? null),
    paypal: computed(() => view.value?.paypal ?? null),
    online: computed(() => view.value?.online ?? false),
    paying: computed(() => view.value?.paying ?? null),
    expiring: computed(() => view.value?.expiring ?? []),
    lastCode: computed(() => view.value?.last_code ?? null),
    chargeDays: computed(() => view.value?.charge_days ?? null),
    bankAutopay: computed(() => view.value?.bank_autopay ?? null),
    lateFeeFigures: computed(() => view.value?.late_fee_figures ?? null),
    pictures: computed(() => view.value?.pictures ?? null),
    cleared,
    answered,
    busy,
    refused,
    load,
    reset: (name) => {
      const s = settings.value[name];
      if (s && !s.secret) values[name] = s.default;
    },
    discard,
    save,
  };
}
