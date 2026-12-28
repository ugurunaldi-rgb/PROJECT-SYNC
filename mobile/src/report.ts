import { fmtBytes, type Transfer } from "./api";
import { tx } from "./i18n";

// A length of time in words: "45 s", "3 min 20 s", "2 h 5 min".
function lasted(sec: number) {
  if (sec < 60) return tx("{0} s", [sec]);
  if (sec < 3600) return tx("{0} min {1} s", [Math.floor(sec / 60), sec % 60]);
  return tx("{0} h {1} min", [Math.floor(sec / 3600), Math.floor((sec % 3600) / 60)]);
}

// speedReport is the line under a finished transfer: what moved, how long it
// took and how fast that was on average.
export function speedReport(files: number, bytes: number, ms: number) {
  const sec = Math.max(1, Math.round(ms / 1000));
  return tx("{0} file(s), {1} in {2} · average {3}/s", [files, fmtBytes(bytes), lasted(sec), fmtBytes(Math.round(bytes / sec))]);
}

// The server's times carry more decimals than every phone can read.
const at = (s: string) => Date.parse(s.replace(/(\.\d{3})\d+/, "$1"));

// Empty while it runs, and when nothing moved.
export const transferReport = (t: Transfer) =>
  t.finished && t.files_done > 0 ? speedReport(t.files_done, t.bytes_done, at(t.finished) - at(t.started)) : "";

// The same without the count and the size, for a list that shows them already.
export function transferSpeed(t: Transfer) {
  if (!t.finished || t.files_done === 0) return "";
  const sec = Math.max(1, Math.round((at(t.finished) - at(t.started)) / 1000));
  return tx("in {0} · average {1}/s", [lasted(sec), fmtBytes(Math.round(t.bytes_done / sec))]);
}
