import { tx } from "./i18n";
import { useState } from "react";
import { Pressable, Text, View } from "react-native";
import { api } from "./api";
import { plain } from "./plain";
import { Button, colors, ErrorText, Field } from "./ui";

// "New folder" where the person is looking.
export default function NewFolder({ conn, path, onDone }: { conn: string; path: string; onDone: () => void }) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  if (!open) return <Pressable accessibilityRole="button" hitSlop={8} onPress={() => setOpen(true)}><Text style={{ color: colors.ink, fontSize: 15, fontWeight: "600", textDecorationLine: "underline" }}>{tx("+ New folder")}</Text></Pressable>;
  const make = async () => {
    setBusy(true);
    setError("");
    try { await api.newFolder(conn, path, name.trim()); setOpen(false); setName(""); onDone(); }
    catch (e) { setError(plain((e as Error).message)); }
    setBusy(false);
  };
  return (
    <View style={{ gap: 8 }}>
      <Field label={tx("Folder name")} value={name} onChangeText={setName} onSubmitEditing={make} autoFocus maxLength={100} />
      <ErrorText text={error} />
      <Button small title={tx("Create folder")} onPress={make} busy={busy} disabled={!name.trim()} />
      <Button small kind="secondary" title={tx("Cancel")} onPress={() => setOpen(false)} />
    </View>
  );
}
