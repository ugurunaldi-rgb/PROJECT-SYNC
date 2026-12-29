import { useState } from "react";
import { api, type Copies, type DuplicateScan } from "./api";
import { BrandLogo } from "./brands";
import { formatBytes } from "./Usage";
import { t } from "./i18n";

const folderOf = (conn: string, path: string) => [conn, ...path.split("/").slice(0, -1)].join(" / ");

// Duplicates lists files that sit in the clouds more than once. Nothing is
// deleted until the person confirms the one file.
export function Duplicates({ brandOf, canDelete, onDeleted, onError }: {
  brandOf: (conn: string) => string; canDelete: (conn: string) => boolean; onDeleted: (conn: string) => void; onError: (e: unknown) => void;
}) {
  const [scan, setScan] = useState<DuplicateScan | "busy" | null>(null);
  const [busy, setBusy] = useState(false);
  const [ticked, setTicked] = useState<Set<string>>(new Set());
  const run = () => {
    setTicked(new Set());
    setScan("busy");
    api.duplicates().then(setScan, (e) => { setScan(null); onError(e); });
  };
  const remove = (g: Copies, i: number) => {
    const file = g.files[i], keep = g.files[i ? 0 : 1];
    const ask = t("Delete {file} from {place}? A copy stays in {other}. OneDrive, Google Drive, Dropbox and Box keep deleted files in their trash for a while; other storage deletes for good.",
      { file: file.name, place: folderOf(file.connection, file.path), other: folderOf(keep.connection, keep.path) });
    if (!window.confirm(ask)) return;
    setBusy(true);
    api.deleteDuplicate(keep, file).then(() => {
      setScan((s) => (s && s !== "busy" ? { ...s, groups: s.groups.map((x) => (x === g ? { ...x, files: x.files.filter((f) => f !== file) } : x)).filter((x) => x.files.length > 1) } : s));
      onDeleted(file.connection);
    }, onError).finally(() => setBusy(false));
  };
  const keyOf = (f: { connection: string; path: string }) => `${f.connection}\u0000${f.path}`;
  const groups = scan && scan !== "busy" ? scan.groups : [];
  // One copy of every group: all but the first that may be deleted.
  const extras = () => setTicked(new Set(groups.flatMap((g) => g.files.slice(1).filter((f) => canDelete(f.connection)).map(keyOf))));
  // A copy of each group always stays.
  const toggle = (g: Copies, k: string) => setTicked((x) => {
    const n = new Set(x);
    if (n.has(k)) n.delete(k);
    else if (g.files.filter((f) => !n.has(keyOf(f))).length > 1) n.add(k);
    return n;
  });
  const removeTicked = async () => {
    if (!window.confirm(t("Delete {n} extra copies? One copy of each file stays. OneDrive, Google Drive, Dropbox and Box keep deleted files in their trash for a while; other storage deletes for good.", { n: ticked.size }))) return;
    setBusy(true);
    let failed: unknown;
    const clouds = new Set<string>();
    const gone = new Set<string>();
    for (const g of groups) {
      const keep = g.files.find((f) => !ticked.has(keyOf(f)));
      for (const f of g.files) {
        if (!keep || !ticked.has(keyOf(f))) continue;
        try { await api.deleteDuplicate(keep, f); gone.add(keyOf(f)); clouds.add(f.connection); } catch (e) { failed = e; }
      }
    }
    setScan((s) => (s && s !== "busy" ? { ...s, groups: s.groups.map((x) => ({ ...x, files: x.files.filter((f) => !gone.has(keyOf(f))) })).filter((x) => x.files.length > 1) } : s));
    setTicked(new Set());
    clouds.forEach(onDeleted);
    if (failed) onError(failed);
    setBusy(false);
  };
  if (scan === null || scan === "busy") {
    return (
      <section className="search dupes">
        <button type="button" className="secondary" onClick={run} disabled={scan === "busy"}>{scan === "busy" ? t("Looking through your clouds… this can take a few minutes.") : t("Find duplicate files")}</button>
      </section>
    );
  }
  return (
    <section className="search found">
      <p role="status">{scan.groups.length === 0 ? t("No duplicate files found.") : t("{n} files have copies. Deleting is one file at a time, and we ask first.", { n: scan.groups.length })} <button type="button" className="link" onClick={() => setScan(null)}>{t("Close")}</button></p>
      {scan.groups.length > 0 && (
        <p className="search-in">
          <button type="button" className="secondary" disabled={busy} onClick={extras}>{t("Select the extra copies")}</button>
          {ticked.size > 0 && <button type="button" className="secondary" disabled={busy} onClick={() => setTicked(new Set())}>{t("Clear")}</button>}
          {ticked.size > 0 && <button type="button" disabled={busy} onClick={removeTicked}>{t("Delete {n} selected", { n: ticked.size })}</button>}
        </p>
      )}
      <ul>
        {scan.groups.flatMap((g) => g.files.map((f, i) => (
          <li key={f.connection + "\u0000" + f.path + "\u0000" + i} className={i === 0 ? "first" : undefined}>
            {canDelete(f.connection) && <input type="checkbox" aria-label={f.path} checked={ticked.has(keyOf(f))} disabled={busy} onChange={() => toggle(g, keyOf(f))} />}
            <span className="tile"><BrandLogo id={brandOf(f.connection)} size={22} /></span>
            <span className="found-name"><strong>{f.name}</strong><span className="muted">{folderOf(f.connection, f.path)} · {formatBytes(g.size)}{!g.sure && " · " + t("same name and size; checked before deleting")}</span></span>
            {canDelete(f.connection) && <span className="found-go"><button type="button" className="secondary" disabled={busy} onClick={() => remove(g, i)}>{t("Delete")}</button></span>}
          </li>
        )))}
      </ul>
      {scan.more.length > 0 && <p className="muted">{t("Not everything in {clouds} was looked at.", { clouds: scan.more.join(", ") })}</p>}
      {scan.failed.length > 0 && <p className="error">{t("Could not search in {clouds}.", { clouds: scan.failed.join(", ") })}</p>}
    </section>
  );
}
