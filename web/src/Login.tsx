import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { link } from "./nav";
import "./landing.css";
import QRCode from "qrcode";
import { api, type Me } from "./api";

// AuthPage is the public sign-in and sign-up screen.
export function AuthPage({ mode, onDone }: { mode: "login" | "signup"; onDone: (me: Me) => void }) {
  const signup = mode === "signup";
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [type, setType] = useState<"personal" | "company">("personal");
  const [company, setCompany] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      onDone(signup ? await api.signup(email, password, type, company) : await api.login(email, password));
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <AuthShell>
      <form className="auth-card" onSubmit={submit}>
        <h1>{signup ? "Ücretsiz hesap açın" : "Tekrar hoş geldiniz"}</h1>
        <p className="muted">{signup ? "Bir dakikada başlayın; kredi kartı gerekmez." : "Bulutlarınıza erişmek için giriş yapın."}</p>
        {signup && (
          <div className="seg" role="radiogroup" aria-label="Hesap türü">
            <button type="button" className={type === "personal" ? "on" : ""} onClick={() => setType("personal")}>Kişisel</button>
            <button type="button" className={type === "company" ? "on" : ""} onClick={() => setType("company")}>Şirket</button>
          </div>
        )}
        {signup && type === "company" && (
          <label>Şirket adı<input value={company} onChange={(e) => setCompany(e.target.value)} autoComplete="organization" required /></label>
        )}
        <label>E-posta<input type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} autoFocus required /></label>
        <label>Parola{signup && " (en az 12 karakter)"}
          <input type="password" autoComplete={signup ? "new-password" : "current-password"} minLength={signup ? 12 : undefined}
            value={password} onChange={(e) => setPassword(e.target.value)} required />
        </label>
        {error && <p className="error">{error}</p>}
        <button type="submit" className="btn primary" disabled={busy}>{signup ? "Hesap oluştur" : "Giriş yap"}</button>
        <p className="switch">
          {signup ? <>Hesabınız var mı? <a {...link("/giris")}>Giriş yapın</a></> : <>Hesabınız yok mu? <a {...link("/kayit")}>Ücretsiz kaydolun</a></>}
        </p>
      </form>
    </AuthShell>
  );
}

export function AuthShell({ children }: { children: ReactNode }) {
  return (
    <div className="auth-page">
      <aside className="auth-side">
        <a className="brand" {...link("/")}><span className="brand-mark" aria-hidden>⇄</span> PROJECT SYNC</a>
        <div>
          <h2>Tüm bulutlarınız tek ekranda.</h2>
          <p>OneDrive, Google Drive, Amazon S3 ve daha fazlası arasında dosyalarınızı sürükleyip bırakın. Dosyalarınız bizde saklanmaz.</p>
        </div>
        <p className="small">Güvenli bağlantı · İsteğe bağlı iki adımlı doğrulama</p>
      </aside>
      <main className="auth-main">{children}</main>
    </div>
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
    <AuthShell>
    <form className="auth-card" onSubmit={submit}>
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
      <button type="submit" className="btn primary" disabled={busy}>Doğrula</button>
      <button type="button" className="link" onClick={onCancel}>Farklı hesapla giriş</button>
    </form>
    </AuthShell>
  );
}
