// Package mailer sends the short mails the service writes to its users.
package mailer

import (
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// minRun is how long a transfer must have run to be worth a mail: people
// still sit in front of shorter ones.
const minRun = time.Minute

// Mailer sends through one SMTP account.
type Mailer struct {
	addr string
	from string
	auth smtp.Auth
	send func(addr string, a smtp.Auth, from string, to []string, msg []byte) error
}

// FromEnv reads CLOUDSYNC_SMTP_URL (smtp://USER:PASSWORD@HOST:587, STARTTLS)
// and CLOUDSYNC_MAIL_FROM. It returns nil when mail is not set up.
func FromEnv(get func(string) string) (*Mailer, error) {
	raw := get("CLOUDSYNC_SMTP_URL")
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "smtp" || u.Hostname() == "" {
		return nil, errors.New("CLOUDSYNC_SMTP_URL must look like smtp://USER:PASSWORD@HOST:587") // never print it: it holds a password
	}
	from, err := mail.ParseAddress(get("CLOUDSYNC_MAIL_FROM"))
	if err != nil {
		return nil, errors.New("CLOUDSYNC_MAIL_FROM must be the sender's email address")
	}
	port := u.Port()
	if port == "" {
		port = "587"
	}
	m := &Mailer{addr: net.JoinHostPort(u.Hostname(), port), from: from.Address, send: smtp.SendMail}
	if u.User != nil {
		pw, _ := u.User.Password()
		m.auth = smtp.PlainAuth("", u.User.Username(), pw, u.Hostname())
	}
	return m, nil
}

// TransferEnded tells the person who started a transfer how it ended. The
// mail holds only numbers: addresses are not verified at sign-up, so it must
// not carry text somebody else could have chosen.
func (m *Mailer) TransferEnded(st transfer.Status) error {
	to, err := mail.ParseAddress(st.By)
	if err != nil || to.Address != st.By || st.Finished == nil || st.Finished.Sub(st.Started) < minRun || st.State == transfer.Canceled || st.Request.Mail != nil && !*st.Request.Mail {
		return nil
	}
	subject, body := transferText(st)
	if st.Request.Move {
		body = movedText(st)
	}
	if st.FilesDone > 0 {
		body += "\r\n\r\n" + speedText(st)
	}
	msg := strings.Join([]string{
		"From: FlingSync <" + m.from + ">",
		"To: " + to.Address,
		"Subject: " + mime.QEncoding.Encode("utf-8", subject),
		"Date: " + time.Now().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Transfer-Encoding: 8bit",
		"Auto-Submitted: auto-generated",
		"", body, "",
	}, "\r\n")
	return m.send(m.addr, m.auth, m.from, []string{to.Address}, []byte(msg))
}

// speedText says how long the transfer took and how fast it went on average.
func speedText(st transfer.Status) string {
	sec := max(1, int64(st.Finished.Sub(st.Started).Round(time.Second)/time.Second))
	lang := st.Request.Lang
	number := func(v float64) string {
		s := fmt.Sprintf("%.1f", v)
		if lang == "tr" || lang == "es" || lang == "it" || lang == "de" {
			s = strings.Replace(s, ".", ",", 1)
		}
		return s
	}
	speed := float64(st.BytesDone) / float64(sec)
	unit := "KB"
	speed /= 1e3
	for _, next := range []string{"MB", "GB"} {
		if speed >= 1e3 {
			speed, unit = speed/1e3, next
		}
	}
	h, min, s := "h", "min", "s"
	switch lang {
	case "tr":
		h, min, s = "sa", "dk", "sn"
	case "de":
		h, min = "Std.", "Min."
	}
	var took string
	switch {
	case sec < 60:
		took = fmt.Sprintf("%d %s", sec, s)
	case sec < 3600:
		took = fmt.Sprintf("%d %s %d %s", sec/60, min, sec%60, s)
	default:
		took = fmt.Sprintf("%d %s %d %s", sec/3600, h, sec%3600/60, min)
	}
	format := "Time: %s · average speed: %s %s/%s"
	switch lang {
	case "tr":
		format = "Süre: %s · ortalama hız: %s %s/%s"
	case "es":
		format = "Duración: %s · velocidad media: %s %s/%s"
	case "it":
		format = "Durata: %s · velocità media: %s %s/%s"
	case "de":
		format = "Dauer: %s · im Schnitt: %s %s/%s"
	}
	return fmt.Sprintf(format, took, number(speed), unit, s)
}

// movedText is the body after a move: the originals are not where they were.
func movedText(st transfer.Status) string {
	n := st.FilesDone // skipped files stay where they were
	switch st.Request.Lang {
	case "tr":
		return fmt.Sprintf("%d / %d dosya taşındı. Taşınanların asılları kaynak bulutun çöp kutusunda.", n, st.Files)
	case "es":
		return fmt.Sprintf("%d de %d archivos movidos. Los originales de los movidos están en la papelera.", n, st.Files)
	case "it":
		return fmt.Sprintf("%d file su %d spostati. Gli originali di quelli spostati sono nel cestino.", n, st.Files)
	case "de":
		return fmt.Sprintf("%d von %d Dateien verschoben. Die Originale der verschobenen liegen im Papierkorb.", n, st.Files)
	}
	return fmt.Sprintf("%d of %d files moved. The originals of the moved files are in the source cloud's recycle bin.", n, st.Files)
}

func transferText(st transfer.Status) (subject, body string) {
	files, size := st.FilesDone+st.Skipped, float64(st.BytesDone)/1e9
	ok := st.State == transfer.Done
	if st.Request.Lang == "tr" {
		gb := strings.Replace(fmt.Sprintf("%.1f", size), ".", ",", 1)
		if ok {
			return "Aktarımınız bitti", fmt.Sprintf("%d dosya (%s GB) yeni yerine ulaştı. Asılları yerinde duruyor.", files, gb)
		}
		return "Aktarımınız tamamlanamadı", fmt.Sprintf("%d / %d dosya ulaştı (%s GB). Kalanları görmek ve kaldığı yerden sürdürmek için FlingSync'te Dosyalar ekranını açın.", files, st.Files, gb)
	}
	gb := strings.Replace(fmt.Sprintf("%.1f", size), ".", ",", 1)
	switch st.Request.Lang {
	case "es":
		if ok {
			return "Tu transferencia ha terminado", fmt.Sprintf("%d archivos (%s GB) han llegado a su nuevo lugar. Los originales siguen donde estaban.", files, gb)
		}
		return "Tu transferencia no ha terminado", fmt.Sprintf("Han llegado %d de %d archivos (%s GB). Abre Archivos en FlingSync para ver el resto y continuar desde ahí.", files, st.Files, gb)
	case "it":
		if ok {
			return "Il trasferimento è completato", fmt.Sprintf("%d file (%s GB) sono arrivati a destinazione. Gli originali sono ancora dov'erano.", files, gb)
		}
		return "Il trasferimento non è stato completato", fmt.Sprintf("Sono arrivati %d file su %d (%s GB). Apri File in FlingSync per vedere gli altri e riprendere da lì.", files, st.Files, gb)
	case "de":
		if ok {
			return "Deine Übertragung ist fertig", fmt.Sprintf("%d Dateien (%s GB) sind an ihrem neuen Ort angekommen. Die Originale sind noch dort, wo sie waren.", files, gb)
		}
		return "Deine Übertragung wurde nicht fertig", fmt.Sprintf("%d von %d Dateien sind angekommen (%s GB). Öffne in FlingSync die Dateien, um den Rest zu sehen und dort weiterzumachen.", files, st.Files, gb)
	}
	if ok {
		return "Your transfer is done", fmt.Sprintf("%d files (%.1f GB) arrived in their new place. The originals are still where they were.", files, size)
	}
	return "Your transfer did not finish", fmt.Sprintf("%d of %d files arrived (%.1f GB). Open Files in FlingSync to see the rest and go on from there.", files, st.Files, size)
}
