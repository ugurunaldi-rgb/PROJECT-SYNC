import { useEffect, useState } from "react";
import { Alert, Linking, Pressable, Share as ShareOS, StyleSheet, Text, View } from "react-native";
import { api, fmtBytes, type Connection, type Copies, type DuplicateScan, type Share } from "./api";
import { Sheet } from "./extras";
import { tx } from "./i18n";
import Gather from "./screens/Gather";
import { Button, colors, ErrorText, Field, Muted } from "./ui";

// The website's extras below the files: share links, duplicate files and
// gathering photos into one folder.

const place = (conn: string, path: string) => [conn, ...path.split("/").slice(0, -1)].join(" › ");

// A link anyone can open without an account.
export function ShareSheet({ conn, items, onClose }: { conn: string; items: { path: string; dir: boolean; conn?: string }[]; onClose: () => void }) {
  const [days, setDays] = useState(7);
  const [busy, setBusy] = useState(false);
  const [link, setLink] = useState("");
  const [error, setError] = useState("");
  const nameOf = (p: string) => p.split("/").pop() || p;
  const name = nameOf(items[0].path) + (items.length > 1 ? ` +${items.length - 1}` : "");
  const make = async () => {
    setBusy(true);
    setError("");
    const made: string[] = [];
    try {
      for (const i of items) made.push((items.length > 1 ? `${nameOf(i.path)}${i.conn ? ` (${i.conn})` : ""}: ` : "") + (await api.share(i.conn ?? conn, i.path, i.dir, days)).url);
    } catch (e) { setError((e as Error).message); }
    setLink(made.join("\n"));
    setBusy(false);
  };
  return (
    <Sheet title={tx("Share {0}", [name])} onClose={onClose}>
      {!link ? (
        <>
          <Muted>{tx("Anyone who has the link can view and download it, without an account.")}</Muted>
          <View style={st.row}>{[1, 7, 30].map((d) => <Button key={d} small kind={days === d ? "primary" : "secondary"} title={tx("{0} days", [d])} onPress={() => setDays(d)} />)}</View>
          <ErrorText text={error} />
          <Button title={tx("Make the link")} onPress={make} busy={busy} />
        </>
      ) : (
        <>
          <Text selectable style={st.text}>{link}</Text>
          <ErrorText text={error} />
          <Button title={tx("Share")} onPress={() => ShareOS.share({ message: items.length > 1 ? link : `${name}: ${link}` })} />
        </>
      )}
    </Sheet>
  );
}

function Links({ onClose, onError }: { onClose: () => void; onError: (e: unknown) => void }) {
  const [list, setList] = useState<Share[] | null>(null);
  const load = () => api.shares().then((r) => setList(r.shares), onError);
  useEffect(() => { load(); }, []);
  return (
    <Sheet title={tx("Open links")} onClose={onClose}>
      {list?.length === 0 && <Muted>{tx("No open links.")}</Muted>}
      {list?.map((s) => (
        <View key={s.id} style={st.item}>
          <Text style={st.text}>{s.path.split("/").pop()}</Text>
          <Muted>{place(s.connection, s.path)}</Muted>
          <View style={st.row}>
            <Button small kind="secondary" title={tx("Share")} onPress={() => ShareOS.share({ message: s.url })} />
            <Button small kind="danger" title={tx("Close the link")} onPress={() => api.closeShare(s.id).then(load, onError)} />
          </View>
        </View>
      ))}
    </Sheet>
  );
}

function Duplicates({ conns, onClose, onError }: { conns: Connection[]; onClose: () => void; onError: (e: unknown) => void }) {
  const [scan, setScan] = useState<DuplicateScan | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => { api.duplicates().then(setScan, (e) => { onError(e); onClose(); }); }, []);
  const canDelete = (n: string) => conns.find((c) => c.name === n)?.access !== "read";
  const [ticked, setTicked] = useState<Set<string>>(new Set());
  const keyOf = (f: { connection: string; path: string }) => `${f.connection}\u0000${f.path}`;
  const shown = scan?.groups.slice(0, 100) ?? [];
  // One copy of every group: all but the first that may be deleted.
  const extras = () => setTicked(new Set(shown.flatMap((g) => g.files.slice(1).filter((f) => canDelete(f.connection)).map(keyOf))));
  // A copy of each group always stays.
  const toggle = (g: Copies, k: string) => setTicked((x) => {
    const n = new Set(x);
    if (n.has(k)) n.delete(k);
    else if (g.files.filter((f) => !n.has(keyOf(f))).length > 1) n.add(k);
    return n;
  });
  const removeTicked = () => Alert.alert(tx("Delete {0} extra copies?", [ticked.size]), tx("One copy of each file stays. OneDrive, Google Drive, Dropbox and Box keep deleted files in their trash for a while; other storage deletes for good."), [
    { text: tx("Cancel"), style: "cancel" },
    { text: tx("Delete"), style: "destructive", onPress: async () => {
      setBusy(true);
      const gone = new Set<string>();
      let failed: unknown;
      for (const g of shown) {
        const keep = g.files.find((f) => !ticked.has(keyOf(f)));
        for (const f of g.files) {
          if (!keep || !ticked.has(keyOf(f))) continue;
          try { await api.deleteDuplicate(keep, f); gone.add(keyOf(f)); } catch (e) { failed = e; }
        }
      }
      setScan((s) => s && { ...s, groups: s.groups.map((x) => ({ ...x, files: x.files.filter((f) => !gone.has(keyOf(f))) })).filter((x) => x.files.length > 1) });
      setTicked(new Set());
      if (failed) onError(failed);
      setBusy(false);
    } },
  ]);
  const remove = (g: Copies, i: number) => {
    const file = g.files[i]!, keep = g.files[i ? 0 : 1]!;
    Alert.alert(tx("Delete {0} from {1}?", [file.name, place(file.connection, file.path)]), tx("A copy stays in {0}. OneDrive, Google Drive, Dropbox and Box keep deleted files in their trash for a while; other storage deletes for good.", [place(keep.connection, keep.path)]), [
      { text: tx("Cancel"), style: "cancel" },
      { text: tx("Delete"), style: "destructive", onPress: () => {
        setBusy(true);
        api.deleteDuplicate(keep, file).then(() => setScan((s) => s && { ...s, groups: s.groups.map((x) => (x === g ? { ...x, files: x.files.filter((f) => f !== file) } : x)).filter((x) => x.files.length > 1) }), onError).finally(() => setBusy(false));
      } },
    ]);
  };
  return (
    <Sheet title={tx("Find duplicate files")} onClose={onClose}>
      {!scan && <Muted>{tx("Looking through your clouds… this can take a few minutes.")}</Muted>}
      {scan?.groups.length === 0 && <Muted>{tx("No duplicate files found.")}</Muted>}
      {!!shown.length && <Button kind="secondary" title={tx("Select the extra copies")} disabled={busy} onPress={extras} />}
      {ticked.size > 0 && <Button title={tx("Delete {0} selected", [ticked.size])} busy={busy} onPress={removeTicked} />}
      {shown.map((g, n) => (
        <View key={n} style={st.item}>
          <Text style={st.text}>{g.files[0]!.name} · {fmtBytes(g.size)}{g.sure ? "" : " · " + tx("same name and size; checked before deleting")}</Text>
          {g.files.map((f, i) => (
            <View key={i} style={st.row}>
              {canDelete(f.connection) && <Pressable accessibilityRole="checkbox" accessibilityLabel={f.path} accessibilityState={{ checked: ticked.has(keyOf(f)) }} hitSlop={12} disabled={busy} onPress={() => toggle(g, keyOf(f))}><Text style={{ color: colors.ink, fontSize: 20 }}>{ticked.has(keyOf(f)) ? "☑" : "☐"}</Text></Pressable>}
              <Muted style={{ flex: 1 }}>{place(f.connection, f.path)}</Muted>
              {canDelete(f.connection) && <Button small kind="secondary" title={tx("Delete")} disabled={busy} onPress={() => remove(g, i)} />}
            </View>
          ))}
        </View>
      ))}
      {!!scan?.more.length && <Muted>{tx("Not everything in {0} was looked at.", [scan.more.join(", ")])}</Muted>}
      {!!scan?.failed.length && <ErrorText text={tx("Could not search in {0}.", [scan.failed.join(", ")])} />}
    </Sheet>
  );
}

export default function Tools({ conns, operate, onError }: { conns: Connection[]; operate: boolean; onError: (e: unknown) => void }) {
  const [open, setOpen] = useState<"" | "links" | "dupes" | "photos">("");
  const writable = conns.filter((c) => c.access !== "read").map((c) => c.name);
  const close = () => setOpen("");
  return (
    <View style={{ gap: 10 }}>
      <Button kind="secondary" title={tx("Find duplicate files")} onPress={() => setOpen("dupes")} />
      {operate && conns.length > 1 && writable.length > 0 && <Button kind="secondary" title={tx("Gather my photos")} onPress={() => setOpen("photos")} />}
      <Button kind="secondary" title={tx("Open links")} onPress={() => setOpen("links")} />
      {open === "links" && <Links onClose={close} onError={onError} />}
      {open === "dupes" && <Duplicates conns={conns} onClose={close} onError={onError} />}
      {open === "photos" && <Gather conns={conns} onClose={close} onError={onError} />}
    </View>
  );
}

const st = StyleSheet.create({
  row: { flexDirection: "row", flexWrap: "wrap", gap: 8, alignItems: "center" },
  item: { borderTopWidth: 1, borderTopColor: colors.line, paddingTop: 10, gap: 6 },
  text: { color: colors.ink, fontSize: 15 },
});
