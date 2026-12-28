import "./landing.css";
import { Footer, Header, useHead } from "./Landing";

// Privacy policy (website, app store listings and the mobile apps link here).
// /privacy is English, /tr/privacy is the Turkish text (KVKK notice).
const updated = { en: "December 28, 2026", tr: "28 Aralık 2026" };
// Address until the brand and domain are final. The data controller's name and
// postal address are still missing: the KVKK notice must have them before launch.
const contact = "info@flingsync.com";
export const privacyHead = {
  en: { title: "Privacy policy | FlingSync", description: "What FlingSync stores and what it doesn't: your files stream from cloud to cloud and are never saved on our server." },
  tr: { title: "Gizlilik ve KVKK | FlingSync", description: "FlingSync neyi tutar, neyi tutmaz: dosyalarınız buluttan buluta akar, sunucumuza kaydedilmez." },
};
const mail = <a href={`mailto:${contact}`}>{contact}</a>;

export default function Privacy({ path, signedIn }: { path: string; signedIn: boolean }) {
  const lang = path.startsWith("/tr") ? "tr" : "en";
  useHead(lang, privacyHead[lang].title, privacyHead[lang].description);
  return (
    <div className="landing">
      <Header lang={lang} path={path} signedIn={signedIn} />
      {lang === "tr" ? <Turkish /> : <English />}
      <Footer lang={lang} />
    </div>
  );
}

function English() {
  return (
    <main className="legal">
      <h1>Privacy policy</h1>
      <p className="fine">Last updated {updated.en}</p>
      <p>FlingSync moves and synchronizes files between the cloud storage accounts you connect (for example OneDrive, Google Drive, Dropbox, Box, Amazon S3 and other S3-compatible storage, or your own Nextcloud, WebDAV or FTP/SFTP server). This policy explains what we store, why, and how to delete it. It applies to the website, the web app and the FlingSync apps for Android and iOS.</p>
      <p>Google Photos: you pick the photos and videos on Google's own page, and FlingSync gets only those. We copy them to the cloud you choose and keep no copy. Our use of information received from Google APIs follows the Google API Services User Data Policy, including its Limited Use requirements.</p>

      <h2>We don't look inside your files, and we don't store them</h2>
      <p>File contents stream from one of your clouds to another through our servers and are never stored by us. We keep only metadata needed to sync: file and folder names and paths, sizes, modification times and checksums, so that the next run copies only what changed.</p>

      <h2>What we store</h2>
      <ul>
        <li><strong>Account:</strong> your email address, a salted password hash (or, if you sign in with Google or Microsoft, your user ID there), your company or account name, your role, and (if enabled) your two-step verification secret, encrypted.</li>
        <li><strong>Cloud connections:</strong> the access tokens or keys you grant, encrypted at rest. We never see your cloud passwords when you sign in with Microsoft, Google, Dropbox or Box.</li>
        <li><strong>Syncs and transfers:</strong> the folders you chose, schedules, run history, errors and the amount of data transferred (shown to you as usage).</li>
        <li><strong>Record of what was moved:</strong> for every copy, upload, download and sync run: who started it, when, from where to where, the names of the files and folders, their size and the result. It is kept for 90 days. Never the contents.</li>
        <li><strong>Sign-in and activity log:</strong> when you signed in or tried to, from which IP address, and changes to your account. Our team can see it to help you and to stop abuse. It is kept for one year.</li>
        <li><strong>Security records:</strong> sign-ins and changes, with time and IP address, in your account's audit log.</li>
      </ul>
      <p>The apps store your sign-in session in the device's secure storage. We do not use advertising, tracking or analytics SDKs, and we do not sell or share your data for advertising.</p>

      <h2>Who can see these records</h2>
      <p>You see your own transfers on the History screen; other users of your account do not see them there. In a company account, admins also see the account's audit log: sign-ins and changes, where files were copied to, and the names of files uploaded, downloaded or shared. That log is kept while the account exists. FlingSync's owner, and the few people the owner appoints to run the service, can see the list of users and the record of what was moved (operation number, counts, size, which clouds and when, without file or folder names), to operate the service, help you, and deal with security problems and abuse. If you choose "Share with support" for an operation, they can see its file and folder names for 3 days, or until you stop sharing. They can block or delete an account and, when you ask, change its email address or send it a password link. They cannot open your files or your clouds. They need two-step verification, and what they do there is logged.</p>

      <h2>Who processes data</h2>
      <p>Your cloud providers receive requests made on your behalf through their official APIs. Our hosting provider runs the servers and database. Nobody else receives your data unless the law requires it.</p>

      <h2>Security</h2>
      <p>Connections use HTTPS. Credentials and secrets are encrypted with keys kept separate from the database. Access within a company is limited to the clouds and folders an admin grants.</p>

      <h2>Keeping and deleting data</h2>
      <p>We keep your data while your account exists. You can disconnect a cloud at any time, which deletes its stored credentials. To delete your account, open <strong>Account → Delete account</strong> in the app or on the website. If you are the last user of an account, its syncs, connections, usage and audit records are deleted with it. Files in your clouds are never touched.</p>

      <h2>Your rights</h2>
      <p>You can access, correct, export or delete your personal data. Contact us at {mail}.</p>

      <h2>Changes</h2>
      <p>If this policy changes, we update the date above and tell account owners about significant changes by email or in the app.</p>
    </main>
  );
}

function Turkish() {
  return (
    <main className="legal">
      <h1>Gizlilik ve KVKK aydınlatma metni</h1>
      <p className="fine">Son güncelleme: {updated.tr}</p>
      <p>FlingSync, bağladığınız bulut hesapları (örneğin OneDrive, Google Drive, Dropbox, Amazon S3 ve uyumlu depolar, kendi Nextcloud, WebDAV ya da FTP/SFTP sunucunuz) arasında dosya taşır ve eşitler. Bu metin, 6698 sayılı Kişisel Verilerin Korunması Kanunu kapsamında hangi verileri neden işlediğimizi ve nasıl sildirebileceğinizi anlatır. Web sitesi, web uygulaması ve mobil uygulamalar için geçerlidir.</p>
      <p>Google Fotoğraflar: fotoğraf ve videoları Google'ın kendi sayfasında siz seçersiniz; FlingSync yalnızca onları alır. Seçtiğiniz buluta kopyalarız, bir kopyasını tutmayız. Google API'lerinden alınan bilgileri, Sınırlı Kullanım koşulları dahil Google API Hizmetleri Kullanıcı Verileri Politikası'na uygun kullanırız.</p>

      <h2>Dosyalarınızın içine bakmıyoruz, onları saklamıyoruz</h2>
      <p>Dosya içerikleri bir bulutunuzdan diğerine sunucumuzdan akarak geçer ve sunucumuza kaydedilmez. Yalnızca aktarımın çalışması için gereken bilgileri tutarız: dosya ve klasör adları ile yolları, boyutları, değişiklik tarihleri ve sağlama değerleri. Böylece bir sonraki aktarımda yalnızca değişenler kopyalanır.</p>

      <h2>İşlediğimiz veriler</h2>
      <ul>
        <li><strong>Hesap:</strong> e-posta adresiniz, parolanızın geri çevrilemeyen özeti (Google ya da Microsoft ile giriyorsanız oradaki kullanıcı numaranız), hesap ya da şirket adı, rolünüz ve açtıysanız iki adımlı doğrulama anahtarınız (şifreli).</li>
        <li><strong>Bulut bağlantıları:</strong> verdiğiniz erişim izinleri ya da anahtarlar, şifreli olarak. Microsoft, Google, Dropbox ya da Box ile bağlandığınızda oradaki parolanızı hiç görmeyiz.</li>
        <li><strong>Eşitleme ve aktarımlar:</strong> seçtiğiniz klasörler, zamanlamalar, çalışma geçmişi, hatalar ve aktarılan veri miktarı.</li>
        <li><strong>Güvenlik kayıtları:</strong> girişler ve değişiklikler, saati ve IP adresiyle birlikte.</li>
        <li><strong>Aktarım kaydı:</strong> her kopyalama, yükleme, indirme ve eşitleme çalışması için kimin başlattığı, ne zaman, nereden nereye, dosya ve klasör adları, boyutu ve sonucu. 90 gün tutulur. Dosya içeriği hiçbir zaman tutulmaz.</li>
        <li><strong>Giriş ve işlem kaydı:</strong> ne zaman giriş yaptığınız ya da denediğiniz, hangi IP adresinden, ve hesabınızda yapılan değişiklikler. Size yardım etmek ve kötüye kullanımı durdurmak için ekibimiz görebilir. Bir yıl saklanır.</li>
      </ul>

      <h2>Neden ve hangi hukuki sebeple</h2>
      <p>Hesap, bağlantı ve aktarım verilerini, istediğiniz hizmeti verebilmek için işleriz (KVKK m. 5/2-c, sözleşmenin kurulması ve ifası). Güvenlik kayıtlarını hesabınızı korumak ve kötüye kullanımı önlemek için tutarız (KVKK m. 5/2-f, meşru menfaat). Verileri, siz siteyi ve uygulamaları kullanırken elektronik yolla toplarız. Reklam, izleme ya da analiz aracı kullanmıyoruz; verilerinizi satmıyoruz.</p>

      <h2>Bu kayıtları kim görür</h2>
      <p>Kendi aktarımlarınızı Geçmiş ekranında siz görürsünüz; hesabınızdaki diğer kullanıcılar bunları orada görmez. Şirket hesaplarında yöneticiler ayrıca denetim kaydını görür: girişler ve değişiklikler, dosyaların nereye kopyalandığı ve yüklenen, indirilen ya da paylaşılan dosyaların adları. Bu kayıt hesap açık olduğu sürece tutulur. FlingSync'in sahibi ve hizmeti yürütmek için yetkilendirdiği az sayıda kişi; hizmeti işletmek, size yardım etmek, güvenlik sorunları ve kötüye kullanımla ilgilenmek amacıyla kullanıcı listesini ve aktarım kaydını (dosya ve klasör adları olmadan: işlem numarası, adet, boyut, hangi bulutlar ve ne zaman) görebilir. Bir işlem için "Destek ile paylaş" derseniz o işlemin dosya ve klasör adlarını 3 gün boyunca, ya da siz paylaşımı durdurana kadar görebilirler. Bir hesabı engelleyebilir ya da silebilir, siz istediğinizde e-posta adresini değiştirebilir veya şifre bağlantısı gönderebilirler. Dosyalarınızı ve bulutlarınızı açamazlar. İki adımlı doğrulama kullanmak zorundadırlar ve orada yaptıkları kaydedilir.</p>

      <h2>Kimlere aktarılır</h2>
      <p>Bağladığınız bulut sağlayıcılarına, sizin adınıza ve yalnızca istediğiniz işlem için istek göndeririz. Sunucumuz ve veri tabanımız Almanya'da, barındırma sağlayıcımız Oracle Cloud üzerinde çalışır. Kanunen zorunlu olmadıkça başka kimseyle paylaşmayız.</p>

      <h2>Ne kadar tutulur, nasıl silinir</h2>
      <p>Verilerinizi hesabınız açık olduğu sürece tutarız. Bir bulutun bağlantısını kestiğinizde ona ait erişim bilgileri silinir. Hesabınızı <strong>Hesap → Hesabı sil</strong> bölümünden silebilirsiniz. Hesabın son kullanıcısıysanız eşitlemeler, bağlantılar, kullanım ve güvenlik kayıtları da silinir. Bulutlarınızdaki dosyalara dokunulmaz.</p>

      <h2>Haklarınız</h2>
      <p>KVKK m. 11 uyarınca verilerinizin işlenip işlenmediğini öğrenebilir, bilgi isteyebilir, düzeltilmesini ya da silinmesini talep edebilir, aktarıldığı kişileri öğrenebilir, işlemeye itiraz edebilir ve zarara uğradıysanız giderilmesini isteyebilirsiniz. Başvurunuzu {mail} adresine yazın; en geç 30 gün içinde yanıtlarız.</p>

      <h2>Değişiklikler</h2>
      <p>Bu metin değişirse yukarıdaki tarihi güncelleriz ve önemli değişiklikleri hesap sahiplerine bildiririz.</p>
    </main>
  );
}
