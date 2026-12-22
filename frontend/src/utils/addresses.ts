// SPDX-License-Identifier: Apache-2.0
// Addresses as their countries write them. A PDF writes one by the same rules (utils/addresses.go).

export interface Address {
  address_line1: string;
  address_line2: string;
  city: string;
  region: string;
  postcode: string;
  country: string;
}

// The countries that write the postcode before the town, on the same line: "20457 Hamburg". The others write it after
// the town and its state or region, as "Portland, ME 04101" has it.
const CODE_FIRST = new Set(
  (
    "AD AL AM AR AT AX AZ BA BE BG BL BY CH CL CV CY CZ DE DK DO DZ EC EE EH ES ET FI FO FR GE GF GL GP GR GT GW " +
    "HR HT HU IS IT KG KW LA LI LR LT LU MA MC MD ME MF MG MK MQ MX MY MZ NC NE NL NO PL PM PT PY RE RO RS SE SI " +
    "SK SM SN SV TJ TM TN TR UY UZ VA WF YT ZM"
  ).split(" "),
);

const joined = (between: string, ...parts: string[]): string => parts.filter(Boolean).join(between);

// lines is an address written its country's way, with nothing where a part of it is not known.
function lines({ address_line1: street, address_line2: more, city, region, postcode, country }: Address): string[] {
  // These start from the region and end with the street, when the address is in their own letters; in Latin letters it
  // is written as abroad.
  if (
    ["JP", "CN", "TW", "KR"].includes(country) &&
    /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u.test(region + city + street)
  ) {
    const all = joined(country === "KR" ? " " : "", region, city, street);
    return country === "JP" && postcode ? [`〒${postcode.replace(/^〒/, "")}`, all, more] : [all, more, postcode];
  }
  if (country === "BR") {
    return [street, more, joined(", ", joined(" - ", city, region), postcode)];
  }
  if (CODE_FIRST.has(country)) {
    const town = joined(" ", postcode, city);
    const inBrackets = (country === "ES" || country === "IT") && town && region;
    return [street, more, inBrackets ? `${town} (${region})` : joined(", ", town, region)];
  }
  return [street, more, joined(" ", joined(", ", city, region), postcode)];
}

// addressLines is an address as its country writes one, a line at a time, but for the country's own name, which goes
// under it in the language of whatever it is on.
export const addressLines = (address: Address): string[] => lines(address).filter(Boolean);

// town is where an address is by its town and its state or region alone, as its country writes the two together:
// "Portland, ME", "Bologna (BO)", "東京都千代田区".
export const town = ({ city, region, country }: Pick<Address, "city" | "region" | "country">): string =>
  addressLines({ address_line1: "", address_line2: "", city, region, postcode: "", country }).join("");
