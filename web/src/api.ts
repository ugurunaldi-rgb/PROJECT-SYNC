export interface Pair {
  name: string;
  source: string;
  destination: string;
  source_endpoint?: string;
  destination_endpoint?: string;
  delete_missing: boolean;
  max_delete: number;
  every_seconds: number;
  enabled: boolean;
  last_synced_at?: string;
  last_status?: string;
  last_error?: string;
}

export interface Run {
  id: number;
  state: string;
  attempt: number;
  full: boolean;
  created_at: string;
  finished_at?: string;
  error?: string;
}

export class Unauthorized extends Error {}

const TOKEN_KEY = "cloudsync.token";
export const getToken = () => localStorage.getItem(TOKEN_KEY) ?? "";
export const setToken = (t: string) =>
  t ? localStorage.setItem(TOKEN_KEY, t) : localStorage.removeItem(TOKEN_KEY);

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(`/api/v1${path}`, {
    method,
    headers: {
      Authorization: `Bearer ${getToken()}`,
      ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (res.status === 401) throw new Unauthorized("Oturum geçersiz");
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error ?? `HTTP ${res.status}`);
  return data as T;
}

const p = (name: string) => `/pairs/${encodeURIComponent(name)}`;

export const api = {
  pairs: () => call<Pair[]>("GET", "/pairs"),
  create: (pair: Partial<Pair>) => call<Pair>("POST", "/pairs", pair),
  update: (pair: Pair) => {
    const { name, source, destination, source_endpoint, destination_endpoint, delete_missing, max_delete, every_seconds, enabled } = pair;
    return call<Pair>("PUT", p(name), {
      name, source, destination, source_endpoint, destination_endpoint, delete_missing, max_delete, every_seconds, enabled,
    });
  },
  remove: (name: string) => call<void>("DELETE", p(name)),
  run: (name: string, full = false) =>
    call<{ queued: boolean; already_queued: boolean }>("POST", `${p(name)}/run${full ? "?full=true" : ""}`),
  runs: (name: string) => call<Run[]>("GET", `${p(name)}/runs`),
};
