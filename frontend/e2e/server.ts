// SPDX-License-Identifier: Apache-2.0
// What the end-to-end tests and the server they run against agree on.

// A port of its own, so that a server somebody has running (the Go server on 8080, the development server on 18086)
// is never the one under test.
export const PORT = Number(process.env.E2E_PORT ?? 19086);
export const ADDRESS = `http://127.0.0.1:${PORT}`;
