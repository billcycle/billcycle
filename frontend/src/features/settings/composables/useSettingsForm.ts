// SPDX-License-Identifier: Apache-2.0
import { computed, reactive, ref, type ComputedRef, type Ref } from "vue";

import { ApiError, errorMessage } from "@/api/http";
import { useRecent } from "@/composables/useRecent";
import {
  getSettings,
  saveSection,
  type SectionName,
  type Setting,
  type Settings,
  type Value,
} from "@/features/settings/api";

export interface SettingsForm {
  // ready is true once the settings have been read.
  ready: ComputedRef<boolean>;
  // loadError is what to tell the person of a read that failed.
  loadError: Ref<string>;
  // settings are the section's, as the server last said, by name.
  settings: ComputedRef<Record<string, Setting>>;
  // values are what the form holds, by name: what was read, as the person changes it.
  values: Record<string, Value>;
  // dirty are the settings whose value differs from what is saved, in the server's order.
  dirty: ComputedRef<string[]>;
  isDirty: (name: string) => boolean;
  busy: Ref<boolean>;
  // refused is what the server refused at the last save: the setting it named ("" for none), and why.
  refused: { setting: string; message: string };
  load: () => Promise<void>;
  // reset puts a setting's default in the form, as a change to save.
  reset: (name: string) => void;
  // discard puts back what is saved.
  discard: () => void;
  // save sends the settings that changed, and says whether they were saved.
  save: () => Promise<boolean>;
}

// useSettingsForm is one section of the settings as a form. Every setting is read at once, as the server sends them,
// and the section's are copied into the form; what differs from what is saved is what Save sends, and the answer, every
// setting as it then stands, is copied in again. A change that needs the password typed lately asks for it and is sent
// again (useRecent).
export function useSettingsForm(section: SectionName): SettingsForm {
  const view = ref<Settings | null>(null);
  const loadError = ref("");
  const values = reactive<Record<string, Value>>({});
  const busy = ref(false);
  const refused = reactive({ setting: "", message: "" });
  const withRecent = useRecent();

  const settings = computed<Record<string, Setting>>(() =>
    Object.fromEntries((view.value?.sections.find((s) => s.name === section)?.settings ?? []).map((s) => [s.name, s])),
  );
  const ready = computed(() => view.value !== null);

  // same says whether a value in the form is what is saved. Text is compared without the spaces at its ends, which
  // the server does not keep.
  function same(a: Value | undefined, b: Value): boolean {
    return typeof a === "string" && typeof b === "string" ? a.trim() === b.trim() : a === b;
  }
  const dirty = computed(() =>
    Object.values(settings.value)
      .filter((s) => !same(values[s.name], s.value))
      .map((s) => s.name),
  );

  function fill(): void {
    for (const s of Object.values(settings.value)) {
      values[s.name] = s.value;
    }
  }

  async function load(): Promise<void> {
    try {
      view.value = await getSettings();
      loadError.value = "";
      fill();
    } catch (e) {
      loadError.value = errorMessage(e);
    }
  }

  function discard(): void {
    fill();
    Object.assign(refused, { setting: "", message: "" });
  }

  async function save(): Promise<boolean> {
    const changes = Object.fromEntries(dirty.value.map((name) => [name, values[name] as Value]));
    busy.value = true;
    Object.assign(refused, { setting: "", message: "" });
    try {
      const saved = await withRecent(() => saveSection(section, changes));
      view.value = saved.settings;
      fill();
      return true;
    } catch (e) {
      const named = e instanceof ApiError && typeof e.details.setting === "string" ? e.details.setting : "";
      Object.assign(refused, { setting: named, message: errorMessage(e) });
      return false;
    } finally {
      busy.value = false;
    }
  }

  return {
    ready,
    loadError,
    settings,
    values,
    dirty,
    isDirty: (name) => dirty.value.includes(name),
    busy,
    refused,
    load,
    reset: (name) => {
      const s = settings.value[name];
      if (s) values[name] = s.default;
    },
    discard,
    save,
  };
}
