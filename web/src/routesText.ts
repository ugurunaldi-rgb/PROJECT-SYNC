import type { Lang } from "./landingText";

// One public page per pair of clouds, e.g. /move/onedrive-to-google-drive and
// /tr/move/onedrive-to-google-drive. The notes state how the product really
// behaves for each service (see README.md and docs/PILOT.md).
type Note = Record<Lang, string[]>;
type Service = { slug: string; name: string; connect: Record<Lang, string>; from: Note; to: Note };

const services: Service[] = [
  {
    slug: "onedrive", name: "OneDrive",
    connect: { en: "Sign in to OneDrive on Microsoft's own page.", tr: "Microsoft'un kendi sayfasında OneDrive oturumu açın." },
    from: {
      en: ["After the first sync, OneDrive tells us what changed, so later runs do not read the whole drive again."],
      tr: ["İlk senkrondan sonra neyin değiştiğini OneDrive bildirir; sonraki çalışmalar tüm sürücüyü yeniden okumaz."],
    },
    to: {
      en: ["Large files are uploaded to OneDrive in parts, so one file can be many gigabytes."],
      tr: ["Büyük dosyalar OneDrive'a parça parça yüklenir; tek dosya gigabaytlarca olabilir."],
    },
  },
  {
    slug: "google-drive", name: "Google Drive",
    connect: { en: "Sign in to Google Drive on Google's own page.", tr: "Google'ın kendi sayfasında Google Drive oturumu açın." },
    from: {
      en: ["In a sync, Google Docs, Sheets, Slides and Drawings are exported as Word, Excel, PowerPoint and PDF files. Google limits each exported file to 10 MB.", "Google Forms cannot be exported and are skipped."],
      tr: ["Senkronda Google Dokümanlar, E-Tablolar, Slaytlar ve Çizimler; Word, Excel, PowerPoint ve PDF olarak dışa aktarılır. Google dışa aktarılan her dosyayı 10 MB ile sınırlar.", "Google Formlar dışa aktarılamadığı için atlanır."],
    },
    to: {
      en: ["Google Docs and Sheets already in the destination are never changed.", "If a sync removes a file from Google Drive, it goes to the Drive trash, so you can still restore it."],
      tr: ["Hedefte duran Google Dokümanlar ve E-Tablolar hiç değiştirilmez.", "Senkron Google Drive'dan bir dosya kaldırırsa dosya Drive çöp kutusuna gider; geri alabilirsiniz."],
    },
  },
  {
    slug: "dropbox", name: "Dropbox",
    connect: { en: "Sign in to Dropbox on Dropbox's own page.", tr: "Dropbox'ın kendi sayfasında oturum açın." },
    from: {
      en: ["After the first sync, only what changed in Dropbox is read."],
      tr: ["İlk senkrondan sonra yalnızca Dropbox'ta değişenler okunur."],
    },
    to: {
      en: ["Each upload is compared with Dropbox's own content hash once it lands."],
      tr: ["Her yükleme, yerine ulaşınca Dropbox'ın kendi içerik özetiyle karşılaştırılır."],
    },
  },
  {
    slug: "amazon-s3", name: "Amazon S3",
    connect: { en: "Add an access key for the S3 bucket. We keep it encrypted.", tr: "S3 kovası için bir erişim anahtarı ekleyin. Anahtarı şifreli saklarız." },
    from: {
      en: ["A read-only key is enough when you only copy out of S3."],
      tr: ["S3'ten yalnızca kopya alacaksanız salt okunur bir anahtar yeterlidir."],
    },
    to: {
      en: ["Files keep their folder structure as object keys, so they are easy to find in the S3 console."],
      tr: ["Klasör yapısı nesne adlarında korunur; dosyaları S3 konsolunda kolayca bulursunuz."],
    },
  },
];

export type Route = { from: Service; to: Service; slug: string };
export const routes: Route[] = services.flatMap((from) =>
  services.filter((to) => to !== from).map((to) => ({ from, to, slug: `${from.slug}-to-${to.slug}` })));

export const routeOf = (path: string) => {
  const m = /^(?:\/tr)?\/move\/([a-z0-9-]+)\/?$/.exec(path);
  return m ? routes.find((r) => r.slug === m[1]) : undefined;
};

export function routeText(r: Route, lang: Lang) {
  const a = r.from.name, b = r.to.name;
  const notes = [...r.from.from[lang], ...r.to.to[lang]];
  if (r.from.slug === "google-drive" && r.to.slug === "onedrive") {
    notes.splice(1, 0, lang === "tr" ? "OneDrive hedefinde, dışa aktarılan Google belgelerinden 4 MB'tan büyük olanlar şimdilik yazılamaz."
      : "With OneDrive as the destination, exported Google documents over 4 MB cannot be written yet.");
  }
  if (lang === "tr") {
    return {
      title: `${a} → ${b}: dosya taşıma ve senkron | PROJECT SYNC`,
      description: `${a} dosyalarınızı bilgisayarınıza indirmeden ${b} hesabına kopyalayın ya da iki klasörü zamanlanmış senkronla eşit tutun. Şimdilik ücretsiz.`,
      h1: `${a} dosyalarını ${b} hesabına taşıyın`,
      p: `Solda klasörü, sağda hedefi seçin, Taşı düğmesine basın. Dosyalar bilgisayarınıza inmeden buluttan buluta gider; asılları ${a} içinde kalır.`,
      stepsTitle: "Üç adımda", steps: [["İki hesabı bağlayın", `${r.from.connect.tr} ${r.to.connect.tr}`],
        ["Klasörü gönderin", `Solda ${a} dosya ya da klasörünü, sağda ${b} klasörünü seçip Taşı düğmesine basın.`],
        ["İsterseniz eşit tutun", "Klasörler sık değişiyorsa saatlik, günlük ya da kendi takviminize göre senkron kurun."]],
      notesTitle: "Bilmeniz gerekenler", notes: [...notes, `Taşırken ${b} içinde aynı adda farklı bir dosya varsa üzerine yazılmaz; yenisi "ad (2)" olarak kaydedilir.`],
      others: "Diğer yönler",
    };
  }
  return {
    title: `Move files from ${a} to ${b} | PROJECT SYNC`,
    description: `Copy files and folders from ${a} to ${b} without downloading them, or keep two folders in sync on a schedule. Free for now.`,
    h1: `Move files from ${a} to ${b}`,
    p: `Pick a folder on the left, its new place on the right, and press Move. Files go from cloud to cloud without passing through your computer, and the originals stay in ${a}.`,
    stepsTitle: "Three steps", steps: [["Connect both accounts", `${r.from.connect.en} ${r.to.connect.en}`],
      ["Send the folder", `Tick a file or folder in ${a} on the left, choose a folder in ${b} on the right and press Move.`],
      ["Keep them in sync, if you like", "If the folder changes often, set up a sync that runs hourly, daily or on your own schedule."]],
    notesTitle: "Good to know", notes: [...notes, `When you move files, a different file with the same name in ${b} is not overwritten; the new one is saved as "name (2)".`],
    others: "Other routes",
  };
}
