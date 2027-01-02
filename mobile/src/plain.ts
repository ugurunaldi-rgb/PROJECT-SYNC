import { tx } from "./i18n";
// The person never sees the machine's own words.
export function plain(m: string) {
  if (/Yandex monthly upload limit is used up/.test(m)) return tx("Yandex Disk's monthly upload limit is used up. You can still view and download there. Uploading opens again 30 days after the first upload of the period.");
  const big = /^(?:(.*): )?larger than this cloud accepts for one file \((.+)\)/.exec(m);
  if (big) return (big[1] ? big[1] + ": " : "") + tx("Larger than this cloud accepts for one file ({0}).", [big[2]]);
  if (/not enough space in this cloud/i.test(m)) return tx("There is not enough space in this cloud.");
  if (/cloud could not do this/i.test(m)) return tx("The cloud could not do this. Try again.");
  if (/cloud no longer has this/i.test(m)) return tx("The file is no longer there. Pull down to refresh.");
  if (/cloud refused access/i.test(m)) return tx("The sign-in to this cloud has ended. Open Clouds and tap Reconnect.");
  if (/cloud did not answer/i.test(m)) return tx("The cloud did not answer. Try again in a moment.");
  if (/invalid_grant|unauthorized_client|token[^.]*expired|expired[^.]*token/i.test(m)) return tx("The sign-in to this cloud has ended. Open Clouds and tap Reconnect.");
  if (/dial tcp|i\/o timeout|deadline exceeded|connection (reset|refused)|EOF|retryable|\bHTTP 5\d\d\b|Get "http|Post "http|Put "http/i.test(m)) return tx("The cloud did not answer. Try again in a moment.");
  if (/sign-in failed/i.test(m)) return tx("The sign-in to this cloud did not work. Open Clouds and tap Reconnect.");
  if (/no recycle bin/i.test(m)) return tx("This cloud has no recycle bin, so FlingSync does not delete or move from it.");
  if (/sync carries deletions/i.test(m)) return tx("A sync would delete these on the other side too, so nothing was removed.");
  if (/folders cannot be made/i.test(m)) return tx("This cloud has no empty folders. A folder appears when a file is put in it.");
  if (/invalid folder name/i.test(m)) return tx("This folder name cannot be used.");
  if (/two of the items are named/i.test(m)) return tx("Two of the ticked items have the same name. Copy them one at a time.");
  if (/already in this folder/i.test(m)) return tx("It is already in this folder. Choose another one.");
  if (/into itself/i.test(m)) return tx("A folder cannot be copied into itself.");
  if (/file not found/i.test(m)) return tx("The file is no longer there. Pull down to refresh.");
  if (/through two connections/i.test(m)) return tx("These look like one file seen through two connections, so nothing was deleted.");
  if (/two files are not the same/i.test(m)) return tx("The two files are not the same, so nothing was deleted.");
  if (/too many deletes/i.test(m)) return tx("Stopped: this would delete an unusual number of files.");
  return m;
}
