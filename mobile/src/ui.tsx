import { tx } from "./i18n";
import { useState, type ReactNode } from "react";
import { ActivityIndicator, Image, type ImageSourcePropType, Platform, Pressable, StyleSheet, Text, TextInput, View, type StyleProp, type TextInputProps, type TextStyle, type ViewStyle } from "react-native";

// The website's colours (web/src/style.css): night blue, yellow for the main
// step and for what is chosen, bright blue for the side files go to.
export const colors = {
  bg: "#0a1440", card: "#131f56", soft: "#1a2766", line: "#34438a", field: "#7282c8", edge: "rgba(255,255,255,.45)",
  ink: "#ffffff", muted: "#b9c3e8", link: "#a9bcff", sun: "#ffd02e", sunOff: "#847237", blue: "#1d4dff", green: "#3fdc86",
  ok: "#6fe6a6", okBg: "#11452f", err: "#ffa3aa", errBg: "#57202f", warn: "#ffd97a", warnBg: "#453a12", infoBg: "#21367f",
};
export const refreshColors = { tintColor: colors.ink, colors: [colors.bg], progressBackgroundColor: colors.sun };

export function Logo({ height = 28 }: { height?: number }) {
  return <Image source={require("../assets/logo.png")} accessibilityLabel="FlingSync" style={{ height, width: (height * 517) / 112 }} />;
}

export function Card({ children, style }: { children: ReactNode; style?: ViewStyle }) {
  return <View style={[s.card, style]}>{children}</View>;
}

export function H1({ children }: { children: ReactNode }) { return <Text accessibilityRole="header" style={s.h1}>{children}</Text>; }
export function H2({ children }: { children: ReactNode }) { return <Text accessibilityRole="header" style={s.h2}>{children}</Text>; }
export function Muted({ children, style }: { children: ReactNode; style?: StyleProp<TextStyle> }) { return <Text style={[s.muted, style]}>{children}</Text>; }

// One short promise, shown wherever files are moved (web/src/PrivacyNote.tsx).
export function PrivacyNote({ style }: { style?: StyleProp<TextStyle> }) {
  return <Muted style={[s.note, style]}>{tx("We never see the contents of your files. We only keep a record of details such as file and folder names, paths and sizes.")}</Muted>;
}

type Kind = "primary" | "secondary" | "danger";
export function Button({ title, onPress, kind = "primary", disabled, busy, busyTitle, small, lines, ellipsize, icon, style }: {
  title: string; onPress: () => void; kind?: Kind; disabled?: boolean; busy?: boolean; busyTitle?: string; small?: boolean; lines?: number; ellipsize?: "middle" | "tail"; icon?: ImageSourcePropType; style?: StyleProp<ViewStyle>;
}) {
  const ink = { primary: colors.bg, secondary: colors.ink, danger: colors.err }[kind];
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ disabled: !!(disabled || busy), busy: !!busy }} onPress={onPress} disabled={disabled || busy}
      style={({ pressed }) => [s.btn, small && s.btnSmall, kind === "primary" ? s.primary : s.outline, (disabled || busy) && (kind === "primary" ? s.primaryOff : s.disabled), pressed && s.pressed, style]}>
      {icon && !busy && <Image source={icon} style={s.btnIcon} />}
      {busy && <ActivityIndicator color={ink} />}
      {(!busy || !!busyTitle) && <Text numberOfLines={busy ? 2 : lines} ellipsizeMode={busy ? "tail" : ellipsize} style={[s.btnText, small && s.btnTextSmall, { color: ink }]}>{busy ? busyTitle : tx(title)}</Text>}
    </Pressable>
  );
}

export function Field({ label, ...props }: TextInputProps & { label: string }) {
  const [on, setOn] = useState(false);
  return (
    <View style={{ gap: 6 }}>
      <Text style={s.label}>{label}</Text>
      <TextInput accessibilityLabel={label} placeholderTextColor={colors.muted} cursorColor={colors.sun} selectionColor={Platform.OS === "android" ? "rgba(255,208,46,.4)" : colors.sun}
        onFocus={() => setOn(true)} onBlur={() => setOn(false)} style={[s.input, on && { borderColor: colors.sun }]} {...props} />
    </View>
  );
}

const badgeColors: Record<string, [string, string]> = {
  ok: [colors.okBg, colors.ok], error: [colors.errBg, colors.err], running: [colors.infoBg, colors.link], queued: [colors.warnBg, colors.warn],
  warn: [colors.warnBg, colors.warn], none: [colors.line, colors.ink],
};
export function Badge({ text, tone = "none" }: { text: string; tone?: keyof typeof badgeColors }) {
  const [bg, fg] = badgeColors[tone];
  return <Text style={[s.badge, { backgroundColor: bg, color: fg }]}>{tx(text)}</Text>;
}

export function ErrorText({ text }: { text: string }) {
  return text ? <Text style={s.error}>{text}</Text> : null;
}

export function Notice({ text }: { text: string }) {
  return text ? <Text style={s.notice}>{text}</Text> : null;
}

// A thin line that fills up.
export function Progress({ pct, color = colors.green }: { pct: number; color?: string }) {
  return <View style={s.track}><View style={[s.fill, { width: `${Math.max(2, Math.min(100, pct))}%`, backgroundColor: color }]} /></View>;
}

export const s = StyleSheet.create({
  card: { backgroundColor: colors.card, borderRadius: 14, borderWidth: 1, borderColor: colors.line, padding: 16, gap: 12 },
  h1: { fontSize: 28, lineHeight: 34, fontWeight: "800", letterSpacing: -0.4, color: colors.ink },
  h2: { fontSize: 18, fontWeight: "700", color: colors.ink },
  muted: { color: colors.muted, fontSize: 14, lineHeight: 20 },
  note: { fontSize: 13, lineHeight: 18 },
  label: { fontSize: 14, color: colors.ink, fontWeight: "600" },
  input: { borderWidth: 1.5, borderColor: colors.field, borderRadius: 10, paddingHorizontal: 14, paddingVertical: 12, fontSize: 16, color: colors.ink, backgroundColor: colors.soft },
  btn: { flexDirection: "row", gap: 10, borderRadius: 10, paddingVertical: 12, paddingHorizontal: 18, alignItems: "center", justifyContent: "center", minHeight: 48 },
  btnSmall: { paddingVertical: 8, paddingHorizontal: 12, minHeight: 40 },
  primary: { backgroundColor: colors.sun },
  primaryOff: { backgroundColor: colors.sunOff },
  outline: { borderWidth: 1, borderColor: colors.edge },
  disabled: { opacity: 0.5 },
  pressed: { opacity: 0.8 },
  btnIcon: { width: 20, height: 20 },
  btnText: { fontWeight: "700", fontSize: 16, flexShrink: 1, textAlign: "center" },
  btnTextSmall: { fontSize: 14, fontWeight: "600" },
  badge: { alignSelf: "flex-start", paddingHorizontal: 10, paddingVertical: 2, borderRadius: 10, fontSize: 12, fontWeight: "600", overflow: "hidden" },
  error: { color: colors.err, fontSize: 14, lineHeight: 20 },
  notice: { color: colors.ink, backgroundColor: colors.infoBg, borderRadius: 10, padding: 12, fontSize: 14, lineHeight: 20, overflow: "hidden" },
  track: { height: 5, backgroundColor: colors.line, borderRadius: 3, overflow: "hidden" },
  fill: { height: "100%", borderRadius: 3 },
  row: { flexDirection: "row", alignItems: "center", gap: 10 },
});
