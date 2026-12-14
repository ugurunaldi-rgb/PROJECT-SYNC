# En az yetki şablonları (MVP-SPEC §6)

Her bağlantıya yalnızca senkron çiftinin ihtiyaç duyduğu izinleri verin. Panelde bağlantı eklerken
aynı şablonlar "Gerekli en az yetki" altında gösterilir.

## Amazon S3 (erişim anahtarı veya rol)
`BUCKET` ve `ONEK/` (çiftin klasörü) değerlerini değiştirin. Kaynak olarak yalnızca okunacaksa
`PutObject` ve `DeleteObject` satırlarını kaldırın.

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {"Effect": "Allow", "Action": "s3:ListBucket", "Resource": "arn:aws:s3:::BUCKET",
     "Condition": {"StringLike": {"s3:prefix": ["ONEK/*"]}}},
    {"Effect": "Allow", "Action": ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"],
     "Resource": "arn:aws:s3:::BUCKET/ONEK/*"}
  ]
}
```

SSE-KMS kullanılıyorsa (`s3://BUCKET/ONEK?sse=aws:kms&kms_key=ANAHTAR_ARN`) anahtar için
`kms:GenerateDataKey` ve `kms:Decrypt` izni ekleyin. Sağlayıcı tarafı şifreleme seçenekleri:
`?sse=AES256` (SSE-S3) veya `?sse=aws:kms` (SSE-KMS, isteğe bağlı `kms_key`).

## Amazon S3 (IAM rolü, önerilen)
Uzun ömürlü anahtar yerine müşteri hesabında bir rol oluşturulur; platform bu rolü harici kimlikle
(external ID) üstlenir ve geçici kimlik bilgileri kullanır. Güven ilişkisi:

```json
{"Version": "2012-10-17", "Statement": [{"Effect": "Allow",
  "Principal": {"AWS": "arn:aws:iam::PLATFORM_HESABI:root"}, "Action": "sts:AssumeRole",
  "Condition": {"StringEquals": {"sts:ExternalId": "EXTERNAL_ID"}}}]}
```

Role yukarıdaki S3 politikasını ekleyin. Panelde *Amazon S3 (IAM rolü)* bağlantısı: rol ARN + harici kimlik
(**Oluştur** ile rastgele). Sunucu rolü kendi AWS kimliğiyle (ortam değişkenleri / örnek rolü) üstlenir.

## Uçtan uca şifreleme anahtarı: müşterinin AWS KMS anahtarı
Bağlantı türü `encryption_key`, alan `kms_key_arn` (isteğe bağlı `role_arn` + `external_id`). Anahtar KMS dışına çıkmaz; platform her çalıştırmada rastgele bir ana anahtarı KMS'e bir kez sardırır, her nesnenin veri anahtarı HKDF ile ondan türetilir (nesne başlığı `CSE2`).
Anahtar politikasına (veya üstlenilen role) ekleyin:
```json
{"Effect":"Allow","Principal":{"AWS":"arn:aws:iam::PLATFORM_HESABI:root"},
 "Action":["kms:Encrypt","kms:Decrypt"],"Resource":"*",
 "Condition":{"StringEquals":{"kms:EncryptionContext:app":"project-sync"}}}
```
Anahtar silinir veya izin kaldırılırsa şifreli yedekler açılamaz; bu, müşteriye verinin tam kontrolünü verir.

## Google Cloud Storage (hizmet hesabı)
Bağlantı türü `gcs_service_account`, URI `gs://BUCKET/ONEK/`.
- Bucket üzerinde hizmet hesabına: kaynak için `roles/storage.objectViewer`, hedef için `roles/storage.objectAdmin`.
  `gcloud storage buckets add-iam-policy-binding gs://BUCKET --member=serviceAccount:HESAP@PROJE.iam.gserviceaccount.com --role=roles/storage.objectAdmin`
- Önerilen (uzun ömürlü anahtar yok): "taklit edilecek hesap" alanına müşterinin hizmet hesabını yazın, anahtar alanını boş bırakın ve proje ID girin. Bu sunucunun kendi Google kimliğine o hesap üzerinde `roles/iam.serviceAccountTokenCreator` verin. Sunucu yalnızca 1 saatlik token alır.
- Anahtar dosyası yalnızca `"type": "service_account"` ise kabul edilir; başka kimlik türleri reddedilir.
- Panel dosya gezgininde bucket listesi için ayrıca projede `storage.buckets.list` gerekir (ör. `roles/storage.objectViewer` yetmez; isteğe bağlı).

## Azure Blob
Depolama hesabı anahtarı yerine **kapsayıcıya özel SAS** kullanın: izinler `r` (okuma), `l` (listeleme),
hedefse ayrıca `w` (yazma), `c` (oluşturma), `d` (silme). Hesap genelinde SAS veya hesap anahtarı vermeyin.

## OneDrive / SharePoint (uygulama izni)
Microsoft Graph **Application** izinleri, yönetici onayıyla:
- Yalnızca yedek kaynağı: `Files.Read.All` (ve SharePoint siteleri için `Sites.Read.All`).
- Hedef olarak da yazılacaksa: `Files.ReadWrite.All` (`Sites.ReadWrite.All`).
Mümkünse `Sites.Selected` ile yalnızca ilgili siteleri yetkilendirin.

## OneDrive / Google Drive (kullanıcı oturumu)
Kullanıcı kendi hesabıyla oturum açar; platform `Files.ReadWrite` + `offline_access` (Microsoft) veya
`drive` kapsamını (Google) ister. Erişim, oturum açan kullanıcının dosyalarıyla sınırlıdır.
