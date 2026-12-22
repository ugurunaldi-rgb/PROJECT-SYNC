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
	if err != nil || to.Address != st.By || st.Finished == nil || st.Finished.Sub(st.Started) < minRun || st.State == transfer.Canceled {
		return nil
	}
	subject, body := transferText(st)
	msg := strings.Join([]string{
		"From: PROJECT SYNC <" + m.from + ">",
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

func transferText(st transfer.Status) (subject, body string) {
	files, size := st.FilesDone+st.Skipped, float64(st.BytesDone)/1e9
	ok := st.State == transfer.Done
	if st.Request.Lang == "tr" {
		gb := strings.Replace(fmt.Sprintf("%.1f", size), ".", ",", 1)
		if ok {
			return "Aktarımınız bitti", fmt.Sprintf("%d dosya (%s GB) yeni yerine ulaştı. Asılları yerinde duruyor.", files, gb)
		}
		return "Aktarımınız tamamlanamadı", fmt.Sprintf("%d / %d dosya ulaştı (%s GB). Kalanları görmek ve kaldığı yerden sürdürmek için PROJECT SYNC'te Dosyalar ekranını açın.", files, st.Files, gb)
	}
	if ok {
		return "Your transfer is done", fmt.Sprintf("%d files (%.1f GB) arrived in their new place. The originals are still where they were.", files, size)
	}
	return "Your transfer did not finish", fmt.Sprintf("%d of %d files arrived (%.1f GB). Open Files in PROJECT SYNC to see the rest and go on from there.", files, st.Files, size)
}
