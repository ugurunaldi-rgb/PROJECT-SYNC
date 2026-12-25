import { locale, tx } from "./i18n";
import DateTimePicker from "@react-native-community/datetimepicker";
import { useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { Button, colors } from "./ui";

// When a sync runs: by hand only, once, or repeating. The date and time come
// from the phone's own calendar and clock.
export type Repeat = "manual" | "once" | "day" | "week" | "month";
export interface When { repeat: Repeat; at: Date; from?: Date; until?: Date }

const stamp = (d: Date | undefined, h: number, m: number, s: number) => { if (!d) return "-"; const x = new Date(d); x.setHours(h, m, s, 0); return `${x.toISOString().slice(0, 19)}Z`; };

const repeats: [Repeat, string][] = [["manual", "Manual only"], ["once", "Once"], ["day", "Every day"], ["week", "Every week"], ["month", "Every month"]];
export const tomorrow2am = (): When => { const d = new Date(Date.now() + 864e5); d.setHours(2, 0, 0, 0); return { repeat: "day", at: d }; };

export function toCron({ repeat, at, from, until }: When, tz: string): string | undefined {
  const range = from || until ? `@between ${stamp(from, 0, 0, 0)} ${stamp(until, 23, 59, 59)} ` : "";
  if (repeat === "manual") return undefined;
  if (repeat === "once") return `@once ${at.toISOString().slice(0, 19)}Z`;
  const t = `${range}CRON_TZ=${tz} ${at.getMinutes()} ${at.getHours()}`;
  if (repeat === "day") return `${t} * * *`;
  if (repeat === "week") return `${t} * * ${at.getDay()}`;
  return `${t} ${at.getDate()} * *`;
}

export const pastOnce = (w: When) => w.repeat === "once" && w.at.getTime() <= Date.now();
const day = (d: Date) => new Date(d).setHours(0, 0, 0, 0);
export const badRange = (w: When) => !!w.until && (day(w.until) < day(new Date()) || (!!w.from && day(w.until) < day(w.from)));

export function WhenPicker({ value, onChange }: { value: When; onChange: (w: When) => void }) {
  const [open, setOpen] = useState<"date" | "time" | "from" | "until" | null>(null);
  const { repeat, at, from, until } = value;
  const repeating = repeat !== "manual" && repeat !== "once";
  return (
    <View style={{ gap: 10 }}>
      <View style={st.chips}>
        {repeats.map(([v, en]) => [v, tx(en)] as const).map(([v, l]) => (
          <Pressable key={v} accessibilityRole="radio" accessibilityState={{ checked: repeat === v }} onPress={() => onChange({ ...value, repeat: v })} style={[st.chip, repeat === v && st.on]}><Text style={[st.text, repeat === v && { color: colors.bg }]}>{l}</Text></Pressable>
        ))}
      </View>
      {repeat !== "manual" && (
        <View style={st.chips}>
          {repeat !== "day" && <Button small kind="secondary" title={repeat === "week" ? at.toLocaleDateString(locale(), { weekday: "long" }) : repeat === "month" ? tx("Day {0}", [at.getDate()]) : at.toLocaleDateString(locale())} onPress={() => setOpen("date")} />}
          <Button small kind="secondary" title={at.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" })} onPress={() => setOpen("time")} />
        </View>
      )}
      {repeating && (
        <View style={st.chips}>
          <Button small kind="secondary" title={from ? tx("Starts {0}", [from.toLocaleDateString(locale())]) : tx("Start date")} onPress={() => setOpen("from")} />
          <Button small kind="secondary" title={until ? tx("Ends {0}", [until.toLocaleDateString(locale())]) : tx("End date")} onPress={() => setOpen("until")} />
          {(from || until) && <Button small kind="secondary" title={tx("No dates")} onPress={() => onChange({ repeat, at })} />}
        </View>
      )}
      {badRange(value) && <Text style={{ color: colors.warn }}>{tx("The end date is before the start date or in the past.")}</Text>}
      {pastOnce(value) && <Text style={{ color: colors.warn }}>{tx("Choose a time in the future.")}</Text>}
      {open && <DateTimePicker mode={open === "time" ? "time" : "date"} value={(open === "from" ? from : open === "until" ? until : at) ?? new Date()}
        onChange={(e, d) => { setOpen(null); if (e.type === "set" && d) onChange(open === "from" ? { ...value, from: d } : open === "until" ? { ...value, until: d } : { ...value, at: d }); }} />}
    </View>
  );
}

const st = StyleSheet.create({
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  chip: { borderWidth: 1, borderColor: colors.field, borderRadius: 18, paddingHorizontal: 12, paddingVertical: 8 },
  on: { backgroundColor: colors.sun, borderColor: colors.sun },
  text: { color: colors.ink, fontSize: 14 },
});
