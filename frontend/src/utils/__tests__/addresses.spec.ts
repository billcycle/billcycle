// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { addressLines, town } from "@/utils/addresses";

// The server is held to the same addresses (utils/addresses_test.go).
describe("addressLines", () => {
  it.each([
    [
      "the United States",
      "18 Harbor Street",
      "Suite 4",
      "Portland",
      "ME",
      "04101",
      "US",
      "18 Harbor Street|Suite 4|Portland, ME 04101",
    ],
    ["no country", "18 Harbor Street", "", "Portland", "ME", "04101", "", "18 Harbor Street|Portland, ME 04101"],
    ["Britain, with no region", "4 King Street", "", "London", "", "SW1Y 6QU", "GB", "4 King Street|London SW1Y 6QU"],
    ["a town alone", "", "", "Portland", "", "", "US", "Portland"],
    ["Germany", "Speicherstraße 12", "", "Hamburg", "", "20457", "DE", "Speicherstraße 12|20457 Hamburg"],
    ["the Netherlands", "Keizersgracht 8", "", "Amsterdam", "", "1015 CN", "NL", "Keizersgracht 8|1015 CN Amsterdam"],
    [
      "Mexico, with its state",
      "Av. Juárez 5",
      "",
      "Ciudad de México",
      "CDMX",
      "06050",
      "MX",
      "Av. Juárez 5|06050 Ciudad de México, CDMX",
    ],
    [
      "Spain, with its province",
      "Calle Mayor 3",
      "2.º B",
      "Alcobendas",
      "Madrid",
      "28100",
      "ES",
      "Calle Mayor 3|2.º B|28100 Alcobendas (Madrid)",
    ],
    ["Italy, with its province", "Via Roma 1", "", "Milano", "MI", "20121", "IT", "Via Roma 1|20121 Milano (MI)"],
    ["Italy, with a region alone", "", "", "", "MI", "", "IT", "MI"],
    [
      "Brazil",
      "Av. Paulista 1000",
      "",
      "São Paulo",
      "SP",
      "01310-100",
      "BR",
      "Av. Paulista 1000|São Paulo - SP, 01310-100",
    ],
    [
      "Japan",
      "丸の内1-1-1",
      "桜ビル3階",
      "千代田区",
      "東京都",
      "100-0005",
      "JP",
      "〒100-0005|東京都千代田区丸の内1-1-1|桜ビル3階",
    ],
    [
      "Japan, with its mark typed",
      "丸の内1-1-1",
      "",
      "千代田区",
      "東京都",
      "〒100-0005",
      "JP",
      "〒100-0005|東京都千代田区丸の内1-1-1",
    ],
    ["Japan, with no postcode", "丸の内1-1-1", "", "千代田区", "東京都", "", "JP", "東京都千代田区丸の内1-1-1"],
    [
      "Japan, in Latin letters",
      "1-1-1 Marunouchi",
      "",
      "Chiyoda-ku",
      "Tokyo",
      "100-0005",
      "JP",
      "1-1-1 Marunouchi|Chiyoda-ku, Tokyo 100-0005",
    ],
    ["China", "科技园路1号", "", "深圳市", "广东省", "518000", "CN", "广东省深圳市科技园路1号|518000"],
    ["Korea", "테헤란로 123", "5층", "강남구", "서울특별시", "06133", "KR", "서울특별시 강남구 테헤란로 123|5층|06133"],
    ["nothing", "", "", "", "", "", "DE", ""],
  ])("writes an address in %s", (_, address_line1, address_line2, city, region, postcode, country, want) => {
    expect(addressLines({ address_line1, address_line2, city, region, postcode, country }).join("|")).toBe(want);
  });

  it.each([
    ["Portland", "ME", "US", "Portland, ME"],
    ["Portland", "ME", "", "Portland, ME"],
    ["Berlin", "", "DE", "Berlin"],
    ["Bologna", "BO", "IT", "Bologna (BO)"],
    ["São Paulo", "SP", "BR", "São Paulo - SP"],
    ["千代田区", "東京都", "JP", "東京都千代田区"],
    ["강남구", "서울특별시", "KR", "서울특별시 강남구"],
    ["", "ME", "US", "ME"],
    ["", "", "US", ""],
  ])("writes the town %s, %s in %s alone", (city, region, country, want) => {
    expect(town({ city, region, country })).toBe(want);
  });
});
