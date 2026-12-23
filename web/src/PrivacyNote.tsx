import { t } from "./i18n";

// One short promise, shown wherever files are moved.
export default function PrivacyNote() {
  return <p className="muted privacy-note">{t("We never see the contents of your files. We only keep a record of details such as file and folder names, paths and sizes.")}</p>;
}
