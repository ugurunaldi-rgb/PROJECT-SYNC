// Text of the public landing page, in English (default) and Turkish.
export type Lang = "en" | "tr";

const en = {
  title: "FlingSync: move and sync files between clouds",
  description: "Copy files and keep folders in sync between OneDrive, Google Drive, Dropbox, Amazon S3, Nextcloud, Azure and 20 more. Files pass straight through; we never store them.",
  nav: { how: "How it works", faq: "FAQ", signIn: "Sign in", start: "Start free", app: "Go to app", menu: "Page sections", language: "Language" },
  hero: { cta: "Create a free account", fine: "Free for now. No credit card." },
  pick: {
    h1: "From one side to the other, in one tap",
    from: "From here", to: "To here", move: "Move",
    more: (n: number) => `${n} more`, less: "Show fewer",
    fine: "50 GB a month, free. We never see the contents of your files; we only keep a record of details such as their names, paths and sizes.", privacy: "See how it works",
  },
  how: {
    h2: "Your files pass through. They never stay.",
    p: "FlingSync is the connection between your clouds, not another place to keep files.",
    steps: [
      ["Connect", "Sign in on Microsoft's, Google's or Dropbox's own page. We never see that password, and you can withdraw access at any time."],
      ["Stream", "Each file is read from the source and written to the destination in one pass, through memory. No copy is saved on our servers."],
      ["Verify", "Size and checksum are compared once the file lands. If anything differs, it is copied again."],
      ["Record", "We keep the file name, size and time, so the next run can skip what has not changed. Never the content."],
    ],
  },
  promise: {
    h2: "Our promise to early members",
    p: "It is free today, up to 50 GB a month, with every feature open. If paid plans come later, we tell you beforehand, nothing is charged by itself, and the first members keep a discount for life.",
  },
  routes: "Popular routes between clouds",
  faq: {
    h2: "Questions people ask first",
    items: [
      ["Are my files stored on your servers?", "No. Files are read from the source cloud and written directly to the destination. We only record which file was transferred and when."],
      ["Do I give you my cloud passwords?", "Not for Microsoft, Google or Dropbox: you sign in on their own pages, and we only use the access you grant. Storage such as Amazon S3, Nextcloud or SFTP needs an access key or app password, which we keep encrypted."],
      ["Are the originals deleted?", "No. Your files are copied to the other cloud and stay where they were. Delete the originals yourself once you have checked the copies."],
      ["What happens if the file already exists at the destination?", "If it is the same file, it is skipped. If a different file has the same name, it is not overwritten; the new one is saved as \"name (2)\"."],
      ["Does it work on my phone?", "Yes. The site works in your phone's browser and can be added to the home screen. Pick a file, pick the folder it goes to and tap Move."],
      ["What can employees at my company see?", "Only the clouds and folders an admin has shared with them. Permissions are set per person, as view only or send."],
      ["Is there a limit?", "Each account can move 50 GB a month and run two transfers at once, so the service stays fast for everyone. If you reach the limit, your syncs pause and continue on the first of the month."],
      ["Do I need to keep my computer on?", "No. Transfers and scheduled syncs run on our side, so you can close the page."],
    ],
  },
  foot: { line: "Your files, cloud to cloud, with no copy left behind.", privacy: "Privacy policy" },
};

export type LandingText = typeof en;

const tr: LandingText = {
  title: "FlingSync: bulutlar arasında dosya taşıma ve senkron",
  description: "OneDrive, Google Drive, Dropbox, Amazon S3, Nextcloud, Azure ve 20 bulut daha arasında dosya kopyalayın, klasörleri eşit tutun. Dosyalarınız bizde saklanmaz.",
  nav: { how: "Nasıl çalışır", faq: "Sık sorulanlar", signIn: "Giriş yap", start: "Ücretsiz başla", app: "Uygulamaya git", menu: "Sayfa bölümleri", language: "Dil" },
  hero: { cta: "Ücretsiz hesap aç", fine: "Şimdilik ücretsiz. Kredi kartı gerekmez." },
  pick: {
    h1: "Bir yakadan öbürüne, tek dokunuşla",
    from: "Buradan", to: "Buraya", move: "Taşı",
    more: (n) => `${n} bulut daha`, less: "Daha az göster",
    fine: "Ayda 50 GB ücretsiz. Dosyalarınızın içeriğini görmeyiz; yalnızca adı, yolu ve boyutu gibi bilgilerin kaydını tutarız.", privacy: "Nasıl çalıştığını görün",
  },
  how: {
    h2: "Dosyalarınız buradan geçer, burada kalmaz.",
    p: "FlingSync bulutlarınız arasındaki bağlantıdır; dosya saklanan yeni bir yer değildir.",
    steps: [
      ["Bağlayın", "Microsoft, Google ya da Dropbox'ın kendi sayfasında oturum açın. Parolanızı görmeyiz, izni istediğiniz an geri alabilirsiniz."],
      ["Aktarın", "Her dosya kaynaktan okunup tek geçişte, bellek üzerinden hedefe yazılır. Sunucularımıza kopya kaydedilmez."],
      ["Doğrulayın", "Dosya yerine ulaşınca boyutu ve sağlama değeri karşılaştırılır. Fark varsa yeniden kopyalanır."],
      ["Kaydedin", "Sonraki çalışmada değişmeyenleri atlamak için dosya adını, boyutunu ve zamanını tutarız. İçeriği asla."],
    ],
  },
  promise: {
    h2: "İlk üyelere sözümüz",
    p: "Bugün ücretsiz: ayda 50 GB'a kadar, bütün özellikler açık. İleride ücretli planlar gelirse önceden haber veririz, kendiliğinden hiçbir ücret alınmaz ve ilk üyeler ömür boyu indirimli kalır.",
  },
  routes: "Bulutlar arasında en çok kullanılan yönler",
  faq: {
    h2: "Sık sorulanlar",
    items: [
      ["Dosyalarım sizin sunucunuzda kalıyor mu?", "Hayır. Dosyalar kaynak buluttan okunur ve doğrudan hedefe yazılır. Yalnızca hangi dosyanın ne zaman aktarıldığını kaydederiz."],
      ["Bulut parolalarımı size veriyor muyum?", "Microsoft, Google ve Dropbox için hayır: kendi sayfalarında oturum açarsınız, biz yalnızca verdiğiniz izni kullanırız. Amazon S3, Nextcloud ya da SFTP gibi alanlar erişim anahtarı veya uygulama parolası ister; bunları şifreli saklarız."],
      ["Asıl dosyalar siliniyor mu?", "Hayır. Dosyalarınız öbür buluta kopyalanır, asılları yerinde kalır. Kopyaları kontrol ettikten sonra isterseniz asıllarını siz silersiniz."],
      ["Aynı dosya hedefte varsa ne olur?", "Aynı dosyaysa atlanır. Aynı adda farklı bir dosya varsa üzerine yazılmaz; yenisi \"ad (2)\" olarak kaydedilir."],
      ["Telefonumda çalışır mı?", "Evet. Site telefon tarayıcısında çalışır ve ana ekrana eklenebilir. Dosyayı seçin, gideceği klasörü seçin ve Taşı'ya dokunun."],
      ["Şirketimdeki çalışanlar ne görebilir?", "Yalnızca yöneticinin onlarla paylaştığı bulut ve klasörleri. Yetki kişi bazında, görme ya da gönderme olarak verilir."],
      ["Bir sınır var mı?", "Her hesap ayda 50 GB aktarabilir ve aynı anda iki aktarım çalıştırabilir; böylece hizmet herkes için hızlı kalır. Sınıra gelirseniz senkronlar durur ve ayın birinde kaldığı yerden sürer."],
      ["Bilgisayarım açık kalmalı mı?", "Hayır. Aktarımlar ve zamanlanmış senkronlar bizim tarafımızda çalışır, sayfayı kapatabilirsiniz."],
    ],
  },
  foot: { line: "Dosyalarınız buluttan buluta, arkada kopya kalmadan.", privacy: "Gizlilik ve KVKK" },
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
