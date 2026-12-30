// Copy of web/src/signUp.ts (Metro cannot import from outside mobile/).
// Where an account is opened, for someone who does not have one yet. By the
// cloud's name as the screens show it. Servers of one's own have no such page.
const pages: Record<string, string> = {
  "OneDrive": "https://signup.live.com/", "Microsoft OneDrive": "https://signup.live.com/",
  "Google Drive": "https://accounts.google.com/signup", "Google Photos": "https://accounts.google.com/signup",
  "Dropbox": "https://www.dropbox.com/register", "Box": "https://account.box.com/signup/personal",
  "Yandex Disk": "https://passport.yandex.com/registration", "Nextcloud": "https://nextcloud.com/sign-up/",
  "pCloud": "https://my.pcloud.com/", "Koofr": "https://app.koofr.net/signup",
  "Infomaniak kDrive": "https://www.infomaniak.com/en/ksuite/kdrive",
  "Amazon S3": "https://signin.aws.amazon.com/signup?request_type=register",
  "Azure Blob Storage": "https://azure.microsoft.com/free/", "Google Cloud Storage": "https://cloud.google.com/free",
  "Cloudflare R2": "https://dash.cloudflare.com/sign-up", "Backblaze B2": "https://www.backblaze.com/sign-up/cloud-storage",
  "Wasabi": "https://console.wasabisys.com/signup", "DigitalOcean Spaces": "https://cloud.digitalocean.com/registrations/new",
  "Hetzner Object Storage": "https://accounts.hetzner.com/signUp", "OVHcloud": "https://www.ovhcloud.com/en/public-cloud/object-storage/",
  "Scaleway": "https://account.scaleway.com/register", "IONOS": "https://cloud.ionos.com/storage/object-storage",
  "IDrive e2": "https://www.idrive.com/s3-storage-e2/", "MEGA S4": "https://mega.io/objectstorage",
  "Storj": "https://www.storj.io/signup", "Synology C2": "https://c2.synology.com/",
  "Oracle Cloud": "https://www.oracle.com/cloud/free/", "Alibaba Cloud OSS": "https://www.alibabacloud.com/en/product/object-storage-service",
};
export const signUpPage = (name: string): string | undefined => pages[name];
