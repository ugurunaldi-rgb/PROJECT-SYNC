import { useRef, useState } from "react";
import { api, type Connection } from "./api";
import { FolderPick } from "./Photos";
import { t } from "./i18n";

// Backs up a folder of this computer: what the cloud does not have yet (same
// name and size) is sent. It runs while this page is open.
export function PcBackup({ conns, onError }: { conns: Connection[]; onError: (e: unknown) => void }) {
  const [conn, setConn] = useState("");
  const [path, setPath] = useState("");
  const [news, setNews] = useState("");
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const target = conn || conns[0]?.name;
  if (!target) return null;
  const run = async (files: File[]) => {
    if (!files.length) return;
    setBusy(true);
    const there = new Map<string, Map<string, number>>(); // folder -> name -> size
    const list = async (dir: string) => {
      let m = there.get(dir);
      if (!m) {
        // a folder that is not there yet lists as empty or not at all
        const r = await api.browse(target, dir).catch(() => ({ entries: [] }));
        there.set(dir, m = new Map(r.entries.filter((e) => !e.dir).map((e) => [e.name, e.size])));
      }
      return m;
    };
    let sent = 0, skipped = 0;
    const failed: string[] = [];
    for (const [i, f] of files.entries()) {
      const rel = f.webkitRelativePath || f.name;
      setNews(t("{done} of {n} files", { done: i, n: files.length }));
      const dir = [path, ...rel.split("/").slice(0, -1)].filter(Boolean).join("/");
      try {
        if ((await list(dir)).get(f.name) === f.size) { skipped++; continue; }
        await api.upload(target, path, rel, f, () => undefined);
        sent++;
      } catch (e) { failed.push(rel); onError(e); if (failed.length >= 5) break; }
    }
    setNews(t("Sent {sent}, already there {skipped}, failed {failed}.", { sent, skipped, failed: failed.length }));
    setBusy(false);
  };
  return (
    <section className="card">
      <h2>{t("Back up a folder of this computer")}</h2>
      <p className="muted">{t("New and changed files are sent; nothing is deleted. It runs while this page is open, each time you choose the folder.")}</p>
      <p><select value={target} disabled={busy} onChange={(e) => { setConn(e.target.value); setPath(""); }} aria-label={t("To here")}>{conns.map((c) => <option key={c.name}>{c.name}</option>)}</select></p>
      <FolderPick conn={target} path={path} onChange={setPath} />
      <input ref={input} type="file" hidden multiple {...{ webkitdirectory: "" }} onChange={(e) => { const fs = [...(e.target.files ?? [])]; e.target.value = ""; run(fs); }} />
      <p><button type="button" disabled={busy} onClick={() => input.current?.click()}>{t("Choose a folder and back it up")}</button></p>
      {news && <p role="status">{news}</p>}
    </section>
  );
}
