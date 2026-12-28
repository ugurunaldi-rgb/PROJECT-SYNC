import { tx } from "../i18n";
import { plain } from "../plain";
import { useEffect, useState } from "react";
import { ActivityIndicator, FlatList, Modal, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { api, browsable, type Found } from "../api";
import { Glyph, st as bs } from "../browse";
import { Button, colors, ErrorText, Field, Muted } from "../ui";

// Search by file or folder name, in every connected cloud or in the one picked.
// Without onClose it is a tab of its own; with it, a sheet over the files.
export default function Search({ onClose, onOpen }: { onClose?: () => void; onOpen: (f: Found) => void }) {
  const [q, setQ] = useState("");
  const [clouds, setClouds] = useState<string[]>([]);
  const [only, setOnly] = useState("");
  useEffect(() => { api.connections().then((r) => setClouds(r.connections.filter((c) => browsable(c.kind)).map((c) => c.name)), (e) => setError(plain((e as Error).message))); }, []);
  const [found, setFound] = useState<{ results: Found[]; failed: string[]; slow?: string[] } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const sorted = [...(found?.results ?? [])].sort((a, b) => a.connection.localeCompare(b.connection));
  const run = async (cloud = only) => {
    if (q.trim().length < 2 || busy) return;
    setBusy(true);
    setError("");
    setFound(null);
    try { setFound(await api.search(q.trim(), cloud)); } catch (e) { setError(plain((e as Error).message)); }
    setBusy(false);
  };
  const pick = (cloud: string) => {
    if (busy) return;
    setOnly(cloud);
    if (found) run(cloud);
  };
  const body = (
        <View style={{ flex: 1, backgroundColor: colors.bg }}>
        <View style={st.head}>
          {onClose && <Pressable accessibilityRole="button" hitSlop={12} onPress={onClose}><Text style={st.link}>{tx("← Back")}</Text></Pressable>}
          {clouds.length > 1 && (
            <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 8 }}>
              {["", ...clouds].map((c) => (
                <Pressable key={c} accessibilityRole="button" accessibilityState={{ selected: only === c }} onPress={() => pick(c)} style={[st.chip, only === c && { borderColor: colors.sun }]}>
                  <Text style={[st.name, only === c && { color: colors.sun, fontWeight: "700" }]}>{c || tx("All clouds")}</Text>
                </Pressable>
              ))}
            </ScrollView>
          )}
          <Field label={only ? tx("Search in {0}", [only]) : tx("Search all clouds")} value={q} onChangeText={setQ} onSubmitEditing={() => run()} returnKeyType="search" autoFocus={!!onClose} autoCapitalize="none" />
          <Button title={tx("Search")} onPress={() => run()} busy={busy} disabled={q.trim().length < 2} />
          <ErrorText text={error} />
          {found?.slow?.length ? <Muted style={{ color: colors.warn }}>{tx("{0} did not finish in time. Try again, or search one cloud at a time.", [found.slow.join(", ")])}</Muted> : null}
          {found?.failed.length ? <Muted style={{ color: colors.warn }}>{tx("Not searched: {0}", [found.failed.join(", ")])}</Muted> : null}
        </View>
        {busy ? <ActivityIndicator color={colors.sun} style={{ margin: 24 }} /> : (
          <FlatList removeClippedSubviews={false} data={sorted} keyExtractor={(e) => `${e.connection}\n${e.path}`} keyboardShouldPersistTaps="handled"
            ListEmptyComponent={found && !found.failed.length && !found.slow?.length ? <Muted style={{ padding: 16 }}>{tx("Nothing found.")}</Muted> : undefined}
            renderItem={({ item, index }) => (
              <View>
              {sorted[index - 1]?.connection !== item.connection && <Text style={st.cloud}>{item.connection}</Text>}
              <Pressable accessibilityRole="button" onPress={() => onOpen(item)} style={[bs.item, { paddingVertical: 6 }]}>
                <Glyph dir={item.dir} />
                <View style={{ flex: 1 }}>
                  <Text style={st.name} numberOfLines={1}>{item.name}</Text>
                  <Muted style={{ fontSize: 12 }}>{item.path.split("/").slice(0, -1).join(" › ") || tx("Home")}</Muted>
                </View>
              </Pressable>
              </View>
            )} />
        )}
        </View>
  );
  if (!onClose) return body;
  return (
    <Modal animationType="slide" onRequestClose={onClose}>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}>{body}</SafeAreaView>
    </Modal>
  );
}

const st = StyleSheet.create({
  head: { padding: 16, gap: 10 },
  link: { color: colors.link, fontSize: 16, fontWeight: "600" },
  chip: { minHeight: 40, justifyContent: "center", paddingHorizontal: 14, borderRadius: 10, borderWidth: 2, borderColor: colors.muted },
  cloud: { color: colors.sun, fontSize: 14, fontWeight: "700", paddingHorizontal: 16, paddingTop: 14, paddingBottom: 4 },
  name: { color: colors.ink, fontSize: 16, fontWeight: "500" },
});
