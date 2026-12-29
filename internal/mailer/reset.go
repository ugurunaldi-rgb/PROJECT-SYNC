package mailer

import (
	"mime"
	"net/mail"
	"strings"
	"time"
)

var resetTexts = map[string][2]string{
	"en": {"Set a new password", "Open this link to set a new FlingSync password. It works once, for one hour.\r\n\r\n%s\r\n\r\nIf you did not ask for it, ignore this mail: your password stays as it is."},
	"tr": {"Yeni şifre belirleyin", "Yeni FlingSync şifrenizi belirlemek için bu bağlantıyı açın. Bir saat içinde, bir kez kullanılabilir.\r\n\r\n%s\r\n\r\nBunu siz istemediyseniz bu postayı yok sayın: şifreniz değişmez."},
	"es": {"Crea una contraseña nueva", "Abre este enlace para crear una contraseña nueva de FlingSync. Sirve una vez, durante una hora.\r\n\r\n%s\r\n\r\nSi no lo pediste, ignora este correo: tu contraseña no cambia."},
	"it": {"Imposta una nuova password", "Apri questo link per impostare una nuova password FlingSync. Vale una volta, per un'ora.\r\n\r\n%s\r\n\r\nSe non l'hai chiesto tu, ignora questa mail: la password resta invariata."},
	"de": {"Neues Passwort festlegen", "Öffne diesen Link, um ein neues FlingSync-Passwort festzulegen. Er gilt einmal, eine Stunde lang.\r\n\r\n%s\r\n\r\nWenn du das nicht warst, ignoriere diese Mail: dein Passwort bleibt."},
}

// Reset mails the link that sets a new password. The address is one that
// already has a user.
func (m *Mailer) Reset(to, link, lang string) error {
	a, err := mail.ParseAddress(to)
	if err != nil || a.Address != to {
		return nil
	}
	text, ok := resetTexts[lang]
	if !ok {
		text = resetTexts["en"]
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
		"", strings.Replace(text[1], "%s", link, 1), "",
	}, "\r\n")
	return m.send(m.addr, m.auth, m.from, []string{a.Address}, []byte(msg))
}

// Moved tells the old address of an account that our team gave it a new one.
func (m *Mailer) Moved(old, email string) error {
	a, err := mail.ParseAddress(old)
	if err != nil || a.Address != old {
		return nil
	}
	n, err := mail.ParseAddress(email)
	if err != nil || n.Address != email {
		return nil
	}
	msg := strings.Join([]string{
		"From: FlingSync <" + m.from + ">",
		"To: " + a.Address,
		"Subject: " + mime.QEncoding.Encode("utf-8", "FlingSync: your sign-in email changed / giriş e-postanız değişti"),
		"Date: " + time.Now().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Transfer-Encoding: 8bit",
		"Auto-Submitted: auto-generated",
		"", "Our team changed the email of your FlingSync account to " + n.Address + ". If you did not ask for this, write to info@flingsync.com at once.",
		"", "Ekibimiz FlingSync hesabınızın e-postasını " + n.Address + " olarak değiştirdi. Bunu siz istemediyseniz hemen info@flingsync.com adresine yazın.", "",
	}, "\r\n")
	return m.send(m.addr, m.auth, m.from, []string{a.Address}, []byte(msg))
}
