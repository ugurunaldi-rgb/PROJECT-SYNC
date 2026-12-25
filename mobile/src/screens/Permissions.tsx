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
          <H1>Permissions</H1>
          <Muted>You decide. Each one can also be changed later.</Muted>
          <Card>
            <H2>Notifications</H2>
            <Muted>Tells you when a transfer finishes or stops.</Muted>
            <Button title={notes ? "Allowed ✓" : notes === false ? "Not allowed (phone settings)" : "Allow notifications"} disabled={!!notes} onPress={() => askNotifications(notes === false).then(setNotes)} />
          </Card>
          <Card>
            <H2>Files on this phone</H2>
            <Muted>Choose a folder FlingSync may tidy up and send from. It sees only the folders you choose.</Muted>
            <Button kind="secondary" title={folder ? `${folder} ✓ Add another` : "Choose a folder"} onPress={pickFolder} />
          </Card>
          <Button title="Continue" onPress={done} />
        </ScrollView>
      </SafeAreaView>
    </Modal>
  );
}
