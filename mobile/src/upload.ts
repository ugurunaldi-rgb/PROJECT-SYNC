import { tx } from "./i18n";
import { getServer } from "./api";
import * as DocumentPicker from "expo-document-picker";
import * as ImagePicker from "expo-image-picker";
import { Alert } from "react-native";

export interface Picked { uri: string; name: string; size: number }

// "Photos and videos" opens the phone's own photo picker: thumbnails, one or
// many, and no access to anything that was not picked. Other files come from
// the file picker.
export function pickFiles(): Promise<Picked[]> {
  const photos = async () => {
    const r = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ["images", "videos"], allowsMultipleSelection: true, quality: 1 });
    return r.canceled ? [] : r.assets.map((a, i) => ({ uri: a.uri, name: a.fileName ?? a.uri.split("/").pop() ?? `photo-${i + 1}`, size: a.fileSize ?? 0 }));
  };
  const files = async () => {
    const r = await DocumentPicker.getDocumentAsync({ multiple: true, copyToCacheDirectory: true });
    return r.canceled ? [] : r.assets.map((a) => ({ uri: a.uri, name: a.name, size: a.size ?? 0 }));
  };
  return new Promise((resolve, reject) => Alert.alert(tx("Upload from this phone"), tx("What do you want to send?"), [
    { text: tx("Cancel"), style: "cancel", onPress: () => resolve([]) },
    { text: tx("Files"), onPress: () => files().then(resolve, reject) },
    { text: tx("Photos and videos"), onPress: () => photos().then(resolve, reject) },
  ], { cancelable: true, onDismiss: () => resolve([]) }));
}

// A connection that drops for a moment should not stop the sending, nor a cloud
// that fails for a moment (the server answers 502): two more tries, a little
// apart. Other answers from the server are not retried here.
export async function steadily<T>(send: () => Promise<T>): Promise<T> {
  for (let i = 1; ; i++) {
    try {
      const r = await send();
      if (i === 3 || !(((r as { status?: number } | null | undefined)?.status ?? 0) >= 502)) return r;
    } catch (e) { if (i === 3) throw e; }
    await new Promise((r) => setTimeout(r, i * 5000));
  }
}

export function uploadError(r: { status: number; body: string }) {
  try { return (JSON.parse(r.body) as { error?: string }).error ?? tx("Upload failed (HTTP {0})", [r.status]); } catch { return tx("Upload failed (HTTP {0})", [r.status]); }
}

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));

// 36: looks every ten seconds, for five minutes, whether the server answers again.
async function serverBack() {
  for (let i = 0; i < 30; i++) {
    await wait(10000);
    try { if ((await fetch(`${getServer()}/healthz`)).ok) return true; } catch { /* still away */ }
  }
  return false;
}

// 35: three files at a time, one bar for all of them. 36: a file the connection
// dropped is sent again when the server is back; what still fails is handed back.
export async function sendMany<T>(items: T[], size: (t: T) => number,
  one: (t: T, progress: (bytes: number) => void) => Promise<{ status: number; body: string }>,
  onProgress: (pct: number, done: number) => void, lanes = 3, name?: (t: T) => string) {
  // two files of one name would be written over each other if sent together
  if (name && new Set(items.map((t) => name(t).toLowerCase())).size < items.length) lanes = 1;
  const total = items.reduce((n, t) => n + size(t), 0);
  const sent = items.map(() => 0);
  let done = 0;
  const say = () => onProgress(total ? (sent.reduce((a, b) => a + b, 0) / total) * 100 : (done / items.length) * 100, done);
  const round = async (which: number[]) => {
    const failed: { i: number; error: Error; dropped: boolean }[] = [];
    let next = 0;
    await Promise.all(Array.from({ length: lanes }, async () => {
      while (next < which.length) {
        const i = which[next++]!;
        let dropped = true;
        try {
          const r = await steadily(() => one(items[i]!, (b) => { sent[i] = b; say(); }));
          dropped = false;
          if (r.status >= 300) throw new Error(uploadError(r));
          sent[i] = size(items[i]!);
          done++;
        } catch (e) { sent[i] = 0; failed.push({ i, error: e as Error, dropped }); }
        say();
      }
    }));
    return failed;
  };
  let failed = await round(items.map((_, i) => i));
  if (failed.some((f) => f.dropped) && (await serverBack())) failed = await round(failed.map((f) => f.i));
  return { done, failed: failed.map((f) => ({ item: items[f.i]!, error: f.error })) };
}
