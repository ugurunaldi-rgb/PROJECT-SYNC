# ADR-0002: Aracı (broker) modeli, platformda müşteri verisi tutulmaz

**Tarih:** 2026-12-11 · **Durum:** Kabul edildi (Ugur)

## Bağlam
"SaaS mı, self-hosted mı?" sorusu (MVP-SPEC §10/1) konuşulurken ürünün konumu netleşti: PROJECT SYNC müşterinin bulutları arasında veri **aktaran bir aracıdır**. Müşteri verisini kendi depolamamızda tutmayız.

## Karar
1. **Stream-through:** Nesne içeriği kaynaktan okunur ve aynı akışta hedefe yazılır. Bizim tarafımızda diske, geçici dosyaya, staging bucket'a veya kuyruğa içerik yazılmaz. Bellekte yalnızca aktarım için gereken sınırlı tampon (parça/chunk) bulunur.
2. **Sadece metadata:** Postgres durum deposu yalnızca yol, nesne kimliği, boyut, hash, ETag, zaman damgası, delta token'ı ve iş/çalışma kayıtlarını tutar. İçerik, içerik parçası veya önizleme saklanmaz. Log ve audit kayıtlarına da içerik yazılmaz.
3. **Müşteri tarafı yardımcı veriler müşterinin deposunda kalır:** Senkron manifest'i (Postgres'e geçene kadar hedefte `.cloudsync/manifest.json`), çakışma kopyaları (`.conflict/`) ve silinenlerin çöp/sürüm alanı müşterinin hedef deposunda tutulur.
4. **Adapter kuralı:** Bir adapter içerik boyutunu bilmeden büyük gövdeyi diske alıp ("spool") yükleyemez. Sağlayıcı toplam boyutu önceden istiyorsa (ör. OneDrive upload session) ve boyut bilinmiyorsa, tek istekte sığmayan gövde `ErrUnsupported` ile reddedilir. Motor boyutu her zaman kaynaktan (`Object.Size`) iletir.
5. **Dağıtım:** Ürün SaaS kontrol düzlemi olarak sunulur. Veri yolu (worker) gerektiğinde müşterinin bölgesinde/hesabında çalışabilir (veri yerelliği talep eden kurumsal müşteriler için); iki modelde de kural 1-3 geçerlidir.

## Sonuçlar
- Olumlu: Veri saklama sorumluluğu ve depolama maliyeti yok; KVKK/GDPR açısından "veri işleyen" rolü daralır; satış konuşmasında güçlü güvence.
- Olumsuz: Yeniden deneme içeriği kaynaktan yeniden okur (ek egress). Kaynak ve hedef aynı anda erişilebilir olmalı; araya tampon depolama konamaz.
- Kontrol: Kod incelemesinde adapter'larda `os.CreateTemp`/staging kullanımı reddedilir (yerel dizin adapter'ı hariç, çünkü o zaten müşterinin diski).
