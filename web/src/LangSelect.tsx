import { langs, type Lang } from "./landingText";

export default function LangSelect({ className, label, value, onPick }: { className: string; label: string; value: Lang; onPick: (l: Lang) => void }) {
  return (
    <select className={className} aria-label={label} value={value} onChange={(e) => onPick(e.target.value as Lang)}>
      {langs.map((l) => <option key={l.code} value={l.code} lang={l.code}>{l.name}</option>)}
    </select>
  );
}
