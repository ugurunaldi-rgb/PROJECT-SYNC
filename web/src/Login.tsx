import { useEffect, useState, type FormEvent } from "react";
import QRCode from "qrcode";
import { api, type Me } from "./api";

export function Login({ onDone }: { onDone: (me: Me) => void }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      onDone(await api.login(email, password));
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="card login" onSubmit={submit}>
      <h1>PROJECT SYNC</h1>
      <label>
        E-posta
        <input type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} autoFocus required />
      </label>
      <label>
        Parola
        <input type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
      </label>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>Giriş</button>
    </form>
  );
}

// MFA asks for a TOTP code; on first login it shows the QR code to enroll.
export function MFA({ me, onDone, onCancel }: { me: Me; onDone: (me: Me) => void; onCancel: () => void }) {
  const [setup, setSetup] = useState<{ secret: string; qr: string } | null>(null);
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (me.mfa_enrolled) return;
    api.mfaSetup().then(
      async ({ secret, uri }) => setSetup({ secret, qr: await QRCode.toDataURL(uri, { margin: 1, width: 200 }) }),
      (e: Error) => setError(e.message),
    );
  }, [me.mfa_enrolled]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      onDone(await api.mfaVerify(code));
    } catch (err) {
      setError((err as Error).message);
      setCode("");
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="card login" onSubmit={submit}>
      <h1>İki adımlı doğrulama</h1>
      {!me.mfa_enrolled && (
        <>
          <p className="muted">
            Hesabınız için iki adımlı doğrulama zorunlu. Google Authenticator, Microsoft Authenticator veya benzeri bir
            uygulamayla bu kodu okutun:
          </p>
          {setup ? (
            <>
              <img className="qr" src={setup.qr} alt="MFA QR kodu" width={200} height={200} />
              <p className="muted">Okutamıyorsanız anahtar: <code>{setup.secret}</code></p>
            </>
          ) : (
            <p className="muted">Hazırlanıyor…</p>
          )}
        </>
      )}
      <label>
        Uygulamadaki 6 haneli kod
        <input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9 ]{6,7}" value={code}
          onChange={(e) => setCode(e.target.value)} autoFocus required />
      </label>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>Doğrula</button>
      <button type="button" className="link" onClick={onCancel}>Farklı hesapla giriş</button>
    </form>
  );
}
