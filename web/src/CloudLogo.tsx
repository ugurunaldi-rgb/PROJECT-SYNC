import type { ConnKind } from "./api";

// Simplified provider marks drawn for the cloud map (24x24 viewBox), and
// each provider's color for the cloud outline.

export const kindColor: Partial<Record<ConnKind, string>> = {
  onedrive_oauth: "#0364b8", onedrive_app: "#0364b8", gdrive_oauth: "#1e8e3e", dropbox_oauth: "#0061fe", box_oauth: "#0061d5",
  s3_keys: "#e47911", s3_role: "#e47911", gcs_service_account: "#4285f4", azblob_connstr: "#0089d6", ftp_login: "#57606a", sftp_login: "#57606a",
};

export function ProviderMark({ kind, size = 34 }: { kind: ConnKind; size?: number }) {
  const svg = (body: React.ReactNode) => <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">{body}</svg>;
  switch (kind) {
    case "onedrive_oauth":
    case "onedrive_app":
      return svg(<>
        <path d="M9.5 8.2a5.2 5.2 0 0 1 9.6 2.3 3.6 3.6 0 0 1 .6 7.1H9z" fill="#0364b8" />
        <path d="M4.5 17.6a3.4 3.4 0 0 1-.4-6.8 5 5 0 0 1 9.4-1.5 4.2 4.2 0 0 1 4.6 4.2 2.9 2.9 0 0 1-.6 4.1z" fill="#28a8ea" />
      </>);
    case "gdrive_oauth":
      return svg(<>
        <path d="M8.2 3h7.6l7 12.1h-7.6z" fill="#fbbc04" />
        <path d="M8.2 3 1.2 15.1 5 21.6l7-12.1z" fill="#1e8e3e" />
        <path d="M5 21.6h14l3.8-6.5H8.8z" fill="#4285f4" />
      </>);
    case "dropbox_oauth":
      return svg(<g fill="#0061fe">
        <path d="m7 2.5-5 3.2 5 3.2 5-3.2zM17 2.5l-5 3.2 5 3.2 5-3.2zM2 12.1l5 3.2 5-3.2-5-3.2zM17 8.9l-5 3.2 5 3.2 5-3.2zM7 16.4l5 3.2 5-3.2-5-3.2z" />
      </g>);
    case "box_oauth":
      return svg(<text x="12" y="16.5" textAnchor="middle" fontFamily="Arial, sans-serif" fontWeight="700" fontSize="11" fill="#0061d5">box</text>);
    case "s3_keys":
    case "s3_role":
      return svg(<>
        <path d="M3.5 6.5 5.6 19c.2 1.4 3 2.5 6.4 2.5s6.2-1.1 6.4-2.5l2.1-12.5z" fill="#e47911" />
        <ellipse cx="12" cy="6.5" rx="8.5" ry="3" fill="#f7a64a" />
        <ellipse cx="12" cy="13" rx="3" ry="1.3" fill="#fff" opacity=".75" />
      </>);
    case "gcs_service_account":
      return svg(<>
        <path d="M7 3h10l5 9-5 9H7l-5-9z" fill="#4285f4" />
        <rect x="7.5" y="8" width="9" height="3" rx=".6" fill="#fff" />
        <rect x="7.5" y="13" width="9" height="3" rx=".6" fill="#fff" />
      </>);
    case "azblob_connstr":
      return svg(<>
        <path d="M9.6 2.8h5.2L8 21.2H2.6z" fill="#0072c6" />
        <path d="M15.2 6.6 21.4 21.2H7.6l8.3-2.6-3.6-4.5z" fill="#35a1e8" />
      </>);
    case "ftp_login":
    case "sftp_login":
      return svg(<>
        <rect x="3" y="3.5" width="18" height="7" rx="1.5" fill="#57606a" />
        <rect x="3" y="13.5" width="18" height="7" rx="1.5" fill="#8c959f" />
        <circle cx="6.5" cy="7" r="1" fill="#3fb950" />
        <circle cx="6.5" cy="17" r="1" fill="#3fb950" />
        {kind === "sftp_login" && <path d="M15 9.5v-1a2 2 0 0 1 4 0v1h.6v4.5h-5.2V9.5zm1.1 0h1.8v-1a.9.9 0 0 0-1.8 0z" fill="#1f2328" stroke="#fff" strokeWidth=".4" />}
      </>);
    default:
      return svg(<path d="M6.5 19a4.5 4.5 0 0 1-.5-9 6 6 0 0 1 11.6 1.5A3.8 3.8 0 0 1 17.5 19z" fill="#8c959f" />);
  }
}

// The cloud outline around a provider mark.
export function CloudIcon({ kind, open }: { kind: ConnKind; open?: boolean }) {
  const color = kindColor[kind] ?? "#57606a";
  return (
    <span className="cloud-icon">
      <svg viewBox="0 0 120 80" aria-hidden="true">
        <path d="M30 74h62a20 20 0 0 0 3-39.8A30 30 0 0 0 38 27 23.5 23.5 0 0 0 30 74z"
          fill={open ? color : "#fff"} fillOpacity={open ? 0.12 : 1} stroke={color} strokeWidth="3.5" strokeLinejoin="round" />
      </svg>
      <span className="cloud-mark"><ProviderMark kind={kind} /></span>
    </span>
  );
}
