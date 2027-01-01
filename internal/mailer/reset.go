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

var confirmTexts = map[string][2]string{
	"en": {"Confirm your email address", "Open this link to confirm your address for FlingSync. The free space of your invitation counts once it is confirmed.\r\n\r\n%s\r\n\r\nIf you did not open an account, ignore this mail."},
	"tr": {"E-posta adresinizi onaylayın", "FlingSync için adresinizi onaylamak üzere bu bağlantıyı açın. Davetten gelen ücretsiz alan, onaydan sonra sayılır.\r\n\r\n%s\r\n\r\nHesabı siz açmadıysanız bu e-postayı yok sayın."},
	"es": {"Confirma tu correo", "Abre este enlace para confirmar tu dirección en FlingSync. El espacio gratis de tu invitación cuenta una vez confirmada.\r\n\r\n%s\r\n\r\nSi no abriste una cuenta, ignora este correo."},
	"it": {"Conferma il tuo indirizzo email", "Apri questo link per confermare il tuo indirizzo su FlingSync. Lo spazio gratuito dell'invito conta dopo la conferma.\r\n\r\n%s\r\n\r\nSe non hai aperto un account, ignora questa mail."},
	"de": {"Bestätige deine E-Mail-Adresse", "Öffne diesen Link, um deine Adresse für FlingSync zu bestätigen. Der Gratis-Platz deiner Einladung zählt nach der Bestätigung.\r\n\r\n%s\r\n\r\nWenn du kein Konto angelegt hast, ignoriere diese Mail."},
}

// Confirm mails an invited newcomer the link that confirms the address.
func (m *Mailer) Confirm(to, link, lang string) error {
	return m.linkMail(confirmTexts, to, link, lang)
}

// Reset mails the link that sets a new password. The address is one that
// already has a user.
func (m *Mailer) Reset(to, link, lang string) error {
	return m.linkMail(resetTexts, to, link, lang)
}

func (m *Mailer) linkMail(texts map[string][2]string, to, link, lang string) error {
	a, err := mail.ParseAddress(to)
	if err != nil || a.Address != to {
		return nil
	}
	text, ok := texts[lang]
	if !ok {
		text = texts["en"]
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
