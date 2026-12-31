import type { LoginResult } from "@/types/menu";
import { storageKey } from "@/config/app";

const SESSION_KEY = storageKey("session", 1);
type SessionListener = (session: LoginResult | null) => void;
const listeners = new Set<SessionListener>();

function notify(session: LoginResult | null) {
  listeners.forEach((listener) => listener(session));
}

// Bind this page to the session that opened it, including the time before
// another tab's storage event arrives. Refresh rotates only the suffix.
let owner: string | undefined;
let detached = false;
function identity(s: LoginResult) {
  return String(s.user.id) + "/" + s.tokens.refresh_token.split(".")[0];
}
function stored(storage: Storage): LoginResult | null {
  const raw = storage.getItem(SESSION_KEY);
  if (!raw) return null;
  try {
    const s = JSON.parse(raw) as LoginResult;
    if (
      typeof s?.tokens?.access_token === "string" &&
      typeof s.tokens.refresh_token === "string" &&
      typeof s.user?.id === "number" &&
      Array.isArray(s.permissions) &&
      Array.isArray(s.menus)
    )
      return s;
  } catch {
    /* discard malformed data in this store only */
  }
  if (storage.getItem(SESSION_KEY) === raw) storage.removeItem(SESSION_KEY);
  return null;
}
function detach() {
  if (detached) return;
  detached = true;
  owner = undefined;
  notify(null);
  if (typeof window !== "undefined")
    window.dispatchEvent(new Event("admin-session-expired"));
}
export function saveSession(session: LoginResult, remember: boolean) {
  const shared = stored(localStorage);
  if (remember) sessionStorage.removeItem(SESSION_KEY);
  else if (shared && identity(shared) === identity(session))
    localStorage.removeItem(SESSION_KEY);
  const storage = remember ? localStorage : sessionStorage;
  storage.setItem(SESSION_KEY, JSON.stringify(session));
  owner = identity(session);
  detached = false;
  notify(session);
}
export function readSession(): LoginResult | null {
  if (detached) return null;
  const active = stored(sessionStorage) ?? stored(localStorage);
  if (owner && (!active || identity(active) !== owner)) {
    detach();
    return null;
  }
  if (active) owner = identity(active);
  return active;
}
export function clearSession() {
  const current = stored(sessionStorage) ? sessionStorage : localStorage;
  const active = stored(current);
  if (active && owner === identity(active)) current.removeItem(SESSION_KEY);
  detached = !!stored(localStorage);
  owner = undefined;
  notify(null);
}
export function updateSavedSession(session: LoginResult) {
  const active = readSession();
  if (!active || identity(session) !== owner) return;
  const storage = sessionStorage.getItem(SESSION_KEY)
    ? sessionStorage
    : localStorage;
  storage.setItem(SESSION_KEY, JSON.stringify(session));
  notify(session);
}
if (typeof window !== "undefined" && window.addEventListener) {
  window.addEventListener("storage", (event) => {
    if (
      !owner ||
      (event.key !== null && event.key !== SESSION_KEY) ||
      sessionStorage.getItem(SESSION_KEY)
    )
      return;
    const active = readSession();
    if (active) notify(active);
  });
}
export function onSessionChange(listener: SessionListener) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}
