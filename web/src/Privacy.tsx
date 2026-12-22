import "./landing.css";
import { Logo } from "./Landing";
import { link } from "./nav";

// Privacy policy (website, app store listings and the mobile apps link here).
const updated = "December 21, 2026";

export default function Privacy() {
  const contact = `privacy@${window.location.hostname.replace(/^(www|app)\./, "")}`;
  return (
    <div className="landing">
      <header className="l-nav">
        <Logo />
        <div className="l-actions"><a className="btn ghost" {...link("/login")}>Sign in</a></div>
      </header>
      <main className="legal">
        <h1>Privacy policy</h1>
        <p className="fine">Last updated {updated}</p>
        <p>PROJECT SYNC moves and synchronizes files between the cloud storage accounts you connect (for example OneDrive, Google Drive, Dropbox, Box, Amazon S3 and other S3-compatible storage, or your own Nextcloud, WebDAV or FTP/SFTP server). This policy explains what we store, why, and how to delete it. It applies to the website, the web app and the PROJECT SYNC apps for Android and iOS.</p>

        <h2>Your files</h2>
        <p>File contents stream from one of your clouds to another through our servers and are never stored by us. We keep only metadata needed to sync: file and folder names and paths, sizes, modification times and checksums, so that the next run copies only what changed.</p>

        <h2>What we store</h2>
        <ul>
          <li><strong>Account:</strong> your email address, a salted password hash (or, if you sign in with Google or Microsoft, your user ID there), your company or account name, your role, and (if enabled) your two-step verification secret, encrypted.</li>
          <li><strong>Cloud connections:</strong> the access tokens or keys you grant, encrypted at rest. We never see your cloud passwords when you sign in with Microsoft, Google, Dropbox or Box.</li>
          <li><strong>Syncs and transfers:</strong> the folders you chose, schedules, run history, errors and the amount of data transferred (shown to you as usage).</li>
          <li><strong>Security records:</strong> sign-ins and changes, with time and IP address, in your account's audit log.</li>
        </ul>
        <p>The apps store your sign-in session in the device's secure storage. We do not use advertising, tracking or analytics SDKs, and we do not sell or share your data for advertising.</p>

        <h2>Who processes data</h2>
        <p>Your cloud providers receive requests made on your behalf through their official APIs. Our hosting provider runs the servers and database. Nobody else receives your data unless the law requires it.</p>

        <h2>Security</h2>
        <p>Connections use HTTPS. Credentials and secrets are encrypted with keys kept separate from the database. Access within a company is limited to the clouds and folders an admin grants.</p>

        <h2>Keeping and deleting data</h2>
        <p>We keep your data while your account exists. You can disconnect a cloud at any time, which deletes its stored credentials. To delete your account, open <strong>Account → Delete account</strong> in the app or on the website. If you are the last user of an account, its syncs, connections, usage and audit records are deleted with it. Files in your clouds are never touched.</p>

        <h2>Your rights</h2>
        <p>You can access, correct, export or delete your personal data. Contact us at <a href={`mailto:${contact}`}>{contact}</a>.</p>

        <h2>Changes</h2>
        <p>If this policy changes, we update the date above and tell account owners about significant changes by email or in the app.</p>
      </main>
      <footer className="l-foot"><Logo /><span>© {new Date().getFullYear()} PROJECT SYNC</span></footer>
    </div>
  );
}
