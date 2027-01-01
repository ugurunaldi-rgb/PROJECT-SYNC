# Yayına alma (herkese açık web sitesi)

FlingSync tek bir sunucuda Docker Compose ile yayınlanır. Caddy, alan adı için
Let's Encrypt sertifikasını kendisi alır ve yeniler.

## Gerekenler

- Linux sunucu (2 vCPU, 4 GB RAM yeterli), Docker ve Docker Compose kurulu.
- Bir alan adı; DNS'te `A` (ve varsa `AAAA`) kaydı sunucunun IP'sine yönlenmiş.
- Sunucuda 80 ve 443 portları dışarıya açık.

## Adımlar

1. Depoyu sunucuya klonlayın ve `cp .env.example .env` yapın.
2. `.env` içinde şunları doldurun:
   - `POSTGRES_PASSWORD`, `CLOUDSYNC_SECRET_KEY` (`openssl rand -base64 32`)
   - `CLOUDSYNC_DOMAIN=ornek.com`, `ACME_EMAIL=...`
   - `CLOUDSYNC_PUBLIC_URL=https://ornek.com`
   - `CLOUDSYNC_TRUST_PROXY=1`
   - Microsoft, Google ve Dropbox uygulama bilgileri. Hepsinde yönlendirme adresi:
     `https://ornek.com/api/v1/connections/oauth/callback`
   - Dropbox: https://www.dropbox.com/developers/apps adresinde "Scoped access",
     "Full Dropbox" uygulaması oluşturun; Permissions sekmesinde
     `files.metadata.read/write`, `files.content.read/write`, `account_info.read`
     seçin; App key/secret değerlerini `CLOUDSYNC_DROPBOX_APP_KEY` ve
     `CLOUDSYNC_DROPBOX_APP_SECRET` olarak yazın. 500'den fazla kullanıcı için
     Dropbox'tan "production" onayı istenir.
   - Box: https://app.box.com/developers/console adresinde "Custom App",
     "User Authentication (OAuth 2.0)" seçin; Redirect URI'yi ekleyin, kapsam olarak
     "Read all files and folders" ve "Write all files and folders" işaretleyin;
     Client ID/Secret değerlerini `CLOUDSYNC_BOX_CLIENT_ID` ve
     `CLOUDSYNC_BOX_CLIENT_SECRET` olarak yazın.
3. `docker compose --profile public up -d --build`
4. İlk yöneticiyi oluşturun:
   `docker compose run --rm -it serve user add admin@ornek.com --role admin`

Site `https://ornek.com` adresinde açılır: `/` tanıtım sayfası, `/kayit` kayıt,
`/app` müşteri uygulaması, `/yonetim` yönetim paneli.

## Notlar

- Müşteri dosyaları sunucuda saklanmaz; aktarımlar akış hâlinde geçer.
  Yedeklenmesi gereken tek veri Postgres (`pgdata` birimi) ve `.env` dosyasıdır.
- Kayıtları kapatmak için `CLOUDSYNC_DISABLE_SIGNUP=1`.
- Adil kullanım sınırı: kayıt olan her hesap ayda `CLOUDSYNC_FREE_GB_PER_MONTH` GB (varsayılan 10; önceden açılmış hesaplarda 50) aktarabilir ve aynı anda `CLOUDSYNC_FREE_TRANSFERS` (varsayılan 2) sürükle-bırak aktarımı çalıştırabilir; 0 sınırı kaldırır. Sunucunun ilk hesabı (kurulumda açılan) sınırsızdır.
- Bellek sınırı: bütün hesapların dosyaları tek sıradan geçer; `serve` ve `worker` ayrı ayrı aynı anda en fazla `CLOUDSYNC_MAX_FILES` (varsayılan 5) dosya kopyalar, diğerleri sırasını bekler. Varsayılanlar 1 GB'lık sunucu içindir. Daha büyük sunucuda `CLOUDSYNC_MAX_FILES` ile `GOMEMLIMIT` (varsayılan 220MiB) birlikte artırılır: dosya başına yaklaşık 45 MB. 1 MB'a kadar olan küçük dosyalar ayrı sıradadır (`CLOUDSYNC_MAX_FILES`'ın dört katı).
- Hız: bir parça yüklenirken sonraki parça indirilir ve büyük parçalar kullanılır. Bunun için `serve` ve `worker` ayrı ayrı en fazla `CLOUDSYNC_BUFFER_MB` (varsayılan 48) MB ek bellek kullanır; büyük sunucuda hızlı gitmesi istenen her büyük dosya için yaklaşık 40 MB verin.
- FTP/SFTP, WebDAV ve S3 uyumlu bağlantılar varsayılan olarak yalnızca internetteki (genel) adreslere bağlanır; müşteriler sunucunun iç ağına ulaşamaz. Kendi ağınızdaki bir NAS/sunucu için (yalnızca özel kurulumda) `CLOUDSYNC_ALLOW_PRIVATE_HOSTS=1`.
- Bilgisayardan yükleme/indirme tarayıcı üzerinden akış halinde geçer (diskte kopya tutulmaz). Caddy/ters vekil önündeyse istek gövdesi boyut sınırı koymayın.
- Güncelleme: `git pull --ff-only && docker compose --profile public up -d --build`.

## Oracle Cloud (Always Free)

`deploy/oci/provision.sh` OCI Cloud Shell'de çalışır ve her şeyi ücretsiz katmanda kurar:
VCN (yalnız 22/80/443 açık), Ampere A1 sunucu (4 OCPU / 24 GB, Ubuntu 24.04),
yedek kovası (sunucu yalnız yazabilir), 1 USD bütçe alarmı. Sunucu ilk açılışta
`deploy/oci/cloud-init.sh` ile Docker'ı kurar, gizli anahtarları üretir ve siteyi
`https://<IP-tireli>.sslip.io` adresinde açar; alan adı alınınca `.env` içindeki
`CLOUDSYNC_DOMAIN` ve `CLOUDSYNC_PUBLIC_URL` değiştirilir.

    NTFY_URL=https://ntfy.sh/KONU SSH_PUB='ssh-ed25519 ...' BUDGET_EMAIL=you@example.com bash provision.sh

Sunucuda: SSH yalnız anahtarla, fail2ban, otomatik güvenlik güncellemeleri, her gece
03:30'da şifreli (`/opt/project-sync/.backup-key`) Postgres yedeği (sunucuda ve kovada
14 gün), 5 dakikada bir sağlık kontrolü ve ntfy bildirimi. `.env` ve
`.backup-key` sunucu dışında da saklanmalıdır.

Küçük ücretsiz AMD sunucu (1 GB RAM) için: `MICRO=1 bash provision.sh` (veya GitHub'da
`oci-provision` iş akışını `micro=1` ile çalıştırın). Bu sunucu kendisi derlemez,
GitHub'ın yayınladığı `ghcr.io/ugurunaldi-rgb/project-sync` imajını çeker ve ayrılmış
(sabit) bir genel IP alır; site A1 sunucusuna taşınırken bu IP de taşınır.
Güncelleme: `git pull --ff-only && docker compose --profile public pull && docker compose --profile public up -d --no-build`.
