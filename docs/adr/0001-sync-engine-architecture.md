# ADR-0001: Senkronizasyon motoru mimarisi

- Durum: Önerildi
- Tarih: 2026-12-11
- Karar verici: Ugur

## Bağlam

PROJECT SYNC, farklı bulut sağlayıcıları (S3, Azure Blob, GCS, Google Drive, OneDrive/SharePoint, Dropbox, Box vb.) arasında veriyi senkronize eden, kurumsal firmalara ve son kullanıcılara sunulacak bir platform. Gereksinimler:

- Çok kiracılı (multi-tenant) SaaS: binlerce kullanıcı, her birinin kendi OAuth bağlantıları.
- Tek yönlü (mirror/backup) ve çift yönlü (bisync) senkronizasyon, çakışma çözümü.
- Değişiklik takibi: tam tarama yerine sağlayıcının delta/olay API'leri.
- Kurumsal ihtiyaçlar: denetim kaydı (audit log), kota/hız limiti yönetimi, yeniden deneme, ilerleme raporu, SLA.

İki seçenek değerlendirildi: rclone üzerine inşa etmek veya kendi motorumuzu yazmak.

## Seçenekler

### A) rclone üzerine inşa (rcd API veya librclone ile)

Artıları:
- 70+ sağlayıcı hazır, olgun, MIT lisanslı, Go ile yazılmış.
- `sync`, `copy`, `bisync`, checksum, chunked upload, hız limiti hazır.
- İlk demoya çok hızlı ulaşılır (haftalar).

Eksileri:
- Tek kullanıcılı CLI olarak tasarlandı; multi-tenant kimlik/sır yönetimi, kiracı izolasyonu ve kota adaletini biz eklemek zorundayız.
- Değişiklik takibi büyük ölçüde listeleme + karşılaştırmaya dayanıyor; milyonlarca nesnede pahalı ve yavaş. Drive/OneDrive delta token'ları kalıcı bir durum modeline bağlanmamış.
- `bisync` durumu yerel dosyalarda tutuyor; dağıtık worker'larda paylaşılan durum (Postgres) ile uyumsuz.
- Çakışma kuralları, audit, dosya bazlı olay akışı gibi ürünü farklılaştıracak parçalar rclone'un iç yapısına gömülü; fork etmeden derin değiştirmek zor.

### B) Sıfırdan özel motor

Artıları:
- Durum modeli, delta takibi, çakışma çözümü ve multi-tenant yapı en baştan bizim tasarımımız.
- Ürünün asıl değeri (güvenilir çift yönlü sync, audit, kurumsal kontrol) tamamen bizde.

Eksileri:
- Her sağlayıcı adapter'ı ayrı iş: kimlik doğrulama, sayfalama, rate limit, büyük dosya yükleme, hata kodları. Uzun kuyruk sağlayıcılar aylar sürer.
- İlk sürüm daha geç çıkar.

### C) Hibrit (önerilen)

Motor çekirdeği (durum, delta, planlama, çakışma, kuyruk) bizim. Sağlayıcılar tek bir `Provider` arayüzünün arkasında. İlk 4-5 ana sağlayıcı için yerel (native) adapter yazılır; geri kalan uzun kuyruk için rclone, aynı arayüzü uygulayan bir `rcloneAdapter` olarak (librclone, Go içinde gömülü) kullanılır. rclone sadece "dosya taşıyıcı" olur, beyin bizde kalır.

## Karar

**Seçenek C: Go ile yazılmış özel çekirdek + native adapter'lar + rclone yedek adapter'ı.**

Gerekçe: Pazardaki boşluk "dosya kopyalamak" değil, çok kiracılı ve güvenilir çift yönlü senkronizasyon. Bu kısım bizde olmalı. Sağlayıcı genişliği ise rclone ile ilk günden sağlanır. Go seçimi rclone'u kütüphane olarak gömmeye ve bulut SDK'larını kullanmaya izin verir.

## Tasarım

### 1. Provider adapter arayüzü

```go
type Provider interface {
    Capabilities() Caps // delta, hash türleri, max dosya boyutu, rate limit, server-side copy
    List(ctx context.Context, path string, cursor string) (Page, error)
    Stat(ctx context.Context, path string) (Object, error)
    Get(ctx context.Context, path string, rng *Range) (io.ReadCloser, Object, error)
    Put(ctx context.Context, path string, r io.Reader, meta PutMeta) (Object, error) // PutMeta.IfMatch ile koşullu yazma
    Delete(ctx context.Context, path string, ifMatch string) error
    Move(ctx context.Context, from, to string) (Object, error) // desteklemiyorsa ErrUnsupported
    Changes(ctx context.Context, token string) (ChangeSet, string, error) // delta; yoksa ErrUnsupported
}

type Object struct {
    ID, Path   string
    Size       int64
    ModTime    time.Time
    Hashes     map[HashType]string // md5, sha1, sha256, quickxor, dropbox...
    ETag       string             // koşullu yazma ve çakışma tespiti için
    IsDir      bool
}

type ChangeSet struct {
    Changes []Change // {Kind: Upsert|Delete|Move, Object, OldPath}
    Reset   bool     // token geçersiz -> tam yeniden tarama gerekir
}
```

Kurallar:
- `Changes` desteklenmiyorsa motor periyodik `List` taraması + durum tablosu karşılaştırması yapar.
- Büyük dosyalar için adapter chunked/resumable upload'u kendi içinde yönetir.
- Hatalar sınıflandırılır: `Retryable`, `RateLimited(retryAfter)`, `AuthExpired`, `NotFound`, `Conflict`, `Fatal`.
- Kimlik bilgileri adapter'a kiracı bazlı, şifreli kasadan (KMS/Vault) kısa ömürlü olarak verilir.

İlk native adapter'lar: S3 (uyumlular dahil), Azure Blob, GCS, Google Drive, OneDrive/SharePoint (Graph delta). Diğerleri rcloneAdapter üzerinden.

### 2. Sync motoru

- **Durum (Postgres, yalnızca metadata, bkz. ADR-0002):** `sync_pairs`, `objects_state(pair_id, side, path, id, size, hash, etag, mtime, synced_version)`, `cursors(pair_id, side, delta_token)`.
- **Döngü:** Değişiklikleri topla (delta veya tarama) -> son senkron durumla karşılaştır (3-yollu: A, B, base) -> plan üret (upload/download/delete/move/conflict) -> planı görevlere böl -> kuyruğa koy -> sonuçlar geldikçe base durumu güncelle.
- **Kimlik eşleme:** Önce hash, yoksa size+mtime. Hash türleri farklıysa içerik bir kez okunup ortak hash hesaplanır ve saklanır.
- **Çakışma politikası (çift başına ayarlanır):** newer-wins, source-wins, her ikisini sakla (`dosya (conflict 2026-12-11).ext`), manuel onay.
- **Güvenlik kemerleri:** Toplu silme eşiği (örn. %X'ten fazla silme -> durdur, onay iste), dry-run, silinenleri çöp/sürüm alanına taşıma.
- **İdempotens:** Her görev `(pair, path, base_version)` anahtarıyla; tekrar çalışması zarar vermez, koşullu yazma (`IfMatch`) ile yarış önlenir.

### 3. İş kuyruğu

- **v1:** Postgres tabanlı kuyruk (Go için River). Ayrı altyapı gerektirmez, iş ve durum aynı transaction'da güncellenir.
- **İş türleri:** `ScanPair`, `PollChanges`, `PlanPair`, `TransferObject`, `DeleteObject`, `RefreshToken`.
- **Adalet ve limitler:** Kiracı bazlı eşzamanlılık kotası, sağlayıcı bazlı token-bucket rate limiter (Redis), `RateLimited` hatasında `retryAfter`'a uyan backoff.
- **Tetikleyiciler:** Webhook (Graph subscriptions, Drive push, S3/Blob/GCS event bildirimleri) -> `PollChanges`; webhook yoksa zamanlayıcı.
- **Ölçek yolu:** Saatte milyonlarca görev aşılırsa transfer görevleri NATS JetStream'e taşınır; uzun soluklu iş akışları gerekirse Temporal değerlendirilir. Arayüz kuyruk soyutlamasının arkasında kalır.

### Genel akış

```
API/UI -> Control plane (Postgres: kiracı, bağlantı, sync çifti, durum)
            |
       Scheduler / Webhook alıcı
            |
        Job queue (River)
            |
   Worker havuzu (Go) -> Provider adapter'ları (native | rclone)
            |
   Audit log + metrikler (OpenTelemetry)
```

## Sonuçlar

Olumlu:
- Ürünü farklılaştıran parçalar (durum, delta, çakışma, multi-tenant) bizde.
- rclone sayesinde ilk günden geniş sağlayıcı kapsamı.
- Adapter'lar bağımsız test edilebilir (ortak conformance test paketi).

Olumsuz / riskler:
- Native adapter'lar için ciddi mühendislik eforu; öncelik sırasını müşteri talebi belirlemeli.
- rcloneAdapter'da delta yok, bu sağlayıcılar tarama ile çalışır (daha yavaş). Kurumsal SLA sadece native adapter'lar için verilir.
- rclone gömüldüğü için sürüm güncellemeleri takip edilmeli (MIT lisans, ticari kullanımda sorun yok).

## Sonraki adımlar

1. Repo iskeleti (Go modülü, `provider` paketi, conformance test paketi).
2. İlk iki native adapter: S3 ve OneDrive (Graph delta) ile tek yönlü sync PoC.
3. Postgres durum şeması + River kuyruğu.
4. Çift yönlü sync ve çakışma politikaları.
5. rcloneAdapter ile uzun kuyruk sağlayıcılar.
