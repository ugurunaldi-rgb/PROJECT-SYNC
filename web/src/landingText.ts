// Text of the public landing page. English is the default and listed first.
export const langs = [
  { code: "en", name: "English" },
  { code: "tr", name: "Türkçe" },
  { code: "es", name: "Español" },
  { code: "it", name: "Italiano" },
  { code: "de", name: "Deutsch" },
] as const;
export type Lang = (typeof langs)[number]["code"];
export const isLang = (l: unknown): l is Lang => langs.some((x) => x.code === l);

const en = {
  title: "FlingSync: move and sync files between clouds",
  description: "Copy files and keep folders in sync between OneDrive, Google Drive, Dropbox, Amazon S3, Nextcloud, Azure and 20 more. Files pass straight through; we never store them.",
  nav: { how: "How it works", faq: "FAQ", signIn: "Sign in", start: "Start free", app: "Go to app", menu: "Page sections", language: "Language" },
  hero: { cta: "Create a free account", fine: "Free for now. No credit card." },
  pick: {
    h1: "Phone full? Files and photos all over the place?", sub: "Manage them all from one place.",
    from: "From here", to: "To here", move: "Move",
    more: (n: number) => `${n} more`, less: "Show fewer",
    fine: "50 GB a month, free. We never see the contents of your files; we only keep a record of details such as their names, paths and sizes.", privacy: "See how it works",
  },
  how: {
    h2: "Your files pass through. They never stay.",
    p: "FlingSync is the connection between your clouds, not another place to keep files.",
    video: "Watch how it works (1 minute, with sound)",
    steps: [
      ["Connect", "Sign in on Microsoft's, Google's or Dropbox's own page. We never see that password, and you can withdraw access at any time."],
      ["Stream", "Each file is read from the source and written to the destination in one pass, through memory. No copy is saved on our servers."],
      ["Verify", "Size and checksum are compared once the file lands. If anything differs, it is copied again."],
      ["Record", "We keep the file name, size and time, so the next run can skip what has not changed. Never the content."],
    ],
  },
  get: {
    h2: "Get the app", android: "Download for Android",
    note: "Test version. Your phone will ask you to allow the install. No iPhone app yet: use the site.",
  },
  promise: {
    h2: "Our promise to early members",
    p: "It is free today, up to 50 GB a month, with every feature open. If paid plans come later, we tell you beforehand, nothing is charged by itself, and the first members keep a discount for life.",
  },
  demo: {
    label: "Try it: send a file from one cloud to another", file: "Contract.pdf",
    hint: "Try it: drag the file onto a cloud, or tap a cloud.",
    send: (to: string) => `Send Contract.pdf to ${to}`, source: (name: string) => `${name}, where Contract.pdf is stored`,
    running: (to: string) => `Copying to ${to}`, done: (to: string) => `Copied to ${to} and verified`,
  },
  show: {
    h2: "Move files between clouds without downloading them",
    p: "Connect OneDrive, Google Drive, Dropbox, Amazon S3 and others. Send a folder from one to another, or keep the two in step.",
  },
  night: {
    h2: "Syncs that run while you sleep",
    p: "Pair two folders and pick a schedule. After the first run only the changes are copied, so a nightly sync of a large folder stays quick.",
  },
  end: "Connect two clouds and send your first file",
  routes: "Popular cloud pairs",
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
      ["Can I send a very large file?", "Each cloud has its own limit for a single file; a free Yandex Disk account, for example, takes up to 1 GB. FlingSync tells you before copying, and you can choose Split and send: the file arrives in pieces ending in .001, .002… To use it, you join the pieces, for example by opening the .001 file with 7-Zip."],
      ["Do I need to keep my computer on?", "No. Transfers and scheduled syncs run on our side, so you can close the page."],
    ],
  },
  invite: { title: "Invite a friend", strip: "You both get 5 GB more every month.", body: "You and your friend each get 5 GB more every month, up to 50 GB. It counts once your friend confirms their email and moves 100 MB.", cta: "Sign up and get your link", ctaIn: "Get your link", later: "Not now" },
  foot: { line: "Your files, cloud to cloud, with no copy left behind.", privacy: "Privacy policy" },
};

export type LandingText = typeof en;

const tr: LandingText = {
  title: "FlingSync: bulutlar arasında dosya taşıma ve senkron",
  description: "OneDrive, Google Drive, Dropbox, Amazon S3, Nextcloud, Azure ve 20 bulut daha arasında dosya kopyalayın, klasörleri eşit tutun. Dosyalarınız bizde saklanmaz.",
  nav: { how: "Nasıl çalışır", faq: "Sık sorulanlar", signIn: "Giriş yap", start: "Ücretsiz başla", app: "Uygulamaya git", menu: "Sayfa bölümleri", language: "Dil" },
  hero: { cta: "Ücretsiz hesap aç", fine: "Şimdilik ücretsiz. Kredi kartı gerekmez." },
  pick: {
    h1: "Telefonun doldu mu? Dosyaların, fotoğrafların her yere dağıldı mı?", sub: "Hepsini tek yerden yönet.",
    from: "Buradan", to: "Buraya", move: "Taşı",
    more: (n) => `${n} bulut daha`, less: "Daha az göster",
    fine: "Ayda 50 GB ücretsiz. Dosyalarınızın içeriğini görmeyiz; yalnızca adı, yolu ve boyutu gibi bilgilerin kaydını tutarız.", privacy: "Nasıl çalıştığını görün",
  },
  how: {
    h2: "Dosyalarınız buradan geçer, burada kalmaz.",
    p: "FlingSync bulutlarınız arasındaki bağlantıdır; dosya saklanan yeni bir yer değildir.",
    video: "Nasıl çalıştığını izleyin (1 dakika, İngilizce anlatım)",
    steps: [
      ["Bağlayın", "Microsoft, Google ya da Dropbox'ın kendi sayfasında oturum açın. Parolanızı görmeyiz, izni istediğiniz an geri alabilirsiniz."],
      ["Aktarın", "Her dosya kaynaktan okunup tek geçişte, bellek üzerinden hedefe yazılır. Sunucularımıza kopya kaydedilmez."],
      ["Doğrulayın", "Dosya yerine ulaşınca boyutu ve sağlama değeri karşılaştırılır. Fark varsa yeniden kopyalanır."],
      ["Kaydedin", "Sonraki çalışmada değişmeyenleri atlamak için dosya adını, boyutunu ve zamanını tutarız. İçeriği asla."],
    ],
  },
  get: {
    h2: "Uygulamayı indirin", android: "Android için indir",
    note: "Test sürümü. Telefonunuz kurulum için izin isteyecek. iPhone uygulaması henüz yok; siteyi kullanın.",
  },
  promise: {
    h2: "İlk üyelere sözümüz",
    p: "Bugün ücretsiz: ayda 50 GB'a kadar, bütün özellikler açık. İleride ücretli planlar gelirse önceden haber veririz, kendiliğinden hiçbir ücret alınmaz ve ilk üyeler ömür boyu indirimli kalır.",
  },
  demo: {
    label: "Deneyin: bir dosyayı başka bir buluta gönderin", file: "Sözleşme.pdf",
    hint: "Deneyin: dosyayı bir buluta sürükleyin ya da buluta dokunun.",
    send: (to) => `Sözleşme.pdf dosyasını gönder: ${to}`, source: (name) => `${name}, Sözleşme.pdf burada duruyor`,
    running: (to) => `Kopyalanıyor: ${to}`, done: (to) => `Kopyalandı ve doğrulandı: ${to}`,
  },
  show: {
    h2: "Dosyalarınızı indirmeden buluttan buluta taşıyın",
    p: "OneDrive, Google Drive, Dropbox, Amazon S3 ve diğerlerini bağlayın. Bir klasörü birinden öbürüne gönderin ya da ikisini eşit tutun.",
  },
  night: {
    h2: "Siz uyurken çalışan senkronlar",
    p: "İki klasörü eşleştirin, sıklığı seçin. İlk çalışmadan sonra yalnızca değişenler kopyalanır; büyük bir klasörün gece senkronu bile kısa sürer.",
  },
  end: "İki bulutu bağlayın, ilk dosyanızı gönderin",
  routes: "En çok kullanılan bulut çiftleri",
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
      ["Çok büyük bir dosya gönderebilir miyim?", "Her bulutun tek dosya için kendi sınırı vardır; örneğin ücretsiz Yandex Disk hesabı en çok 1 GB alır. FlingSync bunu kopyalamadan önce söyler ve “Bölüp gönder”i seçebilirsiniz: dosya .001, .002… diye biten parçalar halinde gider. Kullanmak için parçaları birleştirirsiniz; örneğin .001 dosyasını 7-Zip ile açarsınız."],
      ["Bilgisayarım açık kalmalı mı?", "Hayır. Aktarımlar ve zamanlanmış senkronlar bizim tarafımızda çalışır, sayfayı kapatabilirsiniz."],
    ],
  },
  invite: { title: "Arkadaşını davet et", strip: "İkiniz de her ay 5 GB fazla alın.", body: "Siz ve arkadaşınız her ay 5 GB'ar fazla alırsınız, en çok 50 GB. Arkadaşınız e-postasını onaylayıp 100 MB aktarınca sayılır.", cta: "Üye olun, bağlantınızı alın", ctaIn: "Bağlantımı al", later: "Şimdi değil" },
  foot: { line: "Dosyalarınız buluttan buluta, arkada kopya kalmadan.", privacy: "Gizlilik ve KVKK" },
};

const es: LandingText = {
  title: "FlingSync: mueve y sincroniza archivos entre nubes",
  description: "Copia archivos y mantén carpetas sincronizadas entre OneDrive, Google Drive, Dropbox, Amazon S3, Nextcloud, Azure y 20 más. Los archivos solo pasan; nunca los guardamos.",
  nav: { how: "Cómo funciona", faq: "Preguntas", signIn: "Entrar", start: "Empieza gratis", app: "Ir a la app", menu: "Secciones de la página", language: "Idioma" },
  hero: { cta: "Crear una cuenta gratis", fine: "Gratis por ahora. Sin tarjeta." },
  pick: {
    h1: "¿Teléfono lleno? ¿Tus archivos y fotos están por todas partes?", sub: "Gestiónalo todo desde un solo lugar.",
    from: "Desde aquí", to: "Hasta aquí", move: "Mover",
    more: (n) => `${n} más`, less: "Mostrar menos",
    fine: "50 GB al mes, gratis. Nunca vemos el contenido de tus archivos; solo guardamos datos como nombres, rutas y tamaños.", privacy: "Mira cómo funciona",
  },
  how: {
    h2: "Tus archivos pasan. Nunca se quedan.",
    p: "FlingSync es la conexión entre tus nubes, no otro sitio donde guardar archivos.",
    video: "Mira cómo funciona (1 minuto, audio en inglés)",
    steps: [
      ["Conecta", "Inicia sesión en la página de Microsoft, Google o Dropbox. Nunca vemos esa contraseña y puedes retirar el acceso cuando quieras."],
      ["Transfiere", "Cada archivo se lee del origen y se escribe en el destino de una sola pasada, por la memoria. No se guarda copia en nuestros servidores."],
      ["Verifica", "Al llegar el archivo se comparan tamaño y suma de comprobación. Si algo difiere, se copia de nuevo."],
      ["Registra", "Guardamos nombre, tamaño y hora para que la próxima vez se salte lo que no ha cambiado. Nunca el contenido."],
    ],
  },
  get: {
    h2: "Descarga la aplicación", android: "Descargar para Android",
    note: "Versión de prueba. Tu teléfono pedirá permiso para instalarla. Aún no hay app para iPhone: usa la web.",
  },
  promise: {
    h2: "Nuestra promesa a los primeros usuarios",
    p: "Hoy es gratis, hasta 50 GB al mes, con todas las funciones. Si más adelante hay planes de pago, te avisamos antes, no se cobra nada automáticamente y los primeros usuarios conservan un descuento de por vida.",
  },
  demo: {
    label: "Pruébalo: envía un archivo de una nube a otra", file: "Contrato.pdf",
    hint: "Pruébalo: arrastra el archivo a una nube o toca una nube.",
    send: (to) => `Enviar Contrato.pdf a ${to}`, source: (name) => `${name}, donde está Contrato.pdf`,
    running: (to) => `Copiando a ${to}`, done: (to) => `Copiado a ${to} y verificado`,
  },
  show: {
    h2: "Mueve archivos entre nubes sin descargarlos",
    p: "Conecta OneDrive, Google Drive, Dropbox, Amazon S3 y otras. Envía una carpeta de una a otra o mantén ambas iguales.",
  },
  night: {
    h2: "Sincronizaciones que trabajan mientras duermes",
    p: "Une dos carpetas y elige el horario. Tras la primera vez solo se copian los cambios, así que la sincronización nocturna de una carpeta grande sigue siendo rápida.",
  },
  end: "Conecta dos nubes y envía tu primer archivo",
  routes: "Parejas de nubes populares",
  faq: {
    h2: "Lo primero que se pregunta",
    items: [
      ["¿Se guardan mis archivos en vuestros servidores?", "No. Se leen de la nube de origen y se escriben directamente en la de destino. Solo anotamos qué archivo se transfirió y cuándo."],
      ["¿Os doy las contraseñas de mis nubes?", "No en Microsoft, Google o Dropbox: inicias sesión en sus páginas y solo usamos el acceso que concedes. Amazon S3, Nextcloud o SFTP necesitan una clave de acceso o contraseña de aplicación, que guardamos cifrada."],
      ["¿Se borran los originales?", "No. Tus archivos se copian a la otra nube y siguen donde estaban. Borra tú los originales cuando hayas revisado las copias."],
      ["¿Qué pasa si el archivo ya existe en el destino?", "Si es el mismo, se omite. Si es otro archivo con el mismo nombre, no se sobrescribe; el nuevo se guarda como \"nombre (2)\"."],
      ["¿Funciona en el teléfono?", "Sí. La web funciona en el navegador del teléfono y se puede añadir a la pantalla de inicio. Elige un archivo, la carpeta de destino y toca Mover."],
      ["¿Qué pueden ver los empleados de mi empresa?", "Solo las nubes y carpetas que un administrador haya compartido con ellos. Los permisos son por persona: solo ver o enviar."],
      ["¿Hay un límite?", "Cada cuenta puede mover 50 GB al mes y ejecutar dos transferencias a la vez, para que el servicio sea rápido para todos. Si llegas al límite, las sincronizaciones se pausan y siguen el día 1."],
      ["¿Puedo enviar un archivo muy grande?", "Cada nube tiene su propio límite por archivo; por ejemplo, una cuenta gratuita de Yandex Disk admite hasta 1 GB. FlingSync te avisa antes de copiar y puedes dividirlo al enviar: el archivo llega en partes terminadas en .001, .002… Para usarlo hay que unirlas, por ejemplo abriendo el archivo .001 con 7-Zip."],
      ["¿Tengo que dejar el ordenador encendido?", "No. Las transferencias y sincronizaciones programadas corren en nuestro lado, así que puedes cerrar la página."],
    ],
  },
  invite: { title: "Invita a un amigo", strip: "Los dos ganáis 5 GB más cada mes.", body: "Tú y tu amigo ganáis 5 GB más cada mes cada uno, hasta 50 GB. Cuenta cuando tu amigo confirma su correo y mueve 100 MB.", cta: "Regístrate y consigue tu enlace", ctaIn: "Ver mi enlace", later: "Ahora no" },
  foot: { line: "Tus archivos, de nube a nube, sin dejar copia atrás.", privacy: "Privacidad (en inglés)" },
};

const it: LandingText = {
  title: "FlingSync: sposta e sincronizza file tra cloud",
  description: "Copia file e tieni sincronizzate le cartelle tra OneDrive, Google Drive, Dropbox, Amazon S3, Nextcloud, Azure e altri 20. I file passano soltanto: non li conserviamo mai.",
  nav: { how: "Come funziona", faq: "Domande", signIn: "Accedi", start: "Inizia gratis", app: "Vai all'app", menu: "Sezioni della pagina", language: "Lingua" },
  hero: { cta: "Crea un account gratuito", fine: "Per ora è gratis. Senza carta di credito." },
  pick: {
    h1: "Telefono pieno? File e foto sparsi ovunque?", sub: "Gestisci tutto da un unico posto.",
    from: "Da qui", to: "A qui", move: "Sposta",
    more: (n) => `altri ${n}`, less: "Mostra meno",
    fine: "50 GB al mese, gratis. Non vediamo mai il contenuto dei tuoi file; teniamo solo traccia di dati come nomi, percorsi e dimensioni.", privacy: "Guarda come funziona",
  },
  how: {
    h2: "I tuoi file passano. Non restano mai.",
    p: "FlingSync è il collegamento tra i tuoi cloud, non un altro posto dove conservare file.",
    video: "Guarda come funziona (1 minuto, audio in inglese)",
    steps: [
      ["Collega", "Accedi sulla pagina di Microsoft, Google o Dropbox. Quella password non la vediamo mai e puoi revocare l'accesso quando vuoi."],
      ["Trasferisci", "Ogni file viene letto dall'origine e scritto nella destinazione in un solo passaggio, in memoria. Nessuna copia resta sui nostri server."],
      ["Verifica", "All'arrivo si confrontano dimensione e checksum. Se qualcosa non torna, il file viene ricopiato."],
      ["Registra", "Teniamo nome, dimensione e orario del file, così la volta dopo si salta ciò che non è cambiato. Mai il contenuto."],
    ],
  },
  get: {
    h2: "Scarica l'app", android: "Scarica per Android",
    note: "Versione di prova. Il telefono chiederà il permesso di installarla. Non c'è ancora l'app per iPhone: usa il sito.",
  },
  promise: {
    h2: "La nostra promessa ai primi iscritti",
    p: "Oggi è gratis, fino a 50 GB al mese, con tutte le funzioni. Se in futuro arriveranno piani a pagamento, te lo diciamo prima, nulla viene addebitato da solo e i primi iscritti mantengono uno sconto a vita.",
  },
  demo: {
    label: "Prova: invia un file da un cloud a un altro", file: "Contratto.pdf",
    hint: "Prova: trascina il file su un cloud o tocca un cloud.",
    send: (to) => `Invia Contratto.pdf a ${to}`, source: (name) => `${name}, dove si trova Contratto.pdf`,
    running: (to) => `Copia su ${to} in corso`, done: (to) => `Copiato su ${to} e verificato`,
  },
  show: {
    h2: "Sposta file tra cloud senza scaricarli",
    p: "Collega OneDrive, Google Drive, Dropbox, Amazon S3 e altri. Invia una cartella da uno all'altro o tienile allineate.",
  },
  night: {
    h2: "Sincronizzazioni che lavorano mentre dormi",
    p: "Abbina due cartelle e scegli l'orario. Dopo la prima volta si copiano solo le modifiche, così la sincronizzazione notturna di una cartella grande resta veloce.",
  },
  end: "Collega due cloud e invia il tuo primo file",
  routes: "Coppie di cloud più usate",
  faq: {
    h2: "Le prime domande che ci fanno",
    items: [
      ["I miei file restano sui vostri server?", "No. Vengono letti dal cloud di origine e scritti direttamente nella destinazione. Registriamo solo quale file è stato trasferito e quando."],
      ["Vi do le password dei miei cloud?", "Non per Microsoft, Google o Dropbox: accedi sulle loro pagine e usiamo solo l'accesso che concedi. Amazon S3, Nextcloud o SFTP richiedono una chiave di accesso o una password per app, che conserviamo cifrata."],
      ["Gli originali vengono cancellati?", "No. I file vengono copiati nell'altro cloud e restano dov'erano. Cancella tu gli originali dopo aver controllato le copie."],
      ["Cosa succede se il file esiste già nella destinazione?", "Se è lo stesso file, viene saltato. Se è un file diverso con lo stesso nome, non viene sovrascritto: il nuovo è salvato come \"nome (2)\"."],
      ["Funziona sul telefono?", "Sì. Il sito funziona nel browser del telefono e si può aggiungere alla schermata Home. Scegli un file, la cartella di arrivo e tocca Sposta."],
      ["Cosa vedono i dipendenti della mia azienda?", "Solo i cloud e le cartelle che un amministratore ha condiviso con loro. I permessi sono per persona: sola visione o invio."],
      ["C'è un limite?", "Ogni account può spostare 50 GB al mese ed eseguire due trasferimenti alla volta, così il servizio resta veloce per tutti. Raggiunto il limite, le sincronizzazioni si fermano e riprendono il primo del mese."],
      ["Posso inviare un file molto grande?", "Ogni cloud ha un proprio limite per singolo file; per esempio, un account Yandex Disk gratuito accetta fino a 1 GB. FlingSync ti avvisa prima di copiare e puoi dividerlo e inviarlo: il file arriva in parti che finiscono in .001, .002… Per usarlo devi riunirle, per esempio aprendo il file .001 con 7-Zip."],
      ["Devo tenere acceso il computer?", "No. Trasferimenti e sincronizzazioni pianificate girano da noi, quindi puoi chiudere la pagina."],
    ],
  },
  invite: { title: "Invita un amico", strip: "5 GB in più al mese per entrambi.", body: "Tu e il tuo amico ricevete 5 GB in più ogni mese a testa, fino a 50 GB. Vale quando il tuo amico conferma l'email e sposta 100 MB.", cta: "Registrati e ottieni il tuo link", ctaIn: "Il mio link", later: "Non ora" },
  foot: { line: "I tuoi file, da cloud a cloud, senza lasciare copie.", privacy: "Privacy (in inglese)" },
};

const de: LandingText = {
  title: "FlingSync: Dateien zwischen Clouds verschieben und synchronisieren",
  description: "Kopiere Dateien und halte Ordner synchron zwischen OneDrive, Google Drive, Dropbox, Amazon S3, Nextcloud, Azure und 20 weiteren. Dateien fließen nur durch; wir speichern sie nie.",
  nav: { how: "So geht's", faq: "Fragen", signIn: "Anmelden", start: "Gratis starten", app: "Zur App", menu: "Seitenabschnitte", language: "Sprache" },
  hero: { cta: "Kostenloses Konto erstellen", fine: "Derzeit kostenlos. Ohne Kreditkarte." },
  pick: {
    h1: "Handy voll? Dateien und Fotos überall verstreut?", sub: "Verwalte alles an einem Ort.",
    from: "Von hier", to: "Nach hier", move: "Verschieben",
    more: (n) => `${n} weitere`, less: "Weniger anzeigen",
    fine: "50 GB im Monat, gratis. Den Inhalt deiner Dateien sehen wir nie; wir merken uns nur Angaben wie Namen, Pfade und Größen.", privacy: "So funktioniert es",
  },
  how: {
    h2: "Deine Dateien fließen durch. Sie bleiben nie.",
    p: "FlingSync ist die Verbindung zwischen deinen Clouds, kein weiterer Ablageort.",
    video: "So funktioniert es (1 Minute, Ton auf Englisch)",
    steps: [
      ["Verbinden", "Melde dich auf der Seite von Microsoft, Google oder Dropbox an. Dieses Passwort sehen wir nie, und du kannst den Zugriff jederzeit entziehen."],
      ["Übertragen", "Jede Datei wird aus der Quelle gelesen und in einem Durchgang über den Arbeitsspeicher ins Ziel geschrieben. Auf unseren Servern bleibt keine Kopie."],
      ["Prüfen", "Ist die Datei angekommen, werden Größe und Prüfsumme verglichen. Weicht etwas ab, wird sie erneut kopiert."],
      ["Merken", "Wir speichern Dateiname, Größe und Zeit, damit der nächste Lauf Unverändertes überspringt. Nie den Inhalt."],
    ],
  },
  get: {
    h2: "App herunterladen", android: "Für Android herunterladen",
    note: "Testversion. Ihr Telefon fragt vor der Installation nach Erlaubnis. Noch keine iPhone-App: Nutzen Sie die Website.",
  },
  promise: {
    h2: "Unser Versprechen an die ersten Mitglieder",
    p: "Heute kostenlos, bis 50 GB im Monat, mit allen Funktionen. Falls später Bezahltarife kommen, sagen wir es vorher, nichts wird automatisch berechnet und die ersten Mitglieder behalten lebenslang einen Rabatt.",
  },
  demo: {
    label: "Ausprobieren: eine Datei von einer Cloud in eine andere senden", file: "Vertrag.pdf",
    hint: "Ausprobieren: Ziehen Sie die Datei auf eine Cloud oder tippen Sie eine an.",
    send: (to) => `Vertrag.pdf an ${to} senden`, source: (name) => `${name}, hier liegt Vertrag.pdf`,
    running: (to) => `Wird nach ${to} kopiert`, done: (to) => `Nach ${to} kopiert und geprüft`,
  },
  show: {
    h2: "Dateien zwischen Clouds verschieben, ohne sie herunterzuladen",
    p: "Verbinden Sie OneDrive, Google Drive, Dropbox, Amazon S3 und weitere. Senden Sie einen Ordner von einer zur anderen oder halten Sie beide gleich.",
  },
  night: {
    h2: "Synchronisierung, während Sie schlafen",
    p: "Verbinden Sie zwei Ordner und wählen Sie einen Zeitplan. Nach dem ersten Lauf werden nur Änderungen kopiert, so bleibt auch die nächtliche Synchronisierung großer Ordner schnell.",
  },
  end: "Verbinden Sie zwei Clouds und senden Sie Ihre erste Datei",
  routes: "Beliebte Cloud-Paare",
  faq: {
    h2: "Das wird zuerst gefragt",
    items: [
      ["Werden meine Dateien auf euren Servern gespeichert?", "Nein. Sie werden aus der Quell-Cloud gelesen und direkt ins Ziel geschrieben. Wir halten nur fest, welche Datei wann übertragen wurde."],
      ["Gebe ich euch meine Cloud-Passwörter?", "Bei Microsoft, Google und Dropbox nicht: Du meldest dich auf deren Seiten an, und wir nutzen nur den erlaubten Zugriff. Amazon S3, Nextcloud oder SFTP brauchen einen Zugriffsschlüssel oder ein App-Passwort, das wir verschlüsselt speichern."],
      ["Werden die Originale gelöscht?", "Nein. Deine Dateien werden in die andere Cloud kopiert und bleiben, wo sie waren. Lösche die Originale selbst, wenn du die Kopien geprüft hast."],
      ["Was, wenn die Datei am Ziel schon existiert?", "Ist es dieselbe Datei, wird sie übersprungen. Eine andere Datei mit gleichem Namen wird nicht überschrieben; die neue wird als \"Name (2)\" gespeichert."],
      ["Geht das auch am Handy?", "Ja. Die Website läuft im Handy-Browser und lässt sich zum Startbildschirm hinzufügen. Datei wählen, Zielordner wählen, auf Verschieben tippen."],
      ["Was sehen die Mitarbeitenden in meiner Firma?", "Nur die Clouds und Ordner, die ein Admin für sie freigegeben hat. Rechte gelten je Person: nur ansehen oder senden."],
      ["Gibt es ein Limit?", "Jedes Konto kann 50 GB im Monat bewegen und zwei Übertragungen gleichzeitig ausführen, damit der Dienst für alle schnell bleibt. Am Limit pausieren die Synchronisierungen und laufen am Monatsersten weiter."],
      ["Kann ich eine sehr große Datei senden?", "Jede Cloud hat eine eigene Grenze pro Datei; ein kostenloses Yandex-Disk-Konto nimmt zum Beispiel bis zu 1 GB. FlingSync sagt es vor dem Kopieren, und du kannst die Datei geteilt senden: Sie kommt in Teilen an, die auf .001, .002… enden. Zum Verwenden fügst du die Teile zusammen, etwa indem du die .001-Datei mit 7-Zip öffnest."],
      ["Muss mein Computer anbleiben?", "Nein. Übertragungen und geplante Synchronisierungen laufen bei uns, du kannst die Seite schließen."],
    ],
  },
  invite: { title: "Lade Freunde ein", strip: "Ihr bekommt beide jeden Monat 5 GB mehr.", body: "Du und dein Freund bekommt jeweils 5 GB mehr pro Monat, bis zu 50 GB. Es zählt, sobald dein Freund die E-Mail bestätigt und 100 MB übertragen hat.", cta: "Registrieren und Link holen", ctaIn: "Meinen Link holen", later: "Nicht jetzt" },
  foot: { line: "Deine Dateien, von Cloud zu Cloud, ohne Kopie dazwischen.", privacy: "Datenschutz (auf Englisch)" },
};

export const texts: Record<Lang, LandingText> = { en, tr, es, it, de };

// Other languages live under their own prefix (/tr, /es, …), so each has its own address.
const prefix = /^\/(tr|es|it|de)(?=\/|$)/;
export const langOf = (path: string): Lang => (prefix.exec(path)?.[1] as Lang | undefined) ?? "en";
export const unprefixed = (path: string) => path.replace(prefix, "") || "/";
export const homeOf = (l: Lang) => (l === "en" ? "/" : `/${l}`);
export const baseOf = (l: Lang) => (l === "en" ? "" : `/${l}`);
// The privacy policy exists in English and Turkish only; the others link to the English one.
export const privacyOf = (l: Lang) => (l === "tr" ? "/tr/privacy" : "/privacy");

// inLang returns the same page's address in language l.
export function inLang(path: string, l: Lang) {
  const plain = unprefixed(path);
  if (plain === "/privacy" && l !== "en" && l !== "tr") return homeOf(l);
  return l === "en" ? plain : plain === "/" ? `/${l}` : `/${l}${plain}`;
}

const KEY = "ps-lang";

// A visitor who chose a language before (or followed ?lang=) starts on its pages.
// The browser's language is never used: without a choice the site is English.
export function openInSavedLang() {
  if (window.location.pathname !== "/") return;
  let l = new URLSearchParams(window.location.search).get("lang");
  try { l ??= localStorage.getItem(KEY); } catch { /* storage blocked: English */ }
  if (isLang(l) && l !== "en") window.history.replaceState(null, "", `/${l}` + window.location.hash);
}

export function saveLang(l: Lang) {
  try { localStorage.setItem(KEY, l); } catch { /* storage blocked: the address keeps the language */ }
}
