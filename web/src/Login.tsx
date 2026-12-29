import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { link } from "./nav";
import "./landing.css";
import QRCode from "qrcode";
import { api, type Me } from "./api";
import Brand from "./Brand";
import { BrandLogo, brandById, readPicked } from "./brands";
import LangSwitch from "./LangSwitch";
import { appLang, t, type Key } from "./i18n";
import { privacyOf } from "./landingText";

const signInErrors: Record<string, Key> = {
  failed: "The sign-in did not complete. Please try again.",
  cancelled: "The sign-in was cancelled.",
  exists: "You already have an account with this email. Enter its password once to link it; after that this button signs you in directly.",
  work: "Microsoft work and school accounts can't be used to sign in yet. Create an account with your email, then connect your work OneDrive.",
  closed: "Sign-up is closed.",
  busy: "Too many sign-ups from this address. Try again later.",
  disabled: "This user is disabled. Ask your admin.",
  blocked: "This account is blocked. Write to info@flingsync.com.",
};

const RouteArrow = () => (
  <svg width="34" height="12" viewBox="0 0 34 12" fill="none" stroke="#3fdc86" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M1 6h30M27 2l4.5 4-4.5 4" /></svg>
);

// The sign-in providers' own marks, as their guidelines ask on such buttons.
const SignInLogo = ({ of }: { of: "google" | "microsoft" }) => (
  <svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true">
    {of === "microsoft" ? <><path fill="#f25022" d="M2 2h9.500v9.500H2z" /><path fill="#7fba00" d="M12.500 2H22v9.500h-9.500z" /><path fill="#00a4ef" d="M2 12.500h9.500V22H2z" /><path fill="#ffb900" d="M12.500 12.500H22V22h-9.500z" /></> : (
      <>
        <path fill="#4285f4" d="M23 12.300c0-.8-.1-1.500-.2-2.300H12v4.500h6.200a5.300 5.300 0 0 1-2.300 3.500v2.900h3.700c2.200-2 3.400-5 3.400-8.600z" />
        <path fill="#34a853" d="M12 23.500c3.100 0 5.700-1 7.600-2.800l-3.700-2.900a6.900 6.900 0 0 1-10.300-3.600H1.800v3a11.500 11.500 0 0 0 10.200 6.300z" />
        <path fill="#fbbc04" d="M5.600 14.200a6.900 6.900 0 0 1 0-4.400v-3H1.800a11.500 11.500 0 0 0 0 10.400z" />
        <path fill="#ea4335" d="M12 5.100c1.700 0 3.200.6 4.400 1.700l3.300-3.300A11.500 11.500 0 0 0 1.800 6.800l3.800 3A6.900 6.900 0 0 1 12 5.100z" />
      </>
    )}
  </svg>
);

// AuthPage is the public sign-in and sign-up screen.
export function AuthPage({ mode, onDone }: { mode: "login" | "signup"; onDone: (me: Me) => void }) {
  const signup = mode === "signup";
  const [picked] = useState(readPicked);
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
  // "Forgot password": ask for a link, then set the new password with it.
  const [token, setToken] = useState(() => (window.location.hash.startsWith("#reset=") ? window.location.hash.slice(7) : ""));
  const [forgot, setForgot] = useState(() => window.location.hash === "#forgot");
  const [note, setNote] = useState("");
  const recover = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (token) {
        await api.resetPassword(token, password);
        window.history.replaceState(null, "", window.location.pathname);
        setToken("");
        setForgot(false);
        setPassword("");
        setNote(t("Your new password is saved. Sign in with it."));
      } else {
        await api.forgot(email, appLang());
        setNote(t("If this address has an account, a link is on its way. It works for one hour."));
      }
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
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
  if (!signup && (forgot || token)) {
    return (
      <AuthShell>
        <form className="auth-card" onSubmit={recover}>
          <h1>{token ? t("Set a new password") : t("Forgot your password?")}</h1>
          {token ? (
            <label>{t("Password (at least 12 characters)")}
              <input type="password" autoComplete="new-password" minLength={12} value={password} onChange={(e) => setPassword(e.target.value)} autoFocus required />
            </label>
          ) : (
            <label>{t("Email")}<input type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} autoFocus required /></label>
          )}
          {error && <p className="error">{error}</p>}
          {note && <p className="muted" role="status">{note}</p>}
          <button type="submit" className="btn sun" disabled={busy}>{token ? t("Save password") : t("Send me a link")}</button>
          <button type="button" className="link" onClick={() => { setForgot(false); setToken(""); setError(""); setNote(""); window.history.replaceState(null, "", window.location.pathname); }}>{t("Back to sign in")}</button>
        </form>
      </AuthShell>
    );
  }
  return (
    <AuthShell>
      <form className="auth-card" onSubmit={submit}>
        {signup && picked && <p className="route" aria-label={`${brandById(picked.from)!.name} → ${brandById(picked.to)!.name}`}><BrandLogo id={picked.from} size={30} /><RouteArrow /><BrandLogo id={picked.to} size={30} /> <span>{t("Ready to move")}</span></p>}
        <h1>{signup ? picked ? t("Last step: open your account") : t("Create your free account") : t("Welcome back")}</h1>
        <p className="muted">{signup ? t("Free. We don't ask for a card.") : t("Sign in to access your clouds.")}</p>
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
            {providers.google && <button type="button" className="btn ghost" disabled={busy} onClick={() => signInWith("google")}><SignInLogo of="google" />{t("Continue with Google")}</button>}
            {providers.microsoft && <button type="button" className="btn ghost" disabled={busy} onClick={() => signInWith("microsoft")}><SignInLogo of="microsoft" />{t("Continue with Microsoft")}</button>}
            <p className="or">{t("or with your email")}</p>
          </>
        )}
        <label>{t("Email")}<input type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} autoFocus required /></label>
        <label>{signup ? t("Password (at least 12 characters)") : t("Password")}
          <input type="password" autoComplete={signup ? "new-password" : "current-password"} minLength={signup ? 12 : undefined}
            value={password} onChange={(e) => setPassword(e.target.value)} required />
        </label>
        {error && <p className="error">{error}</p>}
        {!signup && note && <p className="muted" role="status">{note}</p>}
        {!signup && <button type="button" className="link" onClick={() => { setForgot(true); setError(""); setNote(""); }}>{t("Forgot your password?")}</button>}
        <button type="submit" className="btn sun" disabled={busy}>{signup ? t("Create account") : t("Sign in")}</button>
        <p className="switch">
          {signup ? <>{t("Already have an account?")} <a {...link("/login")}>{t("Sign in")}</a></> : <>{t("Don't have an account?")} <a {...link("/signup")}>{t("Sign up free")}</a></>}
        </p>
        {signup && <p className="switch">{t("How we handle your data:")} <a {...link(privacyOf(appLang()))}>{t("Privacy policy")}</a></p>}
      </form>
    </AuthShell>
  );
}

export function AuthShell({ children }: { children: ReactNode }) {
  return (
    <div className="auth-page">
      <aside className="auth-side">
        <h2>{t("Our promise to early members")}</h2>
        <p>{t("Free today. If paid plans come later, the first members keep a discount for life.")}</p>
      </aside>
      <main className="auth-main"><Brand href="/" />{children}<LangSwitch /></main>
    </div>
  );
}

// MFA asks for a TOTP code; on first login it shows the QR code to enroll.
export function MFA({ me, onDone, onCancel, intro, cancelLabel }: { me: Me; onDone: (me: Me) => void; onCancel: () => void; intro?: string; cancelLabel?: string }) {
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
            {intro ?? t("Two-factor authentication is required for your account. Scan this code with Google Authenticator, Microsoft Authenticator, or a similar app:")}
          </p>
          {setup ? (
            <>
              <img className="qr" src={setup.qr} alt={t("MFA QR code")} width={200} height={200} />
              <p className="muted">{t("Can't scan it? Enter this key:")} <code>{setup.secret}</code></p>
              <p className="muted">{t("Already have a FlingSync or PROJECT SYNC entry in the app? Add this one as well and use the code of the new entry.")}</p>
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
      <button type="submit" className="btn sun" disabled={busy}>{t("Verify")}</button>
      <button type="button" className="link" onClick={onCancel}>{cancelLabel ?? t("Sign in with a different account")}</button>
    </form>
    </AuthShell>
  );
}
