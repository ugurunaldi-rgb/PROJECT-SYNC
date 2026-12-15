import { link } from "./nav";
import "./landing.css";

// Clouds we connect today, and those coming next. Names only: no third-party logos.
const clouds: { name: string; color: string; soon?: boolean }[] = [
  { name: "OneDrive", color: "#0078d4" },
  { name: "SharePoint", color: "#038387" },
  { name: "Google Drive", color: "#1fa463" },
  { name: "Amazon S3", color: "#ff9900" },
  { name: "Azure Blob", color: "#0089d6" },
  { name: "Google Cloud Storage", color: "#4285f4" },
  { name: "Dropbox", color: "#0061ff" },
  { name: "Box", color: "#0061d5" },
];

const features = [
  { icon: "🖱️", title: "Sürükle ve bırak", text: "İki bulutu yan yana açın, dosya ya da klasörü diğerine sürükleyin. Telefonda seçip \"gönder\"e dokunmanız yeterli." },
  { icon: "🔁", title: "Zamanlanmış senkron", text: "İki klasörü eşleştirin; saatlik, günlük ya da istediğiniz sıklıkta otomatik eşitlensin." },
  { icon: "⚡", title: "Buluttan buluta, doğrudan", text: "Dosyalar bilgisayarınıza inmeden, bulutlar arasında akarak taşınır." },
  { icon: "🛡️", title: "Verinizi saklamayız", text: "İçerik bizim sunucularımızda durmaz. Yalnızca aktarım için gereken kayıtları tutarız." },
  { icon: "🔐", title: "Uçtan uca şifreleme", text: "İsterseniz yedekleriniz yalnızca sizin anahtarınızla açılacak şekilde şifrelenir." },
  { icon: "👥", title: "Şirketler için yönetim", text: "Ekip üyelerine bulut ve klasör bazında yetki verin, her işlemi denetim kaydında görün." },
];

const steps = [
  { n: "1", title: "Ücretsiz hesap açın", text: "E-posta ve parola yeterli. Kişisel ya da şirket hesabı seçin." },
  { n: "2", title: "Bulutlarınızı bağlayın", text: "Microsoft veya Google ile oturum açın. Parolanız bize gelmez." },
  { n: "3", title: "Sürükleyin, bırakın", text: "Klasörlerinizi görün, dosyaları istediğiniz buluta gönderin ya da senkron kurun." },
];

const plans = [
  { name: "Ücretsiz", price: "0 ₺", note: "ayda 10 GB aktarım", items: ["Tüm bulut bağlantıları", "Sürükle-bırak aktarım", "1 zamanlanmış senkron"], cta: "Hemen başla" },
  { name: "Kullandıkça öde", price: "GB başına", note: "yalnızca aktardığınız kadar", items: ["Sınırsız senkron", "Uçtan uca şifreleme", "E-posta desteği"], cta: "Ücretsiz dene", featured: true },
  { name: "Kurumsal", price: "Teklif", note: "şirketinize özel", items: ["Ekip ve yetki yönetimi", "Zorunlu iki adımlı doğrulama", "Öncelikli destek ve SLA"], cta: "Bize ulaşın" },
];

const faq = [
  { q: "Dosyalarım sizin sunucunuzda kalıyor mu?", a: "Hayır. Dosyalar kaynak buluttan okunup hedef buluta doğrudan yazılır. Biz yalnızca hangi dosyanın ne zaman aktarıldığını tutarız." },
  { q: "Bulut parolalarımı size veriyor muyum?", a: "Hayır. Microsoft ve Google için kendi oturum sayfalarında giriş yaparsınız; biz yalnızca sizin verdiğiniz izni kullanırız ve istediğiniz an geri alabilirsiniz." },
  { q: "Aynı dosya hedefte varsa ne olur?", a: "Aynı dosya ise atlanır. Aynı adla farklı bir dosya varsa üzerine yazılmaz; yeni gelen \"ad (2)\" olarak kaydedilir." },
  { q: "Şirketimdeki çalışanlar ne görebilir?", a: "Yöneticinin verdiği bulutları ve klasörleri. Yetkiler kullanıcı bazında, yalnızca görüntüleme ya da gönderme olarak ayarlanır." },
];

function Logo() {
  return (
    <a className="brand" {...link("/")}>
      <span className="brand-mark" aria-hidden>⇄</span> PROJECT SYNC
    </a>
  );
}

function Mock() {
  const row = (icon: string, name: string, size = "") => (
    <div className="m-row"><span>{icon}</span><span className="m-name">{name}</span><span className="m-size">{size}</span></div>
  );
  return (
    <div className="mock" aria-hidden>
      <div className="m-pane">
        <div className="m-head"><span className="dot" style={{ background: "#0078d4" }} />OneDrive</div>
        {row("📁", "Projeler")}
        {row("📁", "Faturalar 2026")}
        <div className="m-row m-drag">{"📄"}<span className="m-name">Sözleşme.pdf</span><span className="m-size">2,4 MB</span></div>
        {row("📄", "Sunum.pptx", "8,1 MB")}
      </div>
      <div className="m-arrow">→</div>
      <div className="m-pane">
        <div className="m-head"><span className="dot" style={{ background: "#1fa463" }} />Google Drive</div>
        <div className="m-row m-drop">{"📁"}<span className="m-name">Yedekler</span><span className="m-size">buraya bırak</span></div>
        {row("📁", "Paylaşılanlar")}
        {row("📄", "Bütçe.xlsx", "640 KB")}
        <div className="m-progress"><div /></div>
      </div>
    </div>
  );
}

export default function Landing({ signedIn }: { signedIn: boolean }) {
  return (
    <div className="landing">
      <header className="l-nav">
        <Logo />
        <nav>
          <a href="#ozellikler">Özellikler</a>
          <a href="#nasil">Nasıl çalışır</a>
          <a href="#fiyat">Fiyatlandırma</a>
          <a href="#sss">SSS</a>
        </nav>
        <div className="l-actions">
          {signedIn ? <a className="btn primary" {...link("/app")}>Uygulamaya git</a> : (
            <>
              <a className="btn ghost" {...link("/giris")}>Giriş yap</a>
              <a className="btn primary" {...link("/kayit")}>Ücretsiz başla</a>
            </>
          )}
        </div>
      </header>

      <section className="hero">
        <div className="hero-text">
          <span className="pill">Tüm bulutlarınız tek ekranda</span>
          <h1>Bulutlar arasında dosyalarınızı <em>sürükleyip bırakın</em></h1>
          <p>OneDrive, Google Drive, Amazon S3 ve daha fazlası. Klasörlerinizi yan yana görün, dosyaları tek hareketle taşıyın, isterseniz otomatik senkron kurun.</p>
          <div className="hero-cta">
            <a className="btn primary lg" {...link(signedIn ? "/app" : "/kayit")}>Ücretsiz hesap aç</a>
            <a className="btn ghost lg" href="#nasil">Nasıl çalışır?</a>
          </div>
          <p className="fine">Kredi kartı gerekmez · Verileriniz bizde saklanmaz</p>
        </div>
        <Mock />
      </section>

      <section className="clouds">
        <p>Desteklenen bulutlar</p>
        <div className="chips">
          {clouds.map((c) => (
            <span key={c.name} className={"chip" + (c.soon ? " soon" : "")}>
              <span className="dot" style={{ background: c.color }} />{c.name}{c.soon && <small>yakında</small>}
            </span>
          ))}
        </div>
      </section>

      <section id="ozellikler" className="section">
        <h2>Karmaşık ayarlar yok, sadece sonuç</h2>
        <p className="lead">Şirketler ve bireysel kullanıcılar için tasarlandı: ilk aktarımınız bir dakikadan kısa sürer.</p>
        <div className="grid3">
          {features.map((f) => (
            <div key={f.title} className="feature">
              <div className="f-icon">{f.icon}</div>
              <h3>{f.title}</h3>
              <p>{f.text}</p>
            </div>
          ))}
        </div>
      </section>

      <section id="nasil" className="section alt">
        <h2>Üç adımda başlayın</h2>
        <div className="steps">
          {steps.map((s) => (
            <div key={s.n} className="step"><span>{s.n}</span><h3>{s.title}</h3><p>{s.text}</p></div>
          ))}
        </div>
      </section>

      <section id="fiyat" className="section">
        <h2>Aktardığınız kadar ödeyin</h2>
        <p className="lead">Fiyatlandırma aktarılan veri hacmine (GB) göredir. Taslak fiyatlar, yayın öncesi kesinleşecek.</p>
        <div className="plans">
          {plans.map((p) => (
            <div key={p.name} className={"plan" + (p.featured ? " featured" : "")}>
              <h3>{p.name}</h3>
              <div className="price">{p.price}</div>
              <div className="note">{p.note}</div>
              <ul>{p.items.map((i) => <li key={i}>✓ {i}</li>)}</ul>
              <a className={"btn " + (p.featured ? "primary" : "ghost")} {...link("/kayit")}>{p.cta}</a>
            </div>
          ))}
        </div>
      </section>

      <section id="sss" className="section alt">
        <h2>Sık sorulan sorular</h2>
        <div className="faq">
          {faq.map((f) => (
            <details key={f.q}><summary>{f.q}</summary><p>{f.a}</p></details>
          ))}
        </div>
      </section>

      <section className="cta-band">
        <h2>Bulutlarınızı bugün birbirine bağlayın</h2>
        <a className="btn light lg" {...link(signedIn ? "/app" : "/kayit")}>Ücretsiz başla</a>
      </section>

      <footer className="l-foot">
        <Logo />
        <span>© {new Date().getFullYear()} PROJECT SYNC · Dosyalarınız buluttan buluta, bizde kopyası kalmadan.</span>
      </footer>
    </div>
  );
}
