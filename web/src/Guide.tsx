import { useCallback, useEffect, useState } from "react";
import { api, browsable } from "./api";
import { useLive } from "./live";
import { rich, t, type Key } from "./i18n";

// The first-transfer guide: three steps a new account sees until its first
// file has moved, or until it is closed.
const closedKey = "ps-guide-closed";
const closed = () => { try { return localStorage.getItem(closedKey) === "1"; } catch { return false; } };
const close = () => { try { localStorage.setItem(closedKey, "1"); } catch { /* private window: shown again next time */ } };

export default function Guide({ at, onTab }: { at: "files" | "clouds"; onTab: (t: "files" | "clouds") => void }) {
  const [hidden, setHidden] = useState(closed);
  const [s, setS] = useState<{ clouds: number; moved: boolean; started: boolean } | null>(null);
  const load = useCallback(() => {
    if (closed()) return;
    Promise.all([api.connections(), api.transfers(), api.usage()]).then(([c, t, u]) => {
      const moved = u.total.bytes > 0 || t.transfers.some((x) => x.files_done > 0);
      if (moved) close(); // seen through (or never needed): not shown on the next visit
      setS((was) => ({ clouds: c.connections.filter((x) => browsable(x.kind)).length, moved, started: was?.started ?? !moved }));
    }, () => undefined); // the screen below reports errors
  }, []);
  useEffect(load, [load]);
  useLive(["connections", "transfers"], load);
  if (hidden || !s || !s.started) return null;

  const step = s.moved ? 3 : Math.min(s.clouds, 2);
  const steps: { title: Key; text: Key; tab: "files" | "clouds"; button: Key }[] = [
    { title: "Connect your first cloud", text: "Sign in on the cloud's own page. We never see your password.", tab: "clouds", button: "Choose a cloud" },
    { title: "Connect a second one", text: "Files go straight from one to the other.", tab: "clouds", button: "Choose a cloud" },
    { title: "Send your first file", text: at === "files" ? "Open both clouds below. Drag a file onto a folder in the other cloud, or tick it and press Send." : "Pick a file in one cloud and send it to the other.", tab: "files", button: "Go to Files" },
  ];
  const hide = () => { close(); setHidden(true); };
  return (
    <section className="card guide" aria-label={t("Getting started")}>
      <div className="row">
        <h2>{step === 3 ? t("Your first file has arrived") : t("Send your first file in three steps")}</h2>
        <button className="link" onClick={hide}>{step === 3 ? t("Close") : t("Hide")}</button>
      </div>
      {step === 3 ? <p className="muted">{rich("Next, you can keep two folders in step automatically: open **Syncs** and choose how often.")}</p> : (
        <ol>
          {steps.map((x, i) => (
            <li key={x.title} className={i < step ? "done" : i === step ? "now" : ""} aria-current={i === step ? "step" : undefined}>
              <span className="n" aria-hidden>{i < step ? "✓" : i + 1}</span>
              <div>
                <strong>{t(x.title)}</strong>
                {i < step ? <span className="sr-only"> {t("(done)")}</span> : <p>{t(x.text)}</p>}
                {i === step && x.tab !== at && <button onClick={() => onTab(x.tab)}>{t(x.button)}</button>}
              </div>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
