import { tx } from "./i18n";
// The person never sees the machine's own words.
export function plain(m: string) {
  if (/invalid_grant|unauthorized_client|token[^.]*expired|expired[^.]*token/i.test(m)) return tx("The sign-in to this cloud has ended. Open Clouds and tap Reconnect.");
  if (/dial tcp|i\/o timeout|deadline exceeded|connection (reset|refused)|EOF|retryable|\bHTTP 5\d\d\b|Get "http|Post "http|Put "http/i.test(m)) return tx("The cloud did not answer. Try again in a moment.");
  if (/sign-in failed/i.test(m)) return tx("The sign-in to this cloud did not work. Open Clouds and tap Reconnect.");
  return m;
}
