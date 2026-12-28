import * as SecureStore from "expo-secure-store";
import { useEffect, useState } from "react";
import { Pressable, Text, View } from "react-native";
import { Directory, File } from "expo-file-system";
import { api, authHeaders, type Connection } from "../api";
import { type Loc, topOf } from "../browse";
import { tx } from "../i18n";
import { plain } from "../plain";
import { Button, Card, colors, H2, Muted } from "../ui";
import { steadily, uploadError } from "../upload";
import { Target } from "./Files";

// Backs up folders of this phone: what the cloud does not have yet (same name
// and size) is sent, when the person taps. Nothing is deleted on either side.

interface Backup { uri: string; to: Loc }
const key = "phone-backups";
// The address of a picked folder is encoded once or twice.
const plainly = (s: string) => { try { return decodeURIComponent(s); } catch { return s; } };
const label = (uri: string) => plainly(plainly(uri)).split(/[/:]/).filter(Boolean).pop() ?? uri;
const nameOf = (x: Directory | File) => { try { return decodeURIComponent(x.name).split(/[/:]/).pop()!; } catch { return x.name; } };

export default function PhoneBackup({ conns, onError }: { conns: Connection[]; onError: (e: unknown) => void }) {
  const writable = conns.filter((c) => c.access !== "read");
  const [list, setList] = useState<Backup[]>([]);
  const [adding, setAdding] = useState("");
  const [news, setNews] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState("");
  useEffect(() => { SecureStore.getItemAsync(key).then((v) => v && setList(JSON.parse(v) as Backup[]), () => undefined); }, []);
  const keep = (l: Backup[]) => { setList(l); SecureStore.setItemAsync(key, JSON.stringify(l)).catch(onError); };
  if (!writable.length) return null;

  const add = async () => {
    try { setAdding((await Directory.pickDirectoryAsync()).uri); } catch { /* the person closed the picker */ }
  };
  const run = async (b: Backup) => {
    setBusy(b.uri);
    const say = (s: string) => setNews((n) => ({ ...n, [b.uri]: s }));
    let sent = 0, skipped = 0, failed = 0, why = "";
    try {
      const root = new Directory(b.uri);
      const walk = async (dir: Directory, under: string) => {
        const at = [b.to.path, under].filter(Boolean).join("/");
        // a folder that is not there yet lists as empty or not at all
        const r = await api.browse(b.to.conn, at).catch(() => ({ entries: [] }));
        const there = new Map(r.entries.filter((e) => !e.dir).map((e) => [e.name, e.size]));
        for (const x of dir.list()) {
          const name = nameOf(x);
          if (name.startsWith(".") || failed >= 5) continue;
          if (x instanceof Directory) { await walk(x, `${under}/${name}`); continue; }
          if (there.get(name) === x.size) { skipped++; continue; }
          say(tx("Sending {0}…", [name]));
          try {
            const res = await steadily(() => x.upload(api.uploadURL(b.to.conn, b.to.path, `${under}/${name}`), {
              httpMethod: "PUT", headers: { ...authHeaders(), "Content-Type": "application/octet-stream" },
            }));
            if (res.status >= 300) throw new Error(uploadError(res));
            sent++;
          } catch (e) { failed++; why = plain((e as Error).message); }
        }
      };
      await walk(root, label(b.uri));
      say(tx("Sent {0}, already there {1}, failed {2}.", [sent, skipped, failed]) + (why && "\n" + why));
    } catch (e) { say(""); onError(e); }
    setBusy("");
  };

  return (
    <Card>
      <H2>{tx("Back up phone folders")}</H2>
      <Muted>{tx("New and changed files are sent when you tap Back up. It does not run by itself in the background, and nothing is deleted.")}</Muted>
      {list.map((b) => (
        <View key={b.uri} style={{ gap: 4 }}>
          <Text style={{ color: colors.ink, fontWeight: "700" }}>{label(b.uri)} → {[b.to.conn, b.to.path].filter(Boolean).join(" / ")}</Text>
          {!!news[b.uri] && <Muted>{news[b.uri]}</Muted>}
          <View style={{ flexDirection: "row", gap: 16, alignItems: "center" }}>
            <Button small title={tx("Back up")} busy={busy === b.uri} disabled={!!busy} onPress={() => run(b)} />
            <Pressable accessibilityRole="button" hitSlop={10} disabled={!!busy} onPress={() => keep(list.filter((x) => x.uri !== b.uri))}><Text style={{ color: colors.muted }}>{tx("Remove")}</Text></Pressable>
          </View>
        </View>
      ))}
      <Button kind="secondary" title={tx("Add a folder")} onPress={add} />
      {!!adding && <Target conns={writable} at={topOf(writable[0]!)} onClose={() => setAdding("")} onPick={(to) => { keep([...list.filter((x) => x.uri !== adding), { uri: adding, to }]); setAdding(""); }} onError={onError} />}
    </Card>
  );
}
