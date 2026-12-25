import * as SecureStore from "expo-secure-store";
import { useEffect, useState } from "react";
import { Pressable, Text, View } from "react-native";
import { tx } from "./i18n";
import { colors } from "./ui";

// 32: how files are shown, remembered for the phone and the clouds alike.
export type Look = "small" | "list" | "large" | "detail";
const looks: [Look, string][] = [["small", "Small"], ["list", "List"], ["large", "Large"], ["detail", "Details"]];
export const thumb: Record<Look, number> = { small: 24, list: 40, large: 96, detail: 40 };
let kept: Look = "list";
const listeners = new Set<(l: Look) => void>();

export function useLook() {
  const [look, set] = useState(kept);
  useEffect(() => {
    listeners.add(set);
    SecureStore.getItemAsync("look").then((v) => { if (v) { kept = v as Look; set(kept); } }, () => undefined);
    return () => { listeners.delete(set); };
  }, []);
  return look;
}

export function Looks({ look }: { look: Look }) {
  return (
    <View style={{ flexDirection: "row", gap: 14, flexWrap: "wrap" }}>
      {looks.map(([v, en]) => (
        <Pressable key={v} accessibilityRole="radio" accessibilityState={{ checked: look === v }} hitSlop={8} onPress={() => { kept = v; listeners.forEach((f) => f(v)); SecureStore.setItemAsync("look", v).catch(() => undefined); }}>
          <Text style={{ fontSize: 13, color: look === v ? colors.ink : colors.muted, fontWeight: look === v ? "700" : "400" }}>{tx(en)}</Text>
        </Pressable>
      ))}
    </View>
  );
}
