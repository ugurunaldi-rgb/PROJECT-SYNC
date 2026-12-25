import * as SecureStore from "expo-secure-store";
import { useEffect, useState } from "react";
import tr from "./tr";

// The English text is the key. The phone's language until the person picks one.
export type Lang = "en" | "tr";
const phone = (): Lang => { try { return Intl.DateTimeFormat().resolvedOptions().locale.startsWith("tr") ? "tr" : "en"; } catch { return "en"; } };
const saved = SecureStore.getItem("lang");
let lang: Lang = saved === "tr" || saved === "en" ? saved : phone();
const listeners = new Set<(l: Lang) => void>();

export const tx = (key: string, args: unknown[] = []) =>
  ((lang === "tr" ? tr[key] : undefined) ?? key).replace(/\{(\d)\}/g, (_, i) => String(args[+i] ?? ""));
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
export const locale = () => (lang === "tr" ? "tr-TR" : "en-GB");
