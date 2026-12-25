import { tx } from "../i18n";
import * as SecureStore from "expo-secure-store";
import { Directory } from "expo-file-system";
import { useEffect, useState } from "react";
import { Modal, ScrollView } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { askNotifications } from "../notify";
import { Button, Card, colors, H1, H2, Muted } from "../ui";
import { addPhoneFolder } from "./Phone";

const ASKED = "ps.asked";

// Shown once, the first time the app is used: what it may do is up to the person.
export default function Permissions() {
  const [show, setShow] = useState(false);
  const [notes, setNotes] = useState<boolean | null>(null);
  const [folder, setFolder] = useState("");
  useEffect(() => { SecureStore.getItemAsync(ASKED).then((v) => setShow(!v)); }, []);
  const done = () => { setShow(false); SecureStore.setItemAsync(ASKED, "1"); };
  const pickFolder = async () => {
    try {
      const d = await Directory.pickDirectoryAsync();
      addPhoneFolder(d.uri);
      setFolder(d.name);
    } catch { /* the person closed the picker */ }
  };
  if (!show) return null;
  return (
    <Modal animationType="slide" onRequestClose={done}>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}>
        <ScrollView contentContainerStyle={{ padding: 16, gap: 16 }}>
          <H1>{tx("Permissions")}</H1>
          <Muted>{tx("You decide. Each one can also be changed later.")}</Muted>
          <Card>
            <H2>{tx("Notifications")}</H2>
            <Muted>{tx("Tells you when a transfer finishes or stops.")}</Muted>
            <Button title={notes ? tx("Allowed ✓") : notes === false ? tx("Not allowed (phone settings)") : tx("Allow notifications")} disabled={!!notes} onPress={() => askNotifications(notes === false).then(setNotes)} />
          </Card>
          <Card>
            <H2>{tx("Files on this phone")}</H2>
            <Muted>{tx("Choose a folder FlingSync may tidy up and send from. It sees only the folders you choose.")}</Muted>
            <Button kind="secondary" title={folder ? tx("{0} ✓ Add another", [folder]) : tx("Choose a folder")} onPress={pickFolder} />
          </Card>
          <Button title={tx("Continue")} onPress={done} />
        </ScrollView>
      </SafeAreaView>
    </Modal>
  );
}
