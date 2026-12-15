import { link } from "./nav";
import "./landing.css";

// Clouds we connect today, and those coming next. Names only: no third-party logos.
const clouds: { name: string; color: string; soon?: boolean }[] = [
  { name: "OneDrive", color: "#0078d4" },
  { name: "SharePoint", color: "#038387" },
  { name: "Google Drive", color: "#1fa463" },
  { name: "Amazon S3", color: "#ff9900" },
  { name: "Azure Blob", color: "#0089d6" },
  { name: "Google Cloud Storage", color: "#4285f4" },
  { name: "Dropbox", color: "#0061ff" },
  { name: "Box", color: "#0061d5" },
];

const features = [
  { icon: "🖱️", title: "Drag and drop", text: "Open two clouds side by side and drag a file or folder from one to the other. On your phone, just select and tap \"Send\"." },
  { icon: "🔁", title: "Scheduled sync", text: "Pair two folders and keep them in sync automatically: hourly, daily, or on any schedule you choose." },
  { icon: "⚡", title: "Cloud to cloud, directly", text: "Files stream straight between clouds without ever being downloaded to your computer." },
  { icon: "🛡️", title: "We don't store your data", text: "Your content never rests on our servers. We keep only the records needed to run transfers." },
  { icon: "🔐", title: "End-to-end encryption", text: "Optionally encrypt your backups so only your key can unlock them." },
  { icon: "👥", title: "Built for teams", text: "Grant team members access per cloud and per folder, and see every action in the audit log." },
];

const steps = [
  { n: "1", title: "Create a free account", text: "All you need is an email and a password. Choose a personal or company account." },
  { n: "2", title: "Connect your clouds", text: "Sign in with Microsoft or Google. We never see your password." },
  { n: "3", title: "Drag and drop", text: "Browse your folders, send files to any cloud, or set up a sync." },
];

const plans = [
  { name: "Free", price: "$0", note: "10 GB of transfers per month", items: ["All cloud connections", "Drag-and-drop transfers", "1 scheduled sync"], cta: "Get started" },
  { name: "Pay as you go", price: "Per GB", note: "pay only for what you transfer", items: ["Unlimited syncs", "End-to-end encryption", "Email support"], cta: "Try it free", featured: true },
  { name: "Enterprise", price: "Custom", note: "tailored to your company", items: ["Team and permission management", "Enforced two-factor authentication", "Priority support and SLA"], cta: "Contact us" },
];

const faq = [
  { q: "Are my files stored on your servers?", a: "No. Files are read from the source cloud and written directly to the destination. We only record which file was transferred and when." },
  { q: "Do I give you my cloud passwords?", a: "No. For Microsoft and Google, you sign in on their own sign-in pages. We only use the access you grant, and you can revoke it at any time." },
  { q: "What happens if the file already exists at the destination?", a: "If it's the same file, it's skipped. If a different file has the same name, it isn't overwritten; the new one is saved as \"name (2)\"." },
  { q: "What can employees at my company see?", a: "Only the clouds and folders an admin has shared with them. Permissions are set per user, as view-only or send." },
];

export function Logo() {
  return (
    <a className="brand" {...link("/")}>
      <span className="brand-mark" aria-hidden>⇄</span> PROJECT SYNC
    </a>
  );
}

function Mock() {
  const row = (icon: string, name: string, size = "") => (
    <div className="m-row"><span>{icon}</span><span className="m-name">{name}</span><span className="m-size">{size}</span></div>
  );
  return (
    <div className="mock" aria-hidden>
      <div className="m-pane">
        <div className="m-head"><span className="dot" style={{ background: "#0078d4" }} />OneDrive</div>
        {row("📁", "Projects")}
        {row("📁", "Invoices 2026")}
        <div className="m-row m-drag">{"📄"}<span className="m-name">Contract.pdf</span><span className="m-size">2.4 MB</span></div>
        {row("📄", "Presentation.pptx", "8.1 MB")}
      </div>
      <div className="m-arrow">→</div>
      <div className="m-pane">
        <div className="m-head"><span className="dot" style={{ background: "#1fa463" }} />Google Drive</div>
        <div className="m-row m-drop">{"📁"}<span className="m-name">Backups</span><span className="m-size">drop here</span></div>
        {row("📁", "Shared")}
        {row("📄", "Budget.xlsx", "640 KB")}
        <div className="m-progress"><div /></div>
      </div>
    </div>
  );
}

export default function Landing({ signedIn }: { signedIn: boolean }) {
  return (
    <div className="landing">
      <header className="l-nav">
        <Logo />
        <nav>
          <a href="#features">Features</a>
          <a href="#how-it-works">How it works</a>
          <a href="#pricing">Pricing</a>
          <a href="#faq">FAQ</a>
        </nav>
        <div className="l-actions">
          {signedIn ? <a className="btn primary" {...link("/app")}>Go to app</a> : (
            <>
              <a className="btn ghost" {...link("/login")}>Sign in</a>
              <a className="btn primary" {...link("/signup")}>Start free</a>
            </>
          )}
        </div>
      </header>

      <section className="hero">
        <div className="hero-text">
          <span className="pill">All your clouds in one place</span>
          <h1><em>Drag and drop</em> your files between clouds</h1>
          <p>OneDrive, Google Drive, Amazon S3, and more. See your folders side by side, move files in a single gesture, and set up automatic syncs when you need them.</p>
          <div className="hero-cta">
            <a className="btn primary lg" {...link(signedIn ? "/app" : "/signup")}>Create a free account</a>
            <a className="btn ghost lg" href="#how-it-works">How does it work?</a>
          </div>
          <p className="fine">No credit card required · We never store your data</p>
        </div>
        <Mock />
      </section>

      <section className="clouds">
        <p>Supported clouds</p>
        <div className="chips">
          {clouds.map((c) => (
            <span key={c.name} className={"chip" + (c.soon ? " soon" : "")}>
              <span className="dot" style={{ background: c.color }} />{c.name}{c.soon && <small>coming soon</small>}
            </span>
          ))}
        </div>
      </section>

      <section id="features" className="section">
        <h2>No complicated setup, just results</h2>
        <p className="lead">Designed for businesses and individuals alike: your first transfer takes less than a minute.</p>
        <div className="grid3">
          {features.map((f) => (
            <div key={f.title} className="feature">
              <div className="f-icon">{f.icon}</div>
              <h3>{f.title}</h3>
              <p>{f.text}</p>
            </div>
          ))}
        </div>
      </section>

      <section id="how-it-works" className="section alt">
        <h2>Get started in three steps</h2>
        <div className="steps">
          {steps.map((s) => (
            <div key={s.n} className="step"><span>{s.n}</span><h3>{s.title}</h3><p>{s.text}</p></div>
          ))}
        </div>
      </section>

      <section id="pricing" className="section">
        <h2>Pay only for what you transfer</h2>
        <p className="lead">Pricing is based on the volume of data transferred (GB). Prices are preliminary and will be finalized before launch.</p>
        <div className="plans">
          {plans.map((p) => (
            <div key={p.name} className={"plan" + (p.featured ? " featured" : "")}>
              <h3>{p.name}</h3>
              <div className="price">{p.price}</div>
              <div className="note">{p.note}</div>
              <ul>{p.items.map((i) => <li key={i}>✓ {i}</li>)}</ul>
              <a className={"btn " + (p.featured ? "primary" : "ghost")} {...link("/signup")}>{p.cta}</a>
            </div>
          ))}
        </div>
      </section>

      <section id="faq" className="section alt">
        <h2>Frequently asked questions</h2>
        <div className="faq">
          {faq.map((f) => (
            <details key={f.q}><summary>{f.q}</summary><p>{f.a}</p></details>
          ))}
        </div>
      </section>

      <section className="cta-band">
        <h2>Connect your clouds today</h2>
        <a className="btn light lg" {...link(signedIn ? "/app" : "/signup")}>Start free</a>
      </section>

      <footer className="l-foot">
        <Logo />
        <span>© {new Date().getFullYear()} PROJECT SYNC · Your files, cloud to cloud, with no copy left behind.</span>
        <a {...link("/privacy")}>Privacy policy</a>
      </footer>
    </div>
  );
}
