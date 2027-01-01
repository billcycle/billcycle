// SPDX-License-Identifier: Apache-2.0
import { computed, type ComputedRef, type WritableComputedRef } from "vue";
import { useI18n } from "vue-i18n";

import type { Setting, Value } from "@/features/settings/api";
import type { SettingsForm } from "@/features/settings/composables/useSettingsForm";
import { shortDay } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// Row is what a SettingRow shows of its setting: where its value came from, whether it is changed and not saved, and
// what is wrong with it.
export interface Row {
  setting: Setting | null;
  dirty: boolean;
  was: string;
  byDefault: string;
  error: string;
}

export interface MailServer {
  // row stands for the server and its port: changed when either is, set by whoever last changed one.
  row: ComputedRef<Row>;
  reset: () => void;
  // password is null while the one sealed is kept, and text while it is replaced.
  password: WritableComputedRef<string | null>;
  // passwordSource is what the line under the password says: whether one is sealed, and what a save would do to it.
  passwordSource: ComputedRef<{ notSaved: boolean; text: string } | null>;
  // cleared is that the last save removed the password with the server it was typed for.
  cleared: ComputedRef<boolean>;
}

// useMailServer is a server of Settings › Sending mail's: the one mail goes through, or the one the mailbox of bounced
// email is on. Each is a host and a port, which are one row, and a password, sealed once saved, which goes only to the
// server it was typed for. The names are its settings' own, and errorFor is what the page says is wrong with one.
export function useMailServer(
  form: SettingsForm,
  names: { host: string; port: string; password: string },
  errorFor: (name: string) => string,
): MailServer {
  const { t } = useI18n();
  const { values, settings } = form;
  const server = [names.host, names.port];

  function said(host: Value | null | undefined, port: Value | null | undefined): string {
    const h = typeof host === "string" ? host.trim() : "";
    const p = String(port ?? "");
    return h ? t("mail.serverIs", { host: h, port: p }) : t("mail.serverNone", { port: p });
  }
  const row = computed(() => {
    const host = settings.value[names.host];
    const port = settings.value[names.port];
    const changed =
      [host?.changed, port?.changed].filter((c) => c != null).sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
    return {
      setting: host ? { ...host, changed, pinned: host.pinned || port?.pinned || "" } : null,
      dirty: server.some((n) => form.isDirty(n)),
      was: said(host?.value, port?.value),
      byDefault: said(host?.default, port?.default),
      error: errorFor(names.host) || errorFor(names.port),
    };
  });

  const password = computed({
    get: () => {
      const v = values[names.password];
      return typeof v === "string" ? v : null;
    },
    set: (typed: string | null) => (values[names.password] = typed),
  });
  const passwordSource = computed(() => {
    const s = settings.value[names.password];
    const typedNow = password.value;
    if (!s) {
      return null;
    }
    if (typedNow === null) {
      if (form.isDirty(names.host)) {
        return { notSaved: true, text: t("mail.goesWithServer") };
      }
      const by = s.changed;
      return {
        notSaved: false,
        text: by ? t("mail.sealedBy", { who: by.by, when: shortDay(by.at) }) : t("mail.sealed"),
      };
    }
    if (typedNow === "") {
      return s.set
        ? { notSaved: true, text: t("mail.removesSealed") }
        : { notSaved: false, text: t("settings.source.default", { value: t("mail.none") }) };
    }
    return { notSaved: true, text: t("settings.source.was", { value: s.set ? t("mail.wasSealed") : t("mail.none") }) };
  });

  return {
    row,
    reset: () => server.forEach((n) => form.reset(n)),
    password,
    passwordSource,
    cleared: computed(() => form.cleared.value.includes(names.password)),
  };
}

// problemSaid is why a server would not do as it was asked, in its own words: the part before the first colon, to be
// set in bold, and the rest as a sentence.
export function problemSaid(problem: string): { lead: string; rest: string } {
  const cut = problem.indexOf(": ");
  const rest = cut < 0 ? "" : problem.slice(cut + 2);
  return {
    lead: startSentence(cut < 0 ? problem : problem.slice(0, cut + 1)),
    rest: rest && !/[.!?]$/.test(rest) ? `${rest}.` : rest,
  };
}
