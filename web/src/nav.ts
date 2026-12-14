import { useEffect, useState } from "react";

// Minimal client-side routing: "/" landing, "/giris", "/kayit", "/app", "/yonetim".
export function go(path: string) {
  if (window.location.pathname + window.location.search === path) return;
  window.history.pushState(null, "", path);
  window.dispatchEvent(new PopStateEvent("popstate"));
  window.scrollTo(0, 0);
}

export function usePath() {
  const [path, setPath] = useState(window.location.pathname);
  useEffect(() => {
    const on = () => setPath(window.location.pathname);
    window.addEventListener("popstate", on);
    return () => window.removeEventListener("popstate", on);
  }, []);
  return path;
}

// Link renders an in-app link that keeps history without a page load.
export const link = (path: string) => ({
  href: path,
  onClick: (e: { preventDefault: () => void; metaKey?: boolean; ctrlKey?: boolean }) => {
    if (e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    go(path);
  },
});
