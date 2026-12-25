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
  return new Promise((resolve, reject) => Alert.alert("Upload from this phone", "What do you want to send?", [
    { text: "Cancel", style: "cancel", onPress: () => resolve([]) },
    { text: "Files", onPress: () => files().then(resolve, reject) },
    { text: "Photos and videos", onPress: () => photos().then(resolve, reject) },
  ], { cancelable: true, onDismiss: () => resolve([]) }));
}

export function uploadError(r: { status: number; body: string }) {
  try { return (JSON.parse(r.body) as { error?: string }).error ?? `Upload failed (HTTP ${r.status})`; } catch { return `Upload failed (HTTP ${r.status})`; }
}
