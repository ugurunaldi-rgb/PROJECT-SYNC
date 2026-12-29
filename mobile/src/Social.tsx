import { Image, Linking, Pressable, Text, View } from "react-native";
import { tx } from "./i18n";
import { Card, H2, colors } from "./ui";

// FlingSync's own channels. The same list stands on the website (web/src/Social.tsx).
const channels = [
  { name: "YouTube", icon: require("../assets/social/youtube.png"), url: "https://www.youtube.com/channel/UC_c2DWT6cVFICK7VlyqMdug" },
  { name: "LinkedIn", icon: require("../assets/social/linkedin.png"), url: "https://www.linkedin.com/company/flingsync/" },
  { name: "Facebook", icon: require("../assets/social/facebook.png"), url: "https://www.facebook.com/profile.php?id=61598390963123" },
  { name: "Instagram", icon: require("../assets/social/instagram.png"), url: "https://www.instagram.com/flingsync/" },
];

export default function Social() {
  return (
    <Card>
      <H2>{tx("Social media")}</H2>
      <Image source={require("../assets/social/banner.jpg")} style={{ width: "100%", height: undefined, aspectRatio: 1707 / 282, borderRadius: 12 }} />
      {channels.map((c) => (
        <Pressable key={c.name} accessibilityRole="link" onPress={() => Linking.openURL(c.url).catch(() => {})} style={{ flexDirection: "row", alignItems: "center", gap: 12, minHeight: 48 }}>
          <View style={{ width: 40, height: 40, borderRadius: 10, backgroundColor: "#fff", alignItems: "center", justifyContent: "center" }}>
            <Image source={c.icon} style={{ width: 28, height: 28 }} />
          </View>
          <Text style={{ color: colors.ink, fontSize: 16, fontWeight: "600" }}>{c.name}</Text>
        </Pressable>
      ))}
    </Card>
  );
}
