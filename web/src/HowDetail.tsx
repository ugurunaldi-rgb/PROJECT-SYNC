// The detailed "how it works": what each action does to the two folders, as
// pictures. Every line matches the engine (syncer/, transfer/); change both together.
// ponytail: English and Turkish only until the owner approves the text.
import type { Lang } from "./landingText";

type Case = { title: string; text: string; how: "→" | "⇄"; a: string[]; b: string[]; a2: string[]; b2: string[] };
type Group = { h: string; p: string; video?: string; cases: Case[] };
type Text = { h2: string; a: string; b: string; before: string; after: string; watch: string; empty: string; groups: Group[] };

// "+" marks a file that is new in the picture, "-" one that left it.
const en: Text = {
  h2: "Exactly what happens to your files", a: "Cloud A", b: "Cloud B", before: "Before", after: "After", watch: "Watch", empty: "empty",
  groups: [
    { h: "Copy and paste", video: "copy", p: "Tick files on the left, choose a folder on the right, press Copy. The originals stay.", cases: [
      { title: "A plain copy", text: "Both clouds have the file afterwards.", how: "→", a: ["report.pdf"], b: [], a2: ["report.pdf"], b2: ["+report.pdf"] },
      { title: "The name is already taken", text: "You are asked first. Unless you choose otherwise, a file of the same size counts as already there, and a different one is saved beside it. You can also keep both, skip or replace.", how: "→", a: ["report.pdf"], b: ["report.pdf (older)"], a2: ["report.pdf"], b2: ["report.pdf (older)", "+report (2).pdf"] },
    ] },
    { h: "Cut and paste (Move)", video: "move", p: "Press Move. A file leaves the old cloud only after it has arrived in the new one.", cases: [
      { title: "A move", text: "On Google Drive, OneDrive, Dropbox and Box the original goes to the recycle bin.", how: "→", a: ["photo.jpg"], b: [], a2: ["-photo.jpg"], b2: ["+photo.jpg"] },
    ] },
    { h: "Synchronize, one way", video: "sync", p: "Cloud B follows Cloud A, every hour or every night. This is how a one-way sync set up on this website behaves.", cases: [
      { title: "New and changed files", text: "They are copied from A to B. Identical files are skipped.", how: "→", a: ["a.doc (changed)", "new.xls"], b: ["a.doc"], a2: ["a.doc (changed)", "new.xls"], b2: ["+a.doc (changed)", "+new.xls"] },
      { title: "Same name, different content", text: "The file in A replaces the one in B. If B has its own version you want to keep, copy it elsewhere first.", how: "→", a: ["plan.doc (A's)"], b: ["plan.doc (B's)"], a2: ["plan.doc (A's)"], b2: ["+plan.doc (A's)"] },
      { title: "You delete in A", text: "Nothing is deleted in B. Files you add only to B are not copied back to A.", how: "→", a: ["-old.txt"], b: ["old.txt"], a2: [], b2: ["old.txt"] },
    ] },
    { h: "Synchronize, two ways", p: "Both folders are kept the same: what you add or change on either side goes to the other.", cases: [
      { title: "Each side has something new", text: "Each file is copied to the other side.", how: "⇄", a: ["a.txt"], b: ["b.txt"], a2: ["a.txt", "+b.txt"], b2: ["b.txt", "+a.txt"] },
      { title: "The same file is on both sides", text: "If the content is identical, nothing is copied.", how: "⇄", a: ["logo.png"], b: ["logo.png"], a2: ["logo.png"], b2: ["logo.png"] },
      { title: "Changed on both sides", text: "The newer version keeps the name. The older one is saved on both sides, in a folder called .conflict.", how: "⇄", a: ["plan.doc (Monday)"], b: ["plan.doc (Tuesday)"], a2: ["+plan.doc (Tuesday)", "+.conflict/…/plan.doc"], b2: ["plan.doc (Tuesday)", "+.conflict/…/plan.doc"] },
      { title: "You delete on one side", text: "It is deleted on the other side too. If an unusually large number of files would be deleted, the sync stops and asks you first.", how: "⇄", a: ["-old.txt"], b: ["old.txt"], a2: [], b2: ["-old.txt"] },
    ] },
  ],
};
const tr: Text = {
  h2: "Dosyalarınıza tam olarak ne olur", a: "A bulutu", b: "B bulutu", before: "Önce", after: "Sonra", watch: "İzleyin", empty: "boş",
  groups: [
    { h: "Kopyala-yapıştır", video: "copy", p: "Soldan dosyaları işaretleyin, sağdan klasörü seçin, Kopyala'ya basın. Asıllar yerinde kalır.", cases: [
      { title: "Düz kopyalama", text: "Sonunda dosya iki bulutta da bulunur.", how: "→", a: ["rapor.pdf"], b: [], a2: ["rapor.pdf"], b2: ["+rapor.pdf"] },
      { title: "Aynı adda dosya varsa", text: "Önce size sorulur. Başka bir şey seçmezseniz aynı boyuttaki dosya zaten orada sayılır, farklı olan yanına kaydedilir. İsterseniz ikisini de tutabilir, atlayabilir veya değiştirebilirsiniz.", how: "→", a: ["rapor.pdf"], b: ["rapor.pdf (eski)"], a2: ["rapor.pdf"], b2: ["rapor.pdf (eski)", "+rapor (2).pdf"] },
    ] },
    { h: "Kes-yapıştır (Taşı)", video: "move", p: "Taşı'ya basın. Dosya eski buluttan ancak yenisine ulaştıktan sonra ayrılır.", cases: [
      { title: "Taşıma", text: "Google Drive, OneDrive, Dropbox ve Box'ta asıl dosya geri dönüşüm kutusuna gider.", how: "→", a: ["foto.jpg"], b: [], a2: ["-foto.jpg"], b2: ["+foto.jpg"] },
    ] },
    { h: "Tek yönlü senkron", video: "sync", p: "B bulutu, her saat veya her gece A bulutunu izler. Bu sitede kurulan tek yönlü senkron böyle davranır.", cases: [
      { title: "Yeni ve değişen dosyalar", text: "A'dan B'ye kopyalanır. Birebir aynı dosyalar atlanır.", how: "→", a: ["a.doc (değişti)", "yeni.xls"], b: ["a.doc"], a2: ["a.doc (değişti)", "yeni.xls"], b2: ["+a.doc (değişti)", "+yeni.xls"] },
      { title: "Ad aynı, içerik farklı", text: "A'daki dosya B'dekinin yerine geçer. B'deki sürümü saklamak istiyorsanız önce başka yere kopyalayın.", how: "→", a: ["plan.doc (A'nın)"], b: ["plan.doc (B'nin)"], a2: ["plan.doc (A'nın)"], b2: ["+plan.doc (A'nın)"] },
      { title: "A'dan silerseniz", text: "B'den hiçbir şey silinmez. Yalnız B'ye eklediğiniz dosyalar A'ya geri kopyalanmaz.", how: "→", a: ["-eski.txt"], b: ["eski.txt"], a2: [], b2: ["eski.txt"] },
    ] },
    { h: "İki yönlü senkron", p: "İki klasör aynı tutulur: bir tarafta eklediğiniz veya değiştirdiğiniz dosya diğerine de gider.", cases: [
      { title: "İki tarafta da yeni dosya", text: "Her dosya karşı tarafa kopyalanır.", how: "⇄", a: ["a.txt"], b: ["b.txt"], a2: ["a.txt", "+b.txt"], b2: ["b.txt", "+a.txt"] },
      { title: "Aynı dosya iki tarafta da varsa", text: "İçerik birebir aynıysa hiçbir şey kopyalanmaz.", how: "⇄", a: ["logo.png"], b: ["logo.png"], a2: ["logo.png"], b2: ["logo.png"] },
      { title: "İki tarafta da değiştiyse", text: "Yeni olan sürüm adını korur. Eski sürüm iki tarafta da .conflict adlı klasöre kaydedilir.", how: "⇄", a: ["plan.doc (pazartesi)"], b: ["plan.doc (salı)"], a2: ["+plan.doc (salı)", "+.conflict/…/plan.doc"], b2: ["plan.doc (salı)", "+.conflict/…/plan.doc"] },
      { title: "Bir taraftan silerseniz", text: "Diğer taraftan da silinir. Alışılmadık sayıda dosya silinecekse senkron durur ve önce size sorar.", how: "⇄", a: ["-eski.txt"], b: ["eski.txt"], a2: [], b2: ["-eski.txt"] },
    ] },
  ],
};

const Folder = ({ name, files, empty }: { name: string; files: string[]; empty: string }) => (
  <div className="hd-folder">
    <b>{name}</b>
    {files.length ? files.map((f) => <span key={f} className={f[0] === "+" ? "new" : f[0] === "-" ? "gone" : ""}>{f.replace(/^[+-]/, "")}</span>) : <i>{empty}</i>}
  </div>
);

export default function HowDetail({ lang }: { lang: Lang }) {
  if (lang !== "en" && lang !== "tr") return null;
  const t = lang === "tr" ? tr : en;
  return (
    <section className="band hd" aria-labelledby="hd-title">
      <h2 id="hd-title">{t.h2}</h2>
      {t.groups.map((g) => (
        <article key={g.h}>
          <h3>{g.h}</h3>
          <p className="lead">{g.p}</p>
          <div className="hd-body">
            {g.video && <video controls playsInline preload="none" width={1080} height={1920}
              src={`/video/${g.video}-story.mp4`} poster={`/video/${g.video}-story.png`} aria-label={`${t.watch}: ${g.h}`} />}
            <div className="hd-cases">
              {g.cases.map((c) => (
                <figure key={c.title}>
                  <figcaption><strong>{c.title}</strong> {c.text}</figcaption>
                  {([[t.before, c.a, c.b], [t.after, c.a2, c.b2]] as const).map(([when, a, b]) => (
                    <div className="hd-row" key={when}>
                      <em>{when}</em>
                      <Folder name={t.a} files={a} empty={t.empty} />
                      <span className="hd-arrow" aria-hidden>{c.how}</span>
                      <Folder name={t.b} files={b} empty={t.empty} />
                    </div>
                  ))}
                </figure>
              ))}
            </div>
          </div>
        </article>
      ))}
    </section>
  );
}
