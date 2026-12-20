# AEGIS · UPS Kontrol Merkezi

**Megatec Q1 protokolüyle konuşan UPS'ler için modern, hafif ve açık kaynaklı bir Windows izleme ve koruma programı.**

[English README](README.en.md)

![AEGIS paneli](docs/panel.png)

Pek çok UPS hâlâ Windows 95 döneminden kalma arayüzlere ya da yalnızca anlık değer gösteren tarayıcı tabanlı araçlara mahkûm. AEGIS, UPS'in seri porttan verdiği aynı ham veriyi alıp kayıt, grafik, kesinti analizi, akü sağlığı takibi ve otomatik koruma hâline getiriyor. Kurulum gerektirmeyen tek bir dosyadan oluşuyor ve arka planda yaklaşık **9 MB bellek, %0,1 işlemci** kullanıyor.

## Özellikler

- **Canlı güç akışı:** Şebeke → UPS → bilgisayar ve akü dalı arasındaki akış, yüke göre hızlanan animasyonla gösteriliyor.
- **Kesinti günlüğü:** Her kesinti süresi, harcanan enerji ve akü kapasitesindeki düşüşle birlikte kaydediliyor.
- **Şebeke karnesi:** Düşük ve yüksek gerilim dalgalanmaları, frekans sapmaları, günlük gerilim aralığı.
- **Enerji ve maliyet:** Anlık güç, günlük ve aylık kWh, tarife girilirse TL karşılığı ve ay sonu tahmini.
- **Akü sağlığı:** 10 saniyelik akü testinin sonuçları saklanıyor; yük altındaki gerilim düşüşü testten teste kıyaslanarak akü yaşlanması erkenden fark ediliyor.
- **Otomatik koruma:** Kesinti belirlenen süreyi aşarsa, tahmini kapasite eşiğin altına inerse ya da UPS "akü zayıf" derse geri sayım başlıyor, ardından bilgisayar hazırda bekletmeye geçiyor ya da kapanıyor. Geri sayım tek tıkla iptal edilebiliyor, elektrik gelirse kendiliğinden iptal oluyor.
- **Grafikler:** Gerilim, güç, akü, frekans ve sıcaklık için 1 saat ile 30 gün arası; günlük enerji çubukları.
- **Sistem tepsisi ve bildirimler:** Durumu renkle gösteren tepsi simgesi (yeşil şebeke, kırmızı akü, turuncu uyarı), Windows bildirimleri.
- **Windows ile başlatma** seçeneği.

![Kesinti ve koruma geri sayımı (simülasyon)](docs/kesinti-simulasyon.png)

## Desteklenen cihazlar

AEGIS, Megatec Q1 protokolünü (`Q1`, `F`, `I` komutları) konuşan UPS'lerle çalışır. Bu protokol çok sayıda marka ve modelde kullanılıyor; UPS'inizle birlikte UPSilon2000 ya da ViewPower geldiyse büyük ihtimalle uyumludur.

| Cihaz | Bağlantı | Durum |
|---|---|---|
| Tunçmatik Newtech Pro II X9 1 kVA Online | Prolific USB-seri (COM2, 2400 baud) | Test edildi |

Başka bir cihazda denediyseniz sonucu bir *issue* olarak bildirirseniz listeye ekleriz.

## Kurulum

1. [Releases](../../releases) sayfasından `AEGIS.exe` dosyasını indirin.
2. **UPS'in kendi yazılımını kapatın.** Seri portu aynı anda yalnızca bir program kullanabilir.
   - ViewPower: `Win+R` → `services.msc` → **upsMonitor** servisi → *Durdur*, ardından *Başlangıç türü* → **Devre dışı**.
   - UPSilon2000: tepsiden çıkın ve otomatik başlatmasını kapatın.
3. `AEGIS.exe`'yi çalıştırın. Dosya imzasız olduğu için Windows SmartScreen uyarı verebilir: **Ek bilgi → Yine de çalıştır**.
4. Panel kendi penceresinde açılır. Pencereyi kapattığınızda program tepside çalışmaya devam eder.
5. Ayarlardan (sağ üstteki çark) UPS'inizin **nominal gücünü**, **akü kapasitesini**, **elektrik tarifesini** girin ve isterseniz **Windows açılınca başlat** seçeneğini işaretleyin.

### Prolific USB-seri sürücü sorunu

Eski PL2303 çipli USB-seri dönüştürücüler, Windows Update'in yüklediği yeni Prolific sürücüleriyle çalışmayabilir (Aygıt Yöneticisi'nde ünlem işareti ya da "PHASED OUT" uyarısı). Bu durumda eski bir Prolific sürücüsünü elle kurup Windows Update'in sürücüyü değiştirmesini engellemek gerekir. Port Aygıt Yöneticisi'nde **Ports (COM & LPT)** altında sorunsuz görünmeden AEGIS de bağlanamaz.

### Hazırda bekletme

Koruma eylemi varsayılan olarak hazırda bekletmedir. Sisteminizde hazırda bekletme kapalıysa AEGIS normal kapatmaya geçer. Açmak için yönetici terminalinde: `powercfg /h on`

## Veriler ve gizlilik

- Tüm veriler bilgisayarınızda, `%LOCALAPPDATA%\AEGIS` klasöründe tutulur: dakikalık kayıtlar (`data/YYYY-MM-DD.csv`, günde yaklaşık 145 KB), olay günlüğü (`events.jsonl`), akü testleri (`tests.jsonl`), ayarlar ve `aegis.log`.
- Panel yalnızca `127.0.0.1:17777` adresinde çalışır; ağdaki başka cihazlardan erişilemez, başka sitelerin komut göndermesi engellenmiştir.
- Program internete hiçbir şey göndermez.

## Güvenlik

AEGIS UPS'e yalnızca şu komutları gönderir: `Q1` (durum), `F` (nominal değerler), `I` (kimlik), `T` / `CT` (10 sn akü testi ve iptali, yalnızca siz düğmeye basınca), `Q` (uyarı sesini aç/kapat, yalnızca siz düğmeye basınca). **UPS'i kapatan ya da çıkışını kesen hiçbir komut kodda yoktur**; bunlar ayrıca bir izin listesiyle engellenmiştir.

## Tahminler hakkında

Megatec Q1 protokolü akü kapasitesini ve kalan süreyi bildirmez. AEGIS bunları hesaplar:

- **Güç (W):** yük yüzdesi × ayarlardaki nominal güç.
- **Kapasite (%):** kesintide tüketilen enerji ve yük altındaki akü gerilimi; şebeke dönünce ayarlardaki şarj süresine göre dolum.
- **Kalan süre:** 2 × 12 V 9 Ah aküler için tipik değerlerden kurulmuş bir model (yaklaşık 450 W'ta 7 dk, 900 W'ta 2,5 dk), akü kapasitesine göre ölçeklenir.

Bu değerler yol göstericidir; kesin ölçüm değildir.

## Kaynaktan derleme

[Go 1.24](https://go.dev/dl/) veya üstü gerekir.

```powershell
go mod tidy
$env:GOOS="windows"; $env:GOARCH="amd64"
go build -trimpath -ldflags "-s -w -H=windowsgui" -o AEGIS.exe .
```

Ya da hazır betik: `.\build.ps1`

### Donanımsız geliştirme

`sim/fake_ups.py`, gerçek bir Tunçmatik cihazının cevaplarını birebir taklit eden sahte bir UPS'tir (Linux/macOS'ta sanal seri port açar). Senaryoyu değiştirmek için aynı klasördeki `mode` dosyasına `line`, `outage`, `sag` ya da `swell` yazın.

```bash
python3 sim/fake_ups.py          # ekrana /dev/pts/N yazar
go run . --port /dev/pts/N --tray --dir /tmp/aegis-test
# panel: http://127.0.0.1:17777
```

## Yol haritası

- Gerçek kesintilerden öğrenen kalan süre kalibrasyonu
- Aylık otomatik akü testi ve yüke göre normalize edilmiş akü sağlığı skoru
- İsteğe bağlı bilgisayar hoparlöründen sesli uyarı
- İngilizce arayüz

## Hakkında

AEGIS, Dr. Serdar Cenk Güvenç'in kendi UPS'i için başlattığı bir proje olarak, yapay zekâ asistanı Claude (Anthropic) ile birlikte geliştirildi.

Tunçmatik, Voltronic, ViewPower ve UPSilon adları sahiplerine aittir; bu projenin söz konusu şirketlerle resmî bir bağı yoktur.

## Lisans

[MIT](LICENSE). Yazılım "olduğu gibi" sunulur; ayrıntılar için lisans metnine bakın.
