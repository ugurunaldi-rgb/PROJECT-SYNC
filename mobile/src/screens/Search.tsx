import { tx } from "../i18n";
import { plain } from "../plain";
import { useState } from "react";
import { ActivityIndicator, FlatList, Modal, Pressable, StyleSheet, Text, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { api, type Found } from "../api";
import { Glyph, st as bs } from "../browse";
import { Button, colors, ErrorText, Field, Muted } from "../ui";

// Search by file or folder name in every connected cloud.
export default function Search({ onClose, onOpen }: { onClose: () => void; onOpen: (f: Found) => void }) {
  const [q, setQ] = useState("");
  const [found, setFound] = useState<{ results: Found[]; failed: string[] } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const sorted = [...(found?.results ?? [])].sort((a, b) => a.connection.localeCompare(b.connection));
  const run = async () => {
    if (q.trim().length < 2 || busy) return;
    setBusy(true);
    setError("");
    try { setFound(await api.search(q.trim())); } catch (e) { setError(plain((e as Error).message)); }
    setBusy(false);
  };
  return (
    <Modal animationType="slide" onRequestClose={onClose}>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}>
        <View style={st.head}>
          <Pressable accessibilityRole="button" hitSlop={12} onPress={onClose}><Text style={st.link}>{tx("← Back")}</Text></Pressable>
          <Field label={tx("Search all clouds")} value={q} onChangeText={setQ} onSubmitEditing={run} returnKeyType="search" autoFocus autoCapitalize="none" />
          <Button title={tx("Search")} onPress={run} busy={busy} disabled={q.trim().length < 2} />
          <ErrorText text={error} />
          {found?.failed.length ? <Muted style={{ color: colors.warn }}>{tx("Not searched: {0}", [found.failed.join(", ")])}</Muted> : null}
        </View>
        {busy ? <ActivityIndicator color={colors.sun} style={{ margin: 24 }} /> : (
          <FlatList removeClippedSubviews={false} data={sorted} keyExtractor={(e) => `${e.connection}\n${e.path}`} keyboardShouldPersistTaps="handled"
            ListEmptyComponent={found ? <Muted style={{ padding: 16 }}>{tx("Nothing found.")}</Muted> : undefined}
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
      </SafeAreaView>
    </Modal>
  );
}

const st = StyleSheet.create({
  head: { padding: 16, gap: 10 },
  link: { color: colors.link, fontSize: 16, fontWeight: "600" },
  cloud: { color: colors.sun, fontSize: 14, fontWeight: "700", paddingHorizontal: 16, paddingTop: 14, paddingBottom: 4 },
  name: { color: colors.ink, fontSize: 16, fontWeight: "500" },
});
