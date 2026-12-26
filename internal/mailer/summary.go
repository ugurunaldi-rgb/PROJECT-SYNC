package mailer

import (
	"fmt"
	"mime"
	"net/mail"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

var summaryTexts = map[string][2]string{
	"en": {"Your day in FlingSync", "In the last day %d transfers ran: %d files (%.1f GB) arrived, %d transfers did not finish."},
	"tr": {"FlingSync günlük özetiniz", "Son bir günde %d aktarım çalıştı: %d dosya (%.1f GB) yerine ulaştı, %d aktarım tamamlanamadı."},
}

// Summary mails one day's transfers. Like TransferEnded it holds only numbers.
func (m *Mailer) Summary(to string, list []transfer.Status) error {
	a, err := mail.ParseAddress(to)
	if err != nil || a.Address != to || len(list) == 0 {
		return nil
	}
	var files, failed int64
	var size float64
	for _, st := range list {
		files += st.FilesDone
		size += float64(st.BytesDone) / 1e9
		if st.State != transfer.Done && st.State != transfer.Canceled {
			failed++
		}
	}
	text, ok := summaryTexts[list[0].Request.Lang]
	if !ok {
		text = summaryTexts["en"]
	}
	msg := strings.Join([]string{
		"From: FlingSync <" + m.from + ">",
		"To: " + a.Address,
		"Subject: " + mime.QEncoding.Encode("utf-8", text[0]),
		"Date: " + time.Now().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Transfer-Encoding: 8bit",
		"Auto-Submitted: auto-generated",
		"", fmt.Sprintf(text[1], len(list), files, size, failed), "",
	}, "\r\n")
	return m.send(m.addr, m.auth, m.from, []string{a.Address}, []byte(msg))
}
