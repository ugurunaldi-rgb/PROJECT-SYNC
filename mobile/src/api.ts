import { appLang } from "./i18n";
import * as SecureStore from "expo-secure-store";
import Constants from "expo-constants";
import * as WebBrowser from "expo-web-browser";

// Client for the FlingSync REST API. The app is its own client, separate
// from the website: it signs in with a session token (no cookies) and sends
// it as a bearer token. The token lives in the device's secure storage.

export const DEFAULT_SERVER: string = (Constants.expoConfig?.extra?.apiUrl as string | undefined) ?? "https://flingsync.com";

const TOKEN = "ps.session";
const SERVER = "ps.server";

let token: string | null = null;
let server = DEFAULT_SERVER;

export async function loadSession() {
  token = await SecureStore.getItemAsync(TOKEN);
  server = (await SecureStore.getItemAsync(SERVER)) || DEFAULT_SERVER;
  return { token, server };
}

export function getServer() { return server; }
export function getToken() { return token; }

export async function setServer(url: string) {
  let u = url.trim().replace(/\/+$/, "");
  if (u && !/^https?:\/\//i.test(u)) u = "https://" + u;
  server = u || DEFAULT_SERVER;
  if (u && u !== DEFAULT_SERVER) await SecureStore.setItemAsync(SERVER, u);
  else await SecureStore.deleteItemAsync(SERVER);
}

async function saveToken(t: string | null) {
  token = t;
  if (t) await SecureStore.setItemAsync(TOKEN, t);
  else await SecureStore.deleteItemAsync(TOKEN);
}

// One line of the record of what was moved (screens/History.tsx).
export interface LogEntry extends Transfer { kind: "copy" | "upload" | "download" | "sync"; shared_until?: string }
export interface LogPage { transfers: LogEntry[]; more: boolean }

export class Unauthorized extends Error {}

export interface Share { id: number; connection: string; path: string; dir: boolean; url: string; expires_at?: string }
export interface Copies { size: number; sure: boolean; files: { connection: string; name: string; path: string }[] }
export interface DuplicateScan { groups: Copies[]; total: number; more: string[]; failed: string[] }
export interface PhotoScan { sources: { connection: string; files: number; bytes: number; paths: string[]; items: Entry[] }[]; already: number; more: string[]; failed: string[] }

export type Role = "admin" | "operator" | "viewer";
export interface Org { id: number; name: string; kind: "company" | "personal"; require_mfa: boolean }
export interface Me { email: string; role: Role; mfa_enrolled: boolean; mfa_ok: boolean; terms_due?: boolean; no_password?: boolean; mail_tell?: string; org?: Org; session_token?: string }
export type ConnKind = string;
export interface Connection {
  name: string; kind: ConnKind; meta: Record<string, string>; created_at: string; used_by: string[];
  health?: "ok" | "reauth" | "error"; health_error?: string; access?: "read" | "write"; root?: string;
  trash?: boolean; // deleted files can be got back: delete, move and new folder are offered
}
export interface Entry { name: string; path: string; dir: boolean; size: number; modified?: string }
export interface Found extends Entry { connection: string }
export interface TransferItem { path: string; dir: boolean }
export interface TransferOptions { move?: boolean; conflict?: "both" | "skip" | "overwrite"; each?: Record<string, "both" | "skip" | "overwrite">; mail?: boolean; check?: boolean; split?: boolean }
// Something the destination would not take (transfer/limits.go).
export interface Problem { kind: "file_too_big" | "needs_plan" | "name_too_long" | "path_too_long" | "too_deep" | "folder_full" | "no_space" | "daily_limit"; path?: string; size?: number; limit: number }
export interface Limits { max_file?: number; may_max_file?: number; free: number; free_known: boolean }
export interface Transfer {
  id: string;
  request: { source_connection: string; destination_connection: string; destination_path: string; items: TransferItem[] } & TransferOptions;
  state: "listing" | "copying" | "done" | "partial" | "failed" | "canceled" | "held"; // held: it does not fit, nothing copied
  problems?: Problem[]; problem_count?: number;
  files: number; files_done: number; skipped: number; bytes: number; bytes_done: number;
  current?: string; names?: string[]; errors?: string[]; started: string; finished?: string;
}
export interface Pair {
  name: string; source: string; destination: string; source_endpoint?: string; destination_endpoint?: string;
  delete_missing: boolean; max_delete: number; every_seconds: number; cron?: string; next_run_at?: string; enabled: boolean;
  last_synced_at?: string; last_status?: string; last_error?: string;
  source_connection?: string; destination_connection?: string; source_folder?: string; destination_folder?: string;
  last_transfer?: { at: string };
  mode?: string; only?: string[]; progress?: number; conflict_policy?: string; encryption_key?: string; encrypted_side?: string; active?: string;
}

export const can = {
  operate: (r: Role) => r === "admin" || r === "operator",
  manage: (r: Role) => r === "admin",
};

const browsableKinds = ["onedrive_oauth", "gdrive_oauth", "gphotos_oauth", "dropbox_oauth", "box_oauth", "s3_keys", "s3_role", "azblob_connstr", "gcs_service_account", "ftp_login", "sftp_login", "webdav_login"];
export const browsable = (k: ConnKind) => browsableKinds.includes(k);

export const kindLabel: Record<string, string> = {
  onedrive_oauth: "OneDrive", onedrive_app: "Microsoft 365", gdrive_oauth: "Google Drive", gphotos_oauth: "Google Photos", dropbox_oauth: "Dropbox", box_oauth: "Box",
  s3_keys: "Amazon S3", s3_role: "Amazon S3", gcs_service_account: "Google Cloud Storage", azblob_connstr: "Azure Blob Storage",
  ftp_login: "FTP server", sftp_login: "SFTP server", webdav_login: "WebDAV server", encryption_key: "Encryption key",
};
// Services added on the website by key or app password (web/src/services.ts),
// with the colour and initials of their badge.
const service = (name: string, color: string, short: string) => ({ name, color, short });
export const services: Partial<Record<string, ReturnType<typeof service>>> = {
  nextcloud: service("Nextcloud", "#0082c9", "Nc"), owncloud: service("ownCloud", "#1d2d44", "oC"), pcloud: service("pCloud", "#17a2b0", "pC"), yandex: service("Yandex Disk", "#e03e2f", "Y"),
  koofr: service("Koofr", "#2f9e44", "K"), kdrive: service("Infomaniak kDrive", "#5c5cff", "kD"), webdav: service("NAS / WebDAV", "#57606a", "DAV"),
  r2: service("Cloudflare R2", "#f38020", "R2"), b2: service("Backblaze B2", "#d2232a", "B2"), wasabi: service("Wasabi", "#00a94f", "W"), spaces: service("DigitalOcean Spaces", "#0069ff", "DO"),
  hetzner: service("Hetzner Object Storage", "#d50c2d", "H"), ovh: service("OVHcloud", "#000e9c", "OVH"), scaleway: service("Scaleway", "#4f0599", "Sc"), ionos: service("IONOS", "#003d8f", "IO"),
  idrive: service("IDrive e2", "#1c6fb8", "e2"), mega: service("MEGA S4", "#d9272e", "M"), storj: service("Storj", "#0149ff", "St"), synology_c2: service("Synology C2", "#0c5adb", "C2"),
  oracle: service("Oracle Cloud", "#c74634", "O"), alibaba: service("Alibaba Cloud OSS", "#ff6a00", "OSS"), s3_other: service("MinIO / S3", "#c72c48", "S3"),
};
export const connLabel = (c: Pick<Connection, "kind" | "meta">) => services[c.meta?.service]?.name ?? kindLabel[c.kind] ?? c.kind;
export const signInKind: Record<string, "microsoft" | "google" | "google_photos" | "dropbox" | "box"> = { onedrive_oauth: "microsoft", gdrive_oauth: "google", gphotos_oauth: "google_photos", dropbox_oauth: "dropbox", box_oauth: "box" };

export function fmtBytes(n: number) {
  if (n < 1024) return `${n} B`;
  const u = ["KB", "MB", "GB", "TB"];
  let v = n / 1024, i = 0;
  while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
  return `${v.toFixed(v < 10 ? 1 : 0)} ${u[i]}`;
}

const headers = (json: boolean): Record<string, string> => {
  const h: Record<string, string> = { "X-CloudSync-Client": "app", Accept: "application/json" };
  if (json) h["Content-Type"] = "application/json";
  if (token) h.Authorization = `Bearer ${token}`;
  return h;
};

export const url = (path: string) => `${server}/api/v1${path}`;
export const authHeaders = () => headers(false);

// A Google or Microsoft sign-in whose account needs its password once: the
// server links the two when the password comes with this.
let heldLink: string | undefined;

// within: give up after this many seconds, so that a request that hangs does
// not keep the Copy button locked for ever.
async function call<T>(method: string, path: string, body?: unknown, within?: number): Promise<T> {
  let res: Response;
  const stop = within ? new AbortController() : undefined;
  const timer = stop && setTimeout(() => stop.abort(), within! * 1000);
  try {
    res = await fetch(url(path), { method, headers: headers(body !== undefined), body: body === undefined ? undefined : JSON.stringify(body), signal: stop?.signal });
  } catch {
    throw new Error(`Can't reach ${server.replace(/^https?:\/\//, "")}. Check your internet connection.`);
  } finally { clearTimeout(timer); }
  const text = await res.text();
  let data: unknown = undefined;
  try { data = text ? JSON.parse(text) : undefined; } catch { /* not JSON */ }
  if (res.status === 401) throw new Unauthorized((data as { error?: string })?.error ?? "Please sign in again");
  if (!res.ok) {
    heldLink = (data as { link?: string })?.link ?? heldLink;
    throw new Error((data as { error?: string })?.error ?? `Request failed (HTTP ${res.status})`);
  }
  return data as T;
}

const p = (name: string) => `/pairs/${encodeURIComponent(name)}`;
const c = (name: string) => `/connections/${encodeURIComponent(name)}`;

export const api = {
  async login(email: string, password: string) {
    const me = await call<Me>("POST", "/auth/login", { email, password, link: heldLink });
    heldLink = undefined;
    await saveToken(me.session_token ?? null);
    return me;
  },
  // Signs in on the provider's page in the phone's browser; null if the person closed it.
  async loginWith(provider: "google" | "microsoft", account_type: "personal" | "company", company: string, invite = "") {
    const { url: page, browser } = await call<{ url: string; browser?: string }>("POST", "/auth/oauth/start", { provider, account_type, company, invite });
    if (!browser) throw new Error("This server can't do this in the app yet. Sign in with your email and password.");
    const r = await WebBrowser.openAuthSessionAsync(page, "flingsync://login");
    if (r.type !== "success") return null;
    const q = new URL(r.url).searchParams;
    if (!q.get("code")) throw new Error("The sign-in was cancelled.");
    const me = await call<Me>("POST", "/auth/oauth/finish", { state: q.get("state"), code: q.get("code"), browser });
    await saveToken(me.session_token ?? null);
    return me;
  },
  async signup(email: string, password: string, account_type: "personal" | "company", company: string, invite = "", lang = "") {
    const me = await call<Me>("POST", "/auth/signup", { email, password, account_type, company, invite, lang });
    await saveToken(me.session_token ?? null);
    return me;
  },
  async logout() {
    await call<void>("POST", "/auth/logout").catch(() => undefined);
    await saveToken(null);
  },
  forget: () => saveToken(null),
  invite: () => call<{ code: string; joined: number; counted: number; bonus_bytes: number; max_bytes: number }>("GET", "/invite"),
  me: () => call<Me>("GET", "/auth/me"),
  mfaSetup: () => call<{ secret: string; uri: string }>("POST", "/auth/mfa/setup"),
  mfaVerify: (code: string) => call<Me>("POST", "/auth/mfa/verify", { code }),
  mfaDisable: (code: string) => call<Me>("POST", "/auth/mfa/disable", { code }),
  acceptTerms: (cloud: string, version: string) => call<Me>("POST", "/auth/terms", { cloud, version }),
  limits: (conn: string) => call<Limits>("GET", `${c(conn)}/limits`),
  // the spaces joined from several clouds, kept with the account (null = never saved)
  spaces: () => call<{ spaces: string[][] | null }>("GET", "/spaces"),
  setSpaces: (spaces: string[][]) => call<void>("PUT", "/spaces", { spaces }),
  space: (conn: string) => call<{ known: boolean; used?: number; total?: number; files?: number; trash?: number; other?: number }>("GET", `${c(conn)}/space`),
  // all the folders under path at once, where the cloud can (Google Drive)
  sizes: (conn: string, path: string) =>
    call<{ known: boolean; sizes?: Record<string, number> }>("GET", `${c(conn)}/sizes?path=${encodeURIComponent(path)}`),
  size: (conn: string, path: string) => call<{ bytes: number; files: number; partial?: boolean }>("GET", `${c(conn)}/size?path=${encodeURIComponent(path)}`),
  share: (connection: string, path: string, dir: boolean, days: number) => call<{ url: string; expires_at?: string }>("POST", "/shares", { connection, path, dir, days }),
  shares: () => call<{ shares: Share[] }>("GET", "/shares"),
  closeShare: (id: number) => call<void>("DELETE", `/shares/${id}`),
  duplicates: () => call<DuplicateScan>("GET", "/duplicates"),
  deleteDuplicate: (keep: { connection: string; path: string }, remove: { connection: string; path: string }) =>
    call<object>("POST", "/duplicates/delete", { keep: { connection: keep.connection, path: keep.path }, remove: { connection: remove.connection, path: remove.path } }),
  photos: (to: string, folder: string, from: string) => call<PhotoScan>("GET", `/photos?to=${encodeURIComponent(to)}&folder=${encodeURIComponent(folder)}&from=${encodeURIComponent(from)}`, undefined, 200),
  setMail: (tell: string) => call<void>("PUT", "/auth/mail", { tell, lang: appLang() }),
  changePassword: (current: string, next: string) => call<void>("POST", "/auth/password", { current, new: next }),
  async deleteAccount(password: string) {
    const r = await call<{ account_deleted: boolean }>("DELETE", "/auth/account", { password });
    await saveToken(null);
    return r;
  },
  connections: () => call<{ connections: Connection[]; microsoft_sign_in: boolean; google_sign_in: boolean; dropbox_sign_in?: boolean; box_sign_in?: boolean; yandex_sign_in?: boolean }>("GET", "/connections"),
  createConnection: (name: string, kind: ConnKind, meta: Record<string, string>, secret: Record<string, string>) =>
    call<Connection>("POST", "/connections", { name, kind, meta, secret }),
  search: (q: string, cloud = "") => call<{ results: Found[]; more: string[]; failed: string[]; slow?: string[] }>("GET", `/search?q=${encodeURIComponent(q)}${cloud && "&c=" + encodeURIComponent(cloud)}`, undefined, 45),
  deleteConnection: (name: string) => call<void>("DELETE", c(name)),
  startSignIn: (name: string, provider: "microsoft" | "google" | "google_photos" | "dropbox" | "box" | "yandex") => call<{ url: string }>("POST", "/connections/oauth/start", { name, provider }),
  reconnect: (name: string) => call<{ url: string }>("POST", "/connections/oauth/start", { name, reconnect: true }),
  browse: (conn: string, path: string) => call<{ path: string; entries: Entry[] }>("GET", `${c(conn)}/browse?path=${encodeURIComponent(path)}`, undefined, 120),
  transfers: () => call<{ transfers: Transfer[] }>("GET", "/transfers"),
  reportURL: (id: string, lang: string) => url(`/transfers/${id}/report?lang=${lang}&offset=${-new Date().getTimezoneOffset()}`),
  shareSupport: (id: string, share: boolean) => call<{ shared_until: string | null }>("PUT", `/transfers/${id}/support`, { share }),
  pickStart: (name: string) => call<{ url: string }>("POST", `/connections/${encodeURIComponent(name)}/picker`),
  picked: (name: string) => call<{ picked: boolean }>("GET", `/connections/${encodeURIComponent(name)}/picker`),
  record: (q: string, before?: string, from?: string) => call<LogPage>("GET", `/transfers/history?q=${encodeURIComponent(q)}${before ? `&before=${encodeURIComponent(before)}` : ""}${from ? `&from=${encodeURIComponent(from)}` : ""}`),
  clashes: (source_connection: string, items: TransferItem[], destination_connection: string, destination_path: string) =>
    call<{ names: string[] }>("POST", "/transfers/clashes", { source_connection, items, destination_connection, destination_path }, 600),
  startTransfer: (source_connection: string, items: TransferItem[], destination_connection: string, destination_path: string, options: TransferOptions = {}) =>
    call<Transfer>("POST", "/transfers", { source_connection, items, destination_connection, destination_path, lang: appLang(), ...options }, 120),
  deleteFiles: (connection: string, paths: string[], folders: string[] = [], forever = false) => call<{ deleted: number }>("POST", "/files/delete", { connection, paths, folders, forever }),
  newFolder: (connection: string, path: string, name: string) => call<{ path: string }>("POST", "/files/folder", { connection, path, name }),
  cancelTransfer: (id: string) => call<void>("POST", `/transfers/${encodeURIComponent(id)}/cancel`),
  uploadURL: (conn: string, folder: string, name: string, split = false) => url(`${c(conn)}/upload?path=${encodeURIComponent(folder)}&name=${encodeURIComponent(name)}${split ? "&split=1" : ""}`),
  thumbURL: (conn: string, path: string) => url(`${c(conn)}/thumb?path=${encodeURIComponent(path)}`),
  downloadURL: (conn: string, path: string) => url(`${c(conn)}/download?path=${encodeURIComponent(path)}`),
  pairs: () => call<Pair[]>("GET", "/pairs"),
  createPair: (pair: Partial<Pair>) => call<Pair>("POST", "/pairs", pair),
  updatePair: (pair: Pair) => {
    const { name, source, destination, source_endpoint, destination_endpoint, delete_missing, max_delete, every_seconds, cron, enabled,
      source_connection, destination_connection, mode, conflict_policy, encryption_key, encrypted_side, only } = pair;
    return call<Pair>("PUT", p(name), { name, source, destination, source_endpoint, destination_endpoint, delete_missing, max_delete, every_seconds, cron, enabled,
      source_connection, destination_connection, mode, conflict_policy, encryption_key, encrypted_side, only });
  },
  removePair: (name: string) => call<void>("DELETE", p(name)),
  runPair: (name: string, approveDeletes = false) => call<{ queued: boolean }>("POST", `${p(name)}/run${approveDeletes ? "?allow_deletes=true" : ""}`),
};
