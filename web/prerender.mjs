// Writes the public pages into dist as HTML files (see src/prerender.tsx).
// dist/index.html stays an empty shell for the app's own addresses, so the
// home page goes to dist/home.html, which the server returns for "/".
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { build } from "vite";

await build({ logLevel: "warn", build: { ssr: "src/prerender.tsx", outDir: ".prerender", emptyOutDir: true } });
const { pages } = await import("./.prerender/prerender.js");
const shell = readFileSync("dist/index.html", "utf8");
const esc = (s) => s.replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;");
for (const p of pages) {
  const html = shell
    .replace('<html lang="en">', () => `<html lang="${p.lang}">`)
    .replace(/<title>.*?<\/title>/, () => `<title>${esc(p.title)}</title>`)
    .replace(/(<meta name="description" content=")[^"]*/, (_, a) => a + esc(p.description))
    .replace(/(<meta property="og:title" content=")[^"]*/, (_, a) => a + esc(p.title))
    .replace(/(<meta property="og:description" content=")[^"]*/, (_, a) => a + esc(p.description))
    .replace('<div id="root"></div>', () => `<div id="root">${p.html()}</div>`);
  const file = p.path === "/" ? "dist/home.html" : `dist${p.path}.html`;
  mkdirSync(file.slice(0, file.lastIndexOf("/")), { recursive: true });
  writeFileSync(file, html);
}
rmSync(".prerender", { recursive: true });
console.log(`prerendered ${pages.length} public pages`);
