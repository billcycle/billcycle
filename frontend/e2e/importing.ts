// SPDX-License-Identifier: Apache-2.0
import { expect, request, type APIRequestContext } from "@playwright/test";

import { ADMIN } from "./server";

// Importing BillCycle's sample file through the API of a server a test has to itself (e2e/start.ts), for the tests of
// what an import brings, which begin where it ends.

// staff is the admin API of the server at address, signed in as its first Admin.
export async function staff(address: string): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

// Imported is an import as the API answers it, as much of it as the tests read.
interface Imported {
  id: number;
  status: string;
  dry_run_key: string;
}

// importSample imports the sample file as Settings › Import & export does, through the API: upload, a dry run of
// everything it holds, with the earlier links kept and nobody invited, as the steps begin, and Import now with the dry
// run's key, each run followed until it ends.
export async function importSample(api: APIRequestContext): Promise<void> {
  const sample = await api.get("/api/v1/admin/import-samples/billcycle-import.zip");
  expect(sample.status()).toBe(200);
  const uploaded = await api.post("/api/v1/admin/imports", {
    multipart: {
      source: "file",
      file: { name: "billcycle-import.zip", mimeType: "application/zip", buffer: await sample.body() },
    },
  });
  expect(uploaded.status()).toBe(201);
  const { id } = (await uploaded.json()) as Imported;
  const until = async (status: string): Promise<Imported> => {
    let got: Imported | undefined;
    await expect
      .poll(
        async () => {
          got = (await (await api.get(`/api/v1/admin/imports/${id}`)).json()) as Imported;
          return got.status;
        },
        { message: `import ${id} ${status}`, timeout: 30_000 },
      )
      .toBe(status);
    return got!;
  };
  await until("counted");
  expect((await api.post(`/api/v1/admin/imports/${id}/dry-runs`, { data: { leave: [] } })).status()).toBe(200);
  const { dry_run_key: key } = await until("ready");
  expect((await api.post(`/api/v1/admin/imports/${id}/runs`, { data: { key } })).status()).toBe(200);
  await until("imported");
}
