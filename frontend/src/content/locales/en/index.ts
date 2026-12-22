// SPDX-License-Identifier: Apache-2.0
// Every word in English: the customers' pages' and admin's. The pages load the two parts apart (i18n/); this is for what
// asks about every word at once, as the tests do.

import { admin } from "./admin";
import { both } from "../both";
import { site } from "./site";

export const en = both(site, admin);
