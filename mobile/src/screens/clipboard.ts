import { Share } from "react-native";

// Without a clipboard module: offer the system share sheet, which has "Copy".
export function copy(text: string) {
  Share.share({ message: text }).catch(() => undefined);
}
