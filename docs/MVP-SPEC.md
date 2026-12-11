# PROJECT SYNC – MVP Spesifikasyonu (v0.1)

**Tarih:** 2026-12-11 · **Durum:** Taslak, onay bekliyor

## 1. Amaç
Farklı bulut sağlayıcılarındaki nesne depolama (object storage) verilerini güvenli, izlenebilir ve otomatik biçimde senkronize eden bir platform. MVP, tek bir senaryoyu kusursuz çalıştırmayı hedefler: **Microsoft 365 OneDrive/SharePoint → müşterinin kendi S3/Azure Blob deposuna zamanlanmış artımlı yedekleme** (pilot, bkz. §10 ve [PILOT.md](PILOT.md)). S3 ↔ GCS ikinci senaryodur.

## 2. Hedef Kullanıcılar
| Segment | İhtiyaç | MVP'de durum |
|---|---|---|
| **Kurumsal (B2B)** – DevOps/IT ekipleri, multi-cloud kullanan KOBİ ve şirketler | Yedekleme, felaket kurtarma (DR), vendor lock-in'den kaçış, denetim kaydı | **Birincil hedef** |
| **Son kullanıcı (B2C)** – birden fazla bulut hesabı olan bireyler | Dosyaların her yerde aynı olması | MVP dışı (v2: Google Drive, Dropbox, OneDrive) |

**Gerekçe:** Kurumsal müşteri ödeme gücü yüksek, S3/GCS API'leri olgun ve kararlı; B2C tarafı farklı sağlayıcı API'leri (Drive/Dropbox) ve farklı UX gerektirir.

## 3. Kapsam
### MVP içinde
- Sağlayıcılar: OneDrive/SharePoint (kaynak), AWS S3, Azure Blob, Google Cloud Storage, Google Drive
- Kullanım ölçümü: her çalışmada aktarılan bayt/nesne kaydı, aylık toplamlar (panel + API + CLI)
- Bucket/prefix bazlı **senkronizasyon işi (sync job)** tanımlama
- Tek yönlü ve çift yönlü senkronizasyon (bkz. §4)
- Zamanlanmış çalışma (cron, min. 5 dk) + manuel tetikleme
- Artımlı (incremental) aktarım: yalnızca değişen nesneler
- Web paneli: bağlantı ekleme, iş oluşturma, çalışma geçmişi, hata listesi
- REST API (panel ile aynı yetenekler)
- Çakışma yönetimi (bkz. §5), şifreleme (bkz. §6)
- Denetim kaydı (audit log)

### MVP dışında
B2C sağlayıcıları (Dropbox vb.), veritabanı senkronizasyonu, gerçek zamanlı (event-driven) sync, çoklu kiracılı (multi-tenant) fatura kesimi (ölçüm var, faturalama yok), masaüstü istemci.

## 4. Senkronizasyon Modları
| Mod | Davranış | Kullanım |
|---|---|---|
| **Tek yönlü (mirror)** | Kaynak → Hedef. Hedefte kaynakta olmayanlar opsiyonel silinir (`delete_extraneous`, varsayılan **kapalı**) | Yedekleme, DR, göç |
| **Tek yönlü (append)** | Kaynak → Hedef, asla silme yapmaz | Arşivleme |
| **Çift yönlü** | Her iki taraftaki değişiklikler karşıya aktarılır | Aktif-aktif multi-cloud |

- Değişiklik tespiti: nesne listeleme + **durum veritabanı** (son senkron anındaki anahtar, boyut, ETag/MD5/CRC32C, değişiklik zamanı).
- S3 ETag (multipart'ta MD5 değil) ve GCS CRC32C farklı olduğundan, karşılaştırma için platform kendi **SHA-256 içerik özetini** aktarım sırasında hesaplar ve durum DB'de saklar.
- Büyük dosyalar: multipart/resumable upload, 5 GB üstü destekli; aktarım parça bazında yeniden denenir.

## 5. Çakışma Kuralları (çift yönlü mod)
Çakışma: son senkrondan beri **aynı nesne iki tarafta da değişmiş**.

| Durum | Varsayılan kural |
|---|---|
| İki tarafta da değişmiş | **Son yazan kazanır (LWW)** – sağlayıcı zaman damgasına göre; kaybeden sürüm `.conflict/<zaman>/<anahtar>` altına kopyalanır, veri kaybolmaz |
| Bir tarafta silinmiş, diğerinde değişmiş | **Değişiklik kazanır** (silme uygulanmaz), olay loglanır |
| İki tarafta da silinmiş | Durum DB'den kaldırılır |
| İçerik özeti aynı | Çakışma sayılmaz |

İş başına seçilebilir politikalar: `last_writer_wins` (varsayılan), `source_wins`, `target_wins`, `keep_both`. Tüm çakışmalar panelde listelenir ve bildirim (e-posta/webhook) üretir.

**Güvenlik freni:** Tek çalışmada nesnelerin >%10'u silinecekse iş durur ve onay ister.

## 6. Şifreleme ve Güvenlik
- **Aktarımda:** Tüm sağlayıcı çağrıları TLS 1.2+.
- **Depoda (hedef):** Varsayılan sağlayıcı tarafı şifreleme (SSE-S3 / SSE-KMS, GCS Google-managed veya CMEK). İş bazında KMS anahtarı seçilebilir.
- **Opsiyonel uçtan uca (client-side) şifreleme:** AES-256-GCM, nesne başına veri anahtarı; anahtar müşterinin KMS'inde sarılır (envelope encryption). Platform düz metin anahtar saklamaz.
- **Kimlik bilgileri:** Uzun ömürlü anahtar yerine tercihen AWS IAM Role (AssumeRole + external ID) ve GCP Workload Identity Federation / service account impersonation. Saklanan sırlar KMS ile şifreli secrets store'da.
- **En az yetki:** Her bağlantı için gereken minimum IAM politikası panelde hazır şablon olarak verilir.
- **Aracı modeli, veri platformda tutulmaz ([ADR-0002](adr/0002-broker-no-data-at-rest.md)):** İçerik kaynaktan hedefe akış halinde (stream-through) aktarılır; bizim tarafımızda disk, geçici dosya veya staging depolama kullanılmaz. Platform yalnızca metadata (yol, hash, ETag, boyut, zaman, delta token) saklar.
- Kullanıcı girişi: e-posta + parola + zorunlu MFA; rol bazlı yetki (Admin, Operatör, Görüntüleyici).

## 7. Mimari (üst seviye)
- **API + Panel:** REST API, web arayüzü
- **Planlayıcı:** Zamanı gelen işleri kuyruğa atar
- **Worker'lar (Go):** Listeleme, fark hesaplama, paralel aktarım (yatay ölçeklenir)
- **Durum DB:** PostgreSQL (işler, çalışmalar, nesne durum kayıtları, audit log), yalnızca metadata; nesne içeriği asla
- **Kuyruk:** Redis/SQS
- **Sağlayıcı adaptörleri:** Ortak `StorageProvider` arayüzü (list, get, put, delete, head) → yeni sağlayıcı eklemek = yeni adaptör

## 8. Fonksiyonel Olmayan Gereksinimler
- Güvenilirlik: Aktarım en az bir kez + içerik özeti doğrulaması; çalışma yarıda kesilirse kaldığı yerden devam
- Performans hedefi: ≥100 MB/s/worker, 1 milyon nesnelik bucket'ta artımlı tarama < 15 dk
- Gözlemlenebilirlik: Çalışma metrikleri (aktarılan nesne/bayt, hata, süre), webhook bildirimleri
- Maliyet şeffaflığı: Çalışma öncesi tahmini egress maliyeti gösterimi (dry-run)

## 9. Kabul Kriterleri
1. S3 → GCS mirror işi 10.000 nesneyi aktarır; tüm SHA-256 özetleri eşleşir.
2. İkinci çalışmada değişmeyen nesneler aktarılmaz.
3. Çift yönlü işte aynı dosya iki tarafta değiştirildiğinde LWW uygulanır ve kaybeden sürüm `.conflict/` altında bulunur.
4. Silme oranı %10'u aşınca iş durur ve onay ister.
5. Worker işin ortasında öldürülürse sonraki çalışma kaldığı yerden tamamlar.
6. Client-side şifreli işte hedefteki nesne müşteri anahtarı olmadan okunamaz.
7. Dry-run, aktarılacak/silinecek nesneleri ve tahmini maliyeti gerçek değişiklik yapmadan listeler.

## 10. Açık Sorular
1. **Karar:** Ürün bir aracıdır: müşterinin bulutları arasında veri aktarır, müşteri verisini kendi depolamasında tutmaz (bkz. [ADR-0002](adr/0002-broker-no-data-at-rest.md)). SaaS kontrol düzlemi; gerekirse worker müşteri bölgesinde.
2. **Karar:** Çekirdek dil Go. Panel için öneri TypeScript/React (onay bekliyor).
3. **Karar:** Pilot: orta ölçekli bir şirketin Microsoft 365 OneDrive/SharePoint verisini kendi S3 veya Azure deposuna zamanlanmış artımlı (delta) yedeklemesi. Kurulum: [PILOT.md](PILOT.md).
4. **Karar:** Fiyatlandırma aktarılan veri hacmine (GB) göre. Platform her çalışmada aktarılan baytı `usage` tablosuna yazar; aylık toplamlar panelde (Kullanım sekmesi), `GET /api/v1/usage?month=YYYY-MM` ve `cloudsync usage` ile görülür.
