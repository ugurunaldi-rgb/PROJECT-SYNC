import type { Connection, ConnKind } from "./api";
import type { Key } from "./i18n";

// Storage connected with a key or an app password (StorageForm.tsx). A
// service is one of three connection kinds with a known address; its id is
// kept in the connection's meta.service so it is shown by its own name.
// Addresses: each service's documentation, checked December 2026.
export interface Service {
  id: string;
  name: string;
  color: string;
  short: string; // drawn on its badge
  kind: Extract<ConnKind, "s3_keys" | "webdav_login" | "azblob_connstr" | "gcs_service_account">;
  // Where it is: a fixed address, a region put into {region}, or an address
  // the person copies from the service (placeholder shows its form).
  url?: string;
  regions?: Record<string, string>; // region -> place
  signRegion?: string | Record<string, string>; // when it differs from the region above
  regionInHost?: boolean; // the asked address names the region (s3.REGION.…, ….objectstorage.REGION.…)
  ask?: { label: Key; placeholder: string };
  hint?: Key; // the service's own steps
  keyUrl?: string; // its page where the key or app password is made
  // The fields as the service itself names them (not translated).
  keys?: [id: string, secret: string];
  user?: Key; // what one signs in with (WebDAV)
  pass?: Key;
  signIn?: "nextcloud"; // its own sign-in page, no password typed here
}

export const services: Service[] = [
  // Personal clouds and own servers
  { id: "nextcloud", name: "Nextcloud", color: "#0082c9", short: "Nc", signIn: "nextcloud", user: "Username or email", pass: "App password", kind: "webdav_login", ask: { label: "Nextcloud address", placeholder: "https://cloud.example.com" }, hint: "In Nextcloud, open Settings → Security and create an app password. Use it here instead of your own password." },
  { id: "owncloud", name: "ownCloud", color: "#1d2d44", short: "oC", user: "Username or email", pass: "App password", kind: "webdav_login", ask: { label: "ownCloud address", placeholder: "https://cloud.example.com" }, hint: "In ownCloud, open Settings → Security and create an app password. Use it here instead of your own password." },
  { id: "pcloud", name: "pCloud", color: "#17a2b0", short: "pC", user: "Email", pass: "Password", keyUrl: "https://my.pcloud.com", kind: "webdav_login", url: "https://{region}.pcloud.com", regions: { ewebdav: "Europe", webdav: "USA" }, hint: "pCloud allows this connection on its paid plans. Choose the region your account was opened in." },
  { id: "yandex", name: "Yandex Disk", color: "#e03e2f", short: "Y", user: "Yandex login", pass: "App password", keyUrl: "https://id.yandex.ru/security/app-passwords", kind: "webdav_login", url: "https://webdav.yandex.ru", hint: "Yandex does not accept your normal password here. Open the app password page, create an app password for Files (WebDAV) and paste it below. Yandex requires a Yandex 360 plan for this connection." },
  { id: "koofr", name: "Koofr", color: "#2f9e44", short: "K", user: "Email", pass: "App password", keyUrl: "https://app.koofr.net/app/admin/preferences/password", kind: "webdav_login", url: "https://app.koofr.net/dav/Koofr", hint: "Koofr does not accept your normal password here. Open the app password page, go down to App passwords, type a name such as FlingSync, press Generate and paste that password below." },
  { id: "kdrive", name: "Infomaniak kDrive", color: "#5c5cff", short: "kD", user: "Email", pass: "App password", keyUrl: "https://manager.infomaniak.com/", kind: "webdav_login", url: "https://{ask}.connect.kdrive.infomaniak.com", ask: { label: "kDrive ID", placeholder: "123456" }, hint: "The kDrive ID is the number after /drive/ in the address of your kDrive. If two-step verification is on, your normal password is not accepted: create an application password in your Infomaniak account. The free plans do not allow this connection." },
  { id: "webdav", name: "NAS / WebDAV", color: "#57606a", short: "DAV", kind: "webdav_login", ask: { label: "WebDAV address", placeholder: "https://nas.example.com:5006/home" }, hint: "Works with Synology, QNAP and any other server that offers WebDAV over https and can be reached from the internet." },
  // Object storage
  { id: "aws", name: "Amazon S3", color: "#e07b00", short: "S3", keys: ["Access key ID", "Secret access key"], keyUrl: "https://console.aws.amazon.com/iam/home#/security_credentials", hint: "In AWS, open Security credentials and choose Create access key.", kind: "s3_keys", ask: { label: "Region", placeholder: "eu-central-1" } },
  { id: "azure", name: "Azure Blob Storage", color: "#0f6cbd", short: "Az", keyUrl: "https://portal.azure.com/#browse/Microsoft.Storage%2FStorageAccounts", kind: "azblob_connstr", hint: "In the Azure portal, open the storage account → Access keys and copy the connection string." },
  { id: "gcs", name: "Google Cloud Storage", color: "#4285f4", short: "GC", keyUrl: "https://console.cloud.google.com/iam-admin/serviceaccounts", kind: "gcs_service_account", hint: "Create a service account key (JSON) in Google Cloud and give the account access to the bucket." },
  { id: "r2", name: "Cloudflare R2", color: "#f38020", short: "R2", keys: ["Access Key ID", "Secret Access Key"], keyUrl: "https://dash.cloudflare.com/?to=/:account/r2/api-tokens", kind: "s3_keys", ask: { label: "Account ID or S3 API address", placeholder: "https://….r2.cloudflarestorage.com" }, signRegion: "auto", hint: "In Cloudflare, open R2 → Manage API tokens and create a token. The access key is shown once." },
  { id: "b2", name: "Backblaze B2", color: "#d2232a", short: "B2", keys: ["keyID", "applicationKey"], keyUrl: "https://secure.backblaze.com/app_keys.htm", kind: "s3_keys", hint: "In Backblaze, open Application Keys and add a key. The key shows keyID and applicationKey; the address of your storage is found from them." },
  { id: "wasabi", name: "Wasabi", color: "#00a94f", short: "W", keys: ["Access Key", "Secret Key"], keyUrl: "https://console.wasabisys.com/access_keys", hint: "In Wasabi, open Access Keys and choose Create access key.", kind: "s3_keys", url: "https://s3.{region}.wasabisys.com",
    regions: { "eu-central-1": "Amsterdam", "eu-central-2": "Frankfurt", "eu-west-1": "London", "eu-west-2": "Paris", "eu-south-1": "Milan", "us-east-1": "N. Virginia", "us-east-2": "N. Virginia", "us-central-1": "Texas", "us-west-1": "Oregon", "ca-central-1": "Toronto", "ap-northeast-1": "Tokyo", "ap-northeast-2": "Osaka", "ap-southeast-1": "Singapore", "ap-southeast-2": "Sydney" } },
  { id: "spaces", name: "DigitalOcean Spaces", color: "#0069ff", short: "DO", keys: ["Access Key ID", "Secret Key"], keyUrl: "https://cloud.digitalocean.com/spaces/access_keys", hint: "In DigitalOcean, open Spaces Object Storage → Access Keys and create a key.", kind: "s3_keys", url: "https://{region}.digitaloceanspaces.com", signRegion: "us-east-1",
    regions: { fra1: "Frankfurt", ams3: "Amsterdam", lon1: "London", nyc3: "New York", sfo2: "San Francisco", sfo3: "San Francisco", tor1: "Toronto", sgp1: "Singapore", blr1: "Bangalore", syd1: "Sydney" } },
  { id: "hetzner", name: "Hetzner Object Storage", color: "#d50c2d", short: "H", keys: ["Access Key", "Secret Key"], keyUrl: "https://console.hetzner.cloud/", hint: "In Hetzner Console, open your project → Security → S3 credentials and generate credentials.", kind: "s3_keys", url: "https://{region}.your-objectstorage.com", regions: { fsn1: "Falkenstein", nbg1: "Nuremberg", hel1: "Helsinki" } },
  { id: "ovh", name: "OVHcloud", color: "#000e9c", short: "OVH", keys: ["Access key", "Secret key"], keyUrl: "https://www.ovh.com/manager/", hint: "In OVHcloud, open Public Cloud → Object Storage → Users and create a user with S3 credentials.", kind: "s3_keys", url: "https://s3.{region}.io.cloud.ovh.net",
    regions: { gra: "Gravelines", rbx: "Roubaix", sbg: "Strasbourg", "eu-west-par": "Paris", de: "Frankfurt", uk: "London", waw: "Warsaw", bhs: "Beauharnois", "ca-east-tor": "Toronto", sgp: "Singapore", "ap-southeast-syd": "Sydney", "ap-south-mum": "Mumbai" } },
  { id: "scaleway", name: "Scaleway", color: "#4f0599", short: "Sc", keys: ["Access Key ID", "Secret Key"], keyUrl: "https://console.scaleway.com/iam/api-keys", hint: "In Scaleway, open IAM → API keys and generate a key for Object Storage.", kind: "s3_keys", url: "https://s3.{region}.scw.cloud", regions: { "fr-par": "Paris", "nl-ams": "Amsterdam", "pl-waw": "Warsaw", "it-mil": "Milan" } },
  { id: "ionos", name: "IONOS", color: "#003d8f", short: "IO", keys: ["Access Key", "Secret Key"], keyUrl: "https://dcd.ionos.com/", hint: "In IONOS, open Object Storage key management and generate a key.", kind: "s3_keys", url: "https://s3.{region}.ionoscloud.com", signRegion: { "eu-central-1": "de" },
    regions: { "eu-central-1": "Frankfurt", "eu-central-2": "Berlin", "eu-central-3": "Berlin", "eu-central-4": "Frankfurt", "eu-south-2": "Logroño", "us-central-1": "Lenexa" } },
  { id: "idrive", name: "IDrive e2", color: "#1c6fb8", short: "e2", keys: ["Access Key ID", "Secret Access Key"], keyUrl: "https://cloud.idrive.com/s3-storage-e2/faq-access-keys", hint: "In IDrive e2, open Access Keys and create a key. The endpoint of your region is shown in the same panel.", kind: "s3_keys", ask: { label: "Endpoint (in the service's panel)", placeholder: "q9d9.la12.idrivee2-5.com" } },
  { id: "mega", name: "MEGA S4", color: "#d9272e", short: "M", keys: ["Access Key ID", "Secret Access Key"], keyUrl: "https://mega.nz/", kind: "s3_keys", ask: { label: "Endpoint (in the service's panel)", placeholder: "s3.….megas4.com" }, hint: "This is MEGA's S4 object storage. Ordinary MEGA folders cannot be opened by other services." },
  { id: "storj", name: "Storj", color: "#0149ff", short: "St", keys: ["Access Key", "Secret Key"], keyUrl: "https://storj.dev/dcs/api/s3/credentials", hint: "In the Storj Console, open Access Keys, create new S3 credentials and copy both keys.", kind: "s3_keys", url: "https://gateway.storjshare.io" },
  { id: "synology_c2", name: "Synology C2", color: "#0c5adb", short: "C2", keys: ["Access Key ID", "Secret Access Key"], keyUrl: "https://c2.synology.com/", hint: "In the Synology C2 Object Storage console, create an access key.", kind: "s3_keys", url: "https://{region}.s3.synologyc2.net", regions: { "eu-001": "Europe 1", "eu-002": "Europe 2", "us-001": "USA 1", "us-002": "USA 2", "tw-001": "Taiwan" } },
  { id: "oracle", name: "Oracle Cloud", color: "#c74634", short: "O", keys: ["Access Key", "Secret Key"], keyUrl: "https://cloud.oracle.com/", kind: "s3_keys", ask: { label: "S3 compatibility address", placeholder: "https://NAMESPACE.compat.objectstorage.eu-frankfurt-1.oraclecloud.com" }, regionInHost: true, hint: "In Oracle Cloud, open your profile → Customer secret keys and generate a key." },
  { id: "alibaba", name: "Alibaba Cloud OSS", color: "#ff6a00", short: "OSS", keys: ["AccessKey ID", "AccessKey Secret"], keyUrl: "https://ram.console.alibabacloud.com/manage/ak", hint: "In Alibaba Cloud, open AccessKey Management and create an AccessKey pair.", kind: "s3_keys", ask: { label: "Endpoint (in the service's panel)", placeholder: "oss-eu-central-1.aliyuncs.com" } },
  { id: "s3_other", name: "MinIO / S3", color: "#c72c48", short: "S3", kind: "s3_keys", ask: { label: "S3 address", placeholder: "https://s3.example.com" }, hint: "Any service that speaks the S3 protocol and can be reached from the internet." },
];

const byId = new Map(services.map((s) => [s.id, s]));
export const serviceOf = (c?: Pick<Connection, "meta">) => (c?.meta?.service ? byId.get(c.meta.service) : undefined);

const withScheme = (s: string) => (/^https?:\/\//i.test(s) ? s : `https://${s}`).replace(/\/+$/, "");

// address turns the form's answers into the connection's endpoint and region.
export function address(s: Service, region: string, asked: string): { endpoint?: string; region?: string } {
  asked = asked.trim();
  if (s.id === "aws") return { region: asked };
  if (s.id === "b2") return {}; // the server asks Backblaze
  if (s.kind !== "s3_keys" && s.kind !== "webdav_login") return {};
  let endpoint: string;
  if (s.url) endpoint = s.url.replace("{region}", region).replace("{ask}", asked);
  else if (s.id === "r2" && /^[0-9a-f]{32}$/i.test(asked)) endpoint = `https://${asked}.r2.cloudflarestorage.com`;
  else endpoint = withScheme(asked);
  if (s.kind === "webdav_login") {
    // Nextcloud and ownCloud: people know the site's address, not its WebDAV path.
    if ((s.id === "nextcloud" || s.id === "owncloud") && !/\/remote\.php\//.test(endpoint + "/")) endpoint = endpoint.replace(/\/index\.php.*$/, "") + "/remote.php/webdav";
    return { endpoint };
  }
  if (!s.url) endpoint = new URL(endpoint).origin; // a pasted bucket path is not part of it
  const inHost = s.regionInHost ? /(?:^s3|\.objectstorage)\.([a-z0-9-]+)\./.exec(new URL(endpoint).hostname)?.[1] : undefined;
  const sign = (typeof s.signRegion === "string" ? s.signRegion : s.signRegion?.[region]) ?? inHost ?? region.trim();
  return sign ? { endpoint, region: sign } : { endpoint };
}
