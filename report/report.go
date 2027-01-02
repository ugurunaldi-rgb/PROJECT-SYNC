// Package report writes the PDF a customer gets about one finished transfer.
package report

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"strings"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/ugurunaldi-rgb/project-sync/record"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

//go:embed logo.png
var logo []byte

// A record keeps this many errors of a transfer (package transfer).
const keptErrors = 20

type words struct {
	title, operation, route, from, to, what, folder, when, start, end, took, result, state,
	files, found, copied, size, moved, failed, none, capped, check, countOK, countBad,
	sizeNote, minute, second, hour, device, date string
	states map[string]string
}

var languages = map[string]words{
	"en": {"Transfer report", "Operation", "From where to where", "From", "To", "Chosen", "folder", "Date and duration", "Started", "Finished", "Took", "Result", "Outcome",
		"Files", "Found", "%d copied, %d already there", "Size", "Moved", "Failed files and why", "Nothing failed", "Only the first 20 reasons are kept.", "Verification", "Count matches: %d of %d", "Count does NOT match: %d of %d",
		"Each copied file's size was compared with the original when the cloud reported it. File contents are not compared.", "min", "sec", "h", "your device", "2 Jan 2006 15:04",
		map[string]string{transfer.Done: "Done", transfer.Partial: "Partly done", transfer.Failed: "Failed", transfer.Canceled: "Stopped"}},
	"tr": {"Aktarım raporu", "İşlem", "Nereden nereye", "Nereden", "Nereye", "Seçilen", "klasör", "Tarih ve süre", "Başlangıç", "Bitiş", "Süre", "Sonuç", "Durum",
		"Dosyalar", "Bulunan", "%d kopyalandı, %d zaten vardı", "Boyut", "Taşınan", "Başarısız olanlar ve nedeni", "Başarısız olan yok", "Yalnız ilk 20 neden saklanır.", "Doğrulama", "Sayı tutuyor: %d / %d", "Sayı TUTMUYOR: %d / %d",
		"Kopyalanan her dosyanın boyutu, bulut bildirdiğinde aslıyla karşılaştırıldı. Dosya içeriği karşılaştırılmaz.", "dk", "sn", "sa", "cihazınız", "02.01.2006 15:04",
		map[string]string{transfer.Done: "Tamamlandı", transfer.Partial: "Kısmen tamamlandı", transfer.Failed: "Başarısız", transfer.Canceled: "Durduruldu"}},
	"es": {"Informe de transferencia", "Operación", "De dónde a dónde", "Origen", "Destino", "Elegido", "carpeta", "Fecha y duración", "Inicio", "Fin", "Duración", "Resultado", "Estado",
		"Archivos", "Encontrados", "%d copiados, %d ya estaban", "Tamaño", "Transferido", "Archivos fallidos y motivo", "Nada falló", "Solo se guardan los primeros 20 motivos.", "Verificación", "El número coincide: %d de %d", "El número NO coincide: %d de %d",
		"El tamaño de cada archivo copiado se comparó con el original cuando la nube lo indicó. No se compara el contenido.", "min", "s", "h", "su dispositivo", "02/01/2006 15:04",
		map[string]string{transfer.Done: "Completado", transfer.Partial: "Completado en parte", transfer.Failed: "Fallido", transfer.Canceled: "Detenido"}},
	"it": {"Rapporto di trasferimento", "Operazione", "Da dove a dove", "Da", "A", "Scelto", "cartella", "Data e durata", "Inizio", "Fine", "Durata", "Risultato", "Esito",
		"File", "Trovati", "%d copiati, %d già presenti", "Dimensione", "Trasferiti", "File non riusciti e motivo", "Nessun errore", "Si conservano solo i primi 20 motivi.", "Verifica", "Il numero corrisponde: %d di %d", "Il numero NON corrisponde: %d di %d",
		"La dimensione di ogni file copiato è stata confrontata con l'originale quando il cloud l'ha indicata. Il contenuto non viene confrontato.", "min", "s", "h", "il tuo dispositivo", "02/01/2006 15:04",
		map[string]string{transfer.Done: "Completato", transfer.Partial: "Completato in parte", transfer.Failed: "Non riuscito", transfer.Canceled: "Interrotto"}},
	"de": {"Übertragungsbericht", "Vorgang", "Von wo nach wo", "Von", "Nach", "Ausgewählt", "Ordner", "Datum und Dauer", "Beginn", "Ende", "Dauer", "Ergebnis", "Status",
		"Dateien", "Gefunden", "%d kopiert, %d schon vorhanden", "Größe", "Übertragen", "Fehlgeschlagene Dateien und Grund", "Nichts fehlgeschlagen", "Nur die ersten 20 Gründe werden gespeichert.", "Prüfung", "Anzahl stimmt: %d von %d", "Anzahl stimmt NICHT: %d von %d",
		"Die Größe jeder kopierten Datei wurde mit dem Original verglichen, wenn die Cloud sie angab. Inhalte werden nicht verglichen.", "Min.", "Sek.", "Std.", "Ihr Gerät", "02.01.2006 15:04",
		map[string]string{transfer.Done: "Abgeschlossen", transfer.Partial: "Teilweise abgeschlossen", transfer.Failed: "Fehlgeschlagen", transfer.Canceled: "Angehalten"}},
}

type section struct {
	title string
	rows  [][2]string // label, value; label "" = a line of its own
}

func language(lang string) words {
	if w, ok := languages[lang]; ok {
		return w
	}
	return languages["en"]
}

// content is what the report says about e, with times offset minutes from UTC.
func content(e record.Entry, lang string, offset int) []section {
	w := language(lang)
	zone := time.FixedZone("", offset*60)
	at := func(t time.Time) string {
		sign, m := "+", offset
		if m < 0 {
			sign, m = "-", -m
		}
		return fmt.Sprintf("%s (UTC%s%02d:%02d)", t.In(zone).Format(w.date), sign, m/60, m%60)
	}

	from, to := e.Request.SrcConn, place(e.Request.DstConn, e.Request.DstPath)
	if e.Kind == record.Upload {
		from = w.device
	}
	if e.Kind == record.Download {
		to = w.device
	}
	route := section{w.route, [][2]string{{w.from, from}, {w.to, to}}}
	for _, it := range e.Request.Items {
		v := it.Path
		if it.Dir {
			v += " (" + w.folder + ")"
		}
		route.rows = append(route.rows, [2]string{w.what, v})
	}

	when := section{w.when, [][2]string{{w.start, at(e.Started)}}}
	if e.Finished != nil {
		when.rows = append(when.rows, [2]string{w.end, at(*e.Finished)}, [2]string{w.took, took(e.Finished.Sub(e.Started), w)})
	}

	result := section{w.result, [][2]string{
		{w.state, w.states[e.State]},
		{w.found, fmt.Sprint(e.Files)},
		{w.files, fmt.Sprintf(w.copied, e.FilesDone, e.Skipped)},
		{w.size, size(e.Bytes)},
		{w.moved, size(e.BytesDone)},
	}}

	failed := section{title: w.failed}
	for _, msg := range e.Errors {
		failed.rows = append(failed.rows, [2]string{"", msg})
	}
	switch {
	case len(e.Errors) == 0:
		failed.rows = [][2]string{{"", w.none}}
	case len(e.Errors) >= keptErrors:
		failed.rows = append(failed.rows, [2]string{"", w.capped})
	}

	there, count := e.FilesDone+e.Skipped, w.countOK
	if there != e.Files {
		count = w.countBad
	}
	check := section{w.check, [][2]string{{"", fmt.Sprintf(count, there, e.Files)}, {"", w.sizeNote}}}
	return []section{route, when, result, failed, check}
}

// place names a folder of a cloud.
func place(conn, dir string) string {
	if dir = strings.Trim(dir, "/"); dir == "" || dir == "." {
		return conn
	}
	return conn + " / " + strings.ReplaceAll(dir, "/", " / ")
}

func took(d time.Duration, w words) string {
	s := int(d.Round(time.Second).Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%d %s", s, w.second)
	case s < 3600:
		return fmt.Sprintf("%d %s %d %s", s/60, w.minute, s%60, w.second)
	}
	return fmt.Sprintf("%d %s %d %s", s/3600, w.hour, s%3600/60, w.minute)
}

// size counts in thousands, as the panel does.
func size(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, i := float64(n), 0
	for v >= 1000 && i < len(units)-1 {
		v, i = v/1000, i+1
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.2f %s", v, units[i])
}

// PDF writes the report on FlingSync letterhead.
func PDF(out io.Writer, e record.Entry, lang string, offset int) error {
	w := language(lang)
	p := fpdf.New("P", "mm", "A4", "")
	p.AddUTF8FontFromBytes("go", "", goregular.TTF)
	p.AddUTF8FontFromBytes("go", "B", gobold.TTF)
	p.RegisterImageOptionsReader("logo", fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(logo))
	p.SetMargins(18, 34, 18)
	p.SetAutoPageBreak(true, 22)
	p.AliasNbPages("")
	p.SetHeaderFunc(func() {
		p.SetFillColor(11, 18, 48)
		p.Rect(0, 0, 210, 24, "F")
		p.ImageOptions("logo", 18, 7, 46, 0, false, fpdf.ImageOptions{}, 0, "")
		p.SetTextColor(255, 255, 255)
		p.SetFont("go", "", 9)
		p.SetXY(132, 9)
		p.CellFormat(60, 6, "flingsync.com", "", 0, "R", false, 0, "")
		p.SetXY(18, 34)
	})
	p.SetFooterFunc(func() {
		p.SetY(-14)
		p.SetFont("go", "", 8)
		p.SetTextColor(110, 116, 140)
		p.CellFormat(120, 5, "FlingSync · flingsync.com · info@flingsync.com", "", 0, "L", false, 0, "")
		p.CellFormat(54, 5, fmt.Sprintf("%d / {nb}", p.PageNo()), "", 0, "R", false, 0, "")
	})
	p.AddPage()
	p.SetTextColor(11, 18, 48)
	p.SetFont("go", "B", 18)
	p.CellFormat(0, 9, w.title, "", 1, "L", false, 0, "")
	p.SetFont("go", "", 9)
	p.SetTextColor(110, 116, 140)
	p.CellFormat(0, 5, w.operation+" "+e.ID, "", 1, "L", false, 0, "")
	p.SetDrawColor(255, 201, 60)
	p.SetLineWidth(0.6)
	for _, s := range content(e, lang, offset) {
		p.Ln(5)
		p.SetFont("go", "B", 11)
		p.SetTextColor(11, 18, 48)
		p.CellFormat(0, 7, s.title, "B", 1, "L", false, 0, "")
		p.Ln(1.5)
		p.SetFont("go", "", 10)
		for _, r := range s.rows {
			if r[0] != "" {
				p.SetTextColor(110, 116, 140)
				p.CellFormat(36, 5.5, r[0], "", 0, "L", false, 0, "")
			}
			p.SetTextColor(11, 18, 48)
			p.MultiCell(0, 5.5, r[1], "", "L", false)
		}
	}
	return p.Output(out)
}
