import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { Linking, Modal, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import * as SecureStore from "expo-secure-store";
import * as WebBrowser from "expo-web-browser";
import { api, getServer, type Connection, type Me } from "./api";
import { tx } from "./i18n";
import { signUpPage } from "./signUp";
import { Button, colors, H1, H2, Muted } from "./ui";

// Small things the file, cloud and sync screens share; the website has the same
// in web/src/extras.tsx.

// The cloud's own website, where there is one address for every account.
export function cloudSite(c: Pick<Connection, "kind" | "meta">): string {
  const known: Record<string, string> = {
    gdrive_oauth: "https://drive.google.com/drive/my-drive",
    onedrive_oauth: "https://onedrive.live.com/",
    dropbox_oauth: "https://www.dropbox.com/home",
    box_oauth: "https://app.box.com/folder/0",
    gphotos_oauth: "https://photos.google.com/",
  };
  const service = c.meta?.service;
  if (service === "aws") return "https://s3.console.aws.amazon.com/s3/home";
  if (service === "azure") return "https://portal.azure.com/";
  if (service === "gcs") return "https://console.cloud.google.com/storage/browser";
  if ((service === "nextcloud" || service === "owncloud") && c.meta.url) return /^https?:\/\/[^/]+/.exec(c.meta.url)?.[0] ?? "";
  return known[c.kind] ?? "";
}

export function SiteLink({ conn }: { conn?: Pick<Connection, "kind" | "meta"> }) {
  const url = conn ? cloudSite(conn) : "";
  if (!url) return null;
  return <Pressable accessibilityRole="link" hitSlop={8} onPress={() => Linking.openURL(url).catch(() => undefined)}><Text style={st.link}>{tx("Open website")} ↗</Text></Pressable>;
}

// The order of the clouds is each person's own, kept on this phone. All lists
// of clouds follow it, so a change is told to all of them.
let order: string[] = (() => { try { return JSON.parse(SecureStore.getItem("cloudOrder") ?? "[]"); } catch { return []; } })();
const watching = new Set<(o: string[]) => void>();
export function inOrder<T extends { name: string }>(list: T[], by: string[] = order): T[] {
  const at = (n: string) => { const i = by.indexOf(n); return i < 0 ? by.length : i; };
  return [...list].sort((a, b) => at(a.name) - at(b.name));
}
export function useCloudOrder() {
  const [now, set] = useState(order);
  useEffect(() => { watching.add(set); return () => { watching.delete(set); }; }, []);
  // move puts name one step left (-1) or right (+1) among the names shown.
  const move = (names: string[], name: string, by: -1 | 1) => {
    const i = names.indexOf(name), j = i + by;
    if (i < 0 || j < 0 || j >= names.length) return;
    const next = [...names];
    [next[i], next[j]] = [next[j]!, next[i]!];
    order = next;
    SecureStore.setItem("cloudOrder", JSON.stringify(next));
    watching.forEach((f) => f(next));
  };
  return { order: now, move };
}

// ---- cloud storage and folder sizes ----

// What the used room is made of, as far as the cloud tells, and what is left.
const madeOf = (r: { used?: number; total?: number; files?: number; trash?: number; other?: number }, fmt: (n: number) => string) => {
  const made = [
    r.files ? tx("Files {0}", [fmt(r.files)]) : "",
    r.trash ? tx("Recycle bin {0}", [fmt(r.trash)]) : "",
    r.other ? tx("Gmail and Photos {0}", [fmt(r.other)]) : "",
    r.total ? tx("{0} free", [fmt(Math.max(0, r.total - (r.used ?? 0)))]) : "",
  ].filter(Boolean).join(" · ");
  return made ? "\n" + made : "";
};

export function fmtSpace(used: number, total: number, fmt: (n: number) => string) {
  return total > 0 ? tx("{0} used of {1}", [fmt(used), fmt(total)]) : tx("{0} used", [fmt(used)]);
}
export function useSpaces(names: string[], fmt: (n: number) => string) {
  const [spaces, setSpaces] = useState<Record<string, { text: string; used: number; total: number }>>({});
  const key = names.join("\n");
  const load = useCallback((name: string) => api.space(name).then((r) => {
    if (r.known) setSpaces((x) => ({ ...x, [name]: { used: r.used ?? 0, total: r.total ?? 0, text: fmtSpace(r.used ?? 0, r.total ?? 0, fmt) + madeOf(r, fmt) } }));
  }, () => undefined), []);
  useEffect(() => { for (const n of key ? key.split("\n") : []) load(n); }, [key, load]);
  return { spaces, reload: load };
}

// Folder sizes the cloud does not report are measured, two at a time, and only
// for the folders on screen.
export function useSizes(conn: string, folders: string[]) {
  const [epoch, redraw] = useState(0);
  const sizes = useRef(new Map<string, { bytes: number; partial?: boolean } | "busy" | "error">());
  const running = useRef(0);
  const bulked = useRef(new Set<string>()); // Drive folders whose folders were all asked at once
  const want = useRef<string[]>([]);
  want.current = folders.map((p) => conn + "\n" + p);
  const alive = useRef(true);
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);
  // One queue for the life of the screen: a folder or cloud change only changes what it wants.
  const pump = useCallback(() => {
    while (alive.current && running.current < 2) {
      const k = want.current.find((x) => !sizes.current.has(x));
      if (!k) return;
      const [c, p] = k.split("\n");
      const dirOf = (x: string) => (x.includes("/") ? x.slice(0, x.lastIndexOf("/")) : x.slice(0, x.indexOf("\n") + 1));
      const dir = dirOf(k);
      running.current++;
      if (!bulked.current.has(dir)) { // one request, where the cloud can
        bulked.current.add(dir);
        const keys = want.current.filter((x) => !sizes.current.has(x) && dirOf(x) === dir);
        keys.forEach((x) => sizes.current.set(x, "busy"));
        const done = (all: Record<string, number>) => {
          for (const x of keys) {
            const n = all[x.split("\n")[1]!];
            if (n === undefined) sizes.current.delete(x); else sizes.current.set(x, { bytes: n });
          }
          running.current--;
          redraw((v) => v + 1);
          pump();
        };
        api.sizes(c!, dir.split("\n")[1]!).then((r) => done(r.sizes ?? {}), () => done({}));
        continue;
      }
      sizes.current.set(k, "busy");
      api.size(c!, p!).then((r) => sizes.current.set(k, r), () => sizes.current.set(k, "error")).finally(() => {
        running.current--;
        redraw((n) => n + 1);
        pump();
      });
    }
  }, []);
  useEffect(pump, [want.current.join("|"), epoch]);
  const text = (path: string, fmt: (n: number) => string) => {
    const s = sizes.current.get(conn + "\n" + path);
    return s === undefined || s === "busy" ? "…" : s === "error" ? "?" : (s.partial ? "≥ " : "") + fmt(s.bytes);
  };
  // forget: after a change, the sizes of this cloud are asked again
  const forget = () => {
    for (const k of [...sizes.current.keys()]) if (k.startsWith(conn + "\n") && sizes.current.get(k) !== "busy") sizes.current.delete(k);
    for (const k of [...bulked.current]) if (k.startsWith(conn + "\n")) bulked.current.delete(k);
    redraw((n) => n + 1);
  };
  const bytes = (path: string) => {
    const s = sizes.current.get(conn + "\n" + path);
    return typeof s === "object" ? s.bytes : 0;
  };
  return { text, forget, bytes };
}

// ---- terms ----

export const TERMS_VERSION = "2026-12-draft";
const terms = [
  "FlingSync is a transfer platform. It moves files between your clouds and does not keep their contents.",
  "It keeps records such as file and folder names, paths, sizes and times, and the sign-in keys of your clouds in encrypted form.",
  "I am responsible for what I copy, move, share or delete, and for having the right to do so. Moving and deleting change the files in my cloud.",
  "Deleted files and folders go to the cloud's recycle bin where FlingSync can use it, and how long they stay there is decided by that cloud. Elsewhere FlingSync says first that they are deleted for good.",
  "Liability for intent and gross negligence, and rights the law does not allow to be waived, are not affected.",
  "Draft text.",
];
export const termsText = () => terms.map((k) => tx(k)).join("\n\n");

// The text must be scrolled to its end before it can be accepted.
export function Terms({ cloud, onAccept, onCancel }: { cloud?: string; onAccept: () => Promise<unknown>; onCancel: () => void }) {
  const [read, setRead] = useState(false);
  const [ticked, setTicked] = useState(false);
  const [busy, setBusy] = useState(false);
  const size = useRef({ box: 0, text: 0 });
  const short = () => { const s = size.current; if (s.box > 0 && s.text > 0 && s.text <= s.box + 8) setRead(true); };
  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg, padding: 16, gap: 12 }}>
      <H1>{cloud ? tx("Terms of use: {0}", [cloud]) : tx("Terms of use")}</H1>
      {cloud && signUpPage(cloud) ? <Pressable accessibilityRole="link" hitSlop={8} onPress={() => Linking.openURL(signUpPage(cloud)!).catch(() => undefined)}><Text style={st.link}>{tx("No account yet? Create one on the {0} website", [cloud])} ↗</Text></Pressable> : null}
      <ScrollView style={st.box} contentContainerStyle={{ padding: 14, gap: 12 }} scrollEventThrottle={32}
        onLayout={(e) => { size.current.box = e.nativeEvent.layout.height; short(); }}
        onContentSizeChange={(_, h) => { size.current.text = h; short(); }}
        onScroll={(e) => { const { contentOffset, layoutMeasurement, contentSize } = e.nativeEvent; if (contentOffset.y + layoutMeasurement.height >= contentSize.height - 12) setRead(true); }}>
        {cloud && <Text style={[st.text, { fontWeight: "700" }]}>{tx("You are connecting {0}. FlingSync will be able to see, add, change and delete files in it, as far as you allow on the next page.", [cloud])}</Text>}
        {terms.map((k) => <Text key={k} style={st.text}>{tx(k)}</Text>)}
        {cloud && <Text style={st.text}>{tx("You can remove the connection here at any time, and take back the access in {0} itself.", [cloud])}</Text>}
        <Pressable accessibilityRole="link" onPress={() => Linking.openURL(`${getServer()}/privacy`)}><Text style={st.link}>{tx("Privacy policy")}</Text></Pressable>
      </ScrollView>
      <Pressable accessibilityRole="checkbox" accessibilityState={{ checked: ticked, disabled: !read }} disabled={!read} onPress={() => setTicked(!ticked)} style={{ flexDirection: "row", gap: 10, opacity: read ? 1 : 0.5 }}>
        <Text style={st.tick}>{ticked ? "☑" : "☐"}</Text>
        <Text style={[st.text, { flex: 1 }]}>{tx("I have read this and I accept it")}</Text>
      </Pressable>
      {!read && <Muted>{tx("Scroll to the end of the text to accept it.")}</Muted>}
      <Button title={tx("Accept and continue")} disabled={!ticked} busy={busy} onPress={() => { setBusy(true); onAccept().finally(() => setBusy(false)); }} />
      <Button kind="secondary" title={tx("Cancel")} onPress={onCancel} />
    </SafeAreaView>
  );
}

// Asked once of a new account, before anything else.
export function TermsGate({ onDone, onCancel, onError }: { onDone: (me: Me) => void; onCancel: () => void; onError: (e: unknown) => void }) {
  return <Terms onCancel={onCancel} onAccept={() => api.acceptTerms("", TERMS_VERSION).then(onDone, onError)} />;
}

// useCloudTerms asks before a cloud is connected: each cloud on its own.
export function useCloudTerms(onError: (e: unknown) => void) {
  const [ask, setAsk] = useState<{ cloud: string; go: () => void } | null>(null);
  const dialog = ask && (
    <Modal animationType="slide" onRequestClose={() => setAsk(null)}>
      <Terms cloud={ask.cloud} onCancel={() => setAsk(null)} onAccept={() => api.acceptTerms(ask.cloud, TERMS_VERSION).then(() => { setAsk(null); ask.go(); }, (e) => { setAsk(null); onError(e); })} />
    </Modal>
  );
  return { askTerms: (cloud: string, go: () => void) => setAsk({ cloud, go }), termsDialog: dialog };
}

// ---- a sheet, and one-way / two-way ----

export function Sheet({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  return (
    <Modal animationType="slide" onRequestClose={onClose}>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}>
        <ScrollView contentContainerStyle={{ padding: 16, gap: 14 }} keyboardShouldPersistTaps="handled">
          <H2>{title}</H2>
          {children}
          <Button kind="secondary" title={tx("Close")} onPress={onClose} />
        </ScrollView>
      </SafeAreaView>
    </Modal>
  );
}

export function DirectionInfo({ two }: { two: boolean }) {
  const [open, setOpen] = useState(false);
  const title = two ? tx("Two-way") : tx("One-way (backup)");
  const lines = two ? [
    "Both folders are kept the same.",
    "A file you add or change on either side is copied to the other.",
    "A file missing on one side is copied from the other side.",
    "If the same file was changed on both sides, both versions are kept.",
    "Nothing is deleted: to remove a file, delete it on both sides.",
    "Example: one work folder used from two clouds.",
  ] : [
    "Files go one way only: from the source to the destination.",
    "New and changed files in the source are copied to the destination.",
    "What you delete in the source stays at the destination.",
    "Files you add at the destination are not copied back to the source.",
    "Example: the photos of your phone folder are backed up to another cloud.",
  ];
  return (
    <>
      <Pressable accessibilityRole="button" accessibilityLabel={tx("About {0}", [title])} hitSlop={12} onPress={() => setOpen(true)} style={st.info}><Text style={st.infoMark}>i</Text></Pressable>
      {open && <Sheet title={title} onClose={() => setOpen(false)}>{lines.map((k) => <Text key={k} style={st.text}>•  {tx(k)}</Text>)}</Sheet>}
    </>
  );
}

export const st = StyleSheet.create({
  link: { color: colors.link, fontSize: 14, fontWeight: "600", textDecorationLine: "underline" },
  box: { flex: 1, borderWidth: 1, borderColor: colors.line, borderRadius: 12 },
  text: { color: colors.ink, fontSize: 15, lineHeight: 22 },
  tick: { color: colors.ink, fontSize: 20 },
  info: { width: 26, height: 26, borderRadius: 13, borderWidth: 1.5, borderColor: colors.ink, alignItems: "center", justifyContent: "center" },
  infoMark: { color: colors.ink, fontSize: 15, fontWeight: "700", fontStyle: "italic" },
});

// Google Photos shows only what the person picks on Google's own page.
export function PickPhotos({ name, onPicked, onError }: { name: string; onPicked: () => void; onError: (e: unknown) => void }) {
  const [waiting, setWaiting] = useState(false);
  const done = useRef(onPicked);
  done.current = onPicked;
  useEffect(() => {
    if (!waiting) return;
    const until = Date.now() + 10 * 60_000;
    const timer = setInterval(() => {
      api.picked(name).then((r) => {
        if (r.picked) { setWaiting(false); done.current(); }
        else if (Date.now() > until) setWaiting(false);
      }, () => undefined); // no network while the browser is in front: ask again
    }, 3000);
    return () => clearInterval(timer);
  }, [waiting, name]);
  const pick = () => api.pickStart(name).then((r) => { setWaiting(true); return WebBrowser.openBrowserAsync(r.url); }).catch(onError);
  return (
    <View style={{ gap: 6, flexBasis: "100%" }}>
      <Button small title={tx("Pick photos")} onPress={pick} />
      <Muted style={{ fontSize: 13 }}>{waiting ? tx("Waiting for your choice in Google Photos…") : tx("Only what you pick is shown. Google leaves the place a photo was taken out of the copy, and makes videos smaller.")}</Muted>
    </View>
  );
}
