import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { link } from "./nav";
import "./landing.css";
import QRCode from "qrcode";
import { api, type Me } from "./api";
import LangSwitch from "./LangSwitch";
import { t, type Key } from "./i18n";

const signInErrors: Record<string, Key> = {
  failed: "The sign-in did not complete. Please try again.",
  cancelled: "The sign-in was cancelled.",
  exists: "You already have an account with this email. Enter its password once to link it; after that this button signs you in directly.",
  work: "Microsoft work and school accounts can't be used to sign in yet. Create an account with your email, then connect your work OneDrive.",
  closed: "Sign-up is closed.",
  busy: "Too many sign-ups from this address. Try again later.",
  disabled: "This user is disabled. Ask your admin.",
};

// AuthPage is the public sign-in and sign-up screen.
export function AuthPage({ mode, onDone }: { mode: "login" | "signup"; onDone: (me: Me) => void }) {
  const signup = mode === "signup";
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [type, setType] = useState<"personal" | "company">("personal");
  const [company, setCompany] = useState("");
  // A sign-in with Google or Microsoft that failed comes back with ?error=.
  const [error, setError] = useState(() => {
    const code = new URLSearchParams(window.location.search).get("error");
    return code ? t(signInErrors[code] ?? signInErrors.failed) : "";
  });
  const [providers, setProviders] = useState({ google: false, microsoft: false });
  const [busy, setBusy] = useState(false);
  useEffect(() => { api.loginProviders().then(setProviders, () => undefined); }, []);
  const signInWith = async (provider: "google" | "microsoft") => {
    if (signup && type === "company" && !company.trim()) { setError(t("Enter your company name first.")); return; }
    setBusy(true);
    setError("");
    try {
      window.location.assign((await api.loginStart(provider, signup ? type : "personal", company)).url);
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  };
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
        <h1>{signup ? t("Create your free account") : t("Welcome back")}</h1>
        <p className="muted">{signup ? t("Get started in a minute. No credit card required.") : t("Sign in to access your clouds.")}</p>
        {signup && (
          <div className="seg" role="radiogroup" aria-label={t("Account type")}>
            <button type="button" className={type === "personal" ? "on" : ""} onClick={() => setType("personal")}>{t("Personal")}</button>
            <button type="button" className={type === "company" ? "on" : ""} onClick={() => setType("company")}>{t("Company")}</button>
          </div>
        )}
        {signup && type === "company" && (
          <label>{t("Company name")}<input value={company} onChange={(e) => setCompany(e.target.value)} autoComplete="organization" required /></label>
        )}
        {(providers.google || providers.microsoft) && (
          <>
            {providers.google && <button type="button" className="btn ghost" disabled={busy} onClick={() => signInWith("google")}>{t("Continue with Google")}</button>}
            {providers.microsoft && <button type="button" className="btn ghost" disabled={busy} onClick={() => signInWith("microsoft")}>{t("Continue with Microsoft")}</button>}
            <p className="or">{t("or with your email")}</p>
          </>
        )}
        <label>{t("Email")}<input type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} autoFocus required /></label>
        <label>{signup ? t("Password (at least 12 characters)") : t("Password")}
          <input type="password" autoComplete={signup ? "new-password" : "current-password"} minLength={signup ? 12 : undefined}
            value={password} onChange={(e) => setPassword(e.target.value)} required />
        </label>
        {error && <p className="error">{error}</p>}
        <button type="submit" className="btn primary" disabled={busy}>{signup ? t("Create account") : t("Sign in")}</button>
        <p className="switch">
          {signup ? <>{t("Already have an account?")} <a {...link("/login")}>{t("Sign in")}</a></> : <>{t("Don't have an account?")} <a {...link("/signup")}>{t("Sign up free")}</a></>}
        </p>
      </form>
    </AuthShell>
  );
}

export function AuthShell({ children }: { children: ReactNode }) {
  return (
    <div className="auth-page">
      <aside className="auth-side">
        <a className="brand" {...link("/")}><span className="brand-mark" aria-hidden>⇄</span> {t("PROJECT SYNC")}</a>
        <div>
          <h2>{t("All your clouds in one place.")}</h2>
          <p>{t("Drag and drop files between OneDrive, Google Drive, Amazon S3, and more. We never store your files.")}</p>
        </div>
        <p className="small">{t("Secure connection · Optional two-factor authentication")}</p>
      </aside>
      <main className="auth-main">{children}<LangSwitch /></main>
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
      <h1>{t("Two-factor authentication")}</h1>
      {!me.mfa_enrolled && (
        <>
          <p className="muted">
            {t("Two-factor authentication is required for your account. Scan this code with Google Authenticator, Microsoft Authenticator, or a similar app:")}
          </p>
          {setup ? (
            <>
              <img className="qr" src={setup.qr} alt={t("MFA QR code")} width={200} height={200} />
              <p className="muted">{t("Can't scan it? Enter this key:")} <code>{setup.secret}</code></p>
              <p className="muted">{t("Already have a PROJECT SYNC entry in the app? Add this one as well and use the code of the new entry.")}</p>
            </>
          ) : (
            <p className="muted">{t("Preparing…")}</p>
          )}
        </>
      )}
      <label>
        {t("6-digit code from your app")}
        <input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9 ]{6,7}" value={code}
          onChange={(e) => setCode(e.target.value)} autoFocus required />
      </label>
      {error && <p className="error">{error}</p>}
      <button type="submit" className="btn primary" disabled={busy}>{t("Verify")}</button>
      <button type="button" className="link" onClick={onCancel}>{t("Sign in with a different account")}</button>
    </form>
    </AuthShell>
  );
}
