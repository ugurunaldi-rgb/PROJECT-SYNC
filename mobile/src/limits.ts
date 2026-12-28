import { Alert } from "react-native";
import { api, fmtBytes, type Problem, type Transfer } from "./api";
import { tx } from "./i18n";
import { give, take, watch } from "./starting";

// What the destination cloud would not take, said before anything is sent.

export function say(p: Problem) {
  const name = p.path?.split("/").pop() ?? "";
  switch (p.kind) {
    case "file_too_big": return tx("{0} is {1}; this cloud takes files up to {2}.", [name, fmtBytes(p.size ?? 0), fmtBytes(p.limit)]);
    case "needs_plan": return tx("{0} is {1}; over {2} this cloud needs a paid plan.", [name, fmtBytes(p.size ?? 0), fmtBytes(p.limit)]);
    case "name_too_long": return tx("The name of {0} is longer than {1} characters.", [name, p.limit]);
    case "path_too_long": return tx("The folder path of {0} is longer than {1} characters.", [name, p.limit]);
    case "too_deep": return tx("{0} is more than {1} folders deep.", [name, p.limit]);
    case "folder_full": return tx("One folder would get more than {0} items.", [p.limit]);
    case "no_space": return tx("Not enough room: {0} to send, {1} free.", [fmtBytes(p.size ?? 0), fmtBytes(p.limit)]);
    case "daily_limit": return tx("This is {0}; this cloud takes {1} a day.", [fmtBytes(p.size ?? 0), fmtBytes(p.limit)]);
  }
}

// showHeld says why a transfer was held and starts it the way the person picks.
export function showHeld(t: Transfer, onError: (e: unknown) => void, then: () => void = () => undefined) {
  const r = t.request, list = t.problems ?? [], more = (t.problem_count ?? list.length) - Math.min(list.length, 5);
  const big = list.some((p) => p.kind === "file_too_big"), split = (big || list.some((p) => p.kind === "needs_plan")) && !r.move;
  const again = (cut: boolean) => {
    if (!take()) return;
    api.startTransfer(r.source_connection, r.items, r.destination_connection, r.destination_path, { move: r.move, conflict: r.conflict, each: r.each, mail: r.mail, split: cut })
      .then((x) => { watch(x.id); then(); }, onError).finally(give);
  };
  const text = [...list.slice(0, 5).map(say), more > 0 ? tx("…and {0} more.", [more]) : "", "", tx("Nothing has been copied yet."),
    split ? tx("Split: a large file arrives as pieces ending in .001, .002… You have to join them yourself: open the .001 file with 7-Zip, or on Windows use copy /b name.001+name.002 name, on Mac or Linux cat name.0* > name.") : ""].filter((x, i) => x || i === 0 || more > 0).join("\n");
  Alert.alert(tx("This does not fit"), text, [
    { text: tx("Cancel"), style: "cancel" },
    { text: big ? tx("Send the rest") : tx("Send anyway"), onPress: () => again(false) },
    ...(split ? [{ text: tx("Split and send"), onPress: () => again(true) }] : []),
  ], { cancelable: true });
}

// Before an upload from the phone: says what does not fit and asks what to do.
// null = do not send. split: large files go in pieces. A server that cannot
// tell stops nothing.
export async function fitting<T>(conn: string, items: T[], size: (t: T) => number, name: (t: T) => string): Promise<{ items: T[]; split: boolean } | null> {
  const all = { items, split: false };
  const l = await api.limits(conn).catch(() => undefined);
  if (!l) return all;
  const max = l.max_file ?? 0, paid = l.may_max_file ?? 0;
  const big = items.filter((x) => max > 0 && size(x) > max), rest = items.filter((x) => !big.includes(x));
  const plan = rest.filter((x) => paid > 0 && size(x) > paid);
  const lines = [
    ...big.slice(0, 5).map((x) => say({ kind: "file_too_big", path: name(x), size: size(x), limit: max })!),
    ...plan.slice(0, 5).map((x) => say({ kind: "needs_plan", path: name(x), size: size(x), limit: paid })!),
  ];
  const total = rest.reduce((n, x) => n + size(x), 0);
  if (l.free_known && total > l.free) lines.push(say({ kind: "no_space", size: total, limit: l.free })!);
  if (!lines.length) return all;
  const split = big.length > 0 || plan.length > 0;
  if (split) lines.push("", tx("Split: a large file arrives as pieces ending in .001, .002… You have to join them yourself: open the .001 file with 7-Zip, or on Windows use copy /b name.001+name.002 name, on Mac or Linux cat name.0* > name."));
  return new Promise((done) => Alert.alert(tx("This does not fit"), lines.join("\n"), [
    { text: tx("Cancel"), style: "cancel", onPress: () => done(null) },
    ...(rest.length ? [{ text: big.length ? tx("Send the rest") : tx("Send anyway"), onPress: () => done({ items: rest, split: false }) }] : []),
    ...(split ? [{ text: tx("Split and send"), onPress: () => done({ items, split: true }) }] : []),
  ], { cancelable: true, onDismiss: () => done(null) }));
}
