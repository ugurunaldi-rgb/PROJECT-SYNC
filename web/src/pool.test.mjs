import test from "node:test";
import assert from "node:assert/strict";
import { planPool } from "./pool.ts";

const it = (path, bytes) => ({ path, dir: false, bytes });
const rooms = [{ conn: "a", path: "", free: 100 }, { conn: "b", path: "x", free: 80 }];
const shape = (p) => [p.groups.map((g) => [g.to.conn, g.items.map((i) => i.path)]), p.left.map((i) => i.path)];

test("each file goes to the cloud with the most room left, biggest first", () => {
  assert.deepEqual(shape(planPool([it("s", 10), it("l", 60), it("m", 50)], rooms)), [[["a", ["l", "s"]], ["b", ["m"]]], []]);
});
test("a file no single cloud can hold is left out, never split", () => {
  assert.deepEqual(shape(planPool([it("huge", 150), it("ok", 5)], rooms)), [[["a", ["ok"]]], ["huge"]]);
});
test("an item whose size is unknown is left out", () => {
  assert.deepEqual(shape(planPool([it("u", null)], rooms)), [[], ["u"]]);
});
test("no clouds: everything stays", () => {
  assert.deepEqual(shape(planPool([it("s", 1)], [])), [[], ["s"]]);
});
