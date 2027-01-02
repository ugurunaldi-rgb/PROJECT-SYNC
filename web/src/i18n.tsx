import type { ReactNode } from "react";
import de from "./de";
import es from "./es";
import it from "./it";
import tr from "./tr";
import { isLang, saveLang, type Lang } from "./landingText";

// Language of the app (sign-in, customer app, admin panel). The English text is
// the key; tr.ts, es.ts, it.ts and de.ts hold the others. A key missing in one
// of them fails the type check.
export type Key = keyof typeof tr;
type Vars = Record<string, string | number>;

const KEY = "ps-lang"; // shared with the public pages' EN/TR switch

// English unless the visitor picked another language.
export function appLang(): Lang {
  let saved: string | null = null;
  try { saved = localStorage.getItem(KEY); } catch { /* storage blocked: English */ }
  return isLang(saved) ? saved : "en";
}

const locales: Record<Lang, string> = { en: "en-US", tr: "tr-TR", es: "es-ES", it: "it-IT", de: "de-DE" };
export const locale = () => locales[appLang()];

const dicts: Partial<Record<Lang, Record<string, string>>> = { tr, es, it, de };
const text = (key: string) => dicts[appLang()]?.[key] ?? key;

// t returns the text in the app's language; {name} is replaced by vars.name.
export function t(key: Key, vars?: Vars): string {
  return text(key).replace(/\{(\w+)\}/g, (m, k: string) => (vars && k in vars ? String(vars[k]) : m));
}

// tServer translates a text that came from the server (unknown ones stay as they are).
const cloudSays: Record<string, Key> = {
  "there is not enough space in this cloud": "There is not enough space in this cloud.",
  "the cloud no longer has this file or folder": "The cloud no longer has this file or folder. Refresh the list.",
  "the cloud refused access; connect it again": "The cloud refused access. Connect this cloud again.",
  "the cloud did not answer": "The cloud did not answer. Try again in a moment.",
  "the cloud could not do this": "The cloud could not do this. Try again.",
};
export const tServer = (s: string) => {
  const month = /^(?:(.*): )?.*Yandex monthly upload limit is used up/.exec(s);
  if (month) return (month[1] ? month[1] + ": " : "") + t("Yandex Disk's monthly upload limit is used up. You can still view and download there. Uploading opens again 30 days after the first upload of the period.");
  const big = /^(?:(.*): )?larger than this cloud accepts for one file \((.+)\)/.exec(s);
  if (big) return (big[1] ? big[1] + ": " : "") + t("Larger than this cloud accepts for one file ({limit}).", { limit: big[2] });
  const limit = /^(?:(.*): )?monthly limit reached: .*free ([\d.]+) GB per month \(([\d.]+) GB used\)/.exec(s);
  if (limit) return (limit[1] ? limit[1] + ": " : "") + t("This would pass the free {limit} GB per month ({used} GB used). It continues on the first of next month.", { limit: limit[2], used: limit[3] });
  const busy = /^too many transfers at once: (\d+)/.exec(s);
  if (busy) return t("{n} transfers are already running. Start this one when one of them ends.", { n: busy[1] });
  // what the server says in place of a cloud's own answer
  const cloud = /^(?:(.*): )?(there is not enough space in this cloud|the cloud (?:no longer has this file or folder|refused access; connect it again|did not answer|could not do this))$/.exec(s);
  if (cloud) return (cloud[1] && !cloud[1].startsWith("deleted ") ? cloud[1] + ": " : "") + t(cloudSays[cloud[2]]);
  return text(s);
};

// rich is t for text with **bold** parts and React elements in {name} places.
export function rich(key: Key, vars: Record<string, ReactNode> = {}): ReactNode {
  return text(key).split(/(\*\*.+?\*\*|\{\w+\})/).map((part, i) => {
    if (part.startsWith("**")) return <strong key={i}>{part.slice(2, -2).replace(/^\{(\w+)\}$/, (_, k: string) => String(vars[k]))}</strong>;
    const v = /^\{(\w+)\}$/.exec(part);
    return v && v[1] in vars ? <span key={i}>{vars[v[1]]}</span> : part;
  });
}

// switchAppLang stores the choice and reloads, so every text and date follows it.
export function switchAppLang(l: Lang) {
  saveLang(l);
  window.location.reload();
}
