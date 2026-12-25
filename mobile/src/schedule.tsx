import { tx } from "./i18n";
import DateTimePicker from "@react-native-community/datetimepicker";
import { useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { Button, colors } from "./ui";

// When a sync runs: by hand only, once, or repeating. The date and time come
// from the phone's own calendar and clock.
export type Repeat = "manual" | "once" | "day" | "week" | "month";
export interface When { repeat: Repeat; at: Date }

const repeats: [Repeat, string][] = [["manual", "Manual only"], ["once", "Once"], ["day", "Every day"], ["week", "Every week"], ["month", "Every month"]];
export const tomorrow2am = (): When => { const d = new Date(Date.now() + 864e5); d.setHours(2, 0, 0, 0); return { repeat: "day", at: d }; };

export function toCron({ repeat, at }: When, tz: string): string | undefined {
  if (repeat === "manual") return undefined;
  if (repeat === "once") return `@once ${at.toISOString().slice(0, 19)}Z`;
  const t = `CRON_TZ=${tz} ${at.getMinutes()} ${at.getHours()}`;
  if (repeat === "day") return `${t} * * *`;
  if (repeat === "week") return `${t} * * ${at.getDay()}`;
  return `${t} ${at.getDate()} * *`;
}

export const pastOnce = (w: When) => w.repeat === "once" && w.at.getTime() <= Date.now();

export function WhenPicker({ value, onChange }: { value: When; onChange: (w: When) => void }) {
  const [open, setOpen] = useState<"date" | "time" | null>(null);
  const { repeat, at } = value;
  return (
    <View style={{ gap: 10 }}>
      <View style={st.chips}>
        {repeats.map(([v, en]) => [v, tx(en)] as const).map(([v, l]) => (
          <Pressable key={v} accessibilityRole="radio" accessibilityState={{ checked: repeat === v }} onPress={() => onChange({ repeat: v, at })} style={[st.chip, repeat === v && st.on]}><Text style={[st.text, repeat === v && { color: colors.bg }]}>{l}</Text></Pressable>
        ))}
      </View>
      {repeat !== "manual" && (
        <View style={st.chips}>
          {repeat !== "day" && <Button small kind="secondary" title={repeat === "week" ? at.toLocaleDateString(undefined, { weekday: "long" }) : repeat === "month" ? tx("Day {0}", [at.getDate()]) : at.toLocaleDateString()} onPress={() => setOpen("date")} />}
          <Button small kind="secondary" title={at.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })} onPress={() => setOpen("time")} />
        </View>
      )}
      {pastOnce(value) && <Text style={{ color: colors.warn }}>{tx("Choose a time in the future.")}</Text>}
      {open && <DateTimePicker mode={open} value={at} onChange={(e, d) => { setOpen(null); if (e.type === "set" && d) onChange({ repeat, at: d }); }} />}
    </View>
  );
}

const st = StyleSheet.create({
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  chip: { borderWidth: 1, borderColor: colors.field, borderRadius: 18, paddingHorizontal: 12, paddingVertical: 8 },
  on: { backgroundColor: colors.sun, borderColor: colors.sun },
  text: { color: colors.ink, fontSize: 14 },
});
