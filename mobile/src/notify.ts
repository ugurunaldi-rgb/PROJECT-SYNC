import { tx } from "./i18n";
import * as Notifications from "expo-notifications";
import * as SecureStore from "expo-secure-store";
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
  if (Platform.OS === "android") await Notifications.setNotificationChannelAsync("default", { name: tx("Transfers"), importance: Notifications.AndroidImportance.DEFAULT });
  let p = await Notifications.getPermissionsAsync();
  if (!p.granted && p.canAskAgain) p = await Notifications.requestPermissionsAsync();
  else if (!p.granted && openSettings) await Linking.openSettings();
  return p.granted;
}

// Which endings the person wants to hear about.
export type Tell = "all" | "stopped" | "finished";
export const getTell = async () => ((await SecureStore.getItemAsync("tell")) || "all") as Tell;
export const setTell = (t: Tell) => SecureStore.setItemAsync("tell", t);

export async function notify(title: string, body: string, stopped = false) {
  const tell = await getTell();
  if (tell !== "all" && (tell === "stopped") !== stopped) return;
  if (await notificationsOn()) await Notifications.scheduleNotificationAsync({ content: { title, body }, trigger: null });
}
