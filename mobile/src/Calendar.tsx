import { useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { locale, tx } from "./i18n";
import { colors } from "./ui";

// Days chosen in the record: one day, or a first and a last one. null = all.
export type Days = { first: Date; last: Date } | null;

// The times to ask for: from the start of the first day to the end of the last,
// in the person's own time zone.
export function bounds(days: Days): [from: string | undefined, before: string | undefined] {
  if (!days) return [undefined, undefined];
  const after = new Date(days.last.getFullYear(), days.last.getMonth(), days.last.getDate() + 1);
  return [days.first.toISOString(), after.toISOString()];
}

const short = (d: Date) => d.toLocaleDateString(locale(), { day: "numeric", month: "short", year: "numeric" });

export function Calendar({ days, onChange }: { days: Days; onChange: (d: Days) => void }) {
  const [open, setOpen] = useState(false);
  const [range, setRange] = useState(false);
  const [month, setMonth] = useState(() => new Date(new Date().getFullYear(), new Date().getMonth(), 1));
  const y = month.getFullYear(), m = month.getMonth();
  const lead = (month.getDay() + 6) % 7; // weeks start on Monday
  const count = new Date(y, m + 1, 0).getDate();
  const pick = (d: Date) => {
    // with a range: the second tap closes it, whichever side it falls on
    if (range && days && days.first.getTime() === days.last.getTime()) {
      return onChange(d < days.first ? { first: d, last: days.first } : { first: days.first, last: d });
    }
    onChange({ first: d, last: d });
  };
  const label = !days ? tx("All days") : days.first.getTime() === days.last.getTime() ? short(days.first) : `${short(days.first)} – ${short(days.last)}`;
  const link = (text: string, press: () => void, name = text) => <Pressable accessibilityRole="button" accessibilityLabel={name} hitSlop={12} onPress={press}><Text style={st.link}>{text}</Text></Pressable>;
  return (
    <View style={{ gap: 8 }}>
      <View style={st.row}>{link(`📅 ${label} ${open ? "▴" : "▾"}`, () => setOpen(!open))}{days && link(tx("All days"), () => onChange(null))}</View>
      {open && (
        <View style={{ gap: 8 }}>
          <Pressable accessibilityRole="checkbox" accessibilityState={{ checked: range }} onPress={() => { setRange(!range); onChange(null); }}><Text style={st.text}>{range ? "☑" : "☐"} {tx("Between two dates")}</Text></Pressable>
          <View style={[st.row, { justifyContent: "space-between" }]}>
            {link("‹", () => setMonth(new Date(y, m - 1, 1)), tx("Previous month"))}
            <Text style={[st.text, { fontWeight: "700" }]}>{month.toLocaleDateString(locale(), { month: "long", year: "numeric" })}</Text>
            {link("›", () => setMonth(new Date(y, m + 1, 1)), tx("Next month"))}
          </View>
          <View style={st.grid}>
            {Array.from({ length: lead }, (_, i) => <View key={"e" + i} style={st.day} />)}
            {Array.from({ length: count }, (_, i) => {
              const d = new Date(y, m, i + 1);
              const on = !!days && d >= days.first && d <= days.last;
              return (
                <Pressable key={i} accessibilityRole="button" accessibilityState={{ selected: on }} onPress={() => pick(d)} style={[st.day, on && st.on]}>
                  <Text style={[st.text, on && { color: colors.bg }]}>{i + 1}</Text>
                </Pressable>
              );
            })}
          </View>
        </View>
      )}
    </View>
  );
}

const st = StyleSheet.create({
  row: { flexDirection: "row", gap: 16, alignItems: "center" },
  link: { color: colors.ink, fontSize: 15 },
  text: { color: colors.ink, fontSize: 14 },
  grid: { flexDirection: "row", flexWrap: "wrap" },
  day: { width: "14.28%", height: 34, alignItems: "center", justifyContent: "center", borderRadius: 8 },
  on: { backgroundColor: colors.sun },
});
