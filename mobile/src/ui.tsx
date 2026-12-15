import type { ReactNode } from "react";
import { ActivityIndicator, Pressable, StyleSheet, Text, TextInput, View, type TextInputProps, type ViewStyle } from "react-native";

// Brand: indigo to cyan, as on the website.
export const colors = {
  brand: "#4f46e5", brand2: "#06b6d4", ink: "#0f172a", muted: "#64748b", line: "#e2e8f0", bg: "#f6f8fa", card: "#ffffff",
  ok: "#1a7f37", okBg: "#dafbe1", err: "#cf222e", errBg: "#ffebe9", warn: "#9a6700", warnBg: "#fff8c5", info: "#0969da", infoBg: "#ddf4ff",
};

export function Card({ children, style }: { children: ReactNode; style?: ViewStyle }) {
  return <View style={[s.card, style]}>{children}</View>;
}

export function H1({ children }: { children: ReactNode }) { return <Text style={s.h1}>{children}</Text>; }
export function H2({ children }: { children: ReactNode }) { return <Text style={s.h2}>{children}</Text>; }
export function Muted({ children, style }: { children: ReactNode; style?: object }) { return <Text style={[s.muted, style]}>{children}</Text>; }

type Kind = "primary" | "secondary" | "danger";
export function Button({ title, onPress, kind = "primary", disabled, busy, small }: {
  title: string; onPress: () => void; kind?: Kind; disabled?: boolean; busy?: boolean; small?: boolean;
}) {
  return (
    <Pressable accessibilityRole="button" onPress={onPress} disabled={disabled || busy}
      style={({ pressed }) => [s.btn, small && s.btnSmall, s[kind], (disabled || busy) && s.disabled, pressed && s.pressed]}>
      {busy ? <ActivityIndicator color={kind === "primary" ? "#fff" : colors.brand} />
        : <Text style={[s.btnText, small && s.btnTextSmall, kind !== "primary" && { color: kind === "danger" ? colors.err : colors.ink }]}>{title}</Text>}
    </Pressable>
  );
}

export function Field({ label, ...props }: TextInputProps & { label: string }) {
  return (
    <View style={{ gap: 6 }}>
      <Text style={s.label}>{label}</Text>
      <TextInput placeholderTextColor="#94a3b8" style={s.input} {...props} />
    </View>
  );
}

const badgeColors: Record<string, [string, string]> = {
  ok: [colors.okBg, colors.ok], error: [colors.errBg, colors.err], running: [colors.infoBg, colors.info], queued: [colors.warnBg, colors.warn],
  warn: [colors.warnBg, colors.warn], none: ["#eaeef2", colors.muted],
};
export function Badge({ text, tone = "none" }: { text: string; tone?: keyof typeof badgeColors }) {
  const [bg, fg] = badgeColors[tone];
  return <Text style={[s.badge, { backgroundColor: bg, color: fg }]}>{text}</Text>;
}

export function ErrorText({ text }: { text: string }) {
  return text ? <Text style={s.error}>{text}</Text> : null;
}

export function Notice({ text }: { text: string }) {
  return text ? <Text style={s.notice}>{text}</Text> : null;
}

export function Progress({ pct, tone = "info" }: { pct: number; tone?: "info" | "ok" | "err" | "warn" }) {
  const c = { info: colors.info, ok: colors.ok, err: colors.err, warn: colors.warn }[tone];
  return <View style={s.track}><View style={[s.fill, { width: `${Math.max(2, Math.min(100, pct))}%`, backgroundColor: c }]} /></View>;
}

export const s = StyleSheet.create({
  card: { backgroundColor: colors.card, borderRadius: 16, borderWidth: 1, borderColor: colors.line, padding: 16, gap: 12 },
  h1: { fontSize: 24, fontWeight: "800", color: colors.ink },
  h2: { fontSize: 17, fontWeight: "700", color: colors.ink },
  muted: { color: colors.muted, fontSize: 14, lineHeight: 20 },
  label: { fontSize: 13, color: colors.muted, fontWeight: "600" },
  input: { borderWidth: 1, borderColor: "#d0d7de", borderRadius: 12, paddingHorizontal: 14, paddingVertical: 12, fontSize: 16, color: colors.ink, backgroundColor: "#fff" },
  btn: { borderRadius: 12, paddingVertical: 13, paddingHorizontal: 18, alignItems: "center", justifyContent: "center", borderWidth: 1, borderColor: "transparent", minHeight: 48 },
  btnSmall: { paddingVertical: 8, paddingHorizontal: 12, minHeight: 38, borderRadius: 10 },
  primary: { backgroundColor: colors.brand },
  secondary: { backgroundColor: "#fff", borderColor: "#d0d7de" },
  danger: { backgroundColor: "#fff", borderColor: "#d0d7de" },
  disabled: { opacity: 0.5 },
  pressed: { opacity: 0.8 },
  btnText: { color: "#fff", fontWeight: "700", fontSize: 16 },
  btnTextSmall: { fontSize: 14 },
  badge: { alignSelf: "flex-start", paddingHorizontal: 10, paddingVertical: 2, borderRadius: 10, fontSize: 12, fontWeight: "600", overflow: "hidden" },
  error: { color: colors.err, fontSize: 14 },
  notice: { color: colors.info, backgroundColor: colors.infoBg, borderRadius: 10, padding: 10, fontSize: 14, overflow: "hidden" },
  track: { height: 8, backgroundColor: "#eaeef2", borderRadius: 4, overflow: "hidden" },
  fill: { height: "100%", borderRadius: 4 },
  row: { flexDirection: "row", alignItems: "center", gap: 10 },
});
