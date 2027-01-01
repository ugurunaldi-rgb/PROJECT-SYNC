import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@fontsource-variable/figtree/wght.css";
import App from "./App";
import { openInSavedLang } from "./landingText";
import "./style.css";
import { api } from "./api";
import { t } from "./i18n";

openInSavedLang();

// An invitation link: kept while the visitor looks around before signing up.
const ref = new URLSearchParams(window.location.search).get("ref");
if (ref) try { sessionStorage.setItem("invite", ref); } catch { /* storage blocked */ }
if (window.location.hash.startsWith("#confirm=")) {
  const token = window.location.hash.slice(9);
  window.history.replaceState(null, "", window.location.pathname);
  api.confirmEmail(token).then(
    () => window.alert(t("Your email address is confirmed.")),
    () => window.alert(t("This link is no longer valid.")));
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);

// Installable app (PWA): register the service worker in production builds.
if (import.meta.env.PROD && "serviceWorker" in navigator) {
  window.addEventListener("load", () => { navigator.serviceWorker.register("/sw.js").catch(() => undefined); });
}
