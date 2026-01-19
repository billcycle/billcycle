// SPDX-License-Identifier: Apache-2.0
// The call admin's home page makes, with what it answers (api/v1/admin/home).

import { call } from "@/api/http";

// Setup is how far setting BillCycle up has come, a step at a time (setupResponse). Only the steps that can be taken
// today are here: taking payments online and bringing in the customers join as BillCycle comes to do them.
export interface Setup {
  // business is done once the business has a name.
  business: boolean;
  // mail is done once the outbox is not held; from is the address it sends from, and tested whether the last test of
  // Sending mail went through.
  mail: boolean;
  from: string;
  tested: boolean;
  // team are the people who can sign in, those turned off left out: the step is done once there is more than one.
  team: number;
}

// Home is what the home page shows (homeResponse): the business's name, the currency its figures are in, its time
// zone, and how far setup has come.
export interface Home {
  business_name: string;
  currency: string;
  time_zone: string;
  setup: Setup;
}

export function getHome(): Promise<Home> {
  return call<Home>("GET", "/admin/home");
}
