// SPDX-License-Identifier: Apache-2.0
import { createServer, type Socket } from "node:net";

// A mailbox on this machine for the server under test to read bounced email from, over IMAP: as much of a mail server as
// that takes. It signs anybody in, has one folder, which it opens to read only, and gives each of its messages by its
// number, whole or its headers alone.

export interface Mailbox {
  port: number;
  // put adds a message, as it would arrive.
  put: (message: string) => void;
  stop: () => Promise<void>;
}

export async function startMailbox(): Promise<Mailbox> {
  const messages: string[] = [];
  const open = new Set<Socket>();
  const server = createServer((socket) => {
    open.add(socket);
    socket.on("close", () => open.delete(socket)).on("error", () => socket.destroy());
    answer(socket, messages);
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const at = server.address();
  if (at === null || typeof at === "string") {
    throw new Error("the mailbox has no port");
  }
  return {
    port: at.port,
    put: (message) => void messages.push(message.replaceAll(/\r?\n/g, "\r\n")),
    stop: () =>
      new Promise((resolve) => {
        server.close(() => resolve());
        open.forEach((socket) => socket.destroy());
      }),
  };
}

// answer is the mailbox's side of one connection. A command is a line, but for what it sends by its count, such as a
// password, which it waits to be asked for: LOGIN {5}, "+ go ahead", and then the five bytes and the rest of the line.
function answer(socket: Socket, messages: string[]): void {
  let typed = "";
  let command = "";
  socket.setEncoding("latin1");
  socket.write("* OK ready\r\n");
  socket.on("data", (data: string) => {
    typed += data;
    for (let end = typed.indexOf("\r\n"); end >= 0; end = typed.indexOf("\r\n")) {
      command += typed.slice(0, end);
      typed = typed.slice(end + 2);
      if (/\{\d+\}$/.test(command)) {
        command = command.replace(/\{\d+\}$/, "");
        socket.write("+ go ahead\r\n");
        continue;
      }
      socket.write(said(command, messages));
      command = "";
    }
  });
}

function said(command: string, messages: string[]): string {
  const [tag = "", verb = "", what = "", which = ""] = command.split(" ");
  const done = `${tag} OK done\r\n`;
  if (verb === "EXAMINE") {
    return `* ${messages.length} EXISTS\r\n* OK [UIDVALIDITY 1] numbered\r\n${done}`;
  }
  if (verb === "UID" && what === "SEARCH") {
    // Each is as new as the search asks for, and none is numbered past the last: "3:*" of two finds nothing.
    const from = Number(/^UID (\d+)/.exec(command.split("SEARCH ")[1] ?? "")?.[1] ?? 1);
    const found = messages.map((_, i) => i + 1).filter((uid) => uid >= from);
    return `* SEARCH ${found.join(" ")}\r\n${done}`;
  }
  if (verb === "UID" && what === "FETCH") {
    const parts = which.split(",").map(Number);
    return parts.map((uid) => part(uid, messages[uid - 1] ?? "", command.includes("HEADER"))).join("") + done;
  }
  return done;
}

function part(uid: number, message: string, headers: boolean): string {
  const text = headers ? message.slice(0, message.indexOf("\r\n\r\n") + 4) : message;
  // The day it came, as IMAP writes it: "28-Dec-2026 16:20:00 +0000".
  const [, day, month, year, time] = new Date().toUTCString().split(" ");
  const name = headers ? "BODY[HEADER]" : "BODY[]";
  return `* ${uid} FETCH (UID ${uid} INTERNALDATE "${day}-${month}-${year} ${time} +0000" ${name}<0> {${text.length}}\r\n${text})\r\n`;
}

// notice is what a mail server further on writes back about the email with the Message-ID given, which to had no room
// for, as RFC 3464 has it.
export function notice(messageID: string, to: string): string {
  return `From: Mail Delivery System <MAILER-DAEMON@mail.harborpine.example>
To: billing@example.com
Subject: Undelivered Mail Returned to Sender
Content-Type: multipart/report; report-type=delivery-status; boundary="notice"

--notice
Content-Type: text/plain; charset=us-ascii

Your message could not be delivered.

--notice
Content-Type: message/delivery-status

Reporting-MTA: dns; mail.harborpine.example

Final-Recipient: rfc822; ${to}
Action: failed
Status: 5.2.2
Diagnostic-Code: smtp; 552 5.2.2 Mailbox full

--notice
Content-Type: message/rfc822

From: billing@example.com
To: ${to}
Message-ID: ${messageID}
Subject: New invoice

--notice--
`;
}
