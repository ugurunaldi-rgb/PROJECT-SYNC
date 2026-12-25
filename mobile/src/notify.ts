import * as Notifications from "expo-notifications";
import { Linking, Platform } from "react-native";

Notifications.setNotificationHandler({
  handleNotification: async () => ({ shouldShowBanner: true, shouldShowList: true, shouldPlaySound: false, shouldSetBadge: false }),
});

export async function notificationsOn() {
  return (await Notifications.getPermissionsAsync()).granted;
}

// Asks Android (or iOS) for the permission; once the person has refused for
// good, only the phone's settings can turn it on, so open them.
export async function askNotifications(openSettings = false) {
  if (Platform.OS === "android") await Notifications.setNotificationChannelAsync("default", { name: "Transfers", importance: Notifications.AndroidImportance.DEFAULT });
  let p = await Notifications.getPermissionsAsync();
  if (!p.granted && p.canAskAgain) p = await Notifications.requestPermissionsAsync();
  else if (!p.granted && openSettings) await Linking.openSettings();
  return p.granted;
}

export async function notify(title: string, body: string) {
  if (await notificationsOn()) await Notifications.scheduleNotificationAsync({ content: { title, body }, trigger: null });
}
