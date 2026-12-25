import { useCallback, useEffect, useRef, useState } from "react";
import type { LandingText } from "./landingText";

// The landing page's picture: four clouds joined by routes. The visitor drags
// the file onto a cloud (or taps a cloud) and a copy travels there.
const nodes = [
  { name: "OneDrive", x: 160, y: 125 },
  { name: "Google Drive", x: 478, y: 178 },
  { name: "Dropbox", x: 160, y: 408 },
  { name: "Amazon S3", x: 466, y: 452 },
];
const SOURCE = 0;
const cloud = "M30 76C14 76 5 64 9 51c3-10 12-15 21-14 2-16 17-27 33-25 13 1 22 10 25 20 15-2 28 9 28 23 0 12-10 21-22 21z";

// Routes leave the source and turn once at 45 degrees.
const routes = ["", "M160 125H300L353 178H478", "M160 125V408", "M160 125V146L466 452"];
const links = ["M478 178V440L466 452", "M160 408H300L344 452H466"];

type Run = { to: number; done: boolean };

const reduced = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

export function Doc() {
  return (
    <g>
      <path d="M-19-25H9L21-13V25H-19z" fill="#0a1440" opacity=".22" transform="translate(4 5)" />
      <path d="M-19-25H9L21-13V25H-19z" fill="#ffd02e" />
      <path d="M9-25V-13H21z" fill="#d99e00" />
      <path d="M-11-4H12M-11 5H12M-11 14H3" stroke="#0a1440" strokeWidth="3" strokeLinecap="round" />
    </g>
  );
}

// A paper cloud with its name, centred on 0,0.
export function Cloud({ name }: { name: string }) {
  return (
    <>
      <g transform="scale(1.75) translate(-62 -46)">
        <path d={cloud} fill="#0a1440" opacity=".22" transform="translate(4 6)" />
        <path d={cloud} fill="#fff" className="d-body" />
        <path d="M30 76C14 76 5 64 9 51c1-4 3-7 6-9 0 14 12 23 28 23h72c-4 7-12 11-21 11z" fill="#cfdcff" />
      </g>
      <text y="6" textAnchor="middle">{name}</text>
    </>
  );
}

export default function RouteDemo({ t }: { t: LandingText["demo"] }) {
  const svg = useRef<SVGSVGElement>(null);
  const packet = useRef<SVGGElement>(null);
  const paths = useRef<(SVGPathElement | null)[]>([]);
  const frame = useRef(0);
  const [have, setHave] = useState([true, false, false, false]);
  const [run, setRun] = useState<Run | null>(null);
  const [touched, setTouched] = useState(false);
  const [drag, setDrag] = useState<{ x: number; y: number } | null>(null);

  const send = useCallback((to: number) => {
    if (to === SOURCE) return;
    cancelAnimationFrame(frame.current);
    const arrive = () => {
      setHave((h) => h.map((v, i) => v || i === to));
      setRun({ to, done: true });
    };
    // Sending again after every cloud has a copy starts over.
    setHave((h) => (h.every(Boolean) ? h.map((_, i) => i === SOURCE) : h).map((v, i) => v && i !== to));
    setRun({ to, done: false });
    const path = paths.current[to];
    if (!path || reduced()) { arrive(); return; }
    const len = path.getTotalLength();
    const start = performance.now();
    const step = (now: number) => {
      const p = Math.min(1, Math.max(0, now - start) / 1300);
      const eased = p < .5 ? 2 * p * p : 1 - (-2 * p + 2) ** 2 / 2;
      const at = path.getPointAtLength(len * eased);
      packet.current?.setAttribute("transform", `translate(${at.x} ${at.y})`);
      if (p < 1) frame.current = requestAnimationFrame(step); else arrive();
    };
    frame.current = requestAnimationFrame(step);
  }, []);

  useEffect(() => () => cancelAnimationFrame(frame.current), []);

  // Shows itself once around, then waits for the visitor.
  const auto = useRef(1);
  useEffect(() => {
    if (touched || auto.current > 3 || reduced() || (run && !run.done)) return;
    const id = setTimeout(() => send(auto.current++), 1100);
    return () => clearTimeout(id);
  }, [run, touched, send]);

  const pick = (to: number) => { setTouched(true); send(to); };

  const point = (e: React.PointerEvent) => {
    const m = svg.current?.getScreenCTM();
    if (!m) return null;
    const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(m.inverse());
    return { x: p.x, y: p.y };
  };
  const drop = (e: React.PointerEvent) => {
    const p = drag && point(e);
    setDrag(null);
    if (!p) return;
    const to = nodes.findIndex((n) => Math.abs(n.x - p.x) < 115 && Math.abs(n.y - p.y) < 85);
    if (to > SOURCE) pick(to);
  };

  const home = { x: nodes[SOURCE].x + 74, y: nodes[SOURCE].y + 46 };
  const status = !run ? t.hint : run.done ? t.done(nodes[run.to].name) : t.running(nodes[run.to].name);

  return (
    <figure className="demo" aria-label={t.label}>
      <svg ref={svg} viewBox="20 30 580 520">
        <g fill="none" strokeWidth="12" strokeLinejoin="round" className="d-routes">
          {links.map((d) => <path key={d} d={d} />)}
          {routes.map((d, i) => d && (
            <path key={d} d={d} ref={(el) => { paths.current[i] = el; }} className={run?.to === i ? "on" : ""} />
          ))}
        </g>
        {run && !run.done && <g ref={packet} transform={`translate(${nodes[SOURCE].x} ${nodes[SOURCE].y})`}><Doc /></g>}
        {nodes.map((n, i) => {
          const isSource = i === SOURCE;
          return (
            <g key={n.name} transform={`translate(${n.x} ${n.y})`} className={"d-cloud" + (isSource ? " src" : "")}
              role={isSource ? "img" : "button"} tabIndex={isSource ? undefined : 0} aria-label={isSource ? t.source(n.name) : t.send(n.name)}
              onClick={isSource ? undefined : () => pick(i)}
              onKeyDown={isSource ? undefined : (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); pick(i); } }}>
              <Cloud name={n.name} />
              {have[i] && !isSource && <g transform="translate(74 46) scale(.8)"><Doc /></g>}
            </g>
          );
        })}
        <g className="d-file" transform={`translate(${(drag ?? home).x} ${(drag ?? home).y})`}
          onPointerDown={(e) => { e.currentTarget.setPointerCapture(e.pointerId); setTouched(true); setDrag(point(e)); }}
          onPointerMove={(e) => { if (drag) setDrag(point(e)); }}
          onPointerUp={drop} onPointerCancel={() => setDrag(null)}>
          <circle r="42" fill="transparent" />
          <Doc />
        </g>
      </svg>
      <figcaption aria-live={touched ? "polite" : "off"}><strong>{t.file}</strong> {status}</figcaption>
    </figure>
  );
}
