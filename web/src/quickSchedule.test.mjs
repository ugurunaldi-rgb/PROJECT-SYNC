// node --test src/quickSchedule.test.mjs
import assert from "node:assert/strict";
import test from "node:test";
import { quickSchedule } from "./quickSchedule.ts";

const tz = "Europe/Istanbul";
const thursday = new Date(2026, 11, 31, 14, 30);

test("every hour", () => assert.deepEqual(quickSchedule("hour", tz, thursday), { every_seconds: 3600 }));
test("every day at midnight", () => assert.deepEqual(quickSchedule("night", tz, thursday), { every_seconds: 0, cron: `CRON_TZ=${tz} 0 0 * * *` }));
test("every week on today's weekday", () => assert.equal(quickSchedule("week", tz, thursday).cron, `CRON_TZ=${tz} 0 0 * * 4`));
test("every month on today's date", () => assert.equal(quickSchedule("month", tz, new Date(2026, 0, 15)).cron, `CRON_TZ=${tz} 0 0 15 * *`));
test("a late date still runs in every month", () => assert.equal(quickSchedule("month", tz, thursday).cron, `CRON_TZ=${tz} 0 0 28 * *`));
