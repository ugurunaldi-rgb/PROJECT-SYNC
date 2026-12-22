import { useEffect, useState } from "react";
import { api, type AuditEntry } from "./api";
import { locale, t, type Key } from "./i18n";

const labels: Record<string, Key> = {
  "login.password": "Signed in with password", "login.fail": "Failed sign-in", "login.mfa": "MFA verified",
  "login.mfa_fail": "Invalid MFA code", "mfa.enroll": "MFA set up", "pair.create": "Pair added",
  "pair.update": "Pair updated", "pair.delete": "Pair deleted", "pair.run": "Run queued",
  "user.create": "User added", "user.update": "User updated", "user.delete": "User deleted",
  "user.reset_mfa": "MFA reset", "user.link": "Google or Microsoft sign-in linked", "user.password": "Password changed",
  "connection.create": "Connection added", "connection.delete": "Connection deleted",
  "connection.oauth_start": "Microsoft sign-in started", "connection.oauth_fail": "Microsoft sign-in failed",
};

export default function Audit({ onError }: { onError: (e: unknown) => void }) {
  const [entries, setEntries] = useState<AuditEntry[] | null>(null);
  useEffect(() => { api.audit().then(setEntries, onError); }, [onError]);
  return (
    <section className="card">
      <h2>{t("Audit log")}</h2>
      {!entries ? <p className="muted">{t("Loading…")}</p> : (
        <table>
          <thead><tr><th>{t("Time")}</th><th>{t("User")}</th><th>{t("Action")}</th><th>{t("Target")}</th><th>{t("IP")}</th></tr></thead>
          <tbody>
            {entries.map((e) => (
              <tr key={e.id}>
                <td>{new Date(e.at).toLocaleString(locale())}</td>
                <td>{e.actor}</td>
                <td>{labels[e.action] ? t(labels[e.action]) : e.action}</td>
                <td className="uri">{e.target}</td>
                <td>{e.ip}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
