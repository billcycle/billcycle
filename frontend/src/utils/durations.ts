// SPDX-License-Identifier: Apache-2.0
// Lengths of time as the API writes them, the way Go does: "15s", "1m30s", "24h".

// seconds is a duration as the API writes it in whole seconds, or NaN for text that is not one.
export function seconds(duration: string): number {
  const parts = [...duration.trim().matchAll(/(\d+(?:\.\d+)?)(h|m|s)/g)];
  if (parts.length === 0 || parts.map((p) => p[0]).join("") !== duration.trim()) {
    return Number.NaN;
  }
  const unit = { h: 3600, m: 60, s: 1 } as const;
  return Math.round(parts.reduce((sum, [, n, u]) => sum + Number(n) * unit[u as keyof typeof unit], 0));
}

// duration is a number of whole seconds as the API writes a duration, so that a value typed is the same text as the one
// it sends back: 60 is "1m", 90 is "1m30s", 3600 is "1h".
export function duration(total: number): string {
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  let out = h > 0 ? `${h}h${m}m${s}s` : m > 0 ? `${m}m${s}s` : `${s}s`;
  if (out.endsWith("m0s")) out = out.slice(0, -2);
  if (out.endsWith("h0m")) out = out.slice(0, -2);
  return out;
}
