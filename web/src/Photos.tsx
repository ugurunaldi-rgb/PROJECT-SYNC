import { useState, type FormEvent } from "react";
import { api, type PhotoScan } from "./api";
import { BrandLogo } from "./brands";
import { formatBytes } from "./Usage";
import { t } from "./i18n";

// Photos copies the photos and videos of the other clouds into one folder.
// Nothing is moved or deleted.
export function Photos({ clouds, brandOf, onCopy, onError }: {
  clouds: string[]; brandOf: (conn: string) => string; // clouds that may be written to
  onCopy: (from: string, paths: string[], to: { conn: string; path: string }) => void; onError: (e: unknown) => void;
}) {
  const [open, setOpen] = useState(false);
  const [to, setTo] = useState("");
  const [folder, setFolder] = useState(() => t("Photos"));
  const [scan, setScan] = useState<(PhotoScan & { to: string; folder: string }) | "busy" | null>(null);
  const target = to || clouds[0];
  if (!clouds.length) return null;
  if (!open) {
    return <section className="search dupes"><button type="button" className="secondary" onClick={() => setOpen(true)}>{t("Gather my photos")}</button></section>;
  }
  const look = (e: FormEvent) => {
    e.preventDefault();
    const f = folder.trim().replace(/^\/+|\/+$/g, "");
    setScan("busy");
    api.photos(target, f).then((r) => setScan({ ...r, to: target, folder: f }), (err) => { setScan(null); onError(err); });
  };
  return (
    <section className="search found">
      <p>{t("Photos and videos from your other clouds are copied into one folder. The originals stay where they are.")} <button type="button" className="link" onClick={() => { setOpen(false); setScan(null); }}>{t("Close")}</button></p>
      <form onSubmit={look}>
        <select value={target} onChange={(e) => { setTo(e.target.value); setScan(null); }} aria-label={t("To here")}>{clouds.map((c) => <option key={c}>{c}</option>)}</select>
        <input value={folder} onChange={(e) => { setFolder(e.target.value); setScan(null); }} required aria-label={t("Folder")} placeholder={t("Folder")} />
        <button type="submit" disabled={scan === "busy"}>{scan === "busy" ? t("Searching…") : t("Look")}</button>
      </form>
      {scan && scan !== "busy" && (
        <>
          <p role="status">{scan.sources.length === 0 ? t("No new photos to copy.") : t("Choose what to copy.")}{scan.already > 0 && " " + t("{n} are already there or repeated, so they are skipped.", { n: scan.already })}</p>
          <ul>
            {scan.sources.map((s) => (
              <li key={s.connection}>
                <span className="tile"><BrandLogo id={brandOf(s.connection)} size={22} /></span>
                <span className="found-name"><strong>{s.connection}</strong><span className="muted">{t("{n} photos and videos", { n: s.files })} · {formatBytes(s.bytes)}{s.files > s.paths.length && " · " + t("{n} at a time; look again for the rest", { n: s.paths.length })}</span></span>
                <span className="found-go"><button type="button" className="secondary" onClick={() => {
                  onCopy(s.connection, s.paths, { conn: scan.to, path: scan.folder });
                  setScan({ ...scan, sources: scan.sources.filter((x) => x !== s) });
                }}>{t("Copy")}</button></span>
              </li>
            ))}
          </ul>
          {scan.more.length > 0 && <p className="muted">{t("Not everything in {clouds} was looked at.", { clouds: scan.more.join(", ") })}</p>}
          {scan.failed.length > 0 && <p className="error">{t("Could not search in {clouds}.", { clouds: scan.failed.join(", ") })}</p>}
        </>
      )}
    </section>
  );
}
