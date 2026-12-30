import { locale, tx } from "./i18n";
import DateTimePicker from "@react-native-community/datetimepicker";
import { useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { Button, colors } from "./ui";

// When a sync runs: by hand only, once, or repeating. The date and time come
// from the phone's own calendar and clock.
export type Repeat = "manual" | "once" | "day" | "week" | "month";
export interface When { repeat: Repeat; at: Date; from?: Date; until?: Date }

const stamp = (d: Date | undefined, s: number) => { if (!d) return "-"; const x = new Date(d); x.setSeconds(s, 0); return `${x.toISOString().slice(0, 19)}Z`; };
// A newly picked first day starts at 00:00 and a last day ends at 23:59, until a time is chosen.
const onDay = (d: Date, old: Date | undefined, h: number, m: number) => { const x = new Date(d); x.setHours(old?.getHours() ?? h, old?.getMinutes() ?? m, 0, 0); return x; };
const clock = (d: Date) => d.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" });

const repeats: [Repeat, string][] = [["manual", "Manual only"], ["once", "Once"], ["day", "Every day"], ["week", "Every week"], ["month", "Every month"]];
export const tomorrow2am = (): When => { const d = new Date(Date.now() + 864e5); d.setHours(2, 0, 0, 0); return { repeat: "day", at: d }; };

export function toCron({ repeat, at, from, until }: When, tz: string): string | undefined {
  const range = from || until ? `@between ${stamp(from, 0)} ${stamp(until, 59)} ` : "";
  if (repeat === "manual") return undefined;
  if (repeat === "once") return `@once ${at.toISOString().slice(0, 19)}Z`;
  const t = `${range}CRON_TZ=${tz} ${at.getMinutes()} ${at.getHours()}`;
  if (repeat === "day") return `${t} * * *`;
  if (repeat === "week") return `${t} * * ${at.getDay()}`;
  return `${t} ${at.getDate()} * *`;
}

export const pastOnce = (w: When) => w.repeat === "once" && w.at.getTime() <= Date.now();
export const badRange = (w: When) => w.repeat !== "manual" && w.repeat !== "once" && !!w.until && (w.until.getTime() <= Date.now() || (!!w.from && w.until <= w.from));

export function WhenPicker({ value, onChange }: { value: When; onChange: (w: When) => void }) {
  const [open, setOpen] = useState<"date" | "time" | "from" | "until" | "fromTime" | "untilTime" | null>(null);
  const [shown, setShown] = useState(false); // the choices, under one line
  const { repeat, at, from, until } = value;
  const repeating = repeat !== "manual" && repeat !== "once";
  const name = repeats.find(([v]) => v === repeat)![1];
  const summary = [tx(name), repeat === "once" ? at.toLocaleDateString(locale()) : repeat === "week" ? at.toLocaleDateString(locale(), { weekday: "long" }) : repeat === "month" ? tx("Day {0}", [at.getDate()]) : "", repeat === "manual" ? "" : clock(at)].filter(Boolean).join(" · ");
  const pick = (d: Date) => onChange(open === "from" ? { ...value, from: onDay(d, from, 0, 0) } : open === "until" ? { ...value, until: onDay(d, until, 23, 59) }
    : open === "fromTime" ? { ...value, from: d } : open === "untilTime" ? { ...value, until: d } : { ...value, at: d });
  const current = open === "from" || open === "fromTime" ? from : open === "until" || open === "untilTime" ? until : at;
  return (
    <View style={{ gap: 10 }}>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: shown }} onPress={() => setShown(!shown)} style={st.summary}>
        <Text style={[st.text, { flex: 1 }]}>{summary}</Text><Text style={st.text}>{shown ? "▴" : "▾"}</Text>
      </Pressable>
      {shown && <>
      <View style={st.chips}>
        {repeats.map(([v, en]) => [v, tx(en)] as const).map(([v, l]) => (
          <Pressable key={v} accessibilityRole="radio" accessibilityState={{ checked: repeat === v }} onPress={() => onChange({ ...value, repeat: v })} style={[st.chip, repeat === v && st.on]}><Text style={[st.text, repeat === v && { color: colors.bg }]}>{l}</Text></Pressable>
        ))}
      </View>
      {repeat !== "manual" && (
        <View style={st.chips}>
          {repeat !== "day" && <Button small kind="secondary" title={repeat === "week" ? at.toLocaleDateString(locale(), { weekday: "long" }) : repeat === "month" ? tx("Day {0}", [at.getDate()]) : at.toLocaleDateString(locale())} onPress={() => setOpen("date")} />}
          <Button small kind="secondary" title={clock(at)} onPress={() => setOpen("time")} />
        </View>
      )}
      {repeating && (
        <View style={st.chips}>
          <Button small kind="secondary" title={from ? tx("Starts {0}", [from.toLocaleDateString(locale())]) : tx("Start date")} onPress={() => setOpen("from")} />
          {from && <Button small kind="secondary" title={clock(from)} onPress={() => setOpen("fromTime")} />}
          <Button small kind="secondary" title={until ? tx("Ends {0}", [until.toLocaleDateString(locale())]) : tx("End date")} onPress={() => setOpen("until")} />
          {until && <Button small kind="secondary" title={clock(until)} onPress={() => setOpen("untilTime")} />}
          {(from || until) && <Button small kind="secondary" title={tx("No dates")} onPress={() => onChange({ repeat, at })} />}
        </View>
      )}
      </>}
      {badRange(value) && <Text style={{ color: colors.warn }}>{tx("The end date is before the start date or in the past.")}</Text>}
      {pastOnce(value) && <Text style={{ color: colors.warn }}>{tx("Choose a time in the future.")}</Text>}
      {open && <DateTimePicker mode={open === "time" || open === "fromTime" || open === "untilTime" ? "time" : "date"} value={current ?? new Date()}
        onChange={(e, d) => { setOpen(null); if (e.type === "set" && d) pick(d); }} />}
    </View>
  );
}

const st = StyleSheet.create({
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  chip: { borderWidth: 1, borderColor: colors.field, borderRadius: 18, paddingHorizontal: 12, paddingVertical: 8 },
  summary: { flexDirection: "row", alignItems: "center", gap: 10, borderWidth: 1, borderColor: colors.field, borderRadius: 12, paddingHorizontal: 12, minHeight: 44 },
  on: { backgroundColor: colors.sun, borderColor: colors.sun },
  text: { color: colors.ink, fontSize: 14 },
});
