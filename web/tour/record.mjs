// Records the home page's "how it works" video, one per language, from the
// real app (web/dist) with a made-up account. Nothing leaves this machine.
//   cd web && npm run build && node tour/record.mjs [en tr ...]
// Needs playwright (with Chromium) and ffmpeg. Output: web/public/video.
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { extname, join } from "node:path";
import { fileURLToPath } from "node:url";

const { chromium } = createRequire(import.meta.url)("playwright");
const web = fileURLToPath(new URL("..", import.meta.url));
const out = join(web, "public/video");
const origin = "http://tour.test";
const types = { ".js": "text/javascript", ".css": "text/css", ".html": "text/html", ".png": "image/png", ".jpg": "image/jpeg", ".webp": "image/webp", ".svg": "image/svg+xml", ".woff2": "font/woff2", ".json": "application/json" };

// Captions, and the names of the made-up folders.
const text = {
  en: { s1: "1. Connect your clouds", s2: "2. Pick what to copy and where it goes", s3: "3. Press Move and follow the progress", s4: "4. Or let it run on a schedule", end: "Your files, cloud to cloud.", photos: "Photos", docs: "Documents", backup: "Backup" },
  tr: { s1: "1. Bulutlarınızı bağlayın", s2: "2. Neyin nereye kopyalanacağını seçin", s3: "3. Taşı'ya basın ve ilerlemeyi izleyin", s4: "4. Ya da zamanlayın, kendiliğinden çalışsın", end: "Dosyalarınız, buluttan buluta.", photos: "Fotoğraflar", docs: "Belgeler", backup: "Yedek" },
  es: { s1: "1. Conecta tus nubes", s2: "2. Elige qué copiar y adónde", s3: "3. Pulsa Mover y sigue el progreso", s4: "4. O prográmalo para que se haga solo", end: "Tus archivos, de nube a nube.", photos: "Fotos", docs: "Documentos", backup: "Copia" },
  it: { s1: "1. Collega i tuoi cloud", s2: "2. Scegli cosa copiare e dove", s3: "3. Premi Sposta e segui l'avanzamento", s4: "4. Oppure pianificalo e fa tutto da solo", end: "I tuoi file, da cloud a cloud.", photos: "Foto", docs: "Documenti", backup: "Backup" },
  de: { s1: "1. Verbinden Sie Ihre Clouds", s2: "2. Wählen Sie, was wohin kopiert wird", s3: "3. Auf Verschieben klicken und zusehen", s4: "4. Oder nach Zeitplan automatisch", end: "Ihre Dateien, von Cloud zu Cloud.", photos: "Fotos", docs: "Dokumente", backup: "Sicherung" },
};

// The made-up account behind the app's API.
function account(w) {
  const GB = 1024 ** 3;
  const conn = (name, kind, email) => ({ name, kind, meta: { account: email }, created_at: "2026-01-01T00:00:00Z", used_by: [], health: "ok" });
  const dir = (path, size) => ({ name: path.split("/").pop(), path, dir: true, size });
  const s = { conns: [conn("OneDrive", "onedrive_oauth", "alex@example.com")], pairs: [], transfers: [] };
  const answer = (method, url, body) => {
    const p = url.pathname.replace("/api/v1", "");
    if (p === "/auth/me") return { email: "alex@example.com", role: "admin", mfa_enrolled: false, mfa_ok: true, org: { id: 2, name: "Alex", kind: "personal", require_mfa: false } };
    if (p === "/connections") return { connections: s.conns, microsoft_sign_in: true, google_sign_in: true, dropbox_sign_in: true, box_sign_in: false };
    if (p === "/connections/oauth/start") {
      s.conns.push(conn(body.name, "gdrive_oauth", "alex@example.com"));
      return { url: `/app?tab=clouds&connected=${encodeURIComponent(body.name)}` };
    }
    if (p.endsWith("/browse")) {
      const drive = p.includes("Google");
      const inside = url.searchParams.get("path");
      if (inside) return { path: inside, entries: [dir(`${inside}/2025`, 1.9 * GB), dir(`${inside}/2026`, 2.9 * GB)] };
      return { path: "", entries: drive ? [dir(w.backup, 2.1 * GB), dir(w.docs, 0.4 * GB)] : [dir(w.photos, 4.8 * GB), dir(w.docs, 1.2 * GB), { name: "CV.pdf", path: "CV.pdf", dir: false, size: 240 * 1024 }] };
    }
    if (p.endsWith("/space")) return { known: true, used: (p.includes("Google") ? 3 : 7) * GB, total: (p.includes("Google") ? 15 : 100) * GB };
    if (p === "/transfers" && method === "POST") {
      const t = { id: "1", request: body, state: "copying", files: 320, files_done: 0, skipped: 0, bytes: 4.8 * GB, bytes_done: 0, started: new Date().toISOString() };
      s.transfers = [t];
      return t;
    }
    if (p === "/transfers") return { transfers: s.transfers };
    if (p === "/pairs" && method === "POST") {
      s.pairs.push({ ...body, last_status: "" });
      return body;
    }
    if (p === "/pairs") return s.pairs;
    if (p === "/shares") return { shares: [] };
    if (p === "/usage") return { month: "2026-01", allowance: null, total: { runs: 0, bytes: 0, objects_copied: 0, objects_deleted: 0 }, pairs: [] };
    return {};
  };
  const progress = (part) => {
    const t = s.transfers[0];
    t.files_done = Math.round(t.files * part);
    t.bytes_done = t.bytes * part;
    if (part >= 1) Object.assign(t, { state: "done", finished: new Date().toISOString() });
  };
  return { answer, progress };
}

async function record(browser, lang) {
  const w = text[lang];
  const acct = account(w);
  const context = await browser.newContext({ viewport: { width: 960, height: 720 }, deviceScaleFactor: 1.25, serviceWorkers: "block", timezoneId: "Europe/London" });
  await context.addInitScript((l) => {
    localStorage.setItem("ps-lang", l);
    localStorage.setItem("ps-guide-closed", "1");
    window.EventSource = undefined;
  }, lang);
  await context.route("**/*", async (route) => {
    const req = route.request();
    const url = new URL(req.url());
    if (url.origin !== origin) return route.abort();
    if (url.pathname.startsWith("/api/")) return route.fulfill({ json: acct.answer(req.method(), url, req.postDataJSON()) });
    let file = join(web, "dist", url.pathname);
    if (!existsSync(file) || statSync(file).isDirectory()) file = join(web, "dist/index.html");
    return route.fulfill({ body: readFileSync(file), contentType: types[extname(file)] ?? "application/octet-stream" });
  });
  const page = await context.newPage();
  page.on("pageerror", (e) => { throw e; });

  const tmp = mkdtempSync(join(tmpdir(), "tour-"));
  const frames = []; // [file, seconds on screen]
  let caption = "";
  let mouse = { x: 480, y: 500 };

  // The caption bar and the pointer are drawn over the app.
  const overlay = () => page.evaluate(([c, m]) => {
    let bar = document.getElementById("tour-bar");
    if (!bar) {
      document.body.insertAdjacentHTML("beforeend", `<div id="tour-bar" style="position:fixed;left:0;right:0;top:0;height:60px;display:flex;align-items:center;justify-content:center;background:#0a1440;color:#fff;font:700 30px 'Figtree Variable',sans-serif;z-index:9998"></div><svg id="tour-mouse" width="30" height="30" viewBox="0 0 24 24" style="position:fixed;z-index:9999;pointer-events:none"><path d="M5 3l14 9-6 1 4 7-3 1.5-4-7-5 4z" fill="#0a1440" stroke="#fff" stroke-width="1.5"/></svg>`);
      document.body.style.paddingTop = "60px";
      bar = document.getElementById("tour-bar");
    }
    bar.textContent = c;
    Object.assign(document.getElementById("tour-mouse").style, { left: m.x - 6 + "px", top: m.y - 4 + "px" });
  }, [caption, mouse]);
  const shot = async (seconds) => {
    await overlay();
    const file = join(tmp, `${frames.length}.jpg`);
    await page.screenshot({ path: file, type: "jpeg", quality: 92 });
    frames.push([file, seconds]);
  };
  const glide = async (locator) => {
    await locator.scrollIntoViewIfNeeded();
    // Keep the target clear of the caption bar and the fixed bar at the bottom.
    await locator.evaluate((el) => { const r = el.getBoundingClientRect(); if (r.top < 80 || r.bottom > innerHeight - 110) if (!el.closest(".movebar")) window.scrollBy(0, r.top - innerHeight / 2); });
    const box = await locator.boundingBox();
    const from = mouse, to = { x: box.x + Math.min(box.width / 2, 60), y: box.y + box.height / 2 };
    for (let i = 1; i <= 10; i++) {
      const k = (1 - Math.cos((Math.PI * i) / 10)) / 2;
      mouse = { x: from.x + (to.x - from.x) * k, y: from.y + (to.y - from.y) * k };
      await shot(0.06);
    }
    await page.mouse.move(to.x, to.y);
  };
  const click = async (locator, after = 0.9) => {
    await glide(locator);
    await shot(0.25);
    await locator.click();
    await page.waitForTimeout(350);
    await shot(after);
  };
  // t() of the app, for finding buttons by their translated label.
  const dict = lang === "en" ? "" : readFileSync(join(web, `src/${lang}.ts`), "utf8");
  const tr = (key) => {
    if (lang === "en") return key;
    const m = dict.split("\n").map((l) => /^\s*("(?:[^"\\]|\\.)*"):\s*("(?:[^"\\]|\\.)*"),?/.exec(l)).find((x) => x && JSON.parse(x[1]) === key);
    if (!m) throw new Error(`${lang}: no translation for ${key}`);
    return JSON.parse(m[2]);
  };

  // 1. Connect a second cloud.
  caption = w.s1;
  await page.goto(`${origin}/app?tab=clouds`);
  await page.locator(".cloud-card").waitFor();
  await page.evaluate(() => document.fonts.ready);
  await shot(1.8);
  await click(page.locator(".connect-btn", { hasText: "Google Drive" }), 2.2);

  // 2. Tick a folder on the left, choose one on the right.
  caption = w.s2;
  await page.locator(".app-shell nav button", { hasText: tr("Files") }).click();
  await page.locator(".side.dst .tree-row").first().waitFor();
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.locator(".sides").evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top - 72));
  await shot(1.6);
  await click(page.locator(".side.src .pick", { hasText: w.photos }), 1);
  await click(page.locator(".side.dst .pick", { hasText: w.backup }), 1.6);

  // 3. Move, and watch it arrive.
  caption = w.s3;
  await click(page.locator(".movebar .go"), 0.3);
  await page.evaluate(() => window.scrollTo(0, 0));
  for (const part of [0.08, 0.27, 0.46, 0.68, 0.87, 1]) {
    acct.progress(part);
    await page.waitForTimeout(1600); // the app asks every 1.5 s while copying
    await page.evaluate(() => window.scrollTo(0, 0));
    await shot(part < 1 ? 0.6 : 2.4);
  }

  // 4. A nightly sync.
  caption = w.s4;
  await click(page.locator(".app-shell nav button", { hasText: tr("Syncs") }), 0.8);
  await click(page.getByRole("button", { name: tr("+ New sync") }), 0.8);
  await click(page.locator(".picker").first().locator("li.file", { hasText: w.photos }), 0.7);
  await click(page.locator(".picker").last().locator("li.file", { hasText: w.backup }), 0.7);
  await page.getByRole("button", { name: tr("Create sync") }).scrollIntoViewIfNeeded();
  await shot(1.6); // frequency: nightly by default
  await click(page.getByRole("button", { name: tr("Create sync") }), 0.2);
  await page.locator(".sync-list li").waitFor();
  await page.evaluate(() => window.scrollTo(0, 0));
  await shot(2.5);

  // End card.
  await page.evaluate(([line]) => {
    document.body.insertAdjacentHTML("beforeend", `<div style="position:fixed;inset:0;z-index:10000;background:#1d4dff;color:#fff;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:22px;font-family:'Figtree Variable',sans-serif;text-align:center"><div style="font-size:76px;font-weight:800">FlingSync</div><div style="font-size:34px">${line}</div><div style="font-size:28px;font-weight:700;background:#ffd02e;color:#0a1440;padding:10px 26px;border-radius:40px">flingsync.com</div></div>`);
  }, [w.end]);
  const last = join(tmp, "end.jpg");
  await page.screenshot({ path: last, type: "jpeg", quality: 92 });
  frames.push([last, 2.8]);
  await context.close();

  const list = join(tmp, "frames.txt");
  writeFileSync(list, frames.map(([f, d]) => `file '${f}'\nduration ${d}\n`).join("") + `file '${last}'\n`);
  execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "concat", "-safe", "0", "-i", list, "-vf", "fps=20,scale=1200:900,format=yuv420p",
    "-c:v", "libx264", "-preset", "slow", "-crf", "28", "-tune", "stillimage", "-movflags", "+faststart", join(out, `tour-${lang}.mp4`)]);
  // The still shown before the video is played.
  execFileSync("ffmpeg", ["-v", "error", "-y", "-ss", "0.5", "-i", join(out, `tour-${lang}.mp4`), "-frames:v", "1", "-q:v", "5", join(out, `tour-${lang}.jpg`)]);
  console.log(lang, frames.reduce((a, [, d]) => a + d, 0).toFixed(1) + " s", Math.round(statSync(join(out, `tour-${lang}.mp4`)).size / 1024) + " KB");
  if (process.env.KEEP_FRAMES) console.log(tmp);
  else rmSync(tmp, { recursive: true });
}

mkdirSync(out, { recursive: true });
const browser = await chromium.launch();
for (const lang of process.argv.length > 2 ? process.argv.slice(2) : Object.keys(text)) await record(browser, lang);
await browser.close();
