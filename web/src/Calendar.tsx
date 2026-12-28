import { useState } from "react";
import { locale, t } from "./i18n";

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
  const label = !days ? t("All days") : days.first.getTime() === days.last.getTime() ? short(days.first) : `${short(days.first)} – ${short(days.last)}`;
  return (
    <div className="calendar">
      <p>
        <button type="button" className="secondary" aria-expanded={open} onClick={() => setOpen(!open)}>📅 {label}</button>{" "}
        {days && <button type="button" className="link" onClick={() => onChange(null)}>{t("All days")}</button>}
      </p>
      {open && (
        <div className="cal-box">
          <label><input type="checkbox" checked={range} onChange={(e) => { setRange(e.target.checked); onChange(null); }} /> {t("Between two dates")}</label>
          <div className="cal-head">
            <button type="button" className="link" aria-label={t("Previous month")} onClick={() => setMonth(new Date(y, m - 1, 1))}>‹</button>
            <strong>{month.toLocaleDateString(locale(), { month: "long", year: "numeric" })}</strong>
            <button type="button" className="link" aria-label={t("Next month")} onClick={() => setMonth(new Date(y, m + 1, 1))}>›</button>
          </div>
          <div className="cal-days">
            {Array.from({ length: lead }, (_, i) => <span key={"e" + i} />)}
            {Array.from({ length: count }, (_, i) => {
              const d = new Date(y, m, i + 1);
              const on = !!days && d >= days.first && d <= days.last;
              return <button key={i} type="button" className={on ? "on" : ""} aria-pressed={on} onClick={() => pick(d)}>{i + 1}</button>;
            })}
          </div>
        </div>
      )}
    </div>
  );
}
