// The detailed "how it works": what each action does to the two folders, as
// pictures. Every line matches the engine (syncer/, transfer/); change both together.
// The "çakışma" mark in the file name is what the engine writes in every language.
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
    { h: "Synchronize, one way", video: "sync", p: "Cloud B follows Cloud A, every hour or every night. This is how a new one-way sync set up on this website behaves.", cases: [
      { title: "New and changed files", text: "New files, and files you changed in A since the last sync, are copied to B. Identical files are skipped.", how: "→", a: ["a.doc (changed)", "new.xls"], b: ["a.doc"], a2: ["a.doc (changed)", "new.xls"], b2: ["+a.doc (changed)", "+new.xls"] },
      { title: "Same name, different content", text: "Nothing is overwritten: if B has its own version, both are kept in B. The newer one keeps the name, the older one is saved beside it, marked “çakışma” (clash). A is not changed.", how: "→", a: ["plan.doc (Tuesday)"], b: ["plan.doc (Monday)"], a2: ["plan.doc (Tuesday)"], b2: ["+plan.doc (Tuesday)", "+plan (çakışma …).doc"] },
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
    { h: "Tek yönlü senkron", video: "sync", p: "B bulutu, her saat veya her gece A bulutunu izler. Bu sitede yeni kurulan tek yönlü senkron böyle davranır.", cases: [
      { title: "Yeni ve değişen dosyalar", text: "Yeni dosyalar ve son senkrondan beri A'da değiştirdikleriniz B'ye kopyalanır. Birebir aynı dosyalar atlanır.", how: "→", a: ["a.doc (değişti)", "yeni.xls"], b: ["a.doc"], a2: ["a.doc (değişti)", "yeni.xls"], b2: ["+a.doc (değişti)", "+yeni.xls"] },
      { title: "Ad aynı, içerik farklı", text: "Hiçbir şeyin üzerine yazılmaz: B'de kendine ait bir sürüm varsa B'de ikisi de saklanır. Yeni olan adını korur, eskisi yanına “çakışma” işaretiyle kaydedilir. A değişmez.", how: "→", a: ["plan.doc (salı)"], b: ["plan.doc (pazartesi)"], a2: ["plan.doc (salı)"], b2: ["+plan.doc (salı)", "+plan (çakışma …).doc"] },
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
const es: Text = {
  h2: "Qué pasa exactamente con tus archivos", a: "Nube A", b: "Nube B", before: "Antes", after: "Después", watch: "Ver", empty: "vacía",
  groups: [
    { h: "Copiar y pegar", video: "copy", p: "Marca archivos a la izquierda, elige una carpeta a la derecha y pulsa Copiar. Los originales se quedan.", cases: [
      { title: "Una copia sencilla", text: "Después, las dos nubes tienen el archivo.", how: "→", a: ["informe.pdf"], b: [], a2: ["informe.pdf"], b2: ["+informe.pdf"] },
      { title: "El nombre ya existe", text: "Primero se te pregunta. Si no eliges otra cosa, un archivo del mismo tamaño cuenta como ya presente y uno distinto se guarda al lado. También puedes conservar ambos, omitir o reemplazar.", how: "→", a: ["informe.pdf"], b: ["informe.pdf (antiguo)"], a2: ["informe.pdf"], b2: ["informe.pdf (antiguo)", "+informe (2).pdf"] },
    ] },
    { h: "Cortar y pegar (Mover)", video: "move", p: "Pulsa Mover. Un archivo sale de la nube antigua solo cuando ya ha llegado a la nueva.", cases: [
      { title: "Mover un archivo", text: "En Google Drive, OneDrive, Dropbox y Box el original va a la papelera.", how: "→", a: ["foto.jpg"], b: [], a2: ["-foto.jpg"], b2: ["+foto.jpg"] },
    ] },
    { h: "Sincronizar en un sentido", video: "sync", p: "La nube B sigue a la nube A, cada hora o cada noche. Así se comporta una nueva sincronización de un sentido creada en este sitio web.", cases: [
      { title: "Archivos nuevos y modificados", text: "Los archivos nuevos, y los que cambiaste en A desde la última sincronización, se copian a B. Los idénticos se omiten.", how: "→", a: ["a.doc (cambiado)", "nuevo.xls"], b: ["a.doc"], a2: ["a.doc (cambiado)", "nuevo.xls"], b2: ["+a.doc (cambiado)", "+nuevo.xls"] },
      { title: "Mismo nombre, contenido distinto", text: "No se sobrescribe nada: si B tiene su propia versión, en B se conservan las dos. La más reciente mantiene el nombre y la anterior se guarda al lado, marcada «çakışma» (conflicto). A no cambia.", how: "→", a: ["plan.doc (martes)"], b: ["plan.doc (lunes)"], a2: ["plan.doc (martes)"], b2: ["+plan.doc (martes)", "+plan (çakışma …).doc"] },
      { title: "Borras en A", text: "En B no se borra nada. Los archivos que añades solo en B no se copian de vuelta a A.", how: "→", a: ["-viejo.txt"], b: ["viejo.txt"], a2: [], b2: ["viejo.txt"] },
    ] },
    { h: "Sincronizar en dos sentidos", p: "Las dos carpetas se mantienen iguales: lo que añades o cambias en un lado pasa al otro.", cases: [
      { title: "Cada lado tiene algo nuevo", text: "Cada archivo se copia al otro lado.", how: "⇄", a: ["a.txt"], b: ["b.txt"], a2: ["a.txt", "+b.txt"], b2: ["b.txt", "+a.txt"] },
      { title: "El mismo archivo está en los dos lados", text: "Si el contenido es idéntico, no se copia nada.", how: "⇄", a: ["logo.png"], b: ["logo.png"], a2: ["logo.png"], b2: ["logo.png"] },
      { title: "Cambiado en los dos lados", text: "La versión más reciente mantiene el nombre. La anterior se guarda en los dos lados, en una carpeta llamada .conflict.", how: "⇄", a: ["plan.doc (lunes)"], b: ["plan.doc (martes)"], a2: ["+plan.doc (martes)", "+.conflict/…/plan.doc"], b2: ["plan.doc (martes)", "+.conflict/…/plan.doc"] },
      { title: "Borras en un lado", text: "También se borra en el otro. Si se fuera a borrar un número inusualmente grande de archivos, la sincronización se detiene y te pregunta antes.", how: "⇄", a: ["-viejo.txt"], b: ["viejo.txt"], a2: [], b2: ["-viejo.txt"] },
    ] },
  ],
};
const it: Text = {
  h2: "Che cosa succede esattamente ai tuoi file", a: "Cloud A", b: "Cloud B", before: "Prima", after: "Dopo", watch: "Guarda", empty: "vuoto",
  groups: [
    { h: "Copia e incolla", video: "copy", p: "Seleziona i file a sinistra, scegli una cartella a destra e premi Copia. Gli originali restano.", cases: [
      { title: "Una copia semplice", text: "Alla fine il file è in entrambi i cloud.", how: "→", a: ["relazione.pdf"], b: [], a2: ["relazione.pdf"], b2: ["+relazione.pdf"] },
      { title: "Il nome esiste già", text: "Prima ti viene chiesto. Se non scegli altro, un file della stessa dimensione conta come già presente e uno diverso viene salvato accanto. Puoi anche tenerli entrambi, saltare o sostituire.", how: "→", a: ["relazione.pdf"], b: ["relazione.pdf (più vecchio)"], a2: ["relazione.pdf"], b2: ["relazione.pdf (più vecchio)", "+relazione (2).pdf"] },
    ] },
    { h: "Taglia e incolla (Sposta)", video: "move", p: "Premi Sposta. Un file lascia il vecchio cloud solo dopo essere arrivato in quello nuovo.", cases: [
      { title: "Uno spostamento", text: "Su Google Drive, OneDrive, Dropbox e Box l'originale finisce nel cestino.", how: "→", a: ["foto.jpg"], b: [], a2: ["-foto.jpg"], b2: ["+foto.jpg"] },
    ] },
    { h: "Sincronizzare in una direzione", video: "sync", p: "Il cloud B segue il cloud A, ogni ora o ogni notte. Così si comporta una nuova sincronizzazione a una direzione creata su questo sito.", cases: [
      { title: "File nuovi e modificati", text: "I file nuovi, e quelli che hai modificato in A dall'ultima sincronizzazione, vengono copiati in B. Quelli identici vengono saltati.", how: "→", a: ["a.doc (modificato)", "nuovo.xls"], b: ["a.doc"], a2: ["a.doc (modificato)", "nuovo.xls"], b2: ["+a.doc (modificato)", "+nuovo.xls"] },
      { title: "Stesso nome, contenuto diverso", text: "Non viene sovrascritto nulla: se B ha una sua versione, in B restano entrambe. La più recente mantiene il nome, l'altra viene salvata accanto con il segno «çakışma» (conflitto). A non cambia.", how: "→", a: ["plan.doc (martedì)"], b: ["plan.doc (lunedì)"], a2: ["plan.doc (martedì)"], b2: ["+plan.doc (martedì)", "+plan (çakışma …).doc"] },
      { title: "Elimini in A", text: "In B non viene eliminato nulla. I file che aggiungi solo in B non vengono copiati in A.", how: "→", a: ["-vecchio.txt"], b: ["vecchio.txt"], a2: [], b2: ["vecchio.txt"] },
    ] },
    { h: "Sincronizzare in due direzioni", p: "Le due cartelle restano uguali: ciò che aggiungi o modifichi da una parte va anche dall'altra.", cases: [
      { title: "Ogni lato ha qualcosa di nuovo", text: "Ogni file viene copiato sull'altro lato.", how: "⇄", a: ["a.txt"], b: ["b.txt"], a2: ["a.txt", "+b.txt"], b2: ["b.txt", "+a.txt"] },
      { title: "Lo stesso file è su entrambi i lati", text: "Se il contenuto è identico, non viene copiato nulla.", how: "⇄", a: ["logo.png"], b: ["logo.png"], a2: ["logo.png"], b2: ["logo.png"] },
      { title: "Modificato su entrambi i lati", text: "La versione più recente mantiene il nome. Quella più vecchia viene salvata su entrambi i lati, in una cartella chiamata .conflict.", how: "⇄", a: ["plan.doc (lunedì)"], b: ["plan.doc (martedì)"], a2: ["+plan.doc (martedì)", "+.conflict/…/plan.doc"], b2: ["plan.doc (martedì)", "+.conflict/…/plan.doc"] },
      { title: "Elimini da un lato", text: "Viene eliminato anche dall'altro. Se dovesse essere eliminato un numero insolitamente alto di file, la sincronizzazione si ferma e prima te lo chiede.", how: "⇄", a: ["-vecchio.txt"], b: ["vecchio.txt"], a2: [], b2: ["-vecchio.txt"] },
    ] },
  ],
};
const de: Text = {
  h2: "Was genau mit Ihren Dateien passiert", a: "Cloud A", b: "Cloud B", before: "Vorher", after: "Nachher", watch: "Ansehen", empty: "leer",
  groups: [
    { h: "Kopieren und Einfügen", video: "copy", p: "Links Dateien ankreuzen, rechts einen Ordner wählen, auf Kopieren drücken. Die Originale bleiben.", cases: [
      { title: "Eine einfache Kopie", text: "Danach haben beide Clouds die Datei.", how: "→", a: ["bericht.pdf"], b: [], a2: ["bericht.pdf"], b2: ["+bericht.pdf"] },
      { title: "Der Name ist schon vergeben", text: "Sie werden zuerst gefragt. Wählen Sie nichts anderes, gilt eine gleich große Datei als schon vorhanden, und eine andere wird daneben gespeichert. Sie können auch beide behalten, überspringen oder ersetzen.", how: "→", a: ["bericht.pdf"], b: ["bericht.pdf (älter)"], a2: ["bericht.pdf"], b2: ["bericht.pdf (älter)", "+bericht (2).pdf"] },
    ] },
    { h: "Ausschneiden und Einfügen (Verschieben)", video: "move", p: "Drücken Sie auf Verschieben. Eine Datei verlässt die alte Cloud erst, wenn sie in der neuen angekommen ist.", cases: [
      { title: "Ein Verschieben", text: "Bei Google Drive, OneDrive, Dropbox und Box kommt das Original in den Papierkorb.", how: "→", a: ["foto.jpg"], b: [], a2: ["-foto.jpg"], b2: ["+foto.jpg"] },
    ] },
    { h: "Synchronisieren in eine Richtung", video: "sync", p: "Cloud B folgt Cloud A, stündlich oder jede Nacht. So verhält sich eine neue Einweg-Synchronisierung, die auf dieser Website eingerichtet wird.", cases: [
      { title: "Neue und geänderte Dateien", text: "Neue Dateien und solche, die Sie seit der letzten Synchronisierung in A geändert haben, werden nach B kopiert. Identische werden übersprungen.", how: "→", a: ["a.doc (geändert)", "neu.xls"], b: ["a.doc"], a2: ["a.doc (geändert)", "neu.xls"], b2: ["+a.doc (geändert)", "+neu.xls"] },
      { title: "Gleicher Name, anderer Inhalt", text: "Nichts wird überschrieben: Hat B eine eigene Version, bleiben in B beide erhalten. Die neuere behält den Namen, die ältere wird daneben gespeichert, mit „çakışma“ (Konflikt) markiert. A bleibt unverändert.", how: "→", a: ["plan.doc (Dienstag)"], b: ["plan.doc (Montag)"], a2: ["plan.doc (Dienstag)"], b2: ["+plan.doc (Dienstag)", "+plan (çakışma …).doc"] },
      { title: "Sie löschen in A", text: "In B wird nichts gelöscht. Dateien, die Sie nur in B hinzufügen, werden nicht nach A zurückkopiert.", how: "→", a: ["-alt.txt"], b: ["alt.txt"], a2: [], b2: ["alt.txt"] },
    ] },
    { h: "Synchronisieren in beide Richtungen", p: "Beide Ordner bleiben gleich: Was Sie auf einer Seite hinzufügen oder ändern, kommt auch auf die andere.", cases: [
      { title: "Jede Seite hat etwas Neues", text: "Jede Datei wird auf die andere Seite kopiert.", how: "⇄", a: ["a.txt"], b: ["b.txt"], a2: ["a.txt", "+b.txt"], b2: ["b.txt", "+a.txt"] },
      { title: "Dieselbe Datei ist auf beiden Seiten", text: "Ist der Inhalt identisch, wird nichts kopiert.", how: "⇄", a: ["logo.png"], b: ["logo.png"], a2: ["logo.png"], b2: ["logo.png"] },
      { title: "Auf beiden Seiten geändert", text: "Die neuere Version behält den Namen. Die ältere wird auf beiden Seiten in einem Ordner namens .conflict gespeichert.", how: "⇄", a: ["plan.doc (Montag)"], b: ["plan.doc (Dienstag)"], a2: ["+plan.doc (Dienstag)", "+.conflict/…/plan.doc"], b2: ["plan.doc (Dienstag)", "+.conflict/…/plan.doc"] },
      { title: "Sie löschen auf einer Seite", text: "Auch auf der anderen wird gelöscht. Würden ungewöhnlich viele Dateien gelöscht, hält die Synchronisierung an und fragt Sie zuerst.", how: "⇄", a: ["-alt.txt"], b: ["alt.txt"], a2: [], b2: ["-alt.txt"] },
    ] },
  ],
};
const texts: Record<Lang, Text> = { en, tr, es, it, de };

const Folder = ({ name, files, empty }: { name: string; files: string[]; empty: string }) => (
  <div className="hd-folder">
    <b>{name}</b>
    {files.length ? files.map((f) => <span key={f} className={f[0] === "+" ? "new" : f[0] === "-" ? "gone" : ""}>{f.replace(/^[+-]/, "")}</span>) : <i>{empty}</i>}
  </div>
);

export default function HowDetail({ lang }: { lang: Lang }) {
  const t = texts[lang];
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
