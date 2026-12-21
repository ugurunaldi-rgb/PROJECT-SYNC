import { useEffect } from "react";
import { appLang, switchAppLang } from "./i18n";

// Switches the app between English and Turkish; the choice also applies to the public pages.
export default function LangSwitch() {
  const other = appLang() === "tr" ? "en" : "tr";
  // For screen readers and hyphenation; the public pages set their own language.
  useEffect(() => { document.documentElement.lang = appLang(); }, []);
  return (
    <button type="button" className="link lang-switch" lang={other} onClick={() => switchAppLang(other)}>
      {other === "tr" ? "Türkçe" : "English"}
    </button>
  );
}
