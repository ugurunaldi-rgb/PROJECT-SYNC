import type { Lang } from "./landingText";

// One public page per pair of clouds, e.g. /move/onedrive-to-google-drive and
// /tr/move/onedrive-to-google-drive (also /es, /it, /de). The notes state how the product really
// behaves for each service (see README.md and docs/PILOT.md).
type Note = Record<Lang, string[]>;
type Service = { slug: string; name: string; connect: Record<Lang, string>; from: Note; to: Note };

const services: Service[] = [
  {
    slug: "onedrive", name: "OneDrive",
    connect: { en: "Sign in to OneDrive on Microsoft's own page.", tr: "Microsoft'un kendi sayfasında OneDrive oturumu açın.", es: "Inicia sesión en OneDrive en la página de Microsoft.", it: "Accedi a OneDrive sulla pagina di Microsoft.", de: "Melde dich auf der Seite von Microsoft bei OneDrive an." },
    from: {
      en: ["After the first sync, OneDrive tells us what changed, so later runs do not read the whole drive again."],
      tr: ["İlk senkrondan sonra neyin değiştiğini OneDrive bildirir; sonraki çalışmalar tüm sürücüyü yeniden okumaz."], es: ["Tras la primera sincronización, OneDrive nos dice qué cambió, así que no se vuelve a leer toda la unidad."], it: ["Dopo la prima sincronizzazione OneDrive ci dice cosa è cambiato, quindi non si rilegge tutto il drive."], de: ["Nach der ersten Synchronisierung meldet OneDrive die Änderungen; spätere Läufe lesen nicht wieder alles."],
    },
    to: {
      en: ["Large files are uploaded to OneDrive in parts, so one file can be many gigabytes."],
      tr: ["Büyük dosyalar OneDrive'a parça parça yüklenir; tek dosya gigabaytlarca olabilir."], es: ["Los archivos grandes se suben a OneDrive por partes, así que un archivo puede ocupar muchos gigabytes."], it: ["I file grandi vengono caricati su OneDrive a blocchi, quindi un file può essere di molti gigabyte."], de: ["Große Dateien werden in Teilen zu OneDrive hochgeladen; eine Datei kann viele Gigabyte groß sein."],
    },
  },
  {
    slug: "google-drive", name: "Google Drive",
    connect: { en: "Sign in to Google Drive on Google's own page.", tr: "Google'ın kendi sayfasında Google Drive oturumu açın.", es: "Inicia sesión en Google Drive en la página de Google.", it: "Accedi a Google Drive sulla pagina di Google.", de: "Melde dich auf der Seite von Google bei Google Drive an." },
    from: {
      en: ["In a sync, Google Docs, Sheets, Slides and Drawings are exported as Word, Excel, PowerPoint and PDF files. Google limits each exported file to 10 MB.", "Google Forms cannot be exported and are skipped."],
      tr: ["Senkronda Google Dokümanlar, E-Tablolar, Slaytlar ve Çizimler; Word, Excel, PowerPoint ve PDF olarak dışa aktarılır. Google dışa aktarılan her dosyayı 10 MB ile sınırlar.", "Google Formlar dışa aktarılamadığı için atlanır."], es: ["En una sincronización, los Documentos, Hojas, Presentaciones y Dibujos de Google se exportan como Word, Excel, PowerPoint y PDF. Google limita cada archivo exportado a 10 MB.", "Los Formularios de Google no se pueden exportar y se omiten."], it: ["In una sincronizzazione, Documenti, Fogli, Presentazioni e Disegni Google sono esportati in Word, Excel, PowerPoint e PDF. Google limita ogni file esportato a 10 MB.", "I Moduli Google non si possono esportare e vengono saltati."], de: ["Bei einer Synchronisierung werden Google Docs, Tabellen, Präsentationen und Zeichnungen als Word, Excel, PowerPoint und PDF exportiert. Google begrenzt jede exportierte Datei auf 10 MB.", "Google Formulare lassen sich nicht exportieren und werden übersprungen."],
    },
    to: {
      en: ["Google Docs and Sheets already in the destination are never changed.", "If a sync removes a file from Google Drive, it goes to the Drive trash, so you can still restore it."],
      tr: ["Hedefte duran Google Dokümanlar ve E-Tablolar hiç değiştirilmez.", "Senkron Google Drive'dan bir dosya kaldırırsa dosya Drive çöp kutusuna gider; geri alabilirsiniz."], es: ["Los Documentos y Hojas de Google que ya están en el destino nunca se modifican.", "Si una sincronización quita un archivo de Google Drive, va a la papelera de Drive y puedes recuperarlo."], it: ["I Documenti e Fogli Google già presenti nella destinazione non vengono mai modificati.", "Se una sincronizzazione rimuove un file da Google Drive, finisce nel cestino di Drive e puoi ripristinarlo."], de: ["Google Docs und Tabellen, die schon im Ziel liegen, werden nie verändert.", "Entfernt eine Synchronisierung eine Datei aus Google Drive, landet sie im Drive-Papierkorb und lässt sich wiederherstellen."],
    },
  },
  {
    slug: "dropbox", name: "Dropbox",
    connect: { en: "Sign in to Dropbox on Dropbox's own page.", tr: "Dropbox'ın kendi sayfasında oturum açın.", es: "Inicia sesión en Dropbox en la página de Dropbox.", it: "Accedi a Dropbox sulla pagina di Dropbox.", de: "Melde dich auf der Seite von Dropbox an." },
    from: {
      en: ["After the first sync, only what changed in Dropbox is read."],
      tr: ["İlk senkrondan sonra yalnızca Dropbox'ta değişenler okunur."], es: ["Tras la primera sincronización, solo se lee lo que cambió en Dropbox."], it: ["Dopo la prima sincronizzazione si legge solo ciò che è cambiato in Dropbox."], de: ["Nach der ersten Synchronisierung wird nur gelesen, was sich in Dropbox geändert hat."],
    },
    to: {
      en: ["Each upload is compared with Dropbox's own content hash once it lands."],
      tr: ["Her yükleme, yerine ulaşınca Dropbox'ın kendi içerik özetiyle karşılaştırılır."], es: ["Cada subida se compara con el hash de contenido de Dropbox al llegar."], it: ["Ogni caricamento viene confrontato con l'hash del contenuto di Dropbox all'arrivo."], de: ["Jeder Upload wird nach der Ankunft mit Dropbox' eigenem Inhalts-Hash verglichen."],
    },
  },
  {
    slug: "amazon-s3", name: "Amazon S3",
    connect: { en: "Add an access key for the S3 bucket. We keep it encrypted.", tr: "S3 kovası için bir erişim anahtarı ekleyin. Anahtarı şifreli saklarız.", es: "Añade una clave de acceso para el bucket de S3. La guardamos cifrada.", it: "Aggiungi una chiave di accesso per il bucket S3. La conserviamo cifrata.", de: "Füge einen Zugriffsschlüssel für den S3-Bucket hinzu. Wir speichern ihn verschlüsselt." },
    from: {
      en: ["A read-only key is enough when you only copy out of S3."],
      tr: ["S3'ten yalnızca kopya alacaksanız salt okunur bir anahtar yeterlidir."], es: ["Si solo vas a copiar desde S3, basta con una clave de solo lectura."], it: ["Se copi soltanto da S3, basta una chiave di sola lettura."], de: ["Wenn du nur aus S3 herauskopierst, reicht ein Schlüssel mit Lesezugriff."],
    },
    to: {
      en: ["Files keep their folder structure as object keys, so they are easy to find in the S3 console."],
      tr: ["Klasör yapısı nesne adlarında korunur; dosyaları S3 konsolunda kolayca bulursunuz."], es: ["Los archivos conservan la estructura de carpetas como claves de objeto, fáciles de encontrar en la consola de S3."], it: ["I file mantengono la struttura di cartelle come chiavi degli oggetti, facili da trovare nella console S3."], de: ["Die Ordnerstruktur bleibt in den Objektschlüsseln erhalten, so findest du Dateien leicht in der S3-Konsole."],
    },
  },
  {
    slug: "nextcloud", name: "Nextcloud",
    connect: { en: "Sign in on your own Nextcloud's page.", tr: "Kendi Nextcloud sayfanızda oturum açın.", es: "Inicia sesión en la página de tu Nextcloud.", it: "Accedi dalla pagina del tuo Nextcloud.", de: "Melde dich auf der Seite deiner Nextcloud an." },
    from: { en: ["Your Nextcloud must be reachable from the internet over https."], tr: ["Nextcloud sunucunuz internetten https ile erişilebilir olmalıdır."], es: ["Tu Nextcloud debe ser accesible desde internet por https."], it: ["Il tuo Nextcloud deve essere raggiungibile da internet tramite https."], de: ["Deine Nextcloud muss über https aus dem Internet erreichbar sein."] },
    to: { en: ["A sync never deletes folders in Nextcloud."], tr: ["Senkron Nextcloud'da klasör silmez."], es: ["Una sincronización nunca borra carpetas en Nextcloud."], it: ["Una sincronizzazione non elimina mai cartelle in Nextcloud."], de: ["Eine Synchronisierung löscht in Nextcloud nie Ordner."] },
  },
  {
    slug: "azure-blob", name: "Azure Blob Storage",
    connect: { en: "Paste the storage account's connection string. We keep it encrypted.", tr: "Depolama hesabının bağlantı dizesini yapıştırın. Şifreli saklarız.", es: "Pega la cadena de conexión de la cuenta de almacenamiento. La guardamos cifrada.", it: "Incolla la stringa di connessione dell'account di archiviazione. La conserviamo cifrata.", de: "Füge die Verbindungszeichenfolge des Speicherkontos ein. Wir speichern sie verschlüsselt." },
    from: { en: ["Only the container you pick is read."], tr: ["Yalnızca seçtiğiniz kapsayıcı okunur."], es: ["Solo se lee el contenedor que elijas."], it: ["Si legge solo il contenitore che scegli."], de: ["Gelesen wird nur der Container, den du auswählst."] },
    to: { en: ["Large files are uploaded to Azure in blocks."], tr: ["Büyük dosyalar Azure'a bloklar halinde yüklenir."], es: ["Los archivos grandes se suben a Azure por bloques."], it: ["I file grandi vengono caricati su Azure a blocchi."], de: ["Große Dateien werden in Blöcken zu Azure hochgeladen."] },
  },
  {
    slug: "google-cloud-storage", name: "Google Cloud Storage",
    connect: { en: "Add a Google Cloud service account key. We keep it encrypted.", tr: "Bir Google Cloud hizmet hesabı anahtarı ekleyin. Şifreli saklarız.", es: "Añade una clave de cuenta de servicio de Google Cloud. La guardamos cifrada.", it: "Aggiungi una chiave di account di servizio Google Cloud. La conserviamo cifrata.", de: "Füge einen Schlüssel eines Google-Cloud-Dienstkontos hinzu. Wir speichern ihn verschlüsselt." },
    from: { en: ["A read-only key is enough when you only copy out of Google Cloud Storage."], tr: ["Google Cloud Storage tarafından yalnızca kopya alacaksanız salt okunur bir anahtar yeterlidir."], es: ["Si solo vas a copiar desde Google Cloud Storage, basta con una clave de solo lectura."], it: ["Se copi soltanto da Google Cloud Storage, basta una chiave di sola lettura."], de: ["Wenn du nur aus Google Cloud Storage herauskopierst, reicht ein Schlüssel mit Lesezugriff."] },
    to: { en: ["Files keep their folder structure as object names."], tr: ["Klasör yapısı nesne adlarında korunur."], es: ["Los archivos conservan la estructura de carpetas en los nombres de objeto."], it: ["I file mantengono la struttura di cartelle nei nomi degli oggetti."], de: ["Die Ordnerstruktur bleibt in den Objektnamen erhalten."] },
  },
  {
    slug: "backblaze-b2", name: "Backblaze B2",
    connect: { en: "Add a Backblaze application key. We keep it encrypted.", tr: "Bir Backblaze uygulama anahtarı ekleyin. Şifreli saklarız.", es: "Añade una clave de aplicación de Backblaze. La guardamos cifrada.", it: "Aggiungi una application key di Backblaze. La conserviamo cifrata.", de: "Füge einen Application Key von Backblaze hinzu. Wir speichern ihn verschlüsselt." },
    from: { en: ["A read-only key is enough when you only copy out of Backblaze B2."], tr: ["Backblaze B2 tarafından yalnızca kopya alacaksanız salt okunur bir anahtar yeterlidir."], es: ["Si solo vas a copiar desde Backblaze B2, basta con una clave de solo lectura."], it: ["Se copi soltanto da Backblaze B2, basta una chiave di sola lettura."], de: ["Wenn du nur aus Backblaze B2 herauskopierst, reicht ein Schlüssel mit Lesezugriff."] },
    to: { en: ["Files keep their folder structure as object names."], tr: ["Klasör yapısı nesne adlarında korunur."], es: ["Los archivos conservan la estructura de carpetas en los nombres de objeto."], it: ["I file mantengono la struttura di cartelle nei nomi degli oggetti."], de: ["Die Ordnerstruktur bleibt in den Objektnamen erhalten."] },
  },
  {
    slug: "cloudflare-r2", name: "Cloudflare R2",
    connect: { en: "Add an R2 access key. We keep it encrypted.", tr: "Bir R2 erişim anahtarı ekleyin. Şifreli saklarız.", es: "Añade una clave de acceso de R2. La guardamos cifrada.", it: "Aggiungi una chiave di accesso R2. La conserviamo cifrata.", de: "Füge einen R2-Zugriffsschlüssel hinzu. Wir speichern ihn verschlüsselt." },
    from: { en: ["A read-only key is enough when you only copy out of Cloudflare R2."], tr: ["Cloudflare R2 tarafından yalnızca kopya alacaksanız salt okunur bir anahtar yeterlidir."], es: ["Si solo vas a copiar desde Cloudflare R2, basta con una clave de solo lectura."], it: ["Se copi soltanto da Cloudflare R2, basta una chiave di sola lettura."], de: ["Wenn du nur aus Cloudflare R2 herauskopierst, reicht ein Schlüssel mit Lesezugriff."] },
    to: { en: ["Files keep their folder structure as object names."], tr: ["Klasör yapısı nesne adlarında korunur."], es: ["Los archivos conservan la estructura de carpetas en los nombres de objeto."], it: ["I file mantengono la struttura di cartelle nei nomi degli oggetti."], de: ["Die Ordnerstruktur bleibt in den Objektnamen erhalten."] },
  },
];

export type Route = { from: Service; to: Service; slug: string };
// The pairs of clouds offered on the site. Each has a page in both directions.
const popular = `onedrive google-drive, onedrive dropbox, google-drive dropbox, onedrive amazon-s3,
google-drive amazon-s3, dropbox amazon-s3, onedrive nextcloud, google-drive nextcloud,
dropbox nextcloud, amazon-s3 nextcloud, onedrive azure-blob, amazon-s3 azure-blob,
google-drive google-cloud-storage, amazon-s3 google-cloud-storage, azure-blob google-cloud-storage, onedrive backblaze-b2,
google-drive backblaze-b2, dropbox backblaze-b2, amazon-s3 backblaze-b2, amazon-s3 cloudflare-r2,
dropbox azure-blob`;

const route = (from: Service, to: Service): Route => ({ from, to, slug: `${from.slug}-to-${to.slug}` });
const bySlug = (slug: string) => services.find((s) => s.slug === slug)!;
export const pairs: [Route, Route][] = popular.split(",").map((p) => {
  const [a, b] = p.trim().split(" ").map(bySlug);
  return [route(a, b), route(b, a)];
});
export const routes: Route[] = pairs.flat();

export const routeOf = (path: string) => {
  const m = /^(?:\/(?:tr|es|it|de))?\/move\/([a-z0-9-]+)\/?$/.exec(path);
  return m ? routes.find((r) => r.slug === m[1]) : undefined;
};

type RouteCopy = {
  title: string; description: string; h1: string; p: string;
  stepsTitle: string; steps: [string, string][]; notesTitle: string; notes: string[]; others: string;
};

const googleLimit: Record<Lang, string> = {
  en: "With OneDrive as the destination, exported Google documents over 4 MB cannot be written yet.",
  tr: "OneDrive hedefinde, dışa aktarılan Google belgelerinden 4 MB'tan büyük olanlar şimdilik yazılamaz.",
  es: "Con OneDrive como destino, los documentos de Google exportados de más de 4 MB aún no se pueden escribir.",
  it: "Con OneDrive come destinazione, i documenti Google esportati oltre i 4 MB non si possono ancora scrivere.",
  de: "Mit OneDrive als Ziel können exportierte Google-Dokumente über 4 MB noch nicht geschrieben werden.",
};

export function routeText(r: Route, lang: Lang): RouteCopy {
  const a = r.from.name, b = r.to.name;
  const connect = `${r.from.connect[lang]} ${r.to.connect[lang]}`;
  const notes = [...r.from.from[lang], ...r.to.to[lang]];
  if (r.from.slug === "google-drive" && r.to.slug === "onedrive") notes.splice(1, 0, googleLimit[lang]);
  const copy: Record<Lang, () => RouteCopy> = {
    en: () => ({
    title: `Move files from ${a} to ${b} | FlingSync`,
    description: `Copy files and folders from ${a} to ${b} without downloading them, or keep two folders in sync on a schedule. Free for now.`,
    h1: `Move files from ${a} to ${b}`,
    p: `Pick a folder on the left, its new place on the right, and press Move. Files go from cloud to cloud without passing through your computer, and the originals stay in ${a}.`,
    stepsTitle: "Three steps", steps: [["Connect both accounts", connect],
      ["Send the folder", `Tick a file or folder in ${a} on the left, choose a folder in ${b} on the right and press Move.`],
      ["Keep them in sync, if you like", "If the folder changes often, set up a sync that runs hourly, daily or on your own schedule."]],
    notesTitle: "Good to know", notes: [...notes, `When you move files, a different file with the same name in ${b} is not overwritten; the new one is saved as "name (2)".`],
    others: "Other routes",
  }),
    tr: () => ({
      title: `${a} → ${b}: dosya taşıma ve senkron | FlingSync`,
      description: `${a} dosyalarınızı bilgisayarınıza indirmeden ${b} hesabına kopyalayın ya da iki klasörü zamanlanmış senkronla eşit tutun. Şimdilik ücretsiz.`,
      h1: `${a} dosyalarını ${b} hesabına taşıyın`,
      p: `Solda klasörü, sağda hedefi seçin, Taşı düğmesine basın. Dosyalar bilgisayarınıza inmeden buluttan buluta gider; asılları ${a} içinde kalır.`,
      stepsTitle: "Üç adımda", steps: [["İki hesabı bağlayın", connect],
        ["Klasörü gönderin", `Solda ${a} dosya ya da klasörünü, sağda ${b} klasörünü seçip Taşı düğmesine basın.`],
        ["İsterseniz eşit tutun", "Klasörler sık değişiyorsa saatlik, günlük ya da kendi takviminize göre senkron kurun."]],
      notesTitle: "Bilmeniz gerekenler", notes: [...notes, `Taşırken ${b} içinde aynı adda farklı bir dosya varsa üzerine yazılmaz; yenisi "ad (2)" olarak kaydedilir.`],
      others: "Diğer yönler",
    }),
    es: () => ({
      title: `Mover archivos de ${a} a ${b} | FlingSync`,
      description: `Copia archivos y carpetas de ${a} a ${b} sin descargarlos, o mantén dos carpetas sincronizadas con un horario. Gratis por ahora.`,
      h1: `Mueve archivos de ${a} a ${b}`,
      p: `Elige una carpeta a la izquierda, su nuevo sitio a la derecha y pulsa Mover. Los archivos van de nube a nube sin pasar por tu ordenador y los originales siguen en ${a}.`,
      stepsTitle: "Tres pasos", steps: [["Conecta las dos cuentas", connect],
        ["Envía la carpeta", `Marca un archivo o carpeta de ${a} a la izquierda, elige una carpeta de ${b} a la derecha y pulsa Mover.`],
        ["Mantenlas sincronizadas, si quieres", "Si la carpeta cambia a menudo, crea una sincronización cada hora, cada día o con tu propio horario."]],
      notesTitle: "Conviene saber", notes: [...notes, `Al mover archivos, otro archivo con el mismo nombre en ${b} no se sobrescribe; el nuevo se guarda como "nombre (2)".`],
      others: "Otras rutas",
    }),
    it: () => ({
      title: `Spostare file da ${a} a ${b} | FlingSync`,
      description: `Copia file e cartelle da ${a} a ${b} senza scaricarli, o tieni due cartelle sincronizzate a orari prestabiliti. Per ora gratis.`,
      h1: `Sposta i file da ${a} a ${b}`,
      p: `Scegli una cartella a sinistra, la destinazione a destra e premi Sposta. I file vanno da cloud a cloud senza passare dal tuo computer e gli originali restano in ${a}.`,
      stepsTitle: "Tre passaggi", steps: [["Collega i due account", connect],
        ["Invia la cartella", `Spunta un file o una cartella di ${a} a sinistra, scegli una cartella di ${b} a destra e premi Sposta.`],
        ["Se vuoi, tienile allineate", "Se la cartella cambia spesso, crea una sincronizzazione oraria, giornaliera o con il tuo calendario."]],
      notesTitle: "Da sapere", notes: [...notes, `Quando sposti dei file, un file diverso con lo stesso nome in ${b} non viene sovrascritto: il nuovo è salvato come "nome (2)".`],
      others: "Altri percorsi",
    }),
    de: () => ({
      title: `Dateien von ${a} nach ${b} verschieben | FlingSync`,
      description: `Kopiere Dateien und Ordner von ${a} nach ${b}, ohne sie herunterzuladen, oder halte zwei Ordner nach Zeitplan synchron. Derzeit kostenlos.`,
      h1: `Dateien von ${a} nach ${b} verschieben`,
      p: `Wähle links einen Ordner, rechts den neuen Ort und drücke Verschieben. Die Dateien gehen von Cloud zu Cloud, ohne über deinen Computer zu laufen; die Originale bleiben in ${a}.`,
      stepsTitle: "Drei Schritte", steps: [["Beide Konten verbinden", connect],
        ["Ordner senden", `Hake links eine Datei oder einen Ordner in ${a} an, wähle rechts einen Ordner in ${b} und drücke Verschieben.`],
        ["Auf Wunsch synchron halten", "Ändert sich der Ordner oft, richte eine stündliche, tägliche oder eigene Synchronisierung ein."]],
      notesTitle: "Gut zu wissen", notes: [...notes, `Beim Verschieben wird eine andere Datei mit gleichem Namen in ${b} nicht überschrieben; die neue wird als "Name (2)" gespeichert.`],
      others: "Weitere Wege",
    }),
  };
  return copy[lang]();
}
