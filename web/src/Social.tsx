import type { Lang } from "./landingText";
import banner from "./img/social/banner.jpg";
import youtube from "./img/social/youtube.png";
import linkedin from "./img/social/linkedin.png";
import facebook from "./img/social/facebook.png";
import instagram from "./img/social/instagram.png";

// FlingSync's own channels. The same list stands in the app (mobile/src/Social.tsx).
const channels = [
  { name: "YouTube", icon: youtube, url: "https://www.youtube.com/channel/UC_c2DWT6cVFICK7VlyqMdug" },
  { name: "LinkedIn", icon: linkedin, url: "https://www.linkedin.com/company/flingsync/" },
  { name: "Facebook", icon: facebook, url: "https://www.facebook.com/profile.php?id=61598390963123" },
  { name: "Instagram", icon: instagram, url: "https://www.instagram.com/flingsync/" },
];
const heading: Record<Lang, string> = { en: "Social media", tr: "Sosyal medya", es: "Redes sociales", it: "Social media", de: "Soziale Medien" };

export default function Social({ lang }: { lang: Lang }) {
  return (
    <section className="social" aria-labelledby="social-title">
      <h2 id="social-title">{heading[lang]}</h2>
      <img className="social-banner" src={banner} alt="" width="1707" height="282" loading="lazy" />
      <ul>
        {channels.map((c) => (
          <li key={c.name}><a href={c.url} target="_blank" rel="noreferrer"><img src={c.icon} alt="" width="28" height="28" />{c.name}</a></li>
        ))}
      </ul>
    </section>
  );
}
