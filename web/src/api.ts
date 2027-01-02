import { appLang, locale, t, tServer, type Key } from "./i18n";
export interface Pair {
  name: string;
  source: string;
  destination: string;
  source_endpoint?: string;
  destination_endpoint?: string;
  delete_missing: boolean;
  max_delete: number;
  every_seconds: number;
  cron?: string;
  next_run_at?: string;
  enabled: boolean;
  last_synced_at?: string;
  last_status?: string;
  last_error?: string;
  source_connection?: string;
  destination_connection?: string;
  source_folder?: string;
  destination_folder?: string;
  mode?: "mirror" | "bisync";
  encryption_key?: string;
  encrypted_side?: "destination" | "source";
  conflict_policy?: string;
  only?: string[];
  last_transfer?: { at: string; bytes: number; objects_copied: number; objects_deleted: number };
  active?: "queued" | "running";
}

export type ConnKind = "onedrive_app" | "onedrive_oauth" | "s3_keys" | "azblob_connstr" | "gdrive_oauth" | "gphotos_oauth" | "encryption_key" | "s3_role" | "gcs_service_account" | "dropbox_oauth" | "box_oauth" | "ftp_login" | "sftp_login" | "webdav_login";

export interface Connection {
  name: string;
  kind: ConnKind;
  meta: Record<string, string>;
  created_by?: string;
  created_at: string;
  used_by: string[];
  health?: "ok" | "reauth" | "error";
  health_error?: string;
  health_at?: string;
  access?: "read" | "write"; // the caller's right (admins: write)
  root?: string; // folder the caller is limited to
}

export interface Access { connection: string; level: "read" | "write"; root: string }

// Kinds renewed by signing in again, and kinds with a quick credential check.
export const signInKind: Partial<Record<ConnKind, "microsoft" | "google" | "google_photos" | "dropbox" | "box">> = { onedrive_oauth: "microsoft", gdrive_oauth: "google", gphotos_oauth: "google_photos", dropbox_oauth: "dropbox", box_oauth: "box" };
export const checkable = ({ kind: k, meta }: Pick<Connection, "kind" | "meta">) => k === "onedrive_app" || k === "ftp_login" || k === "sftp_login" || k === "webdav_login" || k in signInKind
  || (k === "s3_keys" || k === "azblob_connstr" || k === "gcs_service_account") && !!(meta.service || meta.endpoint || meta.bucket);

export function fmtBytes(n: number) {
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return `${n.toLocaleString(locale(), { maximumFractionDigits: i ? 1 : 0 })} ${u[i]}`;
}

export interface ConnSecret {
  client_secret?: string;
  access_key_id?: string;
  secret_access_key?: string;
  connection_string?: string;
  encryption_key?: string;
  service_account_json?: string;
  password?: string;
  private_key?: string;
  passphrase?: string;
}

// URI scheme each connection kind serves (mirrors connections.Scheme).
export const connScheme: Record<ConnKind, string> = {
  onedrive_app: "onedrive://", onedrive_oauth: "onedrive://", s3_keys: "s3://", azblob_connstr: "az://", gdrive_oauth: "gdrive://", gphotos_oauth: "gphotos://", s3_role: "s3://", gcs_service_account: "gs://", dropbox_oauth: "dropbox://", box_oauth: "box://", ftp_login: "ftp://", sftp_login: "sftp://", webdav_login: "webdav://", encryption_key: "\u0000",
};

export interface Run {
  id: number;
  state: string;
  attempt: number;
  full: boolean;
  created_at: string;
  finished_at?: string;
  error?: string;
}

export interface RunRecord {
  id: number;
  started_at: string;
  finished_at: string;
  status: "ok" | "error";
  mode?: string;
  trigger?: string;
  objects_copied: number;
  objects_deleted: number;
  objects_skipped: number;
  bytes_copied: number;
  objects_failed: number;
  error?: string;
  failed_objects?: Record<string, string>;
  conflicts?: { key: string; winner: "source" | "destination"; saved?: string }[];
}

export interface Preview {
  mode: string;
  copy_count: number;
  copy_bytes: number;
  unknown_sizes: number;
  delete_count: number;
  skip_count: number;
  synced_objects: number;
  copy: string[];
  delete: string[];
  copy_back?: string[];
  conflicts?: string[];
  delete_blocked: boolean;
  egress_usd_per_gb: number;
  estimated_cost_usd: number;
}

export type Answer = "both" | "skip" | "overwrite";
export interface TransferOptions { move?: boolean; conflict?: Answer; each?: Record<string, Answer>; mail?: boolean; check?: boolean; split?: boolean }
// Something the destination would not take (transfer/limits.go).
export interface Limits { max_file?: number; may_max_file?: number; free: number; free_known: boolean }
export interface Problem { kind: "file_too_big" | "needs_plan" | "name_too_long" | "path_too_long" | "too_deep" | "folder_full" | "no_space" | "daily_limit"; path?: string; size?: number; limit: number }

export type Role = "admin" | "operator" | "viewer";

export interface Org { id: number; name: string; kind: "company" | "personal"; require_mfa: boolean }

export interface Me {
  email: string;
  role: Role;
  mfa_enrolled: boolean;
  mfa_ok: boolean;
  no_password?: boolean; // signs in with Google or Microsoft only
  terms_due?: boolean; mail_tell?: string; // a new account that has not accepted the terms yet
  staff?: Staff;
  org?: Org;
}

// Rank in the site's own team, which looks across all accounts (Site.tsx).
export type Staff = "operator" | "admin" | "owner";

// A user as that team sees them; transfers and bytes are of the last 30 days.
export interface SiteUser {
  id: number;
  email: string;
  role: Role;
  staff: Staff | "";
  disabled: boolean;
  blocked: boolean;
  mfa_enrolled: boolean;
  created_at: string;
  account: string;
  kind: Org["kind"];
  last_seen?: string;
  transfers: number;
  bytes: number;
}

export interface User {
  id: number;
  email: string;
  role: Role;
  disabled: boolean;
  blocked?: boolean; // by the site's team; the account's admin cannot lift it
  mfa_enrolled: boolean;
  created_at: string;
}

export interface AuditEntry {
  id: number;
  at: string;
  actor: string;
  action: string;
  target: string;
  ip: string;
}

export interface UsageTotal {
  pair_id?: number;
  pair_name?: string;
  runs: number;
  bytes: number;
  objects_copied: number;
  objects_deleted: number;
}

// This month's free volume (fair use); absent for accounts without a limit.
export interface Allowance { limit_bytes: number; used_bytes: number; renews_at: string }

export interface Usage {
  month: string;
  allowance?: Allowance | null;
  total: UsageTotal;
  pairs: UsageTotal[];
}

export interface Entry {
  name: string;
  path: string;
  dir: boolean;
  size: number;
  modified?: string;
}

// One match of a search by name.
export interface Found extends Entry { connection: string }
export interface ShareLink { url: string; id?: number; expires_at?: string; closable: boolean }
export interface Share { id: number; connection: string; path: string; by: string; expires_at: string }

export interface TransferItem { path: string; dir: boolean }

export interface Transfer {
  id: string;
  request: { source_connection: string; destination_connection: string; destination_path: string; items: TransferItem[] } & TransferOptions;
  by?: string;
  state: "listing" | "copying" | "done" | "partial" | "failed" | "canceled" | "held";
  problems?: Problem[]; problem_count?: number;
  files: number;
  files_done: number;
  skipped: number;
  bytes: number;
  bytes_done: number;
  current?: string;
  errors?: string[];
  started: string;
  finished?: string;
}

// One line of the record of what was moved (History.tsx).
// shared_until: its owner lets the site's team see the names until then.
export interface LogEntry extends Transfer { kind: "copy" | "upload" | "download" | "sync"; shared_until?: string }
export interface SiteCard { clouds: { name: string; kind: string }[] | null; month_bytes: number; total_bytes: number; transfers: LogEntry[] }
export interface LogPage { transfers: LogEntry[]; more: boolean }

// Connection kinds the file browser can open.
export const browsable = (k: ConnKind) => ["onedrive_oauth", "gdrive_oauth", "gphotos_oauth", "dropbox_oauth", "box_oauth", "s3_keys", "s3_role", "azblob_connstr", "gcs_service_account", "ftp_login", "sftp_login", "webdav_login"].includes(k);

export class Unauthorized extends Error {}

export const can = {
  operate: (r: Role) => r === "admin" || r === "operator",
  manage: (r: Role) => r === "admin",
};

// within gives up after so many seconds: a request must not wait for ever.
export type Invites = { code: string; joined: number; counted: number; bonus_bytes: number; max_bytes: number };

// The invitation a visitor came with (kept by main.tsx).
function invite(): string {
  try { return sessionStorage.getItem("invite") ?? ""; } catch { return ""; }
}

async function call<T>(method: string, path: string, body?: unknown, within?: number): Promise<T> {
  const res = await fetch(`/api/v1${path}`, {
    signal: within ? AbortSignal.timeout(within * 1000) : undefined,
    method,
    credentials: "same-origin",
    headers: {
      "X-CloudSync": "1", // CSRF guard, required by the server on writes
      ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (res.status === 401 && !path.startsWith("/auth/")) throw new Unauthorized(translate(data.error) ?? t("Sign-in required"));
  if (!res.ok) throw new Error(translate(data.error) ?? `HTTP ${res.status}`);
  return data as T;
}

export type Copies = { size: number; sure: boolean; files: { connection: string; name: string; path: string }[] };
export type PhotoScan = { sources: { connection: string; files: number; bytes: number; paths: string[]; items: Entry[] }[]; already: number; more: string[]; failed: string[] };
export type DuplicateScan = { groups: Copies[]; total: number; more: string[]; failed: string[] };

// Friendly wording for the server's error messages (unknown ones are shown as is).
const messages: Record<string, Key> = {
  "password is wrong": "Password is incorrect",
  "the two files are not the same, so nothing was deleted": "These two files are not the same, so nothing was deleted.",
  "these look like one file seen through two connections, so nothing was deleted": "These look like one file seen through two connections, so nothing was deleted.",
  "this file is too big to check, so nothing was deleted": "This file is too big to check, so nothing was deleted.",
  "a sync carries deletions from this folder to another, so nothing was deleted": "A sync carries deletions from this folder to another one, so nothing was deleted. Change that sync first.",
  "the file changed, so nothing was deleted": "The file changed, so nothing was deleted.",
  "type your email address to confirm": "Type your email address to confirm",
  "too many sign-ins from this address, try again later": "Too many sign-ins from this address. Please try again later.",
  "connection is used by a pair; change or delete the pair first": "This connection is used by a sync. Change or delete the sync first.",
  "a user with this email exists": "A user with this email already exists",
  "internal error": "Something went wrong on our side. Please try again.",
  "no such file or folder": "This file or folder no longer exists",
  "choose one of your clouds for both sides": "Choose one of your clouds for both sides",
  "wrong email or password": "Incorrect email or password",
  "invalid code": "Invalid code",
  "too many failed attempts, try again later": "Too many failed attempts. Please try again later.",
  "too many failed codes, try again later": "Too many invalid codes. Please try again later.",
  "your role does not allow this": "Your role doesn't allow this action",
  "this is the last admin": "This is the last admin and can't be changed",
  "you cannot demote or disable yourself": "You can't demote or disable your own account",
  "you cannot delete yourself": "You can't delete your own account",
  "current password is wrong": "Current password is incorrect",
  "this kind of connection is checked when a pair runs": "This type of connection is checked when a pair runs",
  "connection not found": "Connection not found",
  "pair not found": "Pair not found",
  "source and destination are required": "Source and destination are required",
  "source and destination must differ": "Source and destination must be different",
  "every_seconds: 0 (manual) or at least 60": "Frequency must be 0 (manual) or at least 1 minute",
  "a pair with this name exists": "A pair with this name already exists",
  "you have no access to this connection or folder": "You don't have access to this connection or folder",
  "an account with this email exists": "An account with this email already exists. Please sign in.",
  "enter a valid email address": "Enter a valid email address",
  "password must be at least 12 characters": "Password must be at least 12 characters",
  "company name is required (at most 100 characters)": "Company name is required (up to 100 characters)",
  "sign-up is closed": "Sign-ups are currently closed",
  "too many sign-ups from this address, try again later": "Too many sign-ups from this address. Please try again later.",
  "invalid file name": "Invalid file name",
  "connection test failed: the service refused the user name, password or key": "The service refused the username, password or key",
  "connection test failed: no such bucket or folder": "There is no such bucket or folder",
  "connection test failed: the key was refused or may not list buckets: check the key, or enter the bucket name": "The key was refused or can't list buckets. Check the key, or enter the bucket name.",
  "connection test failed: the service refused: check the key and its access to this bucket": "The service refused. Check the key and its access to this bucket.",
  "connection test failed: this server address is on a private network and is not allowed": "This address is on a private network. The server must be reachable from the internet.",
  "the server address must start with https://": "The address must start with https://",
  "choose a file or folder to download": "Choose a file or folder to download",
  "choose a bucket or folder first": "Open a bucket or folder first",
  "bad transfer request: nothing to transfer": "Nothing to transfer",
  "this page is for the team of this site": "This page is for the team of this site",
  "turn on two-step verification to use this page": "Turn on two-step verification to use this page",
  "only the owner can change members of the team": "Only the owner can change members of the team.",
  "the owner cannot be changed here": "The owner can't be changed here",
  "This account is blocked. Write to info@flingsync.com.": "This account is blocked. Write to info@flingsync.com.",
  "this is the last admin of an account that has other users": "This is the last admin of an account that has other users. Delete those first.",
  "bad transfer request: cannot transfer a whole connection; open it and select items": "You can't transfer an entire connection. Open it and select items.",
};
const translate = (e?: string) => (e ? (messages[e] ? t(messages[e]) : tServer(e)) : undefined);

// query builds "?a=1&b=2" from the values that are set.
const query = (v: Record<string, string | number | undefined>) => {
  const q = new URLSearchParams(Object.entries(v).flatMap(([k, x]) => (x ? [[k, String(x)]] : []))).toString();
  return q && "?" + q;
};

const p = (name: string) => `/pairs/${encodeURIComponent(name)}`;

// sendFile is one try of api.upload.
const sendFile = (conn: string, folder: string, rel: string, file: Blob, onProgress: (loaded: number) => void, signal?: AbortSignal, split = false) =>
  new Promise<{ path: string; size: number; renamed: boolean }>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", `/api/v1/connections/${encodeURIComponent(conn)}/upload?path=${encodeURIComponent(folder)}&name=${encodeURIComponent(rel)}${split ? "&split=1" : ""}`);
    xhr.setRequestHeader("X-CloudSync", "1");
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    xhr.upload.onprogress = (e) => onProgress(e.loaded);
    xhr.onload = () => {
      let data: { error?: string } = {};
      try { data = JSON.parse(xhr.responseText); } catch { /* not JSON */ }
      if (xhr.status === 401) reject(new Unauthorized(translate(data.error) ?? t("Sign-in required")));
      else if (xhr.status >= 300) reject(Object.assign(new Error(translate(data.error) ?? `HTTP ${xhr.status}`), { again: xhr.status >= 502 }));
      else resolve(data as { path: string; size: number; renamed: boolean });
    };
    xhr.onerror = () => reject(Object.assign(new Error(t("Connection lost")), { again: true }));
    xhr.onabort = () => reject(new DOMException("Stopped", "AbortError"));
    signal?.addEventListener("abort", () => xhr.abort());
    xhr.send(file);
  });

export const api = {
  loginProviders: () => call<{ google: boolean; microsoft: boolean }>("GET", "/auth/providers"),
  loginStart: (provider: "google" | "microsoft", account_type: "personal" | "company", company: string) =>
    call<{ url: string }>("POST", "/auth/oauth/start", { provider, account_type, company, invite: invite() }),
  setMail: (tell: string, lang: string) => call<void>("PUT", "/auth/mail", { tell, lang }),
  forgot: (email: string, lang: string) => call<void>("POST", "/auth/forgot", { email, lang }),
  resetPassword: (token: string, password: string) => call<void>("POST", "/auth/reset", { token, password }),
  login: (email: string, password: string) => call<Me>("POST", "/auth/login", { email, password }),
  signup: (email: string, password: string, account_type: "personal" | "company", company: string) =>
    call<Me>("POST", "/auth/signup", { email, password, account_type, company, invite: invite(), lang: appLang() }),
  invite: () => call<Invites>("GET", "/invite"),
  confirmEmail: (token: string) => call<void>("POST", "/auth/confirm-email", { token }),
  org: () => call<Org>("GET", "/org"),
  setOrg: (name: string, require_mfa: boolean) => call<Org>("PUT", "/org", { name, require_mfa }),
  me: () => call<Me>("GET", "/auth/me"),
  logout: () => call<void>("POST", "/auth/logout"),
  mfaDisable: (code: string) => call<Me>("POST", "/auth/mfa/disable", { code }),
  mfaSetup: () => call<{ secret: string; uri: string }>("POST", "/auth/mfa/setup"),
  mfaVerify: (code: string) => call<Me>("POST", "/auth/mfa/verify", { code }),
  deleteAccount: (password: string) => call<{ account_deleted: boolean }>("DELETE", "/auth/account", { password }),
  changePassword: (current: string, next: string) => call<void>("POST", "/auth/password", { current, new: next }),

  pairs: () => call<Pair[]>("GET", "/pairs"),
  create: (pair: Partial<Pair>) => call<Pair>("POST", "/pairs", pair),
  update: (pair: Pair) => {
    const { name, source, destination, source_endpoint, destination_endpoint, delete_missing, max_delete, every_seconds, cron, enabled,
      source_connection, destination_connection, mode, conflict_policy, encryption_key, encrypted_side, only } = pair;
    return call<Pair>("PUT", p(name), { // cron too: leaving it out would drop the schedule
      name, source, destination, source_endpoint, destination_endpoint, delete_missing, max_delete, every_seconds, cron, enabled,
      source_connection, destination_connection, mode, conflict_policy, encryption_key, encrypted_side, only,
    });
  },
  remove: (name: string) => call<void>("DELETE", p(name)),
  run: (name: string, full = false, allowDeletes = false) => {
    const q = [full && "full=true", allowDeletes && "allow_deletes=true"].filter(Boolean).join("&");
    return call<{ queued: boolean; already_queued: boolean }>("POST", `${p(name)}/run${q ? "?" + q : ""}`);
  },
  preview: (name: string) => call<Preview>("POST", `${p(name)}/preview`),
  runs: (name: string) => call<Run[]>("GET", `${p(name)}/runs`),
  history: (name: string) => call<RunRecord[]>("GET", `${p(name)}/history`),

  users: () => call<User[]>("GET", "/users"),
  createUser: (email: string, password: string, role: Role) => call<User>("POST", "/users", { email, password, role }),
  updateUser: (id: number, role: Role, disabled: boolean) => call<User>("PUT", `/users/${id}`, { role, disabled }),
  deleteUser: (id: number) => call<void>("DELETE", `/users/${id}`),
  resetMFA: (id: number) => call<void>("POST", `/users/${id}/reset-mfa`),
  userAccess: (id: number) => call<{ user_id: number; admin: boolean; access: Access[] }>("GET", `/users/${id}/access`),
  setUserAccess: (id: number, access: Access[]) => call<{ access: Access[] }>("PUT", `/users/${id}/access`, access),
  audit: () => call<AuditEntry[]>("GET", "/audit"),
  connections: () => call<{ connections: Connection[]; microsoft_sign_in: boolean; google_sign_in: boolean; dropbox_sign_in?: boolean; box_sign_in?: boolean; yandex_sign_in?: boolean }>("GET", "/connections"),
  createConnection: (name: string, kind: ConnKind, meta: Record<string, string>, secret: ConnSecret) =>
    call<Connection>("POST", "/connections", { name, kind, meta, secret }),
  nextcloudStart: (name: string, address: string) =>
    call<{ url: string; handle: string }>("POST", "/connections/nextcloud/start", { name, address }),
  nextcloudPoll: (handle: string) => call<{ done: boolean }>("POST", "/connections/nextcloud/poll", { handle }),
  deleteConnection: (name: string) => call<void>("DELETE", `/connections/${encodeURIComponent(name)}`),
  startSignIn: (name: string, provider: "microsoft" | "google" | "google_photos" | "dropbox" | "box" | "yandex") =>
    call<{ url: string }>("POST", "/connections/oauth/start", { name, provider }),
  reconnect: (name: string) => call<{ url: string }>("POST", "/connections/oauth/start", { name, reconnect: true }),
  checkConnection: (name: string) => call<Connection>("POST", `/connections/${encodeURIComponent(name)}/check`),
  browse: (conn: string, path: string) =>
    call<{ path: string; entries: Entry[] }>("GET", `/connections/${encodeURIComponent(conn)}/browse?path=${encodeURIComponent(path)}`),
  // the spaces joined from several clouds, kept with the account (null = never saved)
  spaces: () => call<{ spaces: string[][] | null }>("GET", "/spaces"),
  setSpaces: (spaces: string[][]) => call<void>("PUT", "/spaces", { spaces }),
  space: (conn: string) => call<{ known: boolean; used?: number; total?: number; files?: number; trash?: number; other?: number }>("GET", `/connections/${encodeURIComponent(conn)}/space`),
  // all the folders under path at once, where the cloud can (Google Drive)
  sizes: (conn: string, path: string) =>
    call<{ known: boolean; sizes?: Record<string, number> }>("GET", `/connections/${encodeURIComponent(conn)}/sizes?path=${encodeURIComponent(path)}`),
  size: (conn: string, path: string) =>
    call<{ path: string; bytes: number; files: number; partial?: boolean }>("GET", `/connections/${encodeURIComponent(conn)}/size?path=${encodeURIComponent(path)}`),
  acceptTerms: (cloud: string, version: string) => call<Me>("POST", "/auth/terms", { cloud, version }),
  makeFolder: (connection: string, path: string, name: string) => call<{ path: string }>("POST", "/files/folder", { connection, path, name }),
  deleteFiles: (connection: string, paths: string[], folders: string[], forever = false) => call<{ deleted: number }>("POST", "/files/delete", { connection, paths, folders, forever }),
  clashes: (source_connection: string, items: TransferItem[], destination_connection: string, destination_path: string) =>
    call<{ names: string[] }>("POST", "/transfers/clashes", { source_connection, items, destination_connection, destination_path }),
  transfers: () => call<{ transfers: Transfer[] }>("GET", "/transfers"),
  record: (q: string, before?: string, from?: string) => call<LogPage>("GET", "/transfers/history" + query({ q, before, from })),
  startTransfer: (source_connection: string, items: TransferItem[], destination_connection: string, destination_path: string, options: TransferOptions = {}) =>
    call<Transfer>("POST", "/transfers", { source_connection, items, destination_connection, destination_path, lang: appLang(), ...options }),
  downloadURL: (conn: string, path: string) => `/api/v1/connections/${encodeURIComponent(conn)}/download?path=${encodeURIComponent(path)}`,
  // upload streams one file from the user's computer into folder of conn (XHR for progress).
  limits: (conn: string) => call<Limits>("GET", `/connections/${encodeURIComponent(conn)}/limits`),
  upload: async (...args: Parameters<typeof sendFile>) => {
    // As in the app: a dropped connection or a cloud's passing fault (502) is tried twice more.
    for (let i = 1; ; i++) {
      try { return await sendFile(...args); }
      catch (e) {
        if (i === 3 || args[5]?.aborted || !(e as { again?: boolean }).again) throw e;
        await new Promise((r) => setTimeout(r, i * 5000));
      }
    }
  },
  search: (q: string, cloud = "") => call<{ results: Found[]; more: string[]; failed: string[]; slow?: string[]; similar?: boolean }>("GET", `/search?q=${encodeURIComponent(q)}${cloud && "&c=" + encodeURIComponent(cloud)}`, undefined, 45),
  photos: (to: string, folder: string, from: string) => call<PhotoScan>("GET", `/photos?to=${encodeURIComponent(to)}&folder=${encodeURIComponent(folder)}&from=${encodeURIComponent(from)}`),
  duplicates: () => call<DuplicateScan>("GET", "/duplicates"),
  deleteDuplicate: (keep: { connection: string; path: string }, remove: { connection: string; path: string }) =>
    call<object>("POST", "/duplicates/delete", { keep: { connection: keep.connection, path: keep.path }, remove: { connection: remove.connection, path: remove.path } }),
  shares: () => call<{ shares: Share[] }>("GET", "/shares"),
  share: (connection: string, path: string, dir: boolean, days: number) => call<ShareLink>("POST", "/shares", { connection, path, dir, days }),
  closeShare: (id: number) => call<void>("DELETE", `/shares/${id}`),
  cancelTransfer: (id: string) => call<void>("POST", `/transfers/${encodeURIComponent(id)}/cancel`),

  siteUsers: (v: { q?: string; before?: number; team?: boolean }) =>
    call<{ users: SiteUser[]; more: boolean; total: number }>("GET", "/site/users" + query({ q: v.q, before: v.before, team: v.team ? 1 : undefined })),
  siteTransfers: (q: string, user: string, before?: string) => call<LogPage>("GET", "/site/transfers" + query({ q, user, before })),
  siteBlock: (id: number, blocked: boolean) => call<void>("PUT", `/site/users/${id}/blocked`, { blocked }),
  siteResetMFA: (id: number) => call<void>("POST", `/site/users/${id}/reset-mfa`),
  siteDelete: (id: number) => call<void>("DELETE", `/site/users/${id}`),
  siteTeam: (id: number, role: "" | "operator" | "admin") => call<void>("PUT", `/site/users/${id}/team`, { role }),
  siteAdd: (email: string, password: string, role: "operator" | "admin") => call<void>("POST", "/site/team", { email, password, role }),
  siteEmail: (id: number, email: string) => call<void>("PUT", `/site/users/${id}/email`, { email }),
  siteSendReset: (id: number) => call<void>("POST", `/site/users/${id}/send-reset`),
  pickStart: (name: string) => call<{ url: string }>("POST", `/connections/${encodeURIComponent(name)}/picker`),
  picked: (name: string) => call<{ picked: boolean }>("GET", `/connections/${encodeURIComponent(name)}/picker`),
  siteCard: (id: number) => call<SiteCard>("GET", `/site/users/${id}`),
  reportURL: (id: string) => `/api/v1/transfers/${id}/report` + query({ lang: appLang(), offset: String(-new Date().getTimezoneOffset()) }),
  shareSupport: (id: string, share: boolean) => call<{ shared_until: string | null }>("PUT", `/transfers/${id}/support`, { share }),
  siteSignIns: (id: number) => call<{ entries: AuditEntry[] }>("GET", `/site/users/${id}/sign-ins`),
  siteLog: () => call<{ entries: AuditEntry[] }>("GET", "/site/log"),

  usage: (month?: string) => call<Usage>("GET", "/usage" + (month ? `?month=${encodeURIComponent(month)}` : "")),
};
