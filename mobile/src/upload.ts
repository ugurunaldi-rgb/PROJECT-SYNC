import { tx } from "./i18n";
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

// A connection that drops for a moment should not stop the sending: two more
// tries, a little apart. An answer from the server is not retried here.
export async function steadily<T>(send: () => Promise<T>): Promise<T> {
  for (let i = 1; ; i++) {
    try { return await send(); }
    catch (e) { if (i === 3) throw e; await new Promise((r) => setTimeout(r, i * 5000)); }
  }
}

export function uploadError(r: { status: number; body: string }) {
  try { return (JSON.parse(r.body) as { error?: string }).error ?? tx("Upload failed (HTTP {0})", [r.status]); } catch { return tx("Upload failed (HTTP {0})", [r.status]); }
}
