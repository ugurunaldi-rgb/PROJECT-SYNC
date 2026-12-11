import { useEffect, useState } from "react";
import { api, type AuditEntry } from "./api";

const labels: Record<string, string> = {
  "login.password": "Parola ile giriş", "login.fail": "Hatalı giriş", "login.mfa": "MFA doğrulandı",
  "login.mfa_fail": "Hatalı MFA kodu", "mfa.enroll": "MFA kuruldu", "pair.create": "Çift eklendi",
  "pair.update": "Çift güncellendi", "pair.delete": "Çift silindi", "pair.run": "Çalıştırma kuyruğa alındı",
  "user.create": "Kullanıcı eklendi", "user.update": "Kullanıcı güncellendi", "user.delete": "Kullanıcı silindi",
  "user.reset_mfa": "MFA sıfırlandı", "user.password": "Parola değişti",
  "connection.create": "Bağlantı eklendi", "connection.delete": "Bağlantı silindi",
  "connection.oauth_start": "Microsoft oturumu başlatıldı", "connection.oauth_fail": "Microsoft oturumu başarısız",
};

export default function Audit({ onError }: { onError: (e: unknown) => void }) {
  const [entries, setEntries] = useState<AuditEntry[] | null>(null);
  useEffect(() => { api.audit().then(setEntries, onError); }, [onError]);
  return (
    <section className="card">
      <h2>Denetim kaydı</h2>
      {!entries ? <p className="muted">Yükleniyor…</p> : (
        <table>
          <thead><tr><th>Zaman</th><th>Kim</th><th>İşlem</th><th>Hedef</th><th>IP</th></tr></thead>
          <tbody>
            {entries.map((e) => (
              <tr key={e.id}>
                <td>{new Date(e.at).toLocaleString("tr-TR")}</td>
                <td>{e.actor}</td>
                <td>{labels[e.action] ?? e.action}</td>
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
