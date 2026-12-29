import * as BackgroundTask from "expo-background-task";
import * as TaskManager from "expo-task-manager";
import { Directory, File, Paths } from "expo-file-system";
import { api, authHeaders, loadSession, type Connection } from "./api";
import type { Loc } from "./browse";
import { tx } from "./i18n";
import { notify } from "./notify";
import { plain } from "./plain";
import { sendMany } from "./upload";

// Copies, moves and syncs that start from this phone's folders and are kept to
// be run again: by their schedule (also while the app is closed, as Android
// allows) or by hand. What was sent is remembered for each destination, so a
// run sends only what is new or has changed.

export type Mode = "copy" | "move" | "sync";
export type Every = "" | "hour" | "night";
export interface Source { uri: string; name: string; dir: boolean }
// root: the folder the person opened; sources: what was ticked under it.
export interface Job { id: string; root: string; sources: Source[]; to: Loc[]; mode: Mode; every: Every; last?: number; news?: string }
export type Item = { file: File; rel: string };

// A picked folder's files have names like "primary%3ADCIM%2Fa.jpg".
export const label = (d: Directory | File) => {
  let n = d.name;
  try { n = decodeURIComponent(n); } catch { /* a "%" in a real name */ }
  return n.split(/[/:]/).filter(Boolean).pop() ?? n;
};

// The files of a source, each with its path below the folder it is sent from.
// A folder that cannot be listed throws: it must never look like an empty one,
// or a sync would take its files away from the destination.
export function collect(s: Source): Item[] {
  if (!s.dir) { const file = new File(s.uri); return file.exists ? [{ file, rel: s.name }] : []; }
  const walk = (d: Directory, under: string): Item[] => d.list().flatMap((x) => {
    const name = label(x);
    if (name.startsWith(".")) return [];
    return x instanceof Directory ? walk(x, `${under}${name}/`) : [{ file: x, rel: under + name }];
  });
  return walk(new Directory(s.uri), s.name + "/");
}

const store = (name: string) => new File(Paths.document, name);
async function read<T>(name: string, empty: T): Promise<T> {
  const f = store(name);
  try { return f.exists ? (JSON.parse(await f.text()) as T) : empty; } catch { return empty; }
}
function write(name: string, v: unknown) {
  const f = store(name);
  f.create({ overwrite: true });
  f.write(JSON.stringify(v));
}

const listeners = new Set<() => void>();
export function onJobs(f: () => void) { listeners.add(f); return () => { listeners.delete(f); }; }
export const jobs = () => read<Job[]>("phone-jobs.json", []);
async function keep(change: (l: Job[]) => Job[]) {
  const l = change(await jobs());
  write("phone-jobs.json", l);
  listeners.forEach((f) => f());
  await schedule(l);
}
export const addJob = (j: Job) => keep((l) => [...l, j]);
export async function removeJob(id: string) {
  await keep((l) => l.filter((j) => j.id !== id));
  const f = store(`phone-sent-${id}.json`);
  if (f.exists) f.delete();
}

// Size and time of what was sent, per destination and file. "same": it was
// there already; "beside": the destination kept its own version under the name.
// Neither was written by us, so a sync never removes it.
type Mark = [number, number, ("same" | "beside")?];
type Sent = Record<string, Record<string, Mark>>;
const busy = new Set<string>();
export const running = (id: string) => busy.has(id);

export async function runJob(job: Job, conns: Connection[], progress?: (done: number, of: number, pct: number) => void) {
  if (busy.has(job.id)) return;
  busy.add(job.id);
  listeners.forEach((f) => f());
  let sent = 0, removed = 0, gone = 0;
  const failed: string[] = [];
  const sentName = `phone-sent-${job.id}.json`;
  const memory = await read<Sent>(sentName, {});
  try {
    new Directory(job.root).list(); // throws once the folder is no longer open to the app
    const found = job.sources.map(collect);
    const files = found.flat();
    const emptied = job.sources.filter((s, i) => s.dir && !found[i]!.length).map((s) => s.name);
    const now = new Map(files.map((x) => [x.rel, [x.file.size ?? 0, x.file.modificationTime ?? 0] as [number, number]]));
    for (const to of job.to) {
      const cloud = conns.find((c) => c.name === to.conn);
      if (!cloud) { failed.push(tx("{0}: this cloud is no longer connected", [to.conn])); continue; }
      const m = (memory[`${to.conn}\n${to.path}`] ??= {});
      const todo = files.filter((x) => m[x.rel]?.[0] !== now.get(x.rel)![0] || m[x.rel]?.[1] !== now.get(x.rel)![1]);
      const whose = new Map<string, "same" | "beside">();
      const at = (rel: string) => [to.path, rel].filter(Boolean).join("/");
      const r = await sendMany(todo, (x) => now.get(x.rel)![0],
        async (x, p) => {
          const was = m[x.rel] && m[x.rel]![2] !== "beside" ? m[x.rel]![0] : -1;
          // A move never writes over, or counts on, what is there: the phone's file goes afterwards.
          const over = job.mode === "move" ? "" : `&sync=1&was=${was}&mtime=${Math.round(now.get(x.rel)![1])}`;
          const res = await x.file.upload(api.uploadURL(to.conn, to.path, x.rel) + over, {
            httpMethod: "PUT", headers: { ...authHeaders(), "Content-Type": "application/octet-stream" },
            onProgress: ({ bytesSent }) => p(bytesSent),
          });
          if (over && res.status < 300) {
            const said = JSON.parse(res.body) as { path: string; same?: boolean };
            if (said.same) whose.set(x.rel, "same"); else if (said.path !== at(x.rel)) whose.set(x.rel, "beside");
          }
          return res;
        },
        (pct, done) => progress?.(done, todo.length, pct),
        todo.some((x) => x.rel.includes("/")) ? 1 : 3, (x) => x.rel);
      const bad = new Set(r.failed.map((x) => x.item.rel));
      for (const x of todo) if (!bad.has(x.rel)) m[x.rel] = [...now.get(x.rel)!, whose.get(x.rel)] as Mark;
      sent += r.done;
      failed.push(...r.failed.map((x) => `${x.item.rel}: ${plain(x.error.message)}`));
      write(sentName, memory);
      // Deleted on the phone: to the destination's recycle bin, never for good.
      if (job.mode === "sync" && cloud.trash) {
        const off = Object.keys(m).filter((rel) => !now.has(rel));
        // A folder that suddenly reads as empty is more likely one that cannot
        // be read: nothing is removed for it.
        if (off.length && (!now.size || emptied.some((name) => off.some((rel) => rel.startsWith(name + "/"))))) {
          failed.push(tx("A folder on the phone reads as empty. Nothing was removed at the destination."));
          continue;
        }
        const ours = off.filter((rel) => !m[rel]![2]);
        off.filter((rel) => m[rel]![2]).forEach((rel) => delete m[rel]);
        const drop = async (part: string[]) => {
          await api.deleteFiles(to.conn, part.map(at), []);
          part.forEach((rel) => delete m[rel]);
          gone += part.length;
        };
        for (let i = 0; i < ours.length; i += 100) {
          const part = ours.slice(i, i + 100);
          await drop(part).catch(async () => { // one that is already gone fails them all: one by one
            for (const rel of part) await drop([rel]).catch(async (e) => {
              const path = at(rel);
              const dir = path.includes("/") ? path.slice(0, path.lastIndexOf("/")) : "";
              const there = await api.browse(to.conn, dir).catch(() => null);
              if (there && !there.entries.some((x) => x.path === path)) delete m[rel];
              else failed.push(`${rel}: ${plain((e as Error).message)}`);
            });
          });
        }
      }
    }
    // A move lets go of a file only when every destination has it as it is now.
    if (job.mode === "move") for (const x of files) {
      const [size, at] = now.get(x.rel)!;
      if (!job.to.every((to) => { const s = memory[`${to.conn}\n${to.path}`]?.[x.rel]; return s?.[0] === size && s[1] === at; })) continue;
      try { x.file.delete(); removed++; for (const k in memory) delete memory[k]![x.rel]; }
      catch (e) { failed.push(`${x.rel}: ${plain((e as Error).message)}`); }
    }
  } catch (e) {
    failed.push(plain((e as Error).message));
  }
  write(sentName, memory);
  const news = failed.length ? tx("Sent {0}, failed {1}.", [sent, failed.length]) + "\n" + failed.slice(0, 3).join("\n")
    : !sent && !removed && !gone ? tx("No changes") : tx("Sent {0}, removed from the phone {1}, to the recycle bin {2}.", [sent, removed, gone]);
  busy.delete(job.id);
  await keep((l) => l.map((j) => (j.id === job.id ? { ...j, last: Date.now(), news } : j)));
  if (failed.length) notify(tx("Sending stopped"), news, true);
}

const due = (j: Job, at = new Date()) => (j.every === "hour" ? at.getTime() - (j.last ?? 0) >= 59 * 60_000
  : j.every === "night" ? (j.last ?? 0) < new Date(at.getFullYear(), at.getMonth(), at.getDate()).getTime() : false);

export async function runDue() {
  const list = (await jobs()).filter((j) => due(j) && !busy.has(j.id));
  if (!list.length || !(await loadSession()).token) return;
  const { connections } = await api.connections();
  for (const j of list) await runJob(j, connections);
}

const TASK = "phone-jobs";
TaskManager.defineTask(TASK, async () => {
  try { await runDue(); return BackgroundTask.BackgroundTaskResult.Success; }
  catch { return BackgroundTask.BackgroundTaskResult.Failed; }
});

async function schedule(l: Job[]) {
  try {
    if (l.some((j) => j.every)) await BackgroundTask.registerTaskAsync(TASK, { minimumInterval: 60 });
    else if (await TaskManager.isTaskRegisteredAsync(TASK)) await BackgroundTask.unregisterTaskAsync(TASK);
  } catch { /* a phone that allows no background work: runs when the app is open */ }
}
