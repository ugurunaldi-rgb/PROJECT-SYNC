import { serviceOf, type Service } from "./services";
import type { Connection } from "./api";

// Cloud-shaped badges with each provider's mark, for the Files cloud map.

export const brand: Record<string, { color: string; tint: string }> = {
  onedrive_oauth: { color: "#0078d4", tint: "#e6f2fb" },
  gdrive_oauth: { color: "#1a73e8", tint: "#eef4fe" },
  gphotos_oauth: { color: "#d9480f", tint: "#fdf0e8" },
  dropbox_oauth: { color: "#0061ff", tint: "#e8f0ff" },
  box_oauth: { color: "#0061d5", tint: "#e8f0fc" },
  s3_keys: { color: "#e07b00", tint: "#fff4e5" },
  s3_role: { color: "#e07b00", tint: "#fff4e5" },
  gcs_service_account: { color: "#4285f4", tint: "#eef4fe" },
  azblob_connstr: { color: "#0078d4", tint: "#e6f2fb" },
  ftp_login: { color: "#57606a", tint: "#f0f2f4" },
  sftp_login: { color: "#1a7f37", tint: "#e9f7ee" },
  webdav_login: { color: "#57606a", tint: "#f0f2f4" },
};
const fallback = { color: "#57606a", tint: "#f0f2f4" };
const brandOf = (kind?: string) => (kind && brand[kind]) || fallback;
export const connBrand = (c: Connection) => {
  const s = serviceOf(c);
  return s ? { color: s.color, tint: `color-mix(in srgb, ${s.color} 10%, white)` } : brandOf(c.kind);
};

// Services without a drawing of their own: a disc with their initials.
export function ServiceMark({ service: s }: { service: Service }) {
  if (s.id === "aws" || s.id === "azure" || s.id === "gcs") return <Mark kind={s.kind} />;
  return (
    <g>
      <circle cx="12" cy="12" r="11" fill={s.color} />
      <text x="12" y={s.short.length > 2 ? 15 : 16} textAnchor="middle" fontSize={s.short.length > 2 ? 8.5 : 11} fontWeight="700" fontFamily="Arial, sans-serif" fill="#fff">{s.short}</text>
    </g>
  );
}

// The provider mark, drawn in a 24x24 box.
export function Mark({ kind }: { kind?: string }) {
  switch (kind) {
    case "onedrive_oauth":
      return (
        <g>
          <path d="M9.5 8.2a5.6 5.6 0 0 1 10 2.6 3.8 3.8 0 0 1 .5 7.6H9.8z" fill="#0364b8" />
          <path d="M3.6 18.4a3.6 3.6 0 0 1 .3-7.2 5.7 5.7 0 0 1 10.5-1.4 4.6 4.6 0 0 1 6 5.4l-1.4 3.2z" fill="#1490df" />
          <path d="M3.6 18.4h16.1a3 3 0 0 0 1.2-.3L14 13.6l-6.3 2.3z" fill="#28a8ea" />
        </g>
      );
    case "gphotos_oauth": // a plain picture, not Google's mark
      return (
        <g>
          <rect x="1" y="3" width="22" height="18" rx="3" fill="#d9480f" />
          <circle cx="8" cy="9" r="2.2" fill="#fff" />
          <path d="m3.5 18.5 6-6 3.5 3.5 3-3 4.5 5.5z" fill="#fff" />
        </g>
      );
    case "gdrive_oauth":
      return (
        <g transform="translate(0 2)">
          <path d="M8 0h8l8 13.8h-8z" fill="#fbbc04" />
          <path d="M8 0 0 13.8 4 20.7l8-13.8z" fill="#0f9d58" />
          <path d="M4 20.7h16l4-6.9H8z" fill="#4285f4" />
        </g>
      );
    case "dropbox_oauth":
      return (
        <g fill="#0061ff" transform="translate(0 1)">
          <path d="M6 1 0 4.8l6 3.8 6-3.8zM18 1l-6 3.8 6 3.8 6-3.8zM0 12.4l6 3.8 6-3.8-6-3.8zM18 8.6l-6 3.8 6 3.8 6-3.8zM6 17.4l6 3.8 6-3.8-6-3.8z" />
        </g>
      );
    case "box_oauth":
      return <text x="12" y="17" textAnchor="middle" fontSize="13" fontWeight="800" fontFamily="Arial, sans-serif" fill="#0061d5">box</text>;
    case "s3_keys":
    case "s3_role":
      return (
        <g>
          <path d="M3 5h18l-2.2 15a2 2 0 0 1-2 1.7H7.2a2 2 0 0 1-2-1.7z" fill="#e07b00" />
          <ellipse cx="12" cy="5" rx="9" ry="2.6" fill="#ffb24d" />
          <text x="12" y="17" textAnchor="middle" fontSize="7" fontWeight="700" fontFamily="Arial, sans-serif" fill="#fff">S3</text>
        </g>
      );
    case "gcs_service_account":
      return (
        <g>
          <path d="M7 2h10l5 10-5 10H7L2 12z" fill="#4285f4" />
          <rect x="7" y="8" width="10" height="3" rx="1" fill="#fff" />
          <rect x="7" y="13" width="10" height="3" rx="1" fill="#aecbfa" />
        </g>
      );
    case "azblob_connstr":
      return (
        <g>
          <path d="M9.5 2h5L7 22H2z" fill="#0f6cbd" />
          <path d="M14.5 2 22 22H8.5l6-3.2-3.2-5z" fill="#28a8ea" />
        </g>
      );
    case "ftp_login":
    case "sftp_login":
      return (
        <g>
          <rect x="3" y="3" width="18" height="7" rx="1.5" fill={brandOf(kind).color} />
          <rect x="3" y="12" width="18" height="7" rx="1.5" fill={brandOf(kind).color} opacity=".75" />
          <circle cx="7" cy="6.5" r="1.2" fill="#fff" />
          <circle cx="7" cy="15.5" r="1.2" fill="#fff" />
          {kind === "sftp_login" && <path d="M16 14.5v-1.3a2 2 0 0 1 4 0v1.3h.8v5h-5.6v-5zm1 0h2v-1.3a1 1 0 0 0-2 0z" fill="#1f2328" />}
        </g>
      );
    default:
      return <path d="M7 19a5 5 0 0 1-.6-10A6.5 6.5 0 0 1 19 9.5 4.8 4.8 0 0 1 18 19z" fill="#8c959f" />;
  }
}

const cloudPath = "M30 76C14 76 5 64 9 51c3-10 12-15 21-14 2-16 17-27 33-25 13 1 22 10 25 20 15-2 28 9 28 23 0 12-10 21-22 21z";

// A cloud outline in the provider's colour with its mark inside.
export function CloudBadge({ conn, active, size = 120 }: { conn: Connection; active?: boolean; size?: number }) {
  const b = connBrand(conn);
  const s = serviceOf(conn);
  return (
    <svg className={"cloud-badge" + (active ? " active" : "")} width={size} height={(size * 84) / 120} viewBox="0 0 120 84" aria-hidden="true">
      <path d={cloudPath} style={{ fill: b.tint }} stroke={b.color} strokeWidth={active ? 4 : 3} strokeLinejoin="round" />
      <g transform="translate(43 35) scale(1.45)">{s ? <ServiceMark service={s} /> : <Mark kind={conn.kind} />}</g>
    </svg>
  );
}
