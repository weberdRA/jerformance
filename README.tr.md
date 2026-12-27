# Jerformance

**Yapay zekâ ajanları çalışırken bilgisayarın akıcı kalsın.**

Geliştiren: Erdem Koçak, Weberd Agency, [weberd.net](https://weberd.net)

[English](README.md) · Türkçe · [Français](README.fr.md) · [Español](README.es.md) · [中文](README.zh.md)

Photoshop'ta çalışıyorsun. İki ayrı ajan aynı anda derleme ve tarayıcı testi başlatıyor, bilgisayar donuyor. Jerformance bütün ajanların ağır komutlarını tek sıraya koyar ve bilgisayar uygun oldukça başlatır. `git status` gibi hafif komutlar sıraya girmez.

## Kurulum

Windows, PowerShell içinde:

```powershell
irm https://raw.githubusercontent.com/weberdRA/jerformance/v0.1.0-beta.1/install.ps1 | iex
```

macOS ve Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/weberdRA/jerformance/v0.1.0-beta.1/install.sh | sh
```

Betik programı bu deponun sürüm sayfasından indirir, SHA-256 özetini karşılaştırır ve bulduğu araçları ayarlar. Claude Code, Codex ve Gemini CLI için `jerformance` skill'ini de ekler. Yönetici izni gerekmez. Program henüz dijital imzalı değil, Windows uyarı gösterebilir.

Sonra açık ajan oturumlarını yeniden başlat. **Codex yeni hook'lar için onay ister:** Codex içinde bir kez `/hooks` yaz.

## Kullanım

Her şey otomatiktir. Merak edersen:

```text
jerformance status        yük ve kapasite
jerformance queue         çalışan ve bekleyen işler, bekleme nedeni
jerformance profile eco   daha az iş (balanced, performance)
jerformance doctor        kurulumu denetle
jerformance run -- npm run build
jerformance uninstall --all --purge
```

Komut bulunamazsa `~/.jerformance/bin/jerformance` yolunu kullan.

## Bilmen gerekenler

- Araç bağlantıları belgelerden üretilen örnek olaylarla sınandı. Claude Code, Windows masaüstü uygulamasında canlı da doğrulandı. **Diğerleri henüz canlı doğrulanmadı.** `jerformance run` gerçek süreçlerle sınandı.
- Başlamış programları durdurmaz; fan, BIOS ve güç ayarlarına dokunmaz. İzin sorularını onaylamaz.
- Buluttaki işleri kontrol edemez. Bilgisayarın hiç donmayacağına söz veremez.
- Süre maliyeti vardır: işlemciye yüklenen ölçümümüzde altı ağır işin toplam süresi iki katına çıktı, öndeki küçük işin en kötü gecikmesi ise 2.067 ms'den 4 ms'ye indi (tek dizüstü bilgisayar). Ayrıntı: [docs/benchmarks.md](docs/benchmarks.md).
- Telemetri yoktur. Komutlar ve kodlar diske yazılmaz. Claude Code'un arka plan işi sürerken, bittiğini anlamak için çıktı dosyasının yolu sıra kaydında durur; iş bitince silinir.

Araç tablosu: [docs/compatibility.md](docs/compatibility.md). Bilinen hatalar ve eksikler: [docs/known-issues.md](docs/known-issues.md). Lisans: [MIT](LICENSE).
