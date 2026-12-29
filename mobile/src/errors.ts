import * as SecureStore from "expo-secure-store";
import Constants from "expo-constants";

// 41, 43: the last few errors as they came, for the person to look at and to
// send with a problem report. No file contents, only the message and when.
export interface Failure { at: string; text: string }

export function errors(): Failure[] {
  try { return JSON.parse(SecureStore.getItem("errors") ?? "[]") as Failure[]; } catch { return []; }
}
export function keepError(e: unknown) {
  const text = String((e as Error)?.message ?? e).slice(0, 200);
  try { SecureStore.setItem("errors", JSON.stringify([{ at: new Date().toISOString(), text }, ...errors()].slice(0, 8))); } catch { /* a log must never fail the app */ }
}
export const errorLines = () => errors().map((f) => `${f.at.slice(0, 19)} ${f.text}`).join("\n");
export const appVersion = () => Constants.expoConfig?.version ?? "";
