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
- Panel → **Senkron çiftleri**: son durum, hata, çalışma geçmişi.
- Panel → **Kullanım** / `GET /api/v1/usage?month=YYYY-MM` / `cloudsync usage --month 2026-12`:
  ay bazında çift başına aktarılan bayt, nesne ve çalışma sayısı.

## Bilinen sınırlar
- `onedrive://me/` yalnızca kullanıcı adına (delegated) oturumla çalışır; uygulama izniyle `users/UPN` kullanın.
