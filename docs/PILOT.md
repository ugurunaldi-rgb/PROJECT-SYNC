# Pilot: Microsoft 365 → S3 / Azure yedekleme

**Senaryo:** Orta ölçekli bir şirket, çalışanlarının OneDrive'larını ve SharePoint
doküman kütüphanelerini kendi AWS S3 (veya Azure Blob) deposuna zamanlanmış,
artımlı olarak yedekler. Platform aracıdır: veri Microsoft'tan müşterinin
deposuna akar, bizde kopya kalmaz (bkz. [ADR-0002](adr/0002-broker-no-data-at-rest.md)).
Faturalama aktarılan GB'ye göredir (panelde **Kullanım** sekmesi).

## 1. Microsoft Entra uygulaması (müşteri yöneticisi yapar)
1. Entra admin center → App registrations → **New registration** (ör. `cloudsync-backup`).
2. API permissions → Microsoft Graph → **Application permissions**:
   `Files.Read.All` ve `Sites.Read.All` → **Grant admin consent**. (Yazma izni gerekmez.)
3. Certificates & secrets → yeni client secret. Tenant ID ve Client ID'yi not alın.

## 2. Hedef depo (en az yetki)
**S3** — worker'ın kimliğine yalnızca hedef bucket/prefix için:
```json
{ "Version": "2012-10-17", "Statement": [
  { "Effect": "Allow", "Action": "s3:ListBucket", "Resource": "arn:aws:s3:::BUCKET" },
  { "Effect": "Allow", "Action": ["s3:GetObject", "s3:PutObject", "s3:AbortMultipartUpload"],
    "Resource": "arn:aws:s3:::BUCKET/m365/*" } ] }
```
Yedekte `--delete` kullanmayın; böylece `s3:DeleteObject` da gerekmez ve kaynakta
silinen dosyalar yedekte kalır. Bucket'ta **Versioning** + yaşam döngüsü kuralı önerilir.

**Azure Blob** — `AZURE_STORAGE_CONNECTION_STRING` (konteynere kısıtlı SAS) kullanın;
`AZURE_CLIENT_*` değişkenleri Microsoft 365 uygulamasına ayrılmıştır.

## 3. Ortam değişkenleri (worker ve panel sunucusu)
| Değişken | Değer |
|---|---|
| `CLOUDSYNC_STATE_URL` | Postgres bağlantısı (yalnızca metadata tutar) |
| `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`, `AZURE_CLIENT_SECRET` | Adım 1'deki uygulama |
| `AWS_REGION` + IAM rolü (veya `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY`) | Adım 2 |
| `CLOUDSYNC_SECRET_KEY` | ≥ 32 karakter rastgele (yalnızca `serve`) |

İki yol var:
- **Panelden bağlantı (önerilen):** Panel → **Bağlantılar** → "OneDrive / SharePoint (uygulama izni)"
  ile Adım 1'deki tenant/client ID ve gizli anahtarı, "Amazon S3" ile erişim anahtarını girin; çift
  eklerken kaynak/hedef bağlantısını seçin. Gizli bilgiler `CLOUDSYNC_SECRET_KEY`'den türetilen
  anahtarla AES-256-GCM ile şifrelenip saklanır, API'den hiç dönmez, loglanmaz; yalnızca worker
  bellekte açar. Bu yüzden worker'da da aynı `CLOUDSYNC_SECRET_KEY` gerekir.
- **Ortam değişkenleri:** Bağlantı seçilmeyen çiftler worker ortamındaki `AZURE_*` / `AWS_*` değerlerini kullanır.

**Microsoft oturumuyla bağlantı (delegated OAuth, isteğe bağlı):** Platformun kendi Entra
uygulamasında yönlendirme adresi `https://PANEL/api/v1/connections/oauth/callback` olmalı;
sunucu ve worker'da `CLOUDSYNC_MS_CLIENT_ID`, `CLOUDSYNC_MS_CLIENT_SECRET`, `CLOUDSYNC_PUBLIC_URL`
(ve gerekirse `CLOUDSYNC_MS_TENANT`) tanımlanır. Akış PKCE kullanır, durum tek kullanımlıktır
ve 10 dakikada dolar; yenileme belirteci şifreli saklanır, Microsoft döndürdükçe güncellenir.

## 3b. Google Drive bağlantısı (Google oturumu, buluttan buluta)
Panelde "Google Drive (Google oturumu)" türü, platformun **kendi** Google Cloud OAuth
istemcisiyle çalışır. Bir kez kurulur; sonra her kullanıcı kendi Google hesabıyla oturum açar.

1. [console.cloud.google.com](https://console.cloud.google.com) → yeni proje (ör. `project-sync`).
2. **APIs & Services → Library → Google Drive API → Enable.**
3. **Google Auth Platform → Branding:** uygulama adı, destek e-postası, geliştirici e-postası → Save.
4. **Audience:** User type **External**. *Testing* durumundayken **Test users**'a oturum açacak
   Gmail adresini ekleyin. Not: *Testing*'de Google yenileme belirtecini **7 gün** sonra iptal eder;
   kalıcı kullanım için **Publish app** (doğrulanmamış uygulama uyarısı çıkar, "Gelişmiş → devam"
   ile geçilir; en fazla 100 kullanıcı). Yayımlanamazsa bağlantıyı haftada bir yeniden oluşturun.
5. **Data Access → Add or remove scopes:** `https://www.googleapis.com/auth/drive` → Save.
6. **Clients → Create client → Application type: Web application.**
   *Authorized redirect URIs*: `CLOUDSYNC_PUBLIC_URL` + `/api/v1/connections/oauth/callback`
   (pilot PC'de `http://localhost:8080/api/v1/connections/oauth/callback`). Create.
7. Çıkan **Client ID** ve **Client secret**'ı sunucu ve worker ortamına girin (`.env`):
   `CLOUDSYNC_GOOGLE_CLIENT_ID`, `CLOUDSYNC_GOOGLE_CLIENT_SECRET`; servisleri yeniden başlatın.
8. Panel → **Bağlantılar** → "Google Drive (Google oturumu)" → ad verin → **Google ile oturum aç**.
   Çift eklerken adres `gdrive://root/KLASOR/` (My Drive) veya `gdrive://KLASOR_YA_DA_SHARED_DRIVE_ID/`.

Örnek buluttan buluta çift: kaynak `onedrive://me/Belgeler/` (OneDrive bağlantısı) →
hedef `gdrive://root/OneDrive-Yedek/` (Google bağlantısı). Veri bizde durmadan akar.
Akış Microsoft'takiyle aynıdır: PKCE, tek kullanımlık 10 dakikalık durum, şifreli yenileme belirteci.
Google'a özgü belgeler (Docs/Sheets) henüz dışa aktarılmaz, atlanır.

## 4. Kurulum komutları
```sh
cloudsync user add admin@musteri.com --role admin        # panel yöneticisi (ilk girişte MFA)

# Kullanıcı OneDrive'ı (UPN ile) ve SharePoint sitesi; her 6 saatte bir artımlı
cloudsync pair add onedrive-ali  onedrive://users/ali@musteri.com/  s3://BUCKET/m365/onedrive/ali/  --every 6h
cloudsync pair add sp-finans     onedrive://sites/SITE_ID/          s3://BUCKET/m365/sites/finans/  --every 6h

cloudsync worker --workers 4 &                           # kuyruk işleyici (birden fazla çalıştırılabilir)
cloudsync serve --addr :8080                             # panel + API (TLS arkasında)
cloudsync enqueue onedrive-ali                           # beklemeden ilk tam kopyayı başlat
```
`SITE_ID`: `GET https://graph.microsoft.com/v1.0/sites/{host}:/sites/{ad}` yanıtındaki `id`
(ör. `musteri.sharepoint.com,1a2b…,3c4d…`). Sitenin varsayılan dışındaki bir kütüphanesi
için `onedrive://DRIVE_ID/` kullanın.

İlk çalışma tam listeleme yapar; sonrakiler Graph **delta** ile yalnızca değişenleri
aktarır. Aylık mutabakat için `cloudsync enqueue NAME --full` çalıştırılabilir.

## 5. İzleme ve faturalama
- Panel → **Senkron çiftleri** → çift adına tıklayın: kalıcı çalışma geçmişi (süre, tür, kopyalanan/silinen dosya ve bayt, başarısız dosyalar ve hataları; çift başına son 500 çalıştırma, `GET /api/v1/pairs/NAME/history`).
- Panel → **Kullanım** / `GET /api/v1/usage?month=YYYY-MM` / `cloudsync usage --month 2026-12`:
  ay bazında çift başına aktarılan bayt, nesne ve çalışma sayısı.
- **Hata bildirimi:** `.env` içine `CLOUDSYNC_WEBHOOK_URL=` (Slack, Discord, Google Chat,
  Mattermost ya da herhangi bir JSON uç noktası) yazıp worker'ı yeniden başlatın. Bir çift
  hata verdiğinde bir kez `run_failed`, düzeldiğinde `run_recovered` gönderilir; tekrar
  denemeler sessizdir. Gövde: `event, pair_id, pair_name, src, dst, error, time, text`.
  Telefona anlık bildirim için hesap gerektirmeyen **ntfy**: tahmin edilemez bir konu adı seçip
  `CLOUDSYNC_WEBHOOK_URL=ntfy+https://ntfy.sh/KONU` yazın, telefondaki ntfy uygulamasında aynı
  konuya abone olun. Deneme: `docker compose run --rm worker notify-test`.

- **Önizleme:** Panel → çift → **Önizle**: hiçbir şey değiştirmeden kopyalanacak/silinecek dosyaları,
  boyutu ve tahmini çıkış (egress) maliyetini gösterir (`POST /api/v1/pairs/NAME/preview`).
- **Silme freni:** Zamanlanmış bir çalışma senkron dosyaların %10'undan fazlasını (ve 5'ten fazla dosyayı)
  silecekse durur ve onay bekler. Yönetici Önizle → **Silmeleri onayla ve çalıştır** ile tek seferlik onay verir
  (`POST /api/v1/pairs/NAME/run?allow_deletes=true`, denetim kaydına yazılır).

- **Çift yönlü senkron:** Çift ekle/düzenle → Yön: *Çift yönlü*. Yeni, değişen ve silinen dosyalar iki yönde
  aktarılır; bir tarafta silinip diğerinde değişen dosyada değişiklik kazanır. İki tarafta da değişen dosya
  çakışmadır: kural (*son yazan kazanır* varsayılan, *kaynak kazanır*, *hedef kazanır*, *ikisini de sakla*)
  uygulanır, kaybeden sürüm `.conflict/<zaman>/<yol>` altına kopyalanır, çalışma geçmişinde listelenir ve
  bildirim gönderilir. Silme freni çift yönlüde de geçerlidir. CLI: `cloudsync pair add AD A B --mode bisync --conflict keep_both`.

- **Uçtan uca şifreleme:** Bağlantılar → *Şifreleme anahtarı* → **Rastgele anahtar oluştur**, anahtarı
  kaydetmeden önce güvenli bir yere kopyalayın (panel bir daha göstermez; anahtarsız yedek açılamaz).
  Çift → *Uçtan uca şifreleme: Hedefe şifreli yaz* + anahtar. Her dosya kendi rastgele anahtarıyla
  AES-256-GCM ile şifrelenir, o anahtar da sizin anahtarınızla sarılır; hedef bulut (S3/Azure/OneDrive…)
  içeriği okuyamaz. Geri yükleme: kaynak = şifreli klasör, *Kaynak şifreli: çözerek aktar* + aynı anahtar.

- **En az yetki ve sağlayıcı şifrelemesi:** bağlantılara verilecek izin şablonları [PERMISSIONS.md](PERMISSIONS.md);
  S3 hedefinde `?sse=AES256` veya `?sse=aws:kms&kms_key=ARN`.

## Bilinen sınırlar
- Şifreleme yalnızca tek yönlü çiftlerde; anahtar sunucuda CLOUDSYNC_SECRET_KEY ile mühürlü saklanır (müşteri KMS entegrasyonu sonraki sürümde).
- Çift yönlü çiftler her çalışmada iki tarafı da tam listeler (delta kullanmaz); Google Docs dosyaları çift yönlüde aktarılmaz.
- Google Docs/E-Tablolar/Slaytlar/Çizimler kaynak olduğunda .docx/.xlsx/.pptx/.pdf olarak aktarılır; Google'ın dışa aktarma sınırı dosya başına 10 MB'dir. Formlar atlanır. Dışa aktarılan dosyanın boyutu önceden bilinmediği için OneDrive hedefinde 4 MB'tan büyükleri reddedilir.
- `onedrive://me/` yalnızca kullanıcı adına (delegated) oturumla çalışır; uygulama izniyle `users/UPN` kullanın.
