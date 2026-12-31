// The one-tap choices beside a quick sync. A week starts counting today; a month
// is today's date, at most the 28th, so that no month is skipped.
export type Quick = "hour" | "night" | "week" | "month";

export function quickSchedule(every: Quick, tz: string, now = new Date()): { every_seconds: number; cron?: string } {
  if (every === "hour") return { every_seconds: 3600 };
  const days = every === "night" ? "* * *" : every === "week" ? `* * ${now.getDay()}` : `${Math.min(now.getDate(), 28)} * *`;
  return { every_seconds: 0, cron: `CRON_TZ=${tz} 0 0 ${days}` };
}
