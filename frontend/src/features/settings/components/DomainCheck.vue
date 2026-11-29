<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import { checkMailDomain, getMailDomain, type DomainState, type MailDomain } from "@/features/settings/api";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import { dayAndTime } from "@/utils/dates";

// Your domain, under Sending mail's Delivery: whether the domain email is from lets the mail server send for it, as the
// servers that receive the email check it. SPF, DKIM and DMARC are a line each, with a dot for how each stands: as it
// should be, worth a look, or wrong; a part the check could not tell, or DNS did not answer for, has the plain dot, as
// does DKIM before there is a selector to look under, which is no failure.
//
// The server checks the domain as saved, each morning and whenever what it checks is saved, and keeps the answer, which
// this row reads, and reads again once what it checks is saved (subject). Check again checks it now, as saved: so while
// the selector is changed and not saved it waits for the save, which checks it.
//
// The selector DKIM signs with is the one setting of the row, typed beside Check again and saved with the page. The
// line under the row says when the check was made, rather than who set the selector, unless the selector is changed
// and not saved, when it says so, as any row does.
const props = defineProps<{
  // The address email is from, as saved: Sending mail's, or the billing email; "" for none.
  from: string;
  // What the check is of, as saved, as one text that changes when any of it does.
  subject: string;
  // The selector is changed and not saved; what it was, in words; and what the server refused in it at the last save.
  dirty: boolean;
  was: string;
  error: string;
}>();
const selector = defineModel<string>("selector", { required: true });
const { t } = useI18n();

const answer = ref<MailDomain | null>(null);
// Why the check could not be read or made: the server's words, not DNS's, which are in the answer.
const failure = ref("");
const checking = ref(false);

// The answer that counts is the one to the last read or check asked for, as useLoad's: one asked earlier can come later.
// A read the person left the page before is put aside.
let asked = 0;
const leaving = new AbortController();
async function read(ask: () => Promise<MailDomain>): Promise<void> {
  const mine = ++asked;
  try {
    const got = await ask();
    if (mine === asked) {
      answer.value = got;
      failure.value = "";
    }
  } catch (e) {
    if (mine === asked && !leaving.signal.aborted) {
      failure.value = errorMessage(e);
    }
  }
}
onMounted(() => void read(() => getMailDomain(leaving.signal)));
onBeforeUnmount(() => leaving.abort());
// What was checked is no longer what is saved, so the answer is put away while the new one comes.
watch(
  () => props.subject,
  () => {
    answer.value = null;
    void read(() => getMailDomain(leaving.signal));
  },
);

async function again(): Promise<void> {
  if (checking.value || props.dirty) {
    return;
  }
  checking.value = true;
  try {
    await read(checkMailDomain);
  } finally {
    checking.value = false;
  }
}

const help = computed(() => {
  const at = props.from.lastIndexOf("@");
  return at < 0
    ? t("mail.domain.helpNoFrom")
    : t("mail.domain.help", { domain: props.from.slice(at + 1).toLowerCase(), from: props.from });
});

// A line of the check: the part's name, how its dot is drawn, what its result says, and, for DMARC, whose record it is
// when it is the organization's rather than the domain's own.
interface Line {
  name: string;
  state: DomainState;
  words: string;
  record: string;
}
const lines = computed<Line[]>(() => {
  const a = answer.value;
  if (a?.state !== "checked") {
    return [];
  }
  const { spf, dkim, dmarc } = a;
  const server = spf.address ? t("mail.domain.at", { server: a.server, address: spf.address }) : a.server;
  const unanswered = (problem: string) => t("mail.domain.unanswered", { problem });
  const nested = spf.result === "broken" || spf.result === "cannot_tell";
  return [
    {
      // Bounces that go to another domain have SPF checked there, as receivers check it.
      name: spf.of === a.domain ? t("mail.domain.names.spf") : t("mail.domain.names.spfOf", { domain: spf.of }),
      state: spf.state,
      words:
        spf.result === "unanswered"
          ? unanswered(spf.problem)
          : t(nested ? `mail.domain.spf.${spf.result}.${spf.why}` : `mail.domain.spf.${spf.result}`, {
              server,
              domain: spf.domain || spf.of,
              term: spf.term,
            }),
      record: "",
    },
    {
      name: t("mail.domain.names.dkim"),
      state: dkim.state,
      words:
        dkim.result === "unanswered"
          ? unanswered(dkim.problem)
          : t(`mail.domain.dkim.${dkim.result}`, { name: dkim.name }),
      record: "",
    },
    {
      name: t("mail.domain.names.dmarc"),
      state: dmarc.state,
      words: dmarc.result === "unanswered" ? unanswered(dmarc.problem) : t(`mail.domain.dmarc.${dmarc.result}`),
      record: dmarc.domain && dmarc.domain !== a.domain ? t("mail.domain.record", { domain: dmarc.domain }) : "",
    },
  ];
});
</script>

<template>
  <SettingRow :title="t('mail.domain.title')" :help="help" :dirty="dirty" :was="was" :error="error">
    <template #default="c">
      <span v-if="!answer" class="text-body-secondary">{{ failure || t("mail.domain.checking") }}</span>
      <span v-else-if="answer.state === 'no_server'" class="text-body-secondary">{{ t("mail.domain.noServer") }}</span>
      <span v-else-if="answer.state === 'no_from'" class="text-body-secondary">{{ t("mail.domain.noFrom") }}</span>
      <template v-else>
        <ul class="list-unstyled mb-2 d-grid gap-1 small">
          <li v-for="line in lines" :key="line.name" class="d-flex align-items-start gap-2 bc-mail-line">
            <span class="bc-dot" :class="line.state" aria-hidden="true"></span>
            <span>
              <b>{{ line.name }}</b> {{ line.words }}
              <span v-if="line.record" class="text-body-secondary">{{ line.record }}</span>
            </span>
          </li>
        </ul>
        <div class="d-flex flex-wrap align-items-center gap-2">
          <div class="bc-mail-selector">
            <div class="input-group input-group-sm" :class="{ 'has-validation': c.invalid }">
              <span class="input-group-text">{{ t("mail.domain.selector") }}</span>
              <input
                v-model="selector"
                class="form-control"
                :class="{ 'is-invalid': c.invalid }"
                :placeholder="t('mail.domain.selectorNone')"
                :aria-label="t('mail.domain.selectorLabel')"
                :aria-describedby="c.describedby"
                autocomplete="off"
                autocapitalize="none"
                spellcheck="false"
              />
            </div>
          </div>
          <button
            type="button"
            class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
            :disabled="checking || dirty"
            @click="again"
          >
            <span v-if="checking" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
            <i v-else class="bi bi-arrow-clockwise" aria-hidden="true"></i>{{ t("mail.domain.again") }}
          </button>
        </div>
        <div v-if="failure" class="small text-danger mt-2" role="alert">{{ failure }}</div>
      </template>
    </template>
    <template v-if="answer?.state === 'checked' && !dirty" #source>
      <span>{{ t("mail.domain.checked", { when: dayAndTime(answer.checked_at) }) }}</span>
      <span v-if="answer.stand_in">{{ t("mail.domain.standIn") }}</span>
    </template>
  </SettingRow>
</template>
