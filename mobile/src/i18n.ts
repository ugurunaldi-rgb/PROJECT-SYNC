import * as SecureStore from "expo-secure-store";
import { useEffect, useState } from "react";
import tr from "./tr";
import de from "./de";
import es from "./es";
import it from "./it";

// The English text is the key. The phone's language until the person picks one.
export type Lang = "en" | "tr" | "es" | "it" | "de";
export const languages: [Lang, string][] = [["en", "English"], ["tr", "Türkçe"], ["es", "Español"], ["it", "Italiano"], ["de", "Deutsch"]];
const dicts: Partial<Record<Lang, Record<string, string>>> = { tr, es, it, de };
const locales: Record<Lang, string> = { en: "en-GB", tr: "tr-TR", es: "es-ES", it: "it-IT", de: "de-DE" };
const known = (v: string | null | undefined) => languages.find(([l]) => l === v)?.[0];
const phone = (): Lang => { try { return known(Intl.DateTimeFormat().resolvedOptions().locale.slice(0, 2)) ?? "en"; } catch { return "en"; } };
const saved = SecureStore.getItem("lang");
let lang: Lang = known(saved) ?? phone();
const listeners = new Set<(l: Lang) => void>();

export const tx = (key: string, args: unknown[] = []) =>
  (dicts[lang]?.[key] ?? key).replace(/\{(\d)\}/g, (_, i) => String(args[+i] ?? ""));
export function setLang(l: Lang) {
  lang = l;
  SecureStore.setItem("lang", l);
  listeners.forEach((f) => f(l));
}
export function useLang() {
  const [l, set] = useState(lang);
  useEffect(() => { listeners.add(set); return () => { listeners.delete(set); }; }, []);
  return l;
}
export const appLang = () => lang;
export const locale = () => locales[lang];
