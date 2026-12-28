import * as SecureStore from "expo-secure-store";
import { useEffect, useState } from "react";
import { Pressable, Text, View } from "react-native";
import { locale, tx } from "./i18n";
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

// The order of the list: what there is to choose from and what is chosen.
export interface Sorting { orders: [string, string][]; by: string; back: boolean; pick: (by: string) => void }

// One small button that says what is chosen; under it the order, then the look.
export function ViewMenu({ look, sort }: { look: Look; sort?: Sorting }) {
  const [open, setOpen] = useState(false);
  const word = (en: string) => tx(en);
  const shown = word(looks.find(([v]) => v === look)?.[1] ?? "List");
  const by = sort?.orders.find(([v]) => v === sort.by)?.[1];
  const label = sort && by ? `${word(by)}${sort.back ? " ↑" : ""}, ${shown.toLocaleLowerCase(locale())}` : shown;
  const choice = (key: string, name: string, on: boolean, press: () => void) => (
    <Pressable key={key} accessibilityRole="radio" accessibilityState={{ checked: on }} hitSlop={8} onPress={press}>
      <Text style={{ fontSize: 14, color: on ? colors.ink : colors.muted, fontWeight: on ? "700" : "400" }}>{name}</Text>
    </Pressable>
  );
  return (
    <View style={{ gap: 12, alignItems: "flex-start" }}>
      <Pressable accessibilityRole="button" accessibilityLabel={tx("View: {0}", [label])} accessibilityState={{ expanded: open }} hitSlop={8} onPress={() => setOpen(!open)}
        style={{ flexDirection: "row", gap: 8, borderWidth: 1, borderColor: colors.muted, borderRadius: 16, paddingHorizontal: 12, paddingVertical: 5 }}>
        <Text style={{ fontSize: 13, color: colors.ink }}>{label}</Text>
        <Text style={{ fontSize: 13, color: colors.muted }}>{open ? "▴" : "▾"}</Text>
      </Pressable>
      {open && sort && <View style={{ flexDirection: "row", gap: 18, flexWrap: "wrap" }}>{sort.orders.map(([v, en]) => choice(v, word(en) + (sort.by === v ? (sort.back ? " ↑" : " ↓") : ""), sort.by === v, () => sort.pick(v)))}</View>}
      {open && <View style={{ flexDirection: "row", gap: 18, flexWrap: "wrap" }}>{looks.map(([v, en]) => choice(v, word(en), look === v, () => { kept = v; listeners.forEach((f) => f(v)); SecureStore.setItemAsync("look", v).catch(() => undefined); }))}</View>}
    </View>
  );
}
