// Makes the home page's video: an illustrated story with an English voice-over
// around clips of the real app (web/dist) driven with a made-up account.
// Nothing leaves this machine.
//   python tour/voice.py MODEL_DIR /tmp/voice      (the narration, see there)
//   cd web && npm run build && node tour/film.mjs /tmp/voice
// Needs playwright (with Chromium) and ffmpeg. Output: web/public/video.
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { extname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const { chromium } = createRequire(import.meta.url)("playwright");
const web = fileURLToPath(new URL("..", import.meta.url));
// TOPIC=copy films tour/topics/copy.json instead of the home page's story; OUT says where to.
const topic = process.env.TOPIC;
const name = topic ?? "tour";
const out = resolve(process.env.OUT ?? join(web, "public/video"));
const origin = "http://tour.test";
const types = { ".js": "text/javascript", ".css": "text/css", ".html": "text/html", ".png": "image/png", ".jpg": "image/jpeg", ".webp": "image/webp", ".svg": "image/svg+xml", ".woff2": "font/woff2", ".json": "application/json" };
const voice = resolve(process.argv[2] ?? "");
const lines = JSON.parse(readFileSync(join(web, topic ? `tour/topics/${topic}.json` : "tour/script.json"), "utf8"));
const lengths = JSON.parse(readFileSync(join(voice, "lengths.json"), "utf8"));
const tmp = mkdtempSync(join(tmpdir(), "tour-"));
const w = { photos: "Photos", docs: "Documents", backup: "Backup" }; // made-up folders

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
    if (p.includes("clash")) return { names: [] }; // nothing of that name is at the destination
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

// Drives the app and returns, per scene, the frames as [file, seconds] pairs.
async function clips(browser) {
  const acct = account(w);
  const context = await browser.newContext({ viewport: { width: 960, height: 660 }, deviceScaleFactor: 1.25, serviceWorkers: "block", timezoneId: "Europe/London" });
  await context.addInitScript(() => {
    localStorage.setItem("ps-guide-closed", "1");
    window.EventSource = undefined;
  });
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

  const scenes = {};
  let frames;
  let count = 0;
  let mouse = { x: 480, y: 500 };
  const overlay = () => page.evaluate((m) => {
    if (!document.getElementById("tour-mouse")) {
      document.body.insertAdjacentHTML("beforeend", `<svg id="tour-mouse" width="34" height="34" viewBox="0 0 24 24" style="position:fixed;z-index:9999;pointer-events:none"><path d="M5 3l14 9-6 1 4 7-3 1.5-4-7-5 4z" fill="#0a1440" stroke="#fff" stroke-width="1.5"/></svg>`);
    }
    Object.assign(document.getElementById("tour-mouse").style, { left: m.x - 6 + "px", top: m.y - 4 + "px" });
  }, mouse);
  const shot = async (seconds) => {
    await overlay();
    const file = `ui-${count++}.jpg`;
    await page.screenshot({ path: join(tmp, file), type: "jpeg", quality: 92 });
    frames.push([file, seconds]);
  };
  const glide = async (locator) => {
    await locator.scrollIntoViewIfNeeded();
    // Keep the target clear of the caption bar and the fixed bar at the bottom.
    await locator.evaluate((el) => { const r = el.getBoundingClientRect(); if (r.top < 20 || r.bottom > innerHeight - 110) if (!el.closest(".movebar")) window.scrollBy(0, r.top - innerHeight / 2); });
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

  // Connect a second cloud.
  scenes.connect = frames = [];
  await page.goto(`${origin}/app?tab=clouds`);
  await page.locator(".cloud-card").waitFor();
  await page.evaluate(() => document.fonts.ready);
  await shot(1.8);
  await click(page.locator(".connect-btn", { hasText: "Google Drive" }), 2.2);
  // The app asks for that cloud's terms first; accepted here for the made-up account, off camera.
  const terms = page.locator("dialog[open]");
  if (await terms.count()) {
    for (const box of await terms.locator("input[type=checkbox]").all()) await box.check();
    await terms.locator("button:not(.secondary)").last().click();
    await terms.waitFor({ state: "detached" });
    await page.waitForTimeout(600);
    await shot(2.2);
  }

  // Tick a folder on the left, choose one on the right.
  scenes.pick = frames = [];
  await page.locator(".app-shell nav button", { hasText: "Files" }).click();
  await page.locator(".side.dst .tree-row").first().waitFor();
  await page.locator(".sides").evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top + window.scrollY - 12));
  await shot(1.6);
  await click(page.locator(".side.src .pick", { hasText: w.photos }), 1);
  await click(page.locator(".side.dst .pick", { hasText: w.backup }), 1.6);

  // Move (or, for that topic, copy), and watch it arrive.
  scenes[topic ?? "move"] = frames = [];
  page.on("dialog", (d) => d.accept()); // "Move 1 item?", asked by the app
  if (topic) await click(page.locator(".movebar [role=group] button", { hasText: topic === "copy" ? "Copy" : "Move" }), 0.9);
  await click(page.locator(".movebar .go"), 0.3);
  for (const part of [0.08, 0.27, 0.46, 0.68, 0.87, 1]) {
    acct.progress(part);
    await page.waitForTimeout(1600); // the app asks every 1.5 s while copying
    await page.evaluate(() => window.scrollTo(0, 0));
    await shot(part < 1 ? 0.6 : 2.4);
  }

  // A topic video shows what comes out before how it is done.
  if (topic) { scenes.result = [[frames.at(-1)[0], 3]]; await context.close(); return scenes; }

  // A nightly sync.
  scenes.sync = frames = [];
  await click(page.locator(".app-shell nav button", { hasText: "Syncs" }), 0.8);
  await click(page.getByRole("button", { name: "+ New sync" }), 0.8);
  await click(page.locator(".picker").first().locator("li.file", { hasText: w.photos }), 0.7);
  await click(page.locator(".picker").last().locator("li.file", { hasText: w.backup }), 0.7);
  await page.getByRole("button", { name: "Create sync" }).scrollIntoViewIfNeeded();
  await shot(1.6); // frequency: nightly by default
  await click(page.getByRole("button", { name: "Create sync" }), 0.2);
  await page.locator(".sync-list li").waitFor();
  await page.evaluate(() => window.scrollTo(0, 0));
  await shot(2.5);
  await context.close();
  return scenes;
}

// Scene start times: each lasts as long as its narration, plus a breath.
const LEAD = 0.45;
const starts = [];
let total = 0;
for (const [i, l] of lines.entries()) {
  starts.push(total);
  total += lengths[i] + LEAD + (l.scene === "end" ? 2.6 : 0.5);
}

// Draws the film at time t inside the stage page.
async function film(browser, scenes) {
  const context = await browser.newContext({ viewport: { width: 1280, height: 720 } });
  await context.route("**/*", (route) => {
    const name = new URL(route.request().url()).pathname.slice(1);
    if (!name) return route.fulfill({ body: readFileSync(join(web, "tour/stage.html")), contentType: "text/html" });
    const file = [join(web, "tour/art", name), join(tmp, name), join(web, "tour", name), join(web, "node_modules/@fontsource-variable/figtree/files", name)].find(existsSync);
    return file ? route.fulfill({ body: readFileSync(file), contentType: types[extname(file)] }) : route.abort();
  });
  const page = await context.newPage();
  page.on("pageerror", (e) => { throw e; });
  await page.goto(origin);
  const plan = lines.map((l, i) => ({ scene: l.scene, title: l.title ?? "", at: starts[i], len: (starts[i + 1] ?? total) - starts[i], frames: scenes[l.scene] ?? null }));
  await page.evaluate((p) => window.setup(p), plan);
  const fps = 24;
  const n = Math.round(total * fps);
  for (let f = 0; f < n; f++) {
    await page.evaluate((t) => window.render(t), f / fps);
    await page.screenshot({ path: join(tmp, `f${String(f).padStart(5, "0")}.jpg`), type: "jpeg", quality: 90 });
  }
  await context.close();
  return fps;
}

// Subtitles: one cue per sentence, timed by its share of the line.
function subtitles(lang) {
  const stamp = (s) => new Date(Math.round(s * 1000)).toISOString().slice(11, 23);
  const cues = lines.flatMap((l, i) => {
    const parts = l[lang].match(/.+?(?:[.?!](?=\s|$)|$)/g).map((x) => x.trim()).filter(Boolean);
    const chars = parts.join("").length;
    let at = starts[i] + LEAD;
    return parts.map((text) => {
      const from = at;
      at += (lengths[i] * text.length) / chars;
      return `${stamp(from)} --> ${stamp(at)}\n${text}\n`;
    });
  });
  return "WEBVTT\n\n" + cues.join("\n");
}

mkdirSync(out, { recursive: true });
const browser = await chromium.launch();
const fps = await film(browser, await clips(browser));
await browser.close();

// The voice at each scene's start, over a quiet chord.
const inputs = lines.flatMap((_, i) => ["-i", join(voice, `${i}.wav`)]);
const chord = [130.81, 196, 261.63, 329.63].map((hz) => `sin(2*PI*${hz}*t)`).join("+");
const delays = lines.map((_, i) => `[${i + 1}:a]adelay=${Math.round((starts[i] + LEAD) * 1000)}:all=1,aresample=48000[v${i}]`).join(";");
const mix = `${delays};aevalsrc='0.006*(${chord})*(0.8+0.2*sin(2*PI*0.11*t))':s=48000:d=${total},afade=t=in:d=2,afade=t=out:st=${total - 2.5}:d=2.5[pad];[pad]${lines.map((_, i) => `[v${i}]`).join("")}amix=inputs=${lines.length + 1}:normalize=0,loudnorm=I=-16:TP=-1.5,aresample=48000[a]`;
const video = join(out, `${name}.mp4`);
execFileSync("ffmpeg", ["-v", "error", "-y", "-framerate", String(fps), "-i", join(tmp, "f%05d.jpg"), ...inputs, "-filter_complex", mix,
  "-map", "0:v", "-map", "[a]", "-c:v", "libx264", "-preset", "medium", "-crf", "26", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "96k", "-ac", "1", "-t", String(total), "-movflags", "+faststart", video]);
// The still shown before the video is played.
execFileSync("ffmpeg", ["-v", "error", "-y", "-ss", "2", "-i", video, "-frames:v", "1", "-q:v", "5", join(out, `${name}.jpg`)]);
for (const lang of ["en", "tr", "es", "it", "de"]) writeFileSync(join(out, `${name}.${lang}.vtt`), subtitles(lang));
console.log(total.toFixed(1) + " s", Math.round(statSync(video).size / 1024) + " KB");
if (process.env.KEEP_FRAMES) console.log(tmp);
else rmSync(tmp, { recursive: true });
