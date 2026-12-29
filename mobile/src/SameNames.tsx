import { useState } from "react";
import { FlatList, Modal, Pressable, StyleSheet, Text, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { tx } from "./i18n";
import { Button, colors, H2, Muted } from "./ui";

export type Answer = "both" | "skip" | "overwrite";
// "new": nothing is said about the name, so a file of the same size counts as
// already there and a different one is kept beside it.
type Choice = Answer | "new";
const answers: [Choice, string][] = [["new", "Skip if the same, else keep both"], ["both", "Keep both"], ["skip", "Skip"], ["overwrite", "Replace"]];

// Names already taken at the destination: one answer for all, or one each.
export function SameNames({ names, forGood, onStart, onCancel }: { names: string[]; forGood: boolean; onStart: (each: Record<string, Answer>, all?: Answer) => void; onCancel: () => void }) {
  const [each, setEach] = useState<Record<string, Choice>>(() => Object.fromEntries(names.map((n) => [n, "new" as Choice])));
  const chips = (value: Choice | undefined, set: (a: Choice) => void) => (
    <View style={st.chips}>
      {answers.map(([a, label]) => (
        <Pressable key={a} accessibilityRole="radio" accessibilityState={{ checked: value === a }} onPress={() => set(a)} style={[st.chip, value === a && st.on]}>
          <Text style={[st.text, value === a && { color: colors.bg }]}>{tx(label)}</Text>
        </Pressable>
      ))}
    </View>
  );
  const all = answers.find(([a]) => names.every((n) => each[n] === a))?.[0];
  return (
    <Modal animationType="slide" backdropColor={colors.bg} onRequestClose={onCancel}>
      <SafeAreaView style={{ flex: 1, padding: 16, gap: 12 }}>
        <H2>{tx("{0} names are already there", [names.length])}</H2>
        <Muted>{tx("For all of them:")}</Muted>
        {names.length >= 100 && <Muted>{tx("Only the first 100 are listed; the answer for all covers the rest too.")}</Muted>}
        {chips(all, (a) => setEach(Object.fromEntries(names.map((n) => [n, a]))))}
        {forGood && <Text style={{ color: colors.warn }}>{tx(" Replaced files cannot be got back in this cloud.")}</Text>}
        <FlatList data={names} keyExtractor={(n) => n} extraData={each} contentContainerStyle={{ gap: 14 }} style={{ flex: 1 }}
          renderItem={({ item }) => (
            <View style={{ gap: 6 }}>
              <Text style={st.text} numberOfLines={2}>{item}</Text>
              {chips(each[item], (a) => setEach({ ...each, [item]: a }))}
            </View>
          )} />
        <Button title={tx("Start")} onPress={() => onStart(Object.fromEntries(Object.entries(each).filter((e): e is [string, Answer] => e[1] !== "new")), all === "new" ? undefined : all)} />
        <Button kind="secondary" title={tx("Cancel")} onPress={onCancel} />
      </SafeAreaView>
    </Modal>
  );
}

const st = StyleSheet.create({
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  chip: { borderWidth: 1, borderColor: colors.field, borderRadius: 18, paddingHorizontal: 12, paddingVertical: 8 },
  on: { backgroundColor: colors.sun, borderColor: colors.sun },
  text: { color: colors.ink, fontSize: 14 },
});
