import type { ReactNode } from "react";
import tr from "./tr";
import { saveLang, type Lang } from "./landingText";

// Language of the app (sign-in, customer app, admin panel). The English text is
// the key; tr.ts holds the Turkish. A key missing there fails the type check.
export type Key = keyof typeof tr;
type Vars = Record<string, string | number>;

const KEY = "ps-lang"; // shared with the public pages' EN/TR switch

export function appLang(): Lang {
  let saved: string | null = null;
  try { saved = localStorage.getItem(KEY); } catch { /* storage blocked: the browser's language */ }
  if (saved === "tr" || saved === "en") return saved;
  return navigator.language?.toLowerCase().startsWith("tr") ? "tr" : "en";
}

export const locale = () => (appLang() === "tr" ? "tr-TR" : "en-US");

const text = (key: string) => (appLang() === "tr" ? (tr as Record<string, string>)[key] ?? key : key);

// t returns the text in the app's language; {name} is replaced by vars.name.
export function t(key: Key, vars?: Vars): string {
  return text(key).replace(/\{(\w+)\}/g, (m, k: string) => (vars && k in vars ? String(vars[k]) : m));
}

// tServer translates a text that came from the server (unknown ones stay as they are).
export const tServer = (s: string) => {
  const limit = /^(?:(.*): )?monthly limit reached: .*free ([\d.]+) GB per month \(([\d.]+) GB used\)/.exec(s);
  if (limit) return (limit[1] ? limit[1] + ": " : "") + t("This would pass the free {limit} GB per month ({used} GB used). It continues on the first of next month.", { limit: limit[2], used: limit[3] });
  const busy = /^too many transfers at once: (\d+)/.exec(s);
  if (busy) return t("{n} transfers are already running. Start this one when one of them ends.", { n: busy[1] });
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
