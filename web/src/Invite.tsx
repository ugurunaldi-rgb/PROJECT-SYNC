import { useEffect, useState } from "react";
import { api, type Invites } from "./api";
import { t } from "./i18n";

const gb = (b: number) => `${Math.round(b / 1e9)} GB`;

// The account's invitation link and what it has earned.
export default function Invite({ onError }: { onError: (e: unknown) => void }) {
  const [v, setV] = useState<Invites | null>(null);
  const [copied, setCopied] = useState(false);
  useEffect(() => { api.invite().then(setV, onError); }, [onError]);
  if (!v) return null;
  const link = `${window.location.origin}/signup?ref=${v.code}`;
  return (
    <section className="card">
      <h2>{t("Invite a friend")}</h2>
      <p className="muted">{t("You and your friend each get 5 GB more every month, up to {max}. It counts once they confirm their email and move 100 MB.", { max: gb(v.max_bytes) })}</p>
      <label><input readOnly value={link} onFocus={(e) => e.target.select()} aria-label={t("Invite a friend")} /></label>
      <div className="row">
        <button type="button" className="btn" onClick={() => navigator.clipboard.writeText(link).then(() => setCopied(true), onError)}>{copied ? t("Link copied") : t("Copy link")}</button>
        <span className="muted">{t("{joined} joined, {counted} counted: +{bonus} a month", { joined: v.joined, counted: v.counted, bonus: gb(v.bonus_bytes) })}</span>
      </div>
    </section>
  );
}
