import { Mark, ServiceMark } from "./CloudLogo";
import type { Connection } from "./api";
import { serviceOf, services } from "./services";

// The clouds a visitor can pick on the home page. The first ones show their
// logo at once, the rest open with "all clouds".
export interface Brand { id: string; name: string; signIn?: "microsoft" | "google" | "google_photos" | "dropbox" }

export const brands: Brand[] = [
  { id: "onedrive_oauth", name: "OneDrive", signIn: "microsoft" },
  { id: "gdrive_oauth", name: "Google Drive", signIn: "google" },
  { id: "dropbox_oauth", name: "Dropbox", signIn: "dropbox" },
  { id: "gphotos_oauth", name: "Google Photos", signIn: "google_photos" }, // a source only
  ...["aws", "azure"].map((id) => services.find((s) => s.id === id)!),
  ...services.filter((s) => s.id !== "aws" && s.id !== "azure"),
].map(({ id, name, ...x }) => ({ id, name, signIn: "signIn" in x ? x.signIn as Brand["signIn"] : undefined }));
export const shownFirst = 5;

export const brandById = (id: string) => brands.find((b) => b.id === id);
export const brandIdOf = (c: Connection) => serviceOf(c)?.id ?? c.kind;

// BrandLogo draws a cloud's mark, by brand id or by connection kind.
export function BrandLogo({ id, size = 28 }: { id: string; size?: number }) {
  const s = services.find((x) => x.id === id);
  return <svg className="logo-mark" width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">{s ? <ServiceMark service={s} /> : <Mark kind={id} />}</svg>;
}

// The two clouds picked on the home page, remembered through sign-up.
export interface Picked { from: string; to: string }
const KEY = "ps-route";
export const savePicked = (p: Picked) => { try { sessionStorage.setItem(KEY, JSON.stringify(p)); } catch { /* storage blocked: the app starts without a suggestion */ } };
export function readPicked(): Picked | null {
  try {
    const p = JSON.parse(sessionStorage.getItem(KEY) ?? "null") as Picked | null;
    return p && brandById(p.from) && brandById(p.to) ? p : null;
  } catch { return null; }
}
