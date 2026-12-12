// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { inRow } from "@/utils/lists";

// serverName is what a directory's server goes by: the first part of its name, "dc1" of ldaps://dc1.example.com:636,
// and its whole address when it is given as one.
export function serverName(address: string): string {
  let host = address;
  try {
    host = new URL(address).hostname || address;
  } catch {
    // As typed.
  }
  return /^[\d.]+$/.test(host) || host.includes(":") || host.startsWith("[") ? host : (host.split(".")[0] ?? host);
}

// serverHost is a directory's server by its whole name, as Settings › Server says it: "dc1.example.com" of
// ldaps://dc1.example.com:636, and the address as given when it is not one.
export function serverHost(address: string): string {
  try {
    return new URL(address).hostname || address;
  } catch {
    return address;
  }
}

// groupName is what a directory's group goes by: its DN's first value, "BillCycle Admins" of
// CN=BillCycle Admins,OU=Groups,DC=example,DC=com.
export function groupName(dn: string): string {
  const first = dn.split(/(?<!\\),/)[0] ?? "";
  const at = first.indexOf("=");
  return (at < 0 ? first : first.slice(at + 1)).replace(/\\(.)/g, "$1").trim() || dn;
}

// useDirectoryWords says a directory's servers by name, as Settings › Staff sign-in does: as a source line says what
// they were ("dc1 only", "dc1 and dc2"), and as a sentence names them ("dc1", "dc1 and dc2").
export function useDirectoryWords() {
  const { t } = useI18n();
  function serversSaid(addresses: string[]): string {
    const [a, b] = addresses.map(serverName);
    if (a === undefined) {
      return t("signinSettings.directory.none");
    }
    return b === undefined
      ? t("signinSettings.directory.serversOne", { a })
      : t("signinSettings.directory.serversTwo", { a, b });
  }
  function serversNamed(addresses: string[]): string {
    const names = addresses.map(serverName);
    return names.length < 2
      ? (names[0] ?? "")
      : t("signinSettings.directory.and", { a: inRow(names.slice(0, -1)), b: names[names.length - 1] });
  }
  return { serversSaid, serversNamed };
}
