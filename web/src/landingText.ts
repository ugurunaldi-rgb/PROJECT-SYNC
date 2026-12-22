// Text of the public landing page, in English (default) and Turkish.
export type Lang = "en" | "tr";

const en = {
  title: "PROJECT SYNC: move and sync files between clouds",
  description: "Copy files and keep folders in sync between OneDrive, Google Drive, Dropbox, Amazon S3, Nextcloud, Azure and 20 more. Files pass straight through; we never store them.",
  nav: { features: "Features", how: "How it works", pricing: "Pricing", faq: "FAQ", signIn: "Sign in", start: "Start free", app: "Go to app", menu: "Page sections", language: "Language" },
  hero: {
    h1: "Move files between clouds without downloading them",
    p: "Connect OneDrive, Google Drive, Dropbox, Amazon S3 and more. Drag a folder from one to the other, or keep both in sync on a schedule.",
    cta: "Create a free account", how: "See how it works", fine: "Free for now. No credit card.",
  },
  demo: {
    label: "Try it: send a file from one cloud to another", file: "Contract.pdf",
    hint: "Try it: drag the file onto a cloud, or tap a cloud.",
    send: (to: string) => `Send Contract.pdf to ${to}`, source: (name: string) => `${name}, where Contract.pdf is stored`,
    running: (to: string) => `Copying to ${to}`, done: (to: string) => `Copied to ${to} and verified`,
  },
  clouds: "Works with the storage you already use",
  features: {
    h2: "One place for every copy, backup and hand-over",
    sync: {
      h3: "Syncs that run while you sleep",
      p: "Pair two folders and pick a schedule. After the first run only the changes are copied, so a nightly sync of a large folder stays quick.",
      items: ["One-way copies or two-way sync", "Hourly, daily or your own schedule", "A message when a run fails"],
      from: "Invoices 2026", to: "Backup / Invoices", when: "Every day at 03:00",
      runs: [["Monday", "18 files copied"], ["Tuesday", "No changes"], ["Wednesday", "4 files copied"]],
    },
    guard: {
      h3: "Mistakes stop before they spread",
      p: "If someone empties a folder by accident, the next sync does not empty your backup too. Runs that would delete an unusual number of files are held until an admin approves.",
      items: ["See what a sync will do before it runs", "Files are never silently overwritten when both sides changed", "Every copy is checked against the original"],
      held: "Sync on hold", heldText: "1,240 of 3,000 files would be deleted at the destination.", review: "Waiting for an admin",
    },
    team: {
      h3: "Each person sees only their folders",
      p: "Open a single folder of a company cloud to a colleague without sharing the account itself. Admins can read back every action in the audit log.",
      items: ["Access per person, per cloud and per folder", "Two-step verification for the whole company", "Audit log of sign-ins, changes and transfers"],
      rows: [["Accounting", "OneDrive / Invoices", "Can send"], ["Design", "Dropbox / Campaigns", "Can send"], ["Auditor", "Amazon S3 / Archive", "View only"]],
    },
    example: "Example data",
  },
  how: {
    h2: "Your files pass through. They never stay.",
    p: "PROJECT SYNC is the connection between your clouds, not another place to keep files.",
    steps: [
      ["Connect", "Sign in on Microsoft's, Google's or Dropbox's own page. We never see that password, and you can withdraw access at any time."],
      ["Stream", "Each file is read from the source and written to the destination in one pass, through memory. No copy is saved on our servers."],
      ["Verify", "Size and checksum are compared once the file lands. If anything differs, it is copied again."],
      ["Record", "We keep the file name, size and time, so the next run can skip what has not changed. Never the content."],
    ],
  },
  pricing: {
    h2: "Free while we are starting out",
    p: "Every feature is open to everyone, with no card and no transfer fee, up to 50 GB a month. If paid plans arrive later, we will tell you beforehand, and nothing is charged automatically.",
    price: "$0", note: "for people and companies",
    items: ["Every cloud connection", "Drag-and-drop transfers", "Scheduled and two-way syncs", "Encryption with your own key", "Permissions per person and folder", "Two-step verification and audit log"],
    cta: "Create a free account",
  },
  routes: "Popular routes between clouds",
  faq: {
    h2: "Questions people ask first",
    items: [
      ["Are my files stored on your servers?", "No. Files are read from the source cloud and written directly to the destination. We only record which file was transferred and when."],
      ["Do I give you my cloud passwords?", "Not for Microsoft, Google or Dropbox: you sign in on their own pages, and we only use the access you grant. Storage such as Amazon S3, Nextcloud or SFTP needs an access key or app password, which we keep encrypted."],
      ["What happens if the file already exists at the destination?", "If it is the same file, it is skipped. If a different file has the same name, it is not overwritten; the new one is saved as \"name (2)\"."],
      ["Does it work on my phone?", "Yes. The site works in your phone's browser and can be added to the home screen. Select a file, tap Send and choose where it goes."],
      ["What can employees at my company see?", "Only the clouds and folders an admin has shared with them. Permissions are set per person, as view only or send."],
      ["Is there a limit?", "Each account can move 50 GB a month and run two transfers at once, so the service stays fast for everyone. If you reach the limit, your syncs pause and continue on the first of the month."],
      ["Do I need to keep my computer on?", "No. Transfers and scheduled syncs run on our side, so you can close the page."],
    ],
  },
  end: { h2: "Connect two clouds and send your first file", cta: "Create a free account" },
  foot: { line: "Your files, cloud to cloud, with no copy left behind.", privacy: "Privacy policy" },
};

export type LandingText = typeof en;

const tr: LandingText = {
  title: "PROJECT SYNC: bulutlar arasında dosya taşıma ve senkron",
  description: "OneDrive, Google Drive, Dropbox, Amazon S3, Nextcloud, Azure ve 20 bulut daha arasında dosya kopyalayın, klasörleri eşit tutun. Dosyalarınız bizde saklanmaz.",
  nav: { features: "Özellikler", how: "Nasıl çalışır", pricing: "Fiyatlar", faq: "SSS", signIn: "Giriş yap", start: "Ücretsiz başla", app: "Uygulamaya git", menu: "Sayfa bölümleri", language: "Dil" },
  hero: {
    h1: "Dosyalarınızı indirmeden buluttan buluta taşıyın",
    p: "OneDrive, Google Drive, Dropbox, Amazon S3 ve diğerlerini bağlayın. Bir klasörü diğerine sürükleyin ya da ikisini zamanlanmış senkronla eşit tutun.",
    cta: "Ücretsiz hesap aç", how: "Nasıl çalıştığını gör", fine: "Şimdilik ücretsiz. Kredi kartı gerekmez.",
  },
  demo: {
    label: "Deneyin: bir dosyayı başka bir buluta gönderin", file: "Sözleşme.pdf",
    hint: "Deneyin: dosyayı bir buluta sürükleyin ya da buluta dokunun.",
    send: (to) => `Sözleşme.pdf dosyasını gönder: ${to}`, source: (name) => `${name}, Sözleşme.pdf burada duruyor`,
    running: (to) => `Kopyalanıyor: ${to}`, done: (to) => `Kopyalandı ve doğrulandı: ${to}`,
  },
  clouds: "Zaten kullandığınız depolama alanlarıyla çalışır",
  features: {
    h2: "Kopyalama, yedekleme ve devir için tek yer",
    sync: {
      h3: "Siz uyurken çalışan senkronlar",
      p: "İki klasörü eşleştirin, sıklığı seçin. İlk çalışmadan sonra yalnızca değişenler kopyalanır; büyük bir klasörün gece senkronu bile kısa sürer.",
      items: ["Tek yönlü kopya ya da çift yönlü senkron", "Saatlik, günlük ya da kendi takviminiz", "Bir çalışma başarısız olursa bildirim"],
      from: "Faturalar 2026", to: "Yedek / Faturalar", when: "Her gün 03:00",
      runs: [["Pazartesi", "18 dosya kopyalandı"], ["Salı", "Değişiklik yok"], ["Çarşamba", "4 dosya kopyalandı"]],
    },
    guard: {
      h3: "Hatalar yayılmadan durur",
      p: "Biri bir klasörü yanlışlıkla boşaltırsa sonraki senkron yedeğinizi de boşaltmaz. Olağandışı sayıda dosya silecek çalışmalar, yönetici onaylayana kadar bekletilir.",
      items: ["Senkronun ne yapacağını çalışmadan önce görün", "İki taraf da değiştiyse hiçbir dosya sessizce ezilmez", "Her kopya aslıyla karşılaştırılır"],
      held: "Senkron bekletiliyor", heldText: "Hedefteki 3.000 dosyanın 1.240'ı silinecekti.", review: "Yönetici onayı bekleniyor",
    },
    team: {
      h3: "Herkes yalnızca kendi klasörünü görür",
      p: "Şirket bulutundaki tek bir klasörü, hesabı paylaşmadan bir çalışma arkadaşınıza açın. Yöneticiler tüm işlemleri denetim kaydından okuyabilir.",
      items: ["Kişi, bulut ve klasör bazında yetki", "Tüm şirket için iki adımlı doğrulama", "Giriş, değişiklik ve aktarımların denetim kaydı"],
      rows: [["Muhasebe", "OneDrive / Faturalar", "Gönderebilir"], ["Tasarım", "Dropbox / Kampanyalar", "Gönderebilir"], ["Denetçi", "Amazon S3 / Arşiv", "Yalnızca görür"]],
    },
    example: "Örnek veri",
  },
  how: {
    h2: "Dosyalarınız buradan geçer, burada kalmaz.",
    p: "PROJECT SYNC bulutlarınız arasındaki bağlantıdır; dosya saklanan yeni bir yer değildir.",
    steps: [
      ["Bağlayın", "Microsoft, Google ya da Dropbox'ın kendi sayfasında oturum açın. Parolanızı görmeyiz, izni istediğiniz an geri alabilirsiniz."],
      ["Aktarın", "Her dosya kaynaktan okunup tek geçişte, bellek üzerinden hedefe yazılır. Sunucularımıza kopya kaydedilmez."],
      ["Doğrulayın", "Dosya yerine ulaşınca boyutu ve sağlama değeri karşılaştırılır. Fark varsa yeniden kopyalanır."],
      ["Kaydedin", "Sonraki çalışmada değişmeyenleri atlamak için dosya adını, boyutunu ve zamanını tutarız. İçeriği asla."],
    ],
  },
  pricing: {
    h2: "Başlangıç döneminde ücretsiz",
    p: "Tüm özellikler herkese açık; kart istemiyoruz, ayda 50 GB’a kadar aktarım ücreti almıyoruz. İleride ücretli planlar gelirse önceden haber veririz, kendiliğinden hiçbir ücret alınmaz.",
    price: "0 ₺", note: "kişiler ve şirketler için",
    items: ["Tüm bulut bağlantıları", "Sürükle-bırak aktarım", "Zamanlanmış ve çift yönlü senkron", "Kendi anahtarınızla şifreleme", "Kişi ve klasör bazında yetki", "İki adımlı doğrulama ve denetim kaydı"],
    cta: "Ücretsiz hesap aç",
  },
  routes: "Bulutlar arasında en çok kullanılan yönler",
  faq: {
    h2: "İlk sorulan sorular",
    items: [
      ["Dosyalarım sizin sunucunuzda kalıyor mu?", "Hayır. Dosyalar kaynak buluttan okunur ve doğrudan hedefe yazılır. Yalnızca hangi dosyanın ne zaman aktarıldığını kaydederiz."],
      ["Bulut parolalarımı size veriyor muyum?", "Microsoft, Google ve Dropbox için hayır: kendi sayfalarında oturum açarsınız, biz yalnızca verdiğiniz izni kullanırız. Amazon S3, Nextcloud ya da SFTP gibi alanlar erişim anahtarı veya uygulama parolası ister; bunları şifreli saklarız."],
      ["Aynı dosya hedefte varsa ne olur?", "Aynı dosyaysa atlanır. Aynı adda farklı bir dosya varsa üzerine yazılmaz; yenisi \"ad (2)\" olarak kaydedilir."],
      ["Telefonumda çalışır mı?", "Evet. Site telefon tarayıcısında çalışır ve ana ekrana eklenebilir. Dosyayı seçin, Gönder'e dokunun ve hedefi belirleyin."],
      ["Şirketimdeki çalışanlar ne görebilir?", "Yalnızca yöneticinin onlarla paylaştığı bulut ve klasörleri. Yetki kişi bazında, görme ya da gönderme olarak verilir."],
      ["Bir sınır var mı?", "Her hesap ayda 50 GB aktarabilir ve aynı anda iki aktarım çalıştırabilir; böylece hizmet herkes için hızlı kalır. Sınıra gelirseniz senkronlar durur ve ayın birinde kaldığı yerden sürer."],
      ["Bilgisayarım açık kalmalı mı?", "Hayır. Aktarımlar ve zamanlanmış senkronlar bizim tarafımızda çalışır, sayfayı kapatabilirsiniz."],
    ],
  },
  end: { h2: "İki bulutu bağlayın, ilk dosyanızı gönderin", cta: "Ücretsiz hesap aç" },
  foot: { line: "Dosyalarınız buluttan buluta, arkada kopya kalmadan.", privacy: "Gizlilik politikası (İngilizce)" },
};

export const texts: Record<Lang, LandingText> = { en, tr };

// Turkish pages live under /tr, so each language has its own address.
export const langOf = (path: string): Lang => (path === "/tr" || path.startsWith("/tr/") ? "tr" : "en");

// inLang returns the same page's address in language l.
export function inLang(path: string, l: Lang) {
  const plain = path.replace(/^\/tr(?=\/|$)/, "") || "/";
  return l === "en" ? plain : plain === "/" ? "/tr" : "/tr" + plain;
}

const KEY = "ps-lang";

// A visitor who chose Turkish before (or followed ?lang=tr) starts on /tr.
export function openInSavedLang() {
  if (window.location.pathname !== "/") return;
  let l = new URLSearchParams(window.location.search).get("lang");
  try { l ??= localStorage.getItem(KEY); } catch { /* storage blocked: English */ }
  if (l === "tr") window.history.replaceState(null, "", "/tr" + window.location.hash);
}

export function saveLang(l: Lang) {
  try { localStorage.setItem(KEY, l); } catch { /* storage blocked: the address keeps the language */ }
}
