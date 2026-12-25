import { useState } from "react";
import { ActivityIndicator, FlatList, Modal, Pressable, Text, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { Glyph, parent, useFolder, type Loc } from "./browse";
import { tx } from "./i18n";
import { Button, colors, H2, Muted } from "./ui";

// 1: inside the chosen folder, only some folders and files. Paths are kept
// below that folder; a ticked folder takes everything in it.
export default function OnlyPicker({ from, value, onDone, onError }: { from: Loc; value: string[]; onDone: (only: string[]) => void; onError: (e: unknown) => void }) {
  const [at, setAt] = useState(from.path);
  const [on, setOn] = useState(new Set(value));
  const { entries } = useFolder({ conn: from.conn, path: at }, onError);
  const rel = (p: string) => (from.path ? p.slice(from.path.length + 1) : p);
  const covered = (p: string) => [...on].some((c) => p.startsWith(c + "/"));
  const toggle = (p: string) => setOn((s) => {
    const n = new Set(s);
    if (!n.delete(p)) { for (const c of n) if (c.startsWith(p + "/")) n.delete(c); n.add(p); }
    return n;
  });
  const back = () => (at === from.path ? onDone([...on]) : setAt(parent(at)));
  return (
    <Modal animationType="slide" onRequestClose={back}>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg, padding: 16, gap: 10 }}>
        <H2>{tx("Choose what to copy")}</H2>
        <Muted>{[from.conn, ...at.split("/")].filter(Boolean).join(" › ")}</Muted>
        {at !== from.path && <Pressable accessibilityRole="button" hitSlop={8} onPress={back}><Text style={{ color: colors.ink, fontWeight: "600" }}>← {tx("Back one folder")}</Text></Pressable>}
        {entries === null ? <ActivityIndicator color={colors.sun} /> : (
          <FlatList data={entries} keyExtractor={(e) => e.path} extraData={on} ListEmptyComponent={<Muted>{tx("Empty folder")}</Muted>}
            renderItem={({ item: e }) => {
              const p = rel(e.path), inside = covered(p), ticked = inside || on.has(p);
              return (
                <View style={{ flexDirection: "row", alignItems: "center", gap: 12, minHeight: 48 }}>
                  <Pressable accessibilityRole="checkbox" accessibilityLabel={tx("Tick {0}", [e.name])} accessibilityState={{ checked: ticked, disabled: inside }} disabled={inside} hitSlop={12} onPress={() => toggle(p)}><Text style={{ color: inside ? colors.muted : colors.ink, fontSize: 22 }}>{ticked ? "☑" : "☐"}</Text></Pressable>
                  <Pressable accessibilityRole="button" style={{ flex: 1, flexDirection: "row", alignItems: "center", gap: 10 }} onPress={() => (e.dir ? setAt(e.path) : !inside && toggle(p))}>
                    <Glyph dir={e.dir} />
                    <Text style={{ color: colors.ink, flexShrink: 1 }} numberOfLines={1}>{e.name}</Text>
                  </Pressable>
                </View>
              );
            }} />
        )}
        <Button title={on.size ? tx("Copy {0} chosen", [on.size]) : tx("Copy everything")} onPress={() => onDone([...on])} />
      </SafeAreaView>
    </Modal>
  );
}
