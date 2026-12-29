import { useEffect, useState } from "react";
import { Alert, Pressable, Text, View } from "react-native";
import { api } from "./api";
import { tx } from "./i18n";
import { jobs, onJobs, removeJob, runJob, running, type Job } from "./phoneJobs";
import { Button, Card, colors, H2, Muted } from "./ui";

const kind = { copy: "Copy", move: "Move", sync: "Synchronize" } as const;
const often = { "": "Only when you tap", hour: "Every hour", night: "Every day at 00:00" } as const;

// The copies, moves and syncs from this phone that are kept to run again.
export default function PhoneJobs({ onError }: { onError: (e: unknown) => void }) {
  const [list, setList] = useState<Job[]>([]);
  useEffect(() => {
    const load = () => { jobs().then(setList, () => undefined); };
    load();
    return onJobs(load);
  }, []);
  if (!list.length) return null;
  const run = (j: Job) => api.connections().then((r) => runJob(j, r.connections), onError);
  const drop = (j: Job) => Alert.alert(tx("Remove"), tx("It stops running. The files stay where they are."), [
    { text: tx("Cancel"), style: "cancel" }, { text: tx("Remove"), style: "destructive", onPress: () => { removeJob(j.id).catch(onError); } },
  ]);
  return (
    <Card>
      <H2>{tx("From this phone")}</H2>
      {list.map((j) => (
        <View key={j.id} style={{ gap: 4 }}>
          <Text style={{ color: colors.ink, fontWeight: "700" }}>{j.sources.map((s) => s.name).join(", ")} → {j.to.map((t) => [t.conn, t.path].filter(Boolean).join(" / ")).join(", ")}</Text>
          <Muted>{tx(kind[j.mode])} · {tx(often[j.every])}</Muted>
          {!!j.news && <Muted>{j.news}</Muted>}
          <View style={{ flexDirection: "row", gap: 16, alignItems: "center" }}>
            <Button small title={tx("Run now")} busy={running(j.id)} disabled={running(j.id)} onPress={() => run(j)} />
            <Pressable accessibilityRole="button" hitSlop={10} onPress={() => drop(j)}><Text style={{ color: colors.muted }}>{tx("Remove")}</Text></Pressable>
          </View>
        </View>
      ))}
    </Card>
  );
}
