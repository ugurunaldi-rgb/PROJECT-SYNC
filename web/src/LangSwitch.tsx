import { useEffect } from "react";
import { appLang, switchAppLang, t } from "./i18n";
import LangSelect from "./LangSelect";

// Switches the app's language; the choice also applies to the public pages.
export default function LangSwitch() {
  // For screen readers and hyphenation; the public pages set their own language.
  useEffect(() => { document.documentElement.lang = appLang(); }, []);
  return <LangSelect className="lang-switch" label={t("Language")} value={appLang()} onPick={switchAppLang} />;
}
