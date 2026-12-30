import { useState } from "react";
import { BrandLogo, brandById, brands, savePicked, shownFirst } from "./brands";
import type { LandingText } from "./landingText";
import { link } from "./nav";

// The home page's one job: pick a source on the left and a target on the
// right, then press the button.
type Side = "from" | "to";

export default function Picker({ t, signedIn, how }: { t: LandingText["pick"]; signedIn: boolean; how: string }) {
  const [pick, setPick] = useState({ from: "onedrive_oauth", to: "gdrive_oauth" });
  const [all, setAll] = useState<Side | null>(null);
  const choose = (side: Side, id: string) => {
    const other: Side = side === "from" ? "to" : "from";
    // Picking the other side's cloud swaps them.
    // Google Photos is only a source: it never ends up on the right.
    setPick((p) => (p[other] !== id ? { ...p, [side]: id } : p.from !== "gphotos_oauth" ? { from: p.to, to: p.from }
      : { from: id, to: id === "onedrive_oauth" ? "gdrive_oauth" : "onedrive_oauth" }));
    setAll(null);
  };
  const start = link(signedIn ? "/app" : "/signup");
  const half = (side: Side) => {
    const open = all === side;
    const clouds = side === "from" ? brands : brands.filter((b) => b.id !== "gphotos_oauth");
    const list = open ? clouds : clouds.slice(0, shownFirst);
    const id = pick[side];
    return (
      <section className={"shore " + side} aria-label={t[side]}>
        <p>{t[side]}</p>
        <div className="shore-now" aria-live="polite"><span className="tile big"><BrandLogo id={id} size={44} /></span><strong>{brandById(id)?.name}</strong></div>
        <div className={"tiles" + (open ? " all" : "")}>
          {list.map((b) => (
            <button key={b.id} type="button" className="tile" aria-pressed={b.id === id} aria-label={b.name} title={b.name} onClick={() => choose(side, b.id)}><BrandLogo id={b.id} />{open ? <span>{b.name}</span> : b.id === "gphotos_oauth" && <span className="under">{b.name}</span>}</button>
          ))}
          <button type="button" className="tile more" aria-expanded={open} onClick={() => setAll(open ? null : side)}>{open ? t.less : t.more(clouds.length - shownFirst)}</button>
        </div>
      </section>
    );
  };
  return (
    <div className="picker-home">
      <h1>{t.h1}</h1>
      <p className="picker-sub">{t.sub}</p>
      <div className="shores">{half("from")}{half("to")}</div>
      <div className="picker-go">
        <a className="btn sun move" href={start.href} onClick={(e) => { savePicked(pick); start.onClick(e); }}>{t.move}</a>
        <p>{t.fine} <a {...link(how)}>{t.privacy}</a></p>
      </div>
    </div>
  );
}
