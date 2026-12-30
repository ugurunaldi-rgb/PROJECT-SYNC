import { locale, t, type Key } from "./i18n";

// When a sync runs: by hand only, every few hours, once, or on chosen days.
export type Repeat = "manual" | "hour" | "six" | "once" | "day" | "week" | "month";
export interface When { repeat: Repeat; date: string; time: string; from: string; until: string; fromTime?: string; untilTime?: string }

const pad = (n: number) => String(n).padStart(2, "0");
export const day = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
export const nightly = (): When => ({ repeat: "day", date: day(new Date(Date.now() + 864e5)), time: "02:00", from: "", until: "" });

const repeats: [Repeat, Key][] = [["manual", "Manual only"], ["hour", "Every hour"], ["six", "Every 6 hours"], ["once", "Once"], ["day", "Every day"], ["week", "Every week"], ["month", "Every month"]];
const local = (date: string, time: string) => new Date(`${date}T${time}`);
const stamp = (date: string, time: string) => (date ? `${local(date, time).toISOString().slice(0, 19)}Z` : "-");
// The first day starts at 00:00 and the last day ends at 23:59, unless a time is chosen.
const first = (w: When) => `${w.fromTime || "00:00"}:00`;
const last = (w: When) => `${w.untilTime || "23:59"}:59`;
const calendar = (w: When) => w.repeat === "day" || w.repeat === "week" || w.repeat === "month";

export function schedule(w: When, tz: string): { every_seconds: number; cron?: string } {
  if (w.repeat === "manual") return { every_seconds: 0 };
  if (w.repeat === "hour" || w.repeat === "six") return { every_seconds: w.repeat === "hour" ? 3600 : 21600 };
  if (w.repeat === "once") return { every_seconds: 0, cron: `@once ${stamp(w.date, w.time)}` };
  const range = w.from || w.until ? `@between ${stamp(w.from, first(w))} ${stamp(w.until, last(w))} ` : "";
  const [h, m] = w.time.split(":").map(Number);
  const d = local(w.date, w.time);
  const days = w.repeat === "day" ? "* * *" : w.repeat === "week" ? `* * ${d.getDay()}` : `${d.getDate()} * *`;
  return { every_seconds: 0, cron: `${range}CRON_TZ=${tz} ${m} ${h} ${days}` };
}

export const pastOnce = (w: When) => w.repeat === "once" && local(w.date, w.time).getTime() <= Date.now();
export const badRange = (w: When) => calendar(w) && !!w.until && (local(w.until, last(w)).getTime() <= Date.now() || (!!w.from && local(w.until, last(w)) <= local(w.from, first(w))));

export function WhenPicker({ value, onChange }: { value: When; onChange: (w: When) => void }) {
  const { repeat } = value;
  const set = (part: Partial<When>) => onChange({ ...value, ...part });
  const name = repeats.find(([v]) => v === repeat)![1];
  return (
    <>
    <details className="when" onInvalidCapture={(e) => { e.currentTarget.open = true; }}>
      <summary><span>{t("How often?")}</span> <b>{[t(name), repeat === "once" ? value.date : "", repeat === "once" || calendar(value) ? value.time : ""].filter(Boolean).join(" · ")}</b></summary>
      <label>{t("How often?")}
        <select value={repeat} onChange={(e) => set({ repeat: e.target.value as Repeat })}>{repeats.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}</select>
      </label>
      {(repeat === "once" || repeat === "week" || repeat === "month") && (
        <label>{repeat === "once" ? t("Date") : t("On the day of")}<input type="date" required value={value.date} onChange={(e) => set({ date: e.target.value })} />
          {repeat !== "once" && value.date && <span className="muted small">{repeat === "week" ? local(value.date, "12:00").toLocaleDateString(locale(), { weekday: "long" }) : t("Day {n}", { n: local(value.date, "12:00").getDate() })}</span>}
        </label>
      )}
      {(repeat === "once" || calendar(value)) && <label>{t("Time")}<input type="time" required value={value.time} onChange={(e) => set({ time: e.target.value })} /></label>}
      {calendar(value) && <label>{t("Start date")}<input type="date" value={value.from} onChange={(e) => set({ from: e.target.value })} /></label>}
      {calendar(value) && value.from && <label>{t("Start time")}<input type="time" value={value.fromTime || "00:00"} onChange={(e) => set({ fromTime: e.target.value })} /></label>}
      {calendar(value) && <label>{t("End date")}<input type="date" value={value.until} onChange={(e) => set({ until: e.target.value })} /></label>}
      {calendar(value) && value.until && <label>{t("End time")}<input type="time" value={value.untilTime || "23:59"} onChange={(e) => set({ untilTime: e.target.value })} /></label>}
    </details>
      {badRange(value) && <p className="warn">{t("The end date is before the start date or in the past.")}</p>}
      {pastOnce(value) && <p className="warn">{t("Choose a time in the future.")}</p>}
    </>
  );
}
