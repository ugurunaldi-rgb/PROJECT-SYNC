// The desktop app's own screens, beside "Send". Everything goes to the server
// through /x/api/, where the app adds the session. Names are only set as text.
// ponytail: no transfer filters yet, and two-step setup shows the key as text (no QR code).
const T = {
  tr: ["Gönder", "Dosyalar", "Senkronlar", "Geçmiş", "Arama", "Yinelenenler", "Bulutlar", "Hesap", "Nereden", "Nereye", "Bulut seçin", "Kopyala", "Taşı", "Senkronize et", "Her saat", "Her gün 00:00", "Başlat", "Yeni klasör", "Klasör adı", "Sil", "İndir", "Bilgisayardan yükle", "Yukarı", "Boş klasör", "{n} öğe seçili", "Başlatıldı. Geçmiş'ten izleyebilirsiniz.", "Senkron kuruldu.", "{n} öğe silinsin mi? Buluta göre silme kalıcı olabilir.", "Sürüyor", "Durdur", "Şimdi çalıştır", "Duraklat", "Devam ettir", "duraklatıldı", "Henüz senkron yok. Dosyalar'da seçip “Senkronize et” ile kurulur.", "“{name}” senkronu silinsin mi? Dosyalar silinmez.", "Dosya adı", "Ara", "Sonuç yok", "Yinelenenleri tara", "Taranıyor…", "Yinelenen dosya bulunamadı", "Bunu sil", "{path} silinsin mi? Diğer kopya kalır.", "Bulut bağla", "Bağlantı adı", "Tarayıcınızda girişi tamamlayın, sonra Yenile'ye basın.", "Yenile", "Kaldır", "“{name}” bağlantısı kaldırılsın mı? Buluttaki dosyalar kalır.", "Diğer bulut türleri (S3, FTP, WebDAV) için flingsync.com", "Sosyal medya", "Kopyalandı", "Taşındı", "Aynı klasör iki tarafta olamaz", "Klasör yükle", "Paylaşım linki", "{n} gün", "Linki kopyala", "Link kopyalandı", "Açık linkler", "Linki kapat", "Bu linkin sonu yok; bulutunuzdan kapatabilirsiniz.", "İki adımlı doğrulama", "Aç", "Kapat", "Doğrulama uygulamanıza bu anahtarı girin, sonra uygulamadaki kodu yazın.", "Kod", "Parolayı değiştir", "Mevcut parola", "Yeni parola", "Parola değişti.", "Hesabı sil", "Onay için parolanız (parolanız yoksa e-posta adresiniz)", "Hesabınız silinsin mi? Bu geri alınamaz. Buluttaki dosyalarınız kalır.", "Açık", "Kapalı", "Tek yönlü", "İki yönlü", "İki klasör aynı tutulur: eksik olan karşıya kopyalanır, hiçbir şey silinmez."],
  es: ["Enviar", "Archivos", "Sincronizaciones", "Historial", "Buscar", "Duplicados", "Nubes", "Cuenta", "Desde", "Hacia", "Elige una nube", "Copiar", "Mover", "Sincronizar", "Cada hora", "Cada día 00:00", "Empezar", "Nueva carpeta", "Nombre de carpeta", "Eliminar", "Descargar", "Subir desde el equipo", "Subir nivel", "Carpeta vacía", "{n} elementos elegidos", "Empezado. Síguelo en Historial.", "Sincronización creada.", "¿Eliminar {n} elementos? Según la nube puede ser definitivo.", "En curso", "Parar", "Ejecutar ahora", "Pausar", "Reanudar", "en pausa", "Aún no hay sincronizaciones. Elige en Archivos y pulsa “Sincronizar”.", "¿Eliminar la sincronización “{name}”? Los archivos no se borran.", "Nombre de archivo", "Buscar", "Sin resultados", "Buscar duplicados", "Buscando…", "No hay duplicados", "Eliminar esta", "¿Eliminar {path}? La otra copia se queda.", "Conectar una nube", "Nombre de la conexión", "Termina de entrar en tu navegador y pulsa Actualizar.", "Actualizar", "Quitar", "¿Quitar “{name}”? Los archivos de la nube se quedan.", "Otros tipos (S3, FTP, WebDAV) en flingsync.com", "Redes sociales", "Copiado", "Movido", "No puede ser la misma carpeta en ambos lados", "Subir una carpeta", "Enlace para compartir", "{n} días", "Copiar enlace", "Enlace copiado", "Enlaces abiertos", "Cerrar enlace", "Este enlace no caduca; ciérralo en tu nube.", "Verificación en dos pasos", "Activar", "Desactivar", "Introduce esta clave en tu app de autenticación y escribe el código que muestra.", "Código", "Cambiar contraseña", "Contraseña actual", "Contraseña nueva", "Contraseña cambiada.", "Eliminar cuenta", "Tu contraseña para confirmar (tu correo si no tienes)", "¿Eliminar tu cuenta? No se puede deshacer. Los archivos de tus nubes se quedan.", "Activada", "Desactivada", "Un sentido", "Dos sentidos", "Las dos carpetas se mantienen iguales: lo que falta se copia al otro lado y no se borra nada."],
  it: ["Invia", "File", "Sincronizzazioni", "Cronologia", "Cerca", "Duplicati", "Cloud", "Account", "Da", "A", "Scegli un cloud", "Copia", "Sposta", "Sincronizza", "Ogni ora", "Ogni giorno 00:00", "Avvia", "Nuova cartella", "Nome cartella", "Elimina", "Scarica", "Carica dal computer", "Su", "Cartella vuota", "{n} elementi scelti", "Avviato. Seguilo in Cronologia.", "Sincronizzazione creata.", "Eliminare {n} elementi? A seconda del cloud può essere definitivo.", "In corso", "Ferma", "Esegui ora", "Pausa", "Riprendi", "in pausa", "Nessuna sincronizzazione. Scegli in File e premi “Sincronizza”.", "Eliminare la sincronizzazione “{name}”? I file restano.", "Nome file", "Cerca", "Nessun risultato", "Cerca duplicati", "Ricerca…", "Nessun duplicato", "Elimina questa", "Eliminare {path}? L'altra copia resta.", "Collega un cloud", "Nome del collegamento", "Completa l'accesso nel browser, poi premi Aggiorna.", "Aggiorna", "Rimuovi", "Rimuovere “{name}”? I file nel cloud restano.", "Altri tipi (S3, FTP, WebDAV) su flingsync.com", "Social media", "Copiato", "Spostato", "Non può essere la stessa cartella su entrambi i lati", "Carica una cartella", "Link di condivisione", "{n} giorni", "Copia link", "Link copiato", "Link aperti", "Chiudi link", "Questo link non scade; chiudilo nel tuo cloud.", "Verifica in due passaggi", "Attiva", "Disattiva", "Inserisci questa chiave nell'app di autenticazione, poi scrivi il codice che mostra.", "Codice", "Cambia password", "Password attuale", "Nuova password", "Password cambiata.", "Elimina account", "La tua password per confermare (l'email se non ne hai)", "Eliminare l'account? Non si può annullare. I file nei tuoi cloud restano.", "Attiva", "Non attiva", "Una direzione", "Due direzioni", "Le due cartelle restano uguali: ciò che manca viene copiato dall'altra parte e non si elimina nulla."],
  de: ["Senden", "Dateien", "Synchronisierungen", "Verlauf", "Suche", "Duplikate", "Clouds", "Konto", "Von", "Nach", "Cloud wählen", "Kopieren", "Verschieben", "Synchronisieren", "Stündlich", "Täglich 00:00", "Starten", "Neuer Ordner", "Ordnername", "Löschen", "Herunterladen", "Vom Computer hochladen", "Hoch", "Leerer Ordner", "{n} Elemente gewählt", "Gestartet. Im Verlauf verfolgen.", "Synchronisierung angelegt.", "{n} Elemente löschen? Je nach Cloud endgültig.", "Läuft", "Stopp", "Jetzt ausführen", "Pausieren", "Fortsetzen", "pausiert", "Noch keine Synchronisierung. In Dateien wählen und „Synchronisieren“.", "Synchronisierung „{name}“ löschen? Dateien bleiben.", "Dateiname", "Suchen", "Keine Treffer", "Duplikate suchen", "Suche läuft…", "Keine Duplikate", "Diese löschen", "{path} löschen? Die andere Kopie bleibt.", "Cloud verbinden", "Name der Verbindung", "Anmeldung im Browser abschließen, dann Aktualisieren.", "Aktualisieren", "Entfernen", "„{name}“ entfernen? Dateien in der Cloud bleiben.", "Weitere Arten (S3, FTP, WebDAV) auf flingsync.com", "Soziale Medien", "Kopiert", "Verschoben", "Nicht derselbe Ordner auf beiden Seiten", "Ordner hochladen", "Freigabelink", "{n} Tage", "Link kopieren", "Link kopiert", "Offene Links", "Link schließen", "Dieser Link läuft nicht ab; in deiner Cloud schließen.", "Zwei-Faktor-Schutz", "Einschalten", "Ausschalten", "Gib diesen Schlüssel in deine Authenticator-App ein, dann den Code aus der App.", "Code", "Passwort ändern", "Aktuelles Passwort", "Neues Passwort", "Passwort geändert.", "Konto löschen", "Zur Bestätigung dein Passwort (ohne Passwort: deine E-Mail-Adresse)", "Konto löschen? Das lässt sich nicht rückgängig machen. Deine Dateien in den Clouds bleiben.", "Ein", "Aus", "Einweg", "Zweiweg", "Beide Ordner bleiben gleich: Fehlendes wird auf die andere Seite kopiert, nichts wird gelöscht."],
  en: ["Send", "Files", "Syncs", "History", "Search", "Duplicates", "Clouds", "Account", "From", "To", "Choose a cloud", "Copy", "Move", "Synchronize", "Every hour", "Every day 00:00", "Start", "New folder", "Folder name", "Delete", "Download", "Upload from this computer", "Up", "Empty folder", "{n} items chosen", "Started. Follow it in History.", "The sync is set up.", "Delete {n} items? Depending on the cloud this may be permanent.", "Running", "Stop", "Run now", "Pause", "Resume", "paused", "No syncs yet. Choose items in Files and press “Synchronize”.", "Delete the sync “{name}”? No files are deleted.", "File name", "Search", "No results", "Look for duplicates", "Looking…", "No duplicate files found", "Delete this one", "Delete {path}? The other copy stays.", "Connect a cloud", "Connection name", "Finish signing in in your browser, then press Refresh.", "Refresh", "Remove", "Remove “{name}”? The files in the cloud stay.", "Other cloud types (S3, FTP, WebDAV) on flingsync.com", "Social media", "Copied", "Moved", "Both sides cannot be the same folder", "Upload a folder", "Share link", "{n} days", "Copy link", "Link copied", "Open links", "Close link", "This link has no end; close it in your cloud.", "Two-step verification", "Turn on", "Turn off", "Enter this key in your authenticator app, then type the code it shows.", "Code", "Change password", "Current password", "New password", "Password changed.", "Delete account", "Your password to confirm (your email address if you have none)", "Delete your account? This cannot be undone. The files in your clouds stay.", "On", "Off", "One way", "Two way", "Both folders are kept the same: what is missing is copied to the other side, and nothing is deleted."],
};
const [sendTab, filesTab, syncsTab, historyTab, searchTab, dupTab, cloudsTab, accountTab, fromT, toT, chooseCloud, copyT, moveT, syncT, hourlyT, dailyT, startT, newFolderT, folderNameT, deleteT, downloadT, uploadT, upT, emptyT, chosenT, startedT, syncedT, askDelete, runningT, haltT, runNowT, pauseT, resumeT, pausedT, noSyncs, askDropSync, fileNameT, findT, noResults, scanT, scanningT, noDups, dropCopyT, askDropCopy, connectT, connNameT, finishT, refreshT, removeCloudT, askRemoveCloud, otherKinds, socialT, copiedT, movedT, sameT,
  folderUpT, shareT, daysT, copyLinkT, linkCopiedT, linksT, closeLinkT, noEndT, twoStepT, turnOnT, turnOffT, keyHintT, mfaCodeT, changePwT, curPwT, newPwT, pwChangedT, dropAccountT, dropHintT, askDropAccount, onT, offT, oneWayT, twoWayT, twoWayHintT] = T[lang] || T.en;

const enc = encodeURIComponent;
const api = async (method, path, body) => {
  const r = await fetch("/x/api" + path, { method, headers: { "X-FS": KEY, ...(body ? { "Content-Type": "application/json" } : {}) }, body: body ? JSON.stringify(body) : undefined });
  if (r.status === 204) return null;
  const out = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(out.error || r.status);
  return out;
};
const parentOf = (p) => p.split("/").slice(0, -1).join("/");
const baseOf = (p) => p.slice(p.lastIndexOf("/") + 1);
const trashes = ["gdrive_oauth", "onedrive_oauth", "onedrive_app", "dropbox_oauth", "box_oauth"]; // connections.Trashes
const browsable = [...trashes.filter((k) => k !== "onedrive_app"), "gphotos_oauth", "s3_keys", "s3_role", "azblob_connstr", "gcs_service_account", "ftp_login", "sftp_login", "webdav_login"];
const channels = [["YouTube", "https://www.youtube.com/channel/UC_c2DWT6cVFICK7VlyqMdug"], ["LinkedIn", "https://www.linkedin.com/company/flingsync/"], ["Facebook", "https://www.facebook.com/profile.php?id=61598390963123"], ["Instagram", "https://www.instagram.com/flingsync/"]];

let tab = "send", clouds = [], note = "", problem = "", busy = false;
const pane = () => ({ conn: "", path: "", entries: [], picked: new Set() });
const left = pane(), right = pane();
let mode = "copy", every = "day";

const nav = document.getElementById("nav"), screenBox = document.getElementById("screen"), appBox = document.getElementById("app");
let shown = false;
// The page calls this after every draw: the tabs exist only when signed in.
function showNav(on) {
  if (on === shown) return;
  shown = on;
  if (!on) { tab = "send"; clouds = []; Object.assign(left, pane()); Object.assign(right, pane()); }
  drawScreen();
}
async function run(f) {
  if (busy) return;
  busy = true; problem = ""; note = "";
  try { await f(); } catch (e) { problem = e.message; }
  busy = false; drawScreen();
}
const btn = (label, onclick, more = {}) => h("button", { type: "button", onclick, ...more }, label);
const toggle = (label, on, onclick) => btn(label, onclick, { ariaPressed: String(on) });

async function loadClouds() { clouds = (await api("GET", "/connections")).connections || []; }
const cloudOf = (name) => clouds.find((c) => c.name === name);
async function list(p, path) {
  const out = await api("GET", "/connections/" + enc(p.conn) + "/browse?path=" + enc(path));
  p.path = path; p.entries = (out.entries || []).sort((a, b) => b.dir - a.dir || a.name.localeCompare(b.name, lang)); p.picked = new Set();
}
const chosen = (p) => p.entries.filter((e) => p.picked.has(e.path));

function paneView(p, label, pickable) {
  const root = cloudOf(p.conn)?.root || "";
  const select = h("select", { ariaLabel: label, onchange: () => run(async () => { p.conn = select.value; p.entries = []; if (p.conn) await list(p, cloudOf(p.conn).root || ""); }) },
    h("option", { value: "" }, chooseCloud), clouds.filter((c) => browsable.includes(c.kind)).map((c) => h("option", { value: c.name }, c.name)));
  select.value = p.conn;
  return h("section", { className: "card pane" }, h("h2", {}, label), select,
    p.conn && h("p", { className: "mut" }, p.conn + (p.path ? "/" + p.path : "")),
    p.conn && p.path !== root && btn("← " + upT, () => run(() => list(p, parentOf(p.path)))),
    p.conn && h("ul", { className: "files" }, p.entries.map((e) => h("li", {},
      pickable && h("input", { type: "checkbox", ariaLabel: e.name, checked: p.picked.has(e.path), onchange: (ev) => { ev.target.checked ? p.picked.add(e.path) : p.picked.delete(e.path); drawScreen(); } }),
      e.dir ? btn(e.name + "/", () => run(() => list(p, e.path)), { className: "name" }) : h("span", { className: "name" }, e.name),
      !e.dir && h("span", { className: "mut" }, size(e.size))))),
    p.conn && !p.entries.length && h("p", { className: "mut" }, emptyT));
}

let twoWay = false;
async function transfer() {
  const items = chosen(left);
  const first = items[0];
  if (left.conn === right.conn && items.some((i) => parentOf(i.path) === right.path || i.path === right.path)) throw new Error(sameT);
  if (mode !== "sync") {
    await api("POST", "/transfers", { source_connection: left.conn, items: items.map((i) => ({ path: i.path, dir: i.dir })), destination_connection: right.conn, destination_path: right.path, lang, move: mode === "move" });
    note = startedT;
  } else {
    const one = items.length === 1 && first.dir ? first : null; // a single folder is synced as a folder
    const names = new Set((await api("GET", "/pairs") || []).map((x) => x.name));
    const base = ((items.length === 1 ? baseOf(first.path) : left.conn) + " - " + right.conn).replace(/[\\/?#%]/g, " ").slice(0, 60);
    let name = base;
    for (let i = 2; names.has(name); i++) name = base + " " + i;
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    await api("POST", "/pairs", { name, source: "", destination: "", source_connection: left.conn, source_folder: one ? one.path : left.path,
      destination_connection: right.conn, destination_folder: !twoWay && one && baseOf(right.path) !== baseOf(one.path) ? (right.path ? right.path + "/" : "") + baseOf(one.path) : right.path,
      only: one ? undefined : items.map((i) => baseOf(i.path)),
      ...(every === "hour" ? { every_seconds: 3600 } : { every_seconds: 0, cron: "CRON_TZ=" + tz + " 0 0 * * *" }),
      enabled: true, max_delete: -1, delete_missing: !twoWay && trashes.includes(cloudOf(right.conn).kind), conflict_policy: "keep_both", mode: twoWay ? "bisync" : "mirror" });
    note = syncedT;
  }
  left.picked = new Set();
}

let link = null, days = 7;
const copy = (text) => run(async () => { await navigator.clipboard.writeText(text); note = linkCopiedT; });
function shareRow() {
  const items = chosen(left);
  const pickDays = h("select", { ariaLabel: shareT, style: "width:auto", onchange: () => { days = Number(pickDays.value); } }, [1, 7, 30].map((n) => h("option", { value: n }, fill(daysT, { n }))));
  pickDays.value = days;
  return h("div", {}, h("div", { className: "row" }, pickDays, btn(shareT, () => run(async () => {
    link = await api("POST", "/shares", { connection: left.conn, path: items[0].path, dir: items[0].dir, days });
  }), { disabled: items.length !== 1 })),
  link && h("div", {}, h("input", { readOnly: true, value: link.url, ariaLabel: shareT }), btn(copyLinkT, () => copy(link.url)), !link.expires_at && h("p", { className: "mut" }, noEndT)));
}

function filesView() {
  const n = left.picked.size;
  const canMove = left.conn && trashes.includes(cloudOf(left.conn).kind) && cloudOf(left.conn).access !== "read";
  if (mode === "move" && !canMove) mode = "copy";
  const name = h("input", { placeholder: folderNameT });
  const picker = (more) => h("input", { type: "file", multiple: true, ...more, onchange: (ev) => run(async () => {
    for (const f of ev.target.files) {
      const r = await fetch("/x/api/connections/" + enc(left.conn) + "/upload?path=" + enc(left.path) + "&name=" + enc(f.webkitRelativePath || f.name), { method: "PUT", headers: { "X-FS": KEY, "Content-Type": "application/octet-stream" }, body: f });
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.status);
    }
    await list(left, left.path);
  }) });
  return [h("div", { className: "two" }, paneView(left, fromT, true), paneView(right, toT, false)),
    left.conn && h("div", { className: "card" }, h("p", {}, fill(chosenT, { n })),
      h("div", { className: "row" }, toggle(copyT, mode === "copy", () => { mode = "copy"; drawScreen(); }),
        canMove && toggle(moveT, mode === "move", () => { mode = "move"; drawScreen(); }),
        toggle(syncT, mode === "sync", () => { mode = "sync"; drawScreen(); })),
      mode === "sync" && h("div", { className: "row" }, toggle(oneWayT, !twoWay, () => { twoWay = false; drawScreen(); }), toggle(twoWayT, twoWay, () => { twoWay = true; drawScreen(); })),
      mode === "sync" && twoWay && h("p", {}, twoWayHintT),
      mode === "sync" && h("div", { className: "row" }, toggle(hourlyT, every === "hour", () => { every = "hour"; drawScreen(); }), toggle(dailyT, every === "day", () => { every = "day"; drawScreen(); })),
      h("p", {}, btn(startT, () => run(transfer), { className: "go", disabled: !n || !right.conn || busy })),
      h("div", { className: "row" },
        btn(downloadT, () => run(async () => {
          for (const e of chosen(left).filter((x) => !x.dir)) {
            const r = await fetch("/x/api/connections/" + enc(left.conn) + "/download?path=" + enc(e.path), { headers: { "X-FS": KEY } });
            if (!r.ok) throw new Error(r.status);
            const url = URL.createObjectURL(await r.blob());
            h("a", { href: url, download: e.name }).click();
            setTimeout(() => URL.revokeObjectURL(url), 60000);
          }
        }), { disabled: !chosen(left).some((x) => !x.dir) }),
        btn(deleteT, () => {
          if (!confirm(fill(askDelete, { n }))) return;
          run(async () => {
            const items = chosen(left);
            await api("POST", "/files/delete", { connection: left.conn, paths: items.filter((x) => !x.dir).map((x) => x.path), folders: items.filter((x) => x.dir).map((x) => x.path) });
            await list(left, left.path);
          });
        }, { disabled: !n })),
      h("form", { className: "row", onsubmit: (e) => { e.preventDefault(); if (name.value) run(async () => { await api("POST", "/files/folder", { connection: left.conn, path: left.path, name: name.value }); await list(left, left.path); }); } },
        name, h("button", {}, newFolderT)),
      h("p", {}, h("label", {}, uploadT + " ", picker({}))),
      h("p", {}, h("label", {}, folderUpT + " ", picker({ webkitdirectory: true }))),
      shareRow())];
}

let pairs = [], running = [], past = [], found = null, scan = null, me = null, shares = [], setup = null;
async function loadTab() {
  if (tab === "files") { await loadClouds(); if (left.conn) await list(left, left.path); if (right.conn) await list(right, right.path); }
  if (tab === "syncs") pairs = await api("GET", "/pairs") || [];
  if (tab === "history") { running = ((await api("GET", "/transfers")).transfers || []).filter((x) => !x.finished); past = (await api("GET", "/transfers/history")).transfers || []; }
  if (tab === "search" || tab === "clouds") await loadClouds();
  if (tab === "account") { me = await api("GET", "/auth/me"); shares = (await api("GET", "/shares")).shares || []; }
}

const path = (n) => "/pairs/" + enc(n);
function syncsView() {
  if (!pairs.length) return [h("p", { className: "mut" }, noSyncs)];
  return pairs.map((p) => h("div", { className: "card" },
    h("div", {}, p.name), h("div", { className: "mut" }, [p.source_connection, p.source_folder].filter(Boolean).join("/") + " → " + [p.destination_connection, p.destination_folder].filter(Boolean).join("/")),
    h("div", { className: "mut" }, [p.enabled ? p.active && runningT : pausedT, p.last_synced_at && new Date(p.last_synced_at).toLocaleString(lang), p.last_error].filter(Boolean).join(" · ")),
    h("div", { className: "row" }, btn(runNowT, () => run(async () => { await api("POST", path(p.name) + "/run"); await loadTab(); })),
      // the whole pair goes back: leaving a field out would drop it
      btn(p.enabled ? pauseT : resumeT, () => run(async () => { const keep = "name source destination source_endpoint destination_endpoint delete_missing max_delete every_seconds cron source_connection destination_connection mode conflict_policy encryption_key encrypted_side only".split(" ");
        await api("PUT", path(p.name), { ...Object.fromEntries(keep.map((k) => [k, p[k]])), enabled: !p.enabled }); await loadTab(); })),
      btn(deleteT, () => { if (confirm(fill(askDropSync, { name: p.name }))) run(async () => { await api("DELETE", path(p.name)); await loadTab(); }); }))));
}
function historyRows() {
  const row = (x, live) => h("div", { className: "card" },
    h("div", {}, (x.request?.items || []).map((i) => baseOf(i.path)).slice(0, 4).join(", ")),
    h("div", { className: "mut" }, x.request?.source_connection + " → " + [x.request?.destination_connection, x.request?.destination_path].filter(Boolean).join("/")),
    h("div", { className: "mut" }, [live ? runningT : x.state === "done" ? (x.request?.move ? movedT : copiedT) : x.state, x.files_done + "/" + x.files, size(x.bytes_done), new Date(x.started).toLocaleString(lang)].join(" · ")),
    (x.errors || []).slice(0, 3).map((e) => h("div", { className: "err" }, e)),
    live && btn(haltT, () => run(async () => { await api("POST", "/transfers/" + enc(x.id) + "/cancel"); await loadTab(); })));
  return [btn(refreshT, () => run(loadTab)), running.map((x) => row(x, true)), past.filter((x) => x.finished).map((x) => row(x, false))];
}
function searchView() {
  const q = h("input", { placeholder: fileNameT, value: found?.q || "" });
  return [h("form", { className: "row", onsubmit: (e) => { e.preventDefault(); if (q.value) run(async () => { found = { q: q.value, ...(await api("GET", "/search?q=" + enc(q.value))) }; }); } }, q, h("button", {}, findT)),
    found && !found.results?.length && h("p", { className: "mut" }, noResults),
    found && (found.results || []).map((r) => h("div", { className: "card" }, h("div", {}, r.name), h("div", { className: "mut" }, r.connection + "/" + r.path),
      btn(filesTab, () => run(async () => { tab = "files"; left.conn = r.connection; await list(left, r.dir ? r.path : parentOf(r.path)); if (!r.dir) left.picked.add(r.path); })))),
    found && (found.failed || []).map((x) => h("p", { className: "err" }, x))];
}
function dupView() {
  return [btn(busy ? scanningT : scanT, () => { run(async () => { scan = await api("GET", "/duplicates"); }); drawScreen(); }, { disabled: busy }),
    scan && !scan.groups?.length && h("p", { className: "mut" }, noDups),
    scan && (scan.groups || []).map((g) => h("div", { className: "card" }, h("p", {}, g.files[0].name + " · " + size(g.size)),
      g.files.map((f, i) => h("div", { className: "row" }, h("span", { className: "name" }, f.connection + "/" + f.path),
        btn(dropCopyT, () => {
          if (!confirm(fill(askDropCopy, { path: f.connection + "/" + f.path }))) return;
          const keep = g.files[i ? 0 : 1];
          run(async () => { await api("POST", "/duplicates/delete", { keep: { connection: keep.connection, path: keep.path }, remove: { connection: f.connection, path: f.path } }); scan = await api("GET", "/duplicates"); });
        }, { disabled: g.files.length < 2 })))))];
}
const visit = (url) => run(() => call("/x/open", { url }));
function cloudsView() {
  const name = h("input", { placeholder: connNameT, required: true });
  const connect = (provider, label) => btn(label, () => { if (name.reportValidity()) run(async () => { const out = await api("POST", "/connections/oauth/start", { name: name.value, provider }); await call("/x/open", { url: out.url }); note = finishT; }); });
  return [h("div", { className: "card" }, h("h2", {}, connectT), name,
      h("div", { className: "row" }, connect("google", "Google Drive"), connect("microsoft", "OneDrive"), connect("dropbox", "Dropbox"), connect("box", "Box"), connect("google_photos", "Google Photos"), connect("yandex", "Yandex Disk")),
      h("p", {}, btn(otherKinds, () => visit("https://flingsync.com/app"), { className: "link" }))),
    btn(refreshT, () => run(loadTab)),
    clouds.map((c) => h("div", { className: "card row" }, h("span", { className: "name" }, c.name), c.health && c.health !== "ok" && h("span", { className: "err" }, c.health_error || c.health),
      btn(removeCloudT, () => { if (confirm(fill(askRemoveCloud, { name: c.name }))) run(async () => { await api("DELETE", "/connections/" + enc(c.name)); await loadTab(); }); })))];
}
function twoStep() {
  const code = h("input", { inputMode: "numeric", placeholder: mfaCodeT, autocomplete: "one-time-code", required: true });
  const send = (path) => (e) => { e.preventDefault(); run(async () => { await api("POST", path, { code: code.value.trim() }); setup = null; await loadTab(); }); };
  return h("div", { className: "card" }, h("h2", {}, twoStepT), h("p", { className: "mut" }, me.mfa_enrolled ? onT : offT),
    me.mfa_enrolled ? h("form", { onsubmit: send("/auth/mfa/disable") }, code, h("button", {}, turnOffT))
      : !setup ? btn(turnOnT, () => run(async () => { setup = await api("POST", "/auth/mfa/setup"); }))
      : h("form", { onsubmit: send("/auth/mfa/verify") }, h("p", {}, keyHintT), h("input", { readOnly: true, value: setup.secret, ariaLabel: twoStepT }), code, h("button", {}, turnOnT)));
}
function passwordForm() {
  const current = h("input", { type: "password", placeholder: curPwT, autocomplete: "current-password" });
  const next = h("input", { type: "password", placeholder: newPwT, autocomplete: "new-password", required: true });
  return h("form", { className: "card", onsubmit: (e) => { e.preventDefault(); run(async () => { await api("POST", "/auth/password", { current: current.value, new: next.value }); note = pwChangedT; }); } },
    h("h2", {}, changePwT), current, next, h("button", {}, changePwT));
}
function dropAccount() {
  const proof = h("input", { type: "password", placeholder: dropHintT, ariaLabel: dropHintT, required: true });
  return h("form", { className: "card", onsubmit: (e) => { e.preventDefault(); if (!confirm(askDropAccount)) return;
    run(async () => { await api("DELETE", "/auth/account", { password: proof.value }); await call("/x/signout", {}).catch(() => {}); }); } },
    h("h2", {}, dropAccountT), h("p", { className: "mut" }, dropHintT), proof, h("button", {}, dropAccountT));
}
function accountView() {
  return [me && h("p", {}, me.email), me && [twoStep(), passwordForm()],
    shares.length > 0 && h("div", { className: "card" }, h("h2", {}, linksT), shares.map((x) => h("div", { className: "row" },
      h("span", { className: "name" }, x.connection + "/" + x.path), h("span", { className: "mut" }, new Date(x.expires_at).toLocaleDateString(lang)),
      btn(closeLinkT, () => run(async () => { await api("DELETE", "/shares/" + x.id); await loadTab(); }))))),
    h("h2", {}, socialT), h("div", { className: "row" }, channels.map(([n, u]) => btn(n, () => visit(u)))),
    me && dropAccount()];
}

const views = { files: filesView, syncs: syncsView, history: historyRows, search: searchView, dup: dupView, clouds: cloudsView, account: accountView };
function drawScreen() {
  appBox.hidden = tab !== "send";
  screenBox.hidden = tab === "send";
  const tabs = [["send", sendTab], ["files", filesTab], ["syncs", syncsTab], ["history", historyTab], ["search", searchTab], ["dup", dupTab], ["clouds", cloudsTab], ["account", accountTab]];
  nav.replaceChildren(...(shown ? tabs.map(([id, label]) => toggle(label, tab === id, () => { if (busy) return; tab = id; drawScreen(); run(loadTab); })) : []));
  screenBox.replaceChildren(...(tab === "send" ? [] : [problem && h("p", { className: "err", role: "alert" }, problem), note && h("p", { role: "status" }, note), views[tab]()].flat(Infinity).filter(Boolean)));
}
