// SPDX-License-Identifier: Apache-2.0
import { call } from "@/api/http";

// PortalDevice is a device the contact is signed in on (api/v1/portal/signingin, sessionResponse). browser is the
// browser by its own name ("Safari"), and system the system it runs on as a key for its words ("iphone"); either is ""
// when its user agent does not say. ip_address is where it signed in from, which is all there is of where it is.
export interface PortalDevice {
  id: number;
  created_at: string;
  last_seen_at: string;
  ip_address: string;
  browser: string;
  system: string;
  device: "computer" | "phone" | "tablet";
  current: boolean;
}

// SigningIn is how the contact signs in (signingInResponse): the address links go to, whether they have a password and
// since when (null when that is not known), and the devices they are signed in on, the latest used first. Every change
// on the page answers with it as it then stands.
export interface SigningIn {
  email: string;
  password: boolean;
  password_at: string | null;
  sessions: PortalDevice[];
}

// PortalPasswordCheck is what only the server can say of a password being typed (checkResponse).
export interface PortalPasswordCheck {
  is_common: boolean;
}

export function getSigningIn(): Promise<SigningIn> {
  return call<SigningIn>("GET", "/portal/signing-in");
}

export function setPassword(password: string): Promise<SigningIn> {
  return call<SigningIn>("PUT", "/portal/signing-in/password", { password });
}

export function removePassword(): Promise<SigningIn> {
  return call<SigningIn>("DELETE", "/portal/signing-in/password");
}

export function checkPassword(password: string, signal?: AbortSignal): Promise<PortalPasswordCheck> {
  return call<PortalPasswordCheck>("POST", "/portal/signing-in/password/checks", { password }, signal);
}

export function endSession(id: number): Promise<SigningIn> {
  return call<SigningIn>("DELETE", `/portal/signing-in/sessions/${id}`);
}

export function endOtherSessions(): Promise<SigningIn> {
  return call<SigningIn>("DELETE", "/portal/signing-in/sessions");
}
