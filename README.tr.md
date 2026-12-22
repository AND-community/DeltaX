# and-plugin-DeltaX — DeltaX

[English](README.md) · **Türkçe**

[AND](https://github.com/AND-community/AND) için özel gruplar kur, kendi sürüm kontrol sistemiyle birlikte proje geliştir. Kod ve proje geçmişi yalnızca grubu oluşturan üyeler arasında, merkezi forum/sohbet ağının tamamen dışında, uçtan uca şifreli olarak dolaşır — grubun **kendi özel ağı**.

---

## Genel Bakış

`and-plugin-DeltaX`, üç katmandan oluşur:

1. **Gruplar** — kurucusu tarafından davet edilen üyelerden oluşan, rastgele üretilmiş bir AES-256 sırrını (`Sir`) paylaşan özel topluluklar.
2. **Projeler** — her grubun içinde, içerik-adresli (blob/ağaç/kayıt tabanlı) bir sürüm kontrol deposu (dal, kayıt/commit, günlük, fark/diff, üç yönlü birleştirme dahil).
3. **Senkronizasyon** — AND'ın DM (`/and/dm/1.0.0`) ve dosya aktarım (`/and/file/2.0.0`) protokolleri üzerinden, yalnızca nokta-noktaya (peer-to-peer), grup sırrıyla şifrelenmiş paketlerle. Hiçbir veri forum'a, GossipSub sohbet kanallarına ya da başka bir merkezi bileşene değmez.

Eklenti ayrıca açılışta `GET /api/v1/theme` ile AND'ın o an aktif teması (ör. Ayarlar'dan seçilmiş ya da bir tema eklentisinin uyguladığı tema) hangisiyse onu okur ve kendi renklerini buna göre ayarlar — böylece ana uygulama ile aynı renk şemasında açılır.

---

## Kurulum

DeltaX ayrı bir depodur; [AND](https://github.com/AND-community/AND) deposunun `Eklentiler/` klasörüne klonlanıp AND'ın kök dizininden derlenir:

```bash
git clone https://github.com/AND-community/DeltaX.git Eklentiler/DeltaX
go build -o Eklentiler/DeltaX/and-plugin-DeltaX ./Eklentiler/DeltaX

# Windows
go build -o Eklentiler/DeltaX/and-plugin-DeltaX.exe ./Eklentiler/DeltaX
```

AND, kendi binary'sinin yanındaki `Eklentiler/DeltaX/plugin.json` + yukarıdaki binary'yi otomatik keşfeder.

AND'ın Android ve iOS uygulamaları eklenti binary'si başlatamaz; DeltaX'i kendi süreçlerine katarak
derlerler: DeltaX yukarıdaki gibi klonlanmışsa AND'ın mobil derlemesi `deltax` derleme etiketini ekler
(`gomobile bind -tags deltax ./mobile`). Bkz. Telefonda.

---

## Kullanım

Ana menüden **DeltaX**'ı seç.

### Görünüm

DeltaX, AND'ın kendisiyle aynı görsel dili kullanır: tam ekran çerçeve, her ekranın üstünde
nerede olduğunu gösteren bir yol (`DeltaX › Grup › Proje › Günlük`), sağda etkin dal (`⎇ ana`,
kaydedilmemiş değişiklik varsa `●`) ya da çevrimiçi üye sayısı, seçim çubuklu listeler ve altta
o ekranın kısayolları. Uzun listeler ekrana sığacak kadar gösterilir ("↑ 3 daha"). Renkler AND'da
seçili temadan gelir.

### Ana menü

| Tuş | İşlev |
|-----|-------|
| `↑/↓`, `j/k` | Gez |
| `enter` | Seç |
| `q`/`esc` | Çık |

Seçenekler: **Gruplarım**, **Yeni Grup Oluştur**, **Davetler**, **Keşfet** (herkese açık depolar, bkz. Açık depolar ve Keşfet), **Kimlik Bilgileri**, **Şifreli ayna** (başka grupların şifreli paketlerini saklama, bkz. Şifreli ayna), **Çıkış**.
Geniş bir terminalde sağda bir özet durur: grup sayısı, çevrimiçi grup arkadaşların, bekleyen
davetler ve bütün projelerden **son kayıtlar**.

### Kısayol yardımı, ilerleme göstergesi ve onay pencereleri

- **`?` — kısayollar**: liste/menü ekranlarının çoğunda (metin girişi olan ekranlar hariç) `?`'ye basınca o ekranın tüm kısayolları büyük, okunaklı bir kutuda açılır; herhangi bir tuşla kapanır.
- **Gerçek ilerleme göstergesi**: Kaydet/Gönder/Çek/Birleştir/Dışa Aktar gibi arka planda süren işlemler artık statik bir metin yerine dönen bir spinner ile gösterilir — işlemin donmadığını görebilirsin.
- **Onay pencereleri**: Gruptan çıkma/grubu kapatma gibi, **dal değiştirme** ve **birleştirme** de `y`/`n` ile onay isteyen aynı pencereyi kullanır. İkisi de yalnızca **izlenen** dosyaları değiştirir; izlenmeyen ve yok sayılan dosyalara (`.git`, derleme çıktıları…) dokunmaz. Kaydedilmemiş bir değişikliği kaybettirecek geçiş — git'teki gibi — yapılmaz ve hangi dosyaların engel olduğu yazılır. (İstisna: Dosyalar ekranındaki tekil dosya silme hâlâ hızlı "d'ye iki kez bas" deseninde — düşük riskli, sık kullanılan bir işlem için modal pencere gereksiz yavaşlık olurdu.)
- **Gruplarım'da arama**: `/` ile grup adına/kurucu adına göre canlı filtrele (Günlük ekranındaki arama ile aynı desen), `esc` ile aramadan çık.

### Grup akışı

1. **Yeni Grup Oluştur** — grup adını gir; rastgele bir grup anahtarı üretilir.
2. Grup panelinde `i` ile bir üyeyi Peer ID'siyle davet et (kurucu ya da bir yönetici davet edebilir). Ekranda o an bağlı, grupta olmayan **AND düğümleri** önerilir; `↑/↓` ile seçince Peer ID kutuya yazılır. Kişi çevrimdışıysa AND daveti giden kutusunda bekletir ve bağlandığında iletir (7 güne kadar).
3. Davet edilen kişi **Davetler** ekranında `a` ile kabul eder (ya da `r` ile reddeder) — yanıt otomatik olarak davet edene bildirilir ve güncel üye listesi gruptaki herkese yeniden yayınlanır, böylece herkesin listesi yakınsar. Davet eden o sırada DeltaX'i kapatmış olsa da yanıt kaybolmaz: bir sonraki açılışta işlenir.
4. Grup panelinde `n` ile yeni bir proje oluştur. Var olan bir kod klasörünü projeye almak için klasörün tam yolunu da yaz (`tab` ile ikinci alana geç); boş bırakırsan proje DeltaX'in kendi klasöründe çalışır.

### Yönetici ata (yedek kurucu)

Kurucu, grup panelinde `y` ile bir üyeyi **yönetici** yapabilir (ya da yöneticilikten çıkarabilir). Yöneticiler kurucuyla aynı şekilde üye davet edebilir ve grubu kapatabilir — kurucunun cihazı/erişimi kaybolursa grup yönetimsiz kalmasın diye. Yalnızca gerçek kurucu yönetici atayabilir/kaldırabilir; bu yetkiyi bir yönetici devredemez.

### Gruptan çıkma / grubu kapatma

Grup panelinde `x` tuşuna bas, ardından `y` ile onayla:

- **Sıradan bir üyeysen** → *Gruptan Çık*: kurucuya ve tüm yöneticilere bildirilir (biri ulaşılabilirse seni listeden çıkarıp güncel listeyi yeniden yayınlar); grubun yerel kaydın senin tarafında silinir.
- **Kurucu ya da bir yöneticiysen** → *Grubu Kapat*: tüm üyelere grup dağıtıldı bildirimi gönderilir, alıcı tarafta grup otomatik olarak kendi listelerinden kalkar; grubun yerel kaydı herkeste silinir.

Her iki durumda da **proje dosyaların diskte kalır** — hiçbir yerel çalışma silinmez, yalnızca grubun/roster'ın kendisi kaldırılır. `n` ile vazgeçebilirsin.

### Kendiliğinden eşitleme (2.17.0)

Üyeler birbirine bağlandığında projeleri kendiliğinden eşitlenir; Gönder ya da Çek demek gerekmez:

- **Projeler görünür.** Çevrimiçi üyeler gruptaki projelerini birbirine duyurur; sende olmayan proje grup panelinde belirir ve kayıtları çekilir.
- **Yeni kayıtlar gelir.** Bir üye kayıt aldığında çevrimiçi üyelere duyurulur (arayüzde hemen; birleştirme, geri alma ve düzeltmelerde birkaç saniyede; komut satırında en geç bir dakikada) ve onların DeltaX'i kaydı çeker. Dalın gerideyse ve etkilenen dosyalarda kaydedilmemiş değişiklik yoksa ileri sarılır; aksi halde, ya da grubun imza kuralı veya dal koruması izin vermiyorsa, uç **Uzak Dallar**'da bekler.
- **İçerik bir kez iner.** Aynı kaydı birkaç üye duyurursa paket yalnızca birinden istenir; bir dakika içinde yanıt gelmezse sıradaki üyeden. Aynı anda en çok dört proje beklenir, ötekiler sırayla gelir. Çevrimdışı bir üyenin duyurduğu kayıt, o bağlanınca istenir.
- **Hemen eşitlemek** için grup görünümündeki **Eşitle** düğmesi çevrimiçi üyelerden listeleri yeniden ister.

### Şifreli ayna

Gönderim iki tarafın da çevrimiçi olmasını ister: sen gönderirken çevrimdışı olan üye değişikliği
ancak ikiniz yeniden aynı anda açıkken alır. **Şifreli ayna** bu boşluğu doldurur. Sürekli açık
duran bir DeltaX'tir (kendi sunucun, bir arkadaşının bilgisayarı): grubun şifreli paketlerini saklar
ve sonradan açılan üyelere iletir. Grup anahtarını hiç almaz; sakladığı hiçbir şeyi okuyamaz.

- **Ayna ekleme (kurucu ya da yönetici):** grup panelinde `a` (**Şifreli aynalar**), ardından `n` ile sürekli açık duran düğümün Peer ID'sini yaz; o an bağlı AND düğümleri önerilir. Masaüstünde: grup görünümünün Şifreli aynalar bölümünde **Ayna ekle**. Düğümün sahibi isteği Ana menü › **Şifreli ayna**'da (masaüstünde giriş görünümünde) görür, `y` ile kabul eder ya da `n` ile reddeder. Kabul edilince ayna gruba eklenir ve üye listesiyle üyelere ulaşır. Bir üye ayna olamaz (üyeler zaten her şeyi bilir); sen de olamazsın.
- **Değişiklikleri bırakma:** herkese gönderim (Gönder ekranında `a`, masaüstünde **Çevrimiçi herkese gönder**) değişikliği grubun aynalarına da bırakır; hiçbir üye çevrimiçi değilken de. Ayna o an erişilemiyorsa değişiklik o bağlanınca bırakılır. Yeni sorun, istek ve sürüm olayları aynalara kendiliğinden bırakılır.
- **Değişiklikleri alma:** 5 dakikada bir, AND'ın arka plan zamanlayıcısı DeltaX'i her uyandırdığında ve istenince `e` (**Eşitle**) ile her üye aynadan henüz görmediği paketleri ister. Gelen dal ucu, bir üyenin gönderimi gibi **Uzak Dallar** ekranında görünür; sorunlar, istekler ve sürümler her zamanki gibi gelir.
- **Durum ve yer:** Şifreli aynalar ekranı her aynanın durumunu (eşitlendi, çevrimdışı, dolu, grubu barındırmıyor), kullandığı yeri ve ona bırakılmayı bekleyen gönderimleri gösterir. Bir ayna grup başına en çok 2 GB saklar. `r` (**Sıfırla**) aynadan grup için sakladığı her şeyi silmesini ister, üyeler bildiklerini kendiliğinden yeniden bırakır; `x` (**Kaldır**) aynayı gruptan çıkarır ve grubun paketlerini silmesini ister.
- **Ayna olmak:** Ana menü › **Şifreli ayna** gelen istekleri ve bu düğümün barındırdığı grupları, kullandıkları yerle listeler; `x` bir grubu barındırmayı bırakır, sakladıklarını siler ve grubun yetkililerine bildirir. DeltaX, masaüstündeki AND onu penceresi kapalıyken de çalışır tutsun ve 5 dakikada bir uyandırsın diye AND'ın `background` iznini ister.

Aynanın görebildikleri: grubun kimliği ve adı, üyelerin Peer ID'leri ve adları, her paketin boyutu,
zamanı ve yükleyeni. Proje adları, dallar, kayıtlar, dosyalar, sorunlar ve geri kalan her şey şifreli
paketlerin içinde kalır.

### Proje paneli

Panelin üstünde projenin durumu görünür: etkin dal, son kayıt (mesajı, yazarı, ne zaman), çalışma
klasöründeki değişiklikler (`~2 değişen  +1 yeni`), çevrimiçi üyeler ve birleştirilmemiş kayıt
taşıyan uzak uçlar. Her işlemin bir kısayolu vardır; listede seçmeden doğrudan çalışır.

| Tuş | İşlem | Açıklama |
|-----|-------|----------|
| `d` | Değişiklikler | Kaydedilmemiş dosyalar; `enter` farkı gösterir, `g` değişikliği geri alır (dosya son kayıttaki hâline döner, yeni dosya silinir; onay ister), `boşluk` dosyayı kayda hazırlar ya da hazırlıktan çıkarır, `c` kaydeder, `s` değişiklikleri saklar, `p` en son saklananı geri getirir; birleştirme sürerken `z` çakışan dosyayı çakışma çözücüde açar |
| `c` | Kaydet (Commit) | Anlık görüntüyü al, mesaj yazıp yeni bir kayıt oluştur; ekranda neyin kaydedileceği görünür |
| `l` | Günlük | Etkin daldaki kayıtlar; `/` ile mesaj/yazar/hash'e göre ara, `d` başka bir dalın günlüğünü, `v` dal grafiğini gösterir, `enter` ile **kaydın ayrıntısı** (`g` o kayıttaki dosyalara gözatar, `u` başka daldaki bir kaydı etkin dala uygular — cherry-pick) |
| `g` | Kod | Bir dalın, etiketin ya da kaydın kayıtlı dosyalarını gez (bkz. Kod gezgini) |
| `b` | Dallar | Dalları son kayıtlarıyla listeler; `enter` dala geç, `n` yeni dal, `d` dalı sil (etkin dal silinemez; kayıtlar geçmişte kalır), `p` dalın korumasını ayarla (bkz. Dal koruması) |
| `p` | Gönder (Push) | Yeni kayıtları bir üyeye ya da (`a`) çevrimiçi herkese şifreli paket olarak gönder; her üyenin bildiği son kayıt görünür |
| `m` | Uzak Dallar (Birleştir) | Üyelerden gelen uçlar, her birinde **kaç yeni kayıt** olduğu ya da "güncel" olduğu; `enter` üç yönlü birleştirir; bir klonda `g` kaynaktan günceller |
| `u` | Üyeden Çek İste (Pull) | Bir üyeden ya da (`a`) çevrimiçi herkesten değişikliklerini göndermesini iste |
| `s` | Sorunlar | Projenin hata ve istek kayıtları: `n` yenisini açar, `enter` yorumlarıyla gösterir, `y` yorum yazar, `x` kapatır ya da yeniden açar (bkz. Sorunlar) |
| `i` | Birleştirme İstekleri | Bir dalı incelet ve birleştir: `n` istek açar, `enter` kayıtlarını, değişen dosyalarını ve yorumlarını gösterir, `f` bütün farkı, `o` onaylar, `b` etkin dala birleştirir, `x` kapatır ya da yeniden açar (bkz. Birleştirme istekleri) |
| `v` | Sürümler | Bir etikete notlu sürüm yayınla; `enter` notlarını ve önceki sürümden bu yana kayıtları gösterir, `a` kaynak kodunu .zip olarak yazar, `g` gözatar, `e` düzenler, `x` siler (bkz. Sürümler) |
| `a` | Etkinlik | Katkıda bulunanlar, son 12 haftanın haftalık kayıtları ve son kayıt, sorun, istek ve sürümlerden oluşan akış (bkz. Etkinlik) |
| `f` | Dosyalar (Düzenle) | AND'dan çıkmadan dosya oluştur/düzenle/sil (gömülü metin düzenleyici) |
| `o` | Çalışma Klasörünü Aç | Projenin dosyalarının bulunduğu klasörü sistem dosya yöneticisinde aç |
| `w` | Çalışma Klasörünü Değiştir | Projeyi kendi seçtiğin bir klasöre bağla (bkz. Çalışma klasörü) |
| `e` | Dışa Aktar (.zip) | Projenin tüm geçmişini (nesneler + çalışma klasörü) tek bir .zip'e paketle |
| `y` | Görünürlük (Açık depo) | Projeyi herkese açık katalogda yayınla, açıklamasını ve konularını güncelle ya da gizle; bir klonda `ctrl+r` aynalığı açar ya da kapatır (bkz. Açık depolar ve Keşfet) |

**Kaydın ayrıntısı** (Günlük'te `enter`): kaydın tam kimliği, yazarı, tarihi, önceki kayıtları
(birleştirme kaydıysa ikisi), mesajı ve değiştirdiği dosyalar. Bir dosyada `enter` o kayıtta neyin
değiştiğini gösterir; `b` bu kayıttan yeni bir dal açar (eski bir sürüme dönüp oradan ilerlemek için);
`r` (masaüstünde **Tersine çevir**) kaydın değişikliğini geri alan yeni bir kayıt oluşturur (git revert —
geçmiş değişmez, onay ister); `t` (**Etiketle**) kayda bir etiket (ör. `v1.0`) koyar. Etiketler Günlük'te kaydın yanında görünür ve gönderimle grup üyelerine de gider; alan taraf, aynı adı yerelde taşımıyorsa etiketi alır.

**Farklar** uzun dosyalarda yalnızca değişen yerleri ve çevresindeki üç satırı gösterir; aradaki
değişmeyen bölümler "⋯ 42 satır aynı" olarak katlanır. Üstte eklenen ve silinen satır sayısı yazar.

### Zengin proje sayfası (masaüstü)

AND masaüstünde (arayüz protokolü 4 ve sonrası) proje, kod barındırma sitelerindeki gibi düzenlenmiş
zengin bir sayfa olarak açılır: grup ve proje adı, kopyalama düğmesiyle projenin `and://` adresi ve
**Kod**, **Değişiklikler**, **Geçmiş**, **Sorunlar**, **Çekme İstekleri**, **Sürümler**, **Etkinlik**
ve **Ayarlar** sekmeleri (sekmelerde değişiklik, açık sorun ve istek, sürüm sayısı görünür).

- **Kod**: dal ya da etiket seç, klasörlerde gez; her girdiyi son değiştiren kaydı ve klasörün
  Markdown olarak çizilmiş README'sini gör. Dosya satır numaraları ve sözdizimi renklendirmesiyle açılır
  (Go, JavaScript/TypeScript, Python, Rust, C/C++, C#, Java, Kotlin, Swift, PHP, Ruby, Lua, Dart,
  kabuk, PowerShell, SQL, HTML, CSS, JSON, YAML, TOML, Markdown ve daha fazlası).
- **Geçmiş**: bütün dalların ve etiketlerin grafiği (en yeni 400 kayıt; imzalı kayıtlar işaretli) ve
  bir kaydın mesajı, imzası, önceki kayıtları ve değiştirdiği dosyalar. Dosya farkı yan yana ya da
  birleşik gösterilir; uzun değişmeyen bölümler katlanır.
- **Değişiklikler**: kaydedilmemiş dosyalar (yeni, değişen, silinen ve birleştirme sırasındaki
  çakışmalar) ve yanında seçili dosyanın son kayda göre farkı. Dosyayı hazırla ya da hazırlıktan çıkar,
  geri al, çakışan dosyada uzaktakini al ya da çakışmalarını bölge bölge çöz, mesajı yazıp kaydet,
  değişiklikleri sakla ya da saklananı geri getir.
- **Sorunlar** ve **Çekme İstekleri**: arama ve süzgeçli (etiket, bana atananlar, benim açtıklarım)
  açık ve kapalı listeler. Sorun ya da istek; yorumları ve olaylarıyla imzalarını gösteren zaman
  çizelgesi, yorum kutusu, kapatma ve yeniden açma, yan panelde etiketler ve atananlarla açılır. Çekme
  isteğinde ayrıca **Kayıtlar** ve **Değişen dosyalar** vardır: hedef dala göre fark (satır numarasına
  tıklayınca satır yorumu yazılır; isteğin önceki bir hâline yazılan yorumlar ayrı listelenir) ve
  birleştirme kutusu (onayla, hedef dala geç, birleştir).
- **Sürümler**: Markdown notlu sürüm kartları; etiket, kayıt, kaynak kodu .zip, sürümün dosyalarında
  gezinme, düzenleme ve silme. Sürümün kendi sayfası önceki sürümden bu yana kayıtları listeler.
- **Etkinlik**: son bir yılın günlük kayıt ısı haritası, katkıda bulunanlar ve son etkinlik.
- **Ayarlar**: projenin adresi ve git ile nasıl klonlanacağı (bkz. Git köprüsü).

Yeni sorun, çekme isteği ya da sürüm açmak ve dal değiştirme gibi onaylar sayfanın üstünde AND'ın
diyaloglarıyla yapılır.

Araç çubuğundaki **Klasik görünüm** düğmesi projeyi AND'ın bileşenlerine geçirir (**Zengin görünüm**
geri döner); menüler, diyaloglar ve öbür ekranlar hep AND'ın bileşenleriyle kalır. Sayfa AND'ın
korumalı alanında çalışır: ağa erişemez, projeyi yalnızca DeltaX üzerinden okur. Dosyaları eklentiye
gömülüdür ve DeltaX açılırken eklentinin yanına, `assets/ui` klasörüne yazılır (oradaki, DeltaX'in
yazmadığı bir klasöre — ör. bir geliştirme kopyası — dokunulmaz); telefonda AND'ın veri klasöründeki
`DeltaX/arayuz/assets/ui`'ye yazılır.

### Telefonda (Android, iOS)

AND'ın mobil uygulaması DeltaX'i öbür resmi eklentileri gibi kendi sürecinde çalıştırır; Ayarlar ›
Eklentiler › Resmi eklentiler'den kurulur. Gruplar, projeler, zengin proje sayfası, sorunlar,
birleştirme istekleri (inceleme, yorum, onay, birleştirme), sürümler, kod gezgini, gönderme ve çekme
masaüstündeki gibidir; kayıtlar aynı kimlikle imzalanır. Farklar:

- **Kendi klasörün yok.** Projeler AND'ın veri klasöründe, DeltaX'in kendi klasöründe durur;
  projenin klasörünü açma, değiştirme, dışa aktarma ve bir sürümün kaynak kodu `.zip`'ini yazma
  sunulmaz.
- **Kontroller telefonda çalışmaz.** Telefonda derleyici yoktur ve projenin komutlarının orada
  çalışması gerekmez: istek, onları masaüstünde çalıştıran üyelerin imzalı sonuçlarını gösterir.
- **Kendi çevirileri.** DeltaX'in metinleri kendi sözlüğünden çevrilir; ortak süreçte AND'ın ve öbür
  eklentilerin metinlerini değiştirmez (DeltaX'te "Gönder" "Push" olur, sohbette "Send" kalır).

DeltaX açılırken AND kimliği henüz alınamıyorsa kimliksiz açılmaz: nedenini ve **Yeniden dene**
düğmesini gösterir; kimlik gelince zengin sayfa da açılır.

Zengin sayfa telefona uyar: dar ekranda üst kısım küçülür (proje adresi bir kopyalama düğmesidir,
tamamı Ayarlar'dadır), farklar hep birleşik gösterilir, kod satırları kaydırılır, dosya listesinde
kayıt mesajı sütunu yerine yalnızca adlar görünür, düğmeler ve satırlar parmakla basılacak
büyüklüktedir. Yazı alanları 16 px olduğundan iOS yazmaya başlayınca sayfayı yakınlaştırmaz.

### Kendi cihazların (2.16.0)

Aynı AND hesabı birden çok cihazda açıksa (örneğin bir bilgisayar ve bir telefon; AND'ın **Ayarlar ›
Hesap › Cihaz ekle**'siyle eklenir), DeltaX onlar aynı ağdayken kendiliğinden eşitler: gruplar
(anahtarlarıyla), gruptan çıkma, projeler bütün dalları, etiketleri, sorunları, istekleri ve
sürümleriyle, üyelerden gelen uçlar. Bir üyenin gönderdiği paket cihazlarından yalnızca birine
ulaşır; öbürleri onu oradan alır. Eklenti API 6'yı sunan bir AND gerekir; eski bir AND'da özellik
görünmez.

- **Dallar uzak izleme gibi işler.** Dalın öbür cihazdakinin gerisindeyse ileri sarılır (etkin dal
  çalışma klasörüyle birlikte); ikisinde de yeni kayıt varsa öbür cihazın ucu Uzak Dallar'da
  "<cihaz> (cihazın)/<dal>" olarak görünür ve bir üyeninki gibi birleştirirsin. Kaydedilmemiş
  değişikliklerin üzerine yazacak ya da grubun imza kuralının veya dal korumasının izin vermediği
  ileri sarma yapılmaz: uç Uzak Dallar'da bekler.
- **Yeni ve silinen dallar.** Bir cihazda açılan dal öbürlerinde de açılır; bir cihazda silinen dal,
  öbüründe o günden beri ilerlemediyse orada da silinir; sildiğin dal geri gelmez.
- **Gruplar.** Bir grubun en son değişen kaydı kazanır; bir cihazda gruptan çıkmak ya da grubu
  kapatmak, öbür cihazda sonradan yeniden katılmadıysan grubu oradan da kaldırır.
- **Görmek.** Giriş ekranındaki **Cihazlarım** kartı cihazlarını, çevrimiçi olup olmadıklarını ve
  onlarla son eşitlemeyi gösterir; **Şimdi eşitle** düğmesi vardır. Terminalde ana menünün özetinde
  Cihazlar satırı görünür, **e** hemen eşitler.

### İmzalı kayıtlar

Her kayıt, yazarının AND kimliğiyle imzalanır: kayıt, yazarın Peer ID'sini ve kaydın içeriğinin imzasını taşır. İmzayı AND atar (`sign` izni); AND veriyi bir alan ayırıcıyla sardığı için bu imza AND'ın kendi mesajlarının (forum, sohbet, moderasyon) yerine geçemez. Doğrulamak için anahtar dağıtmak gerekmez: Peer ID, yazarın açık anahtarını içerir. Günlük'te ve kaydın ayrıntısında imza durumu görünür:

- **✓ ayşe imzaladı** — kayıt o eşten çıktı ve değiştirilmedi; ad grubun üye listesinden gelir (üye değilse "grup üyesi değil" yazar).
- **imzasız** — eski bir kayıt ya da imzalanamamış bir kayıt (eski AND, izin verilmemiş, komut satırında AND kapalı).
- **✗ geçersiz imza** — kayıt değiştirilmiş ya da sahte; masaüstünde geçmişte ✗ rozetiyle işaretlenir.

İmzasız kayıtlar reddedilmez (eski DeltaX'ler imzalamaz); yalnızca öyle gösterilir — grupta **imza kuralı**
açık değilse. Kurucu ya da bir yönetici kuralı grup panelinde `s` ile (masaüstünde düğmeyle) açar; kural üye
listesiyle birlikte yayılır. Kural açıkken imzalanamayan kayıt oluşturulmaz (saklananlar muaf, hiç
paylaşılmazlar), gelen kayıtlardan biri imzasızsa ya da grup dışından biri imzalamışsa bir üyenin ucunu ya
da bir isteği birleştirmek reddedilir, imzasız sorun, yorum ve sürüm olayları ne yazılır ne gösterilir.

### Sorunlar

Her projenin GitHub'dakine benzer bir sorun listesi vardır: grup üyelerinin açıp tartıştığı ve
kapattığı hata ve istek kayıtları. Proje panelinde `s`'ye bas (masaüstünde **Sorunlar** sekmesi) ya da
`deltax sorun` komutunu kullan. Bir sorunun başlığı, isteğe bağlı bir açıklaması ve yorumlarla durum
değişikliklerinden oluşan bir zaman çizelgesi vardır; listede önce açık olanlar görünür.

- Sorun açmak ve yorum yazmak her üyeye açıktır. **Kapatma ve yeniden açma** sorunu açanın, grubun
  kurucusunun ve yöneticilerinindir.
- Sorunlar, yorumlar ve durum değişiklikleri, yazarının AND kimliğiyle imzalanan, değiştirilemez,
  içerik adresli olaylardır (bkz. İmzalı kayıtlar); zaman çizelgesi her girdinin imzasını gösterir. Bir
  durum değişikliği yalnızca onu yapmaya yetkili birinin geçerli imzasını taşıyorsa sayılır: kimse sahte
  bir mesajla başkasının sorununu kapatamaz — DeltaX de imzalayamadığı bir durum değişikliğini yazmaz.
- Olaylar kayıtlarla aynı şifreli paketlerle gider. DeltaX'te yazdığın şey çevrimiçi üyelere hemen
  gider; diğerleri onu bir sonraki gönderim ya da çekişte alır (her gönderim, o üyenin henüz almadığı
  olayları da taşır). Komut satırında yazılan sorunlar DeltaX'ten yapılan bir sonraki gönderimle gider.
  Eski DeltaX'ler olayları saklar ama göstermez.
- Bir sorunun durumu olaylarının zaman sırasıyla hesaplanır: olayları farklı sırayla alan üyeler aynı
  sonucu görür.
- **Kayıtla kapatma:** mesajında `düzeltir #a1b2c3` (ya da `kapatır`, `çözer`, `fixes`, `closes`,
  `resolves`; ardından birden çok numara gelebilir: `düzeltir #a1b2, #c3d4`) geçen bir kayıt varsayılan dala
  (`ana`) girince sorun bir sonraki kayıt ya da birleştirmeden sonra kapanır; zaman çizelgesi kaydı
  gösterir. Bunu her grup üyesi yapabilir: her üye kaydın gerçekten o sorunu andığını kendi deposunda
  denetler. Bir istek, birleşince kapatacağı sorunları da gösterir.
- **Etiketler ve atananlar:** sorun ve isteklere etiket (`hata`, `arayüz`…) konabilir ve grup üyelerine
  atanabilir — terminalde `e` (etiketler) ve `a` (kendini ata/çıkar), masaüstünde kartın altındaki form, komut
  satırında `deltax sorun etiket <no> hata, arayüz` ve `deltax sorun ata <no> ben, ayşe` (boş değer kaldırır).
  Bunları imzalı her grup üyesi değiştirebilir; listeler bunları gösterir, etikete ve "bana atananlar"a göre
  süzülebilir (terminalde `e`/`b`, komut satırında `--etiket`/`--bana`).
- **Bildirimler:** bir üyenin sorunu, isteği, yorumu, onayı ya da sürümü gelince DeltaX kimin ne yaptığını
  söyler (masaüstünde AND'ın köşe bildirimi olarak da). Görmediğin etkinliği olan sorun, istek ve sürümler
  **yeni** işareti alır; Sorunlar, İstekler ve Sürümler sekmeleri bunları sayar, grup panelindeki proje
  listesi "N yeni" gösterir. Açtığında görülmüş sayılır; kendi etkinliğin hiçbir zaman yeni sayılmaz.
  Neyi gördüğün proje başına `GORULEN.json`'da tutulur.

### Birleştirme istekleri

Bir dalın işini asıl dala girmeden önce incelettirmek için birleştirme isteği aç: proje panelinde `i`'ye
bas (masaüstünde **İstekler** sekmesi) ya da o dalda `deltax istek ac "başlık"` komutunu çalıştır. İstek
bir kaynak ve bir hedef dal belirtir (varsayılan: etkin dal → `ana`) ve kaynak dalın ucunu taşır.

- İstek ve kaynak dalın kayıtları grup üyelerine gider (çevrimiçi olanlara hemen). İnceleyenler hedef
  dalda olmayan kayıtları, değişen dosyaları ve her dosyanın farkını görür (terminalde `f` bütün farkı
  gösterir, `deltax istek fark` git biçiminde yazar); yorum yazabilir ve **onaylayabilir** (kimse kendi
  isteğini onaylayamaz; imzasız bir istek, açanı doğrulanamadığı için onaylanamaz).
- **Satıra yorum:** inceleyenler değişen bir dosyanın satırına yorum yazabilir — terminalde `l`, masaüstünde
  dosya farkının altındaki form, `deltax istek yorum <no> --dosya <yol> --satir <n> -m <metin>`. Satır, isteğin o
  anki ucundaki dosyaya göredir; zaman çizelgesi satırı alıntılar, yorumlar o dosyanın farkının altında da
  görünür (`deltax istek fark` dahil).
- **Birleştirme** hedef dalda yapılır: o dala geç, `b`'ye bas (masaüstünde ve zengin sayfada **Birleştir**,
  komut satırında `deltax istek birlestir`) ve GitHub'daki birleştirme düğmesi gibi isteğin nasıl gireceğini
  seç. DeltaX son seçimi açık kaldıkça hatırlar.
  - **Birleştirme kaydı oluştur** (varsayılan): isteğin bütün kayıtları hedefe, hedef ileri sarılabilse de
    bir birleştirme kaydıyla girer. Kaydın ilk ebeveyni hedefin birleşmeden önceki hâlidir; böylece
    birleşmiş isteğin kayıtları ve değişen dosyaları her üyede görünmeye devam eder. Çakışma varsa
    Değişiklikler'de çözüp kaydedince istek birleşmiş olur.
  - **Sıkıştırarak birleştir** (`--sikistir`): isteğin değişiklikleri hedefe tek bir kayıt olarak girer;
    isteğin kendi kayıtları hedefin geçmişine girmez. Kaydın mesajı isteğin başlığı ve numarasıyla altında
    kayıtlarının mesajlarıdır; bu yüzden herhangi birindeki "düzeltir #a1b2" o sorunu yine kapatır. Kaydı,
    birleştirenin olayı gelmeden çeken üye de isteği birleşmiş görür: kayıt numarasından ve içeriğinden
    tanınır.
  - **İleri sar** (`--ileri`): hedef dal isteğin ucuna taşınır, yeni kayıt oluşmaz; yalnızca hedefte
    kaynağın içermediği kayıt yoksa olur. Birleşmiş isteğin kayıtlarını ve dosyalarını sonradan yalnızca
    ileri sarmayı yapan bilgisayar gösterebilir; başka yerlerde istek, dosya değiştirmiyor demek yerine
    değişikliklerinin gösterilemediğini söyler.

  Hedefle çakışan bir istek yalnızca birleştirme kaydıyla birleşir; sıkıştırmak için hedef dalı kaynak dala
  birleştir, çakışmaları orada çöz ve isteği güncelle. İsteğin kayıtları hedef dala başka bir yoldan (ör.
  sıradan bir birleştirmeyle) girerse istek yine birleşmiş sayılır.
- İsteği açan kaynak dala yeni kayıtlar ekleyince istek yeni uca taşınır ve önceki onaylar düşer: yeni
  kayıtları kapsamazlar.
- Sorunlarda olduğu gibi her adım imzalı bir olaydır: onay ve birleştirme yalnızca bir grup üyesinin,
  güncelleme yalnızca isteği açanın geçerli imzasıyla sayılır.

### Kontroller

DeltaX Kontrolleri, DeltaX'in kendi CI'ıdır: proje testlerini ve denetimlerini `.deltax/checks.json`
dosyasında tanımlar, her üye bunları kendi bilgisayarında bir birleştirme isteğinin ucunda çalıştırır ve
sonuç, GitHub'daki ✓/✗ durumu gibi isteğe imzalı bir olay olarak eklenir.

```json
{
  "version": 1,
  "checks": [
    { "name": "test", "run": "go test ./...", "timeout": "15m" },
    { "name": "lint", "run": ["go", "vet", "./..."], "dir": "tools" }
  ]
}
```

- `run`, sistem kabuğuyla (`sh -c`, Windows'ta `cmd /c`) çalışan bir komut satırı ya da doğrudan
  çalışan bir programla argümanlarının listesidir. `timeout` `1s` ile `2h` arasındadır (varsayılan 10
  dakika), `dir` depo içinde bir klasördür. En çok 20 kontrol olabilir; bilinmeyen alanlar yok sayılır,
  yani daha yeni bir checks.json bu sürümde de açılır (`version` 1'den büyükse reddedilir).
- Bir istekte `c`'ye bas (masaüstünde isteğin kartında **Kontrolleri çalıştır**, komut satırında
  `deltax istek kontrol <no>`). İsteğin ucu geçici bir klasöre yazılır — çalışma klasörüne dokunulmaz —
  ve kontroller orada sırayla çalışır; yeniden `c` (**Kontrolleri durdur**, Ctrl+C) onları başlattıkları
  bütün süreçlerle birlikte durdurur ve hiçbir şey yayınlanmaz.
- **Onayın olmadan hiçbir şey çalışmaz.** Bir checks.json bilgisayarında ilk kez ancak komutları
  gösterilip onaylandıktan sonra çalışır (terminalde `y`, masaüstünde onay penceresi, komut satırında
  `--guven`/`--trust`). Onay tam olarak o içeriği kapsar: istek checks.json'unu değiştirince yeniden
  sorulur; isteği başkası açtıysa pencere uyarır, çünkü çalışacak kod onundur.
- Komutlar senin adınla ama AND'ın eklenti anahtarı olmadan çalışır (`AND_*` değişkenleri kaldırılır);
  `CI=true` ve `DELTAX_KONTROL=1` tanımlanır. Çıktı bilgisayarında kalır: istek, kalan bir kontrolün
  son satırlarını **Bu bilgisayardaki son çalıştırma** altında gösterir; yayınlanan olay ise yalnızca
  her kontrolün adını, sonucunu ve süresini, kaydı ve işletim sistemini taşır.
- İsteğin rozeti — "✓ Kontroller geçti (2)" ya da "✗ Kontroller kaldı: lint", kimin ne zaman
  çalıştırdığıyla — yalnızca isteğin güncel ucundaki sonuçları ve her üyenin orada son çalıştırmasını
  sayar; birinin son çalıştırması kaldıysa kaldı yazar. İstek listeleri (terminal, masaüstü ve zengin
  sayfa) aynı ✓/✗ işaretini gösterir. İsteğe yeni bir kayıt gelince kontrollerin yeniden çalışması gerekir.
- Kontroller isteğin kendi checks.json'uyla çalışır, yani isteği açan onları zayıflatabilir. Bir istek
  `.deltax/checks.json`'u değiştiriyorsa sayfası inceleyenleri rozete güvenmeden önce o farka bakmaları
  için uyarır.
- Korumalı bir dal, isteğin birleşmesi için kontrollerin geçmesini isteyebilir (bkz. Dal koruması).
- `deltax kontrol` kontrolleri çalışma klasöründe, hiçbir şey yayınlamadan çalıştırır ve biri kalırsa
  sıfırdan farklı kodla çıkar; böylece betiklere ve git kancalarına uyar.

### Dal koruması

Grubun kurucusu ya da bir yönetici, GitHub'daki dal koruma kuralları gibi bir projenin dalını koruyabilir:
Dallar'da `p` (masaüstünde Dallar sekmesindeki **Koruma** düğmesi ya da zengin sayfanın Ayarlar sekmesindeki
**Dal koruması**). Korunan dal silinemez ve geçmişi yeniden yazılamaz (son kaydı düzeltilemez, şimdiki ucunu
içermeyen bir kayda taşınamaz). Kural ayrıca şunları isteyebilir:

- **Değişiklikler yalnızca birleştirme isteğiyle girer:** kimse dala doğrudan kayıt yapamaz (kaydetme, başka
  daldaki bir kaydı uygulama, sıradan bir dalı birleştirme); bir kayıt dala ancak o dalı hedefleyen ve
  kapatılmamış bir isteğin parçası olarak girer. Çakışan bir birleştirme dalda çözülemez: hedef dalı kaynak
  dala birleştir, çakışmaları orada çöz ve isteği güncelle.
- **Gereken onay (0–10):** istek ancak bu kadar grup üyesi onayladıktan sonra birleşir; istek "Gereken
  onaylar: 1/2" diye gösterir. Onay istemek birleştirme isteğini de zorunlu kılar.
- **Kontroller geçmeli** (terminal ekranında `c`): istek ancak son kaydındaki kontrol rozeti geçti derse
  birleşir — en az bir üye kontrolleri orada çalıştırmış ve kimsenin son çalıştırması kalmamış olmalıdır (bkz.
  Kontroller). Kontrol istemek birleştirme isteğini de zorunlu kılar.
- **Yalnızca grup üyelerinin imzaladığı kayıtlar:** dala giren her kayıt bir grup üyesinin geçerli imzasını
  taşımalıdır (bkz. İmzalı kayıtlar).

Kurallar üye listesiyle yayılır, böylece her üyeye ulaşır; her üye onları kendi bilgisayarında kaydederken,
birleştirirken, bir üyenin ucunu çekerken ve Git köprüsünden push alırken uygular (korunan dala push
"protected branch" diye reddedilir). Bir üyenin ucu geldiğinde ilk-ebeveyn çizgisindeki her kayıt onaylı bir
istekten gelmeli (birleştirme kaydıyla, sıkıştırılarak ya da ileri sarılarak; sıkıştırma kaydının içeriği
tam olarak ebeveyniyle isteğin ucunun birleşimi olmalıdır) ya da bu tür iki çizginin temiz, kendiliğinden birleşmesi olmalıdır; değilse sorunlu kayıt
adıyla reddedilir — isteğin onayları henüz gelmediyse önce çek. Kontroller zorunluysa gelen bir uç için
isteğin ucunda geçen tek bir sonuç yeter: sonradan gelen bir "kaldı" sonucu, birleşmiş kayıtları geriye
dönük reddettiremez. İlk kez görülen bir dal olduğu gibi kabul edilir. Eski DeltaX sürümleri ve VS Code
eklentisi kuralları uygulamaz.

### Sürümler

GitHub'daki **Releases** gibi bir sürüm, bir etikete başlık ve sürüm notları verir: proje panelinde `v`'ye
bas (masaüstünde **Sürümler** sekmesi) ya da `deltax surum yayinla v1.0` komutunu çalıştır. Etiket yoksa
seçilen kayda (varsayılan: etkin dalın son kaydı) konur. Notları boş bırakırsan önceki sürümden (kaydın
atası olan en yeni sürüm) bu yana kayıtların mesajlarından oluşturulur. Sürüm, notlarını ve önceki
sürümden bu yana kayıtları gösterir; **Kaynak kodu (.zip)** (`a`, `deltax surum arsiv`) o kaydın
dosyalarını dışa aktarma klasörüne zip arşivi olarak yazar, **Bu sürümde gözat** kod gezginini o kayıtta
açar. `deltax arsiv [kayıt]` herhangi bir kaydı aynı biçimde yazar (git'teki `archive`).

Sürümler sorunlar gibi imzalı olaylardır ve kayıtlarıyla birlikte paketlerle gider. Yalnızca grup üyeleri
yayınlayabilir; sürümü yayınlayan, kurucu ve yöneticiler düzenleyebilir (aynı etiketi yeniden yayınlar)
ya da silebilir — sürümü silmek etiketi ve kayıtları silmez.

### Etkinlik

GitHub'daki **Insights** gibi etkinlik sayfası (proje panelinde `a`, masaüstünde **Etkinlik** sekmesi, komut
satırında `deltax etkinlik`) projeyi yerel depodan özetler: kayıt, katkıda bulunan, dal, etiket, sürüm ve
açık sorun/istek sayıları; her katkıda bulunanın kayıtları, değiştirdiği dosyalar ve ilk/son kaydı (imzalı
kayıtlar yazarın Peer ID'sine göre sayılır ve ✓ ile işaretlenir, imzasızlar ada göre); son 12 haftanın
haftalık kayıt sayıları çubuk grafik olarak; ve son kayıtlar, sorun ve istek adımları ile sürümlerden
oluşan bir akış. Akışta yalnızca imza ve yetki denetiminden geçen sorun/istek adımları görünür.

### Kod gezgini

GitHub'daki **Code** sekmesi gibi kod gezgini, projeyi çalışma klasörüne dokunmadan kaydedildiği hâliyle
gösterir: proje panelinde `g`'ye bas (masaüstünde **Kod** sekmesi). Önce klasörler gelir; her girdinin
yanında onu son değiştiren kayıt (klasörde: altındaki herhangi bir dosyayı) ve zamanı görünür. `enter`
bir klasöre girer ya da bir dosyayı (satır numaralarıyla; ikili ve çok büyük dosyalar gösterilmez) açar,
`⌫` bir üst klasöre çıkar; klasörün README'si listenin altında (masaüstünde sağda) gösterilir. `t`
(masaüstünde dal/etiket listesi ya da **Kayıt seç…**) başka bir dala, etikete ya da kayda geçer — ör.
`v1.0`, `ana~3`, `a1b2c3d`; kaydın ayrıntısındaki **Bu kayıtta gözat** (`g`) gezgini o kayıtta açar.
Komut satırında git'teki gibi `deltax agac [kayıt] [yol]` bir klasörü listeler, `deltax goster kayıt:yol`
bir dosyayı yazar.

Masaüstünde `README.md` Markdown olarak biçimli gösterilir (başlıklar, listeler, görev listeleri, alıntılar,
kod blokları, tablolar, bağlantılar); sorun ve isteklerin metinleri ile yorumları ve sürüm notları da öyle.
Terminalde düz metin olarak görünürler.

Bir dosyadayken `b` (masaüstünde **Satır geçmişi**) her satırı son değiştiren kaydı, yazarı ve tarihi
gösterir. Masaüstünde Geçmiş sekmesinde de dal seçimi, **Grafik** düğmesi ve kayıt ayrıntısında **Etkin
dala uygula** vardır.

**Arama:** kod gezgininde `/` (masaüstünde **Kod** sekmesindeki arama kutusu) gezilen kaydın dosyalarında
arar — büyük/küçük harf fark etmez, dosya adları da aranır; ikili dosyalar ve 1 MB'tan büyükler atlanır.
Bir sonuç seçilince dosya eşleşen satırda açılır. Komut satırında `deltax ara <metin> [kayıt]`, `git grep
-n` gibi `yol:satır:metin` yazar; `-b` büyük/küçük harfe duyarlı yapar, `-E` düzenli ifade alır; eşleşme
yoksa çıkış kodu 1'dir.

### Saklama

Yarım kalmış değişiklikleri kaydetmeden kenara koymak için Değişiklikler'de `s` (masaüstünde **Sakla**) ya da `deltax sakla`: değişiklikler (izlenmeyen yeni dosyalar dahil, yok sayılanlar hariç) saklanır ve klasör son kayda döner — git'in `stash`'i. `p` (**Saklananı geri getir**) ya da `deltax sakla geri` en son saklananı şimdiki son kayda üç yönlü birleştirmeyle uygular ve listeden siler; çakışma olursa işaretler yazılır, saklanan silinmez. Saklananlar dala bağlı değildir ve gönderilmez.

### Seçerek kaydetme

Hiçbir dosya hazırlanmamışsa **Kaydet** bütün değişiklikleri kaydeder. Yalnızca bazı dosyaları kaydetmek için onları Değişiklikler'de `boşluk` (masaüstünde **Hazırla**) ya da `deltax ekle <yol…>` ile **kayda hazırla** (git'in `add`'i): kayıt artık son kayda yalnızca hazırlananları, hazırlandıkları andaki içerikleriyle ekler; diğer değişiklikler klasörde bekler. Hazırlıktan çıkarmak için yine `boşluk` / **Çıkar** ya da `deltax cikar <yol…>`. `deltax kaydet -a` hazırlığı yok sayıp hepsini kaydeder. Hazırlık dosya düzeyindedir (bir dosyanın yalnız bazı satırları hazırlanamaz); hazırlık varken dal değiştirme, birleştirme ve kayıt uygulama yapılmaz.

### Çalışma klasörü

Projenin dosyaları **çalışma klasörü**nde durur (proje panelinde yolu gösterilir). git'teki depo klasörü gibi bu, **kendi seçtiğin herhangi bir klasör** olabilir: projeyi oluştururken klasörün yolunu yaz ya da sonradan `w` (**Çalışma Klasörünü Değiştir**) ile bağla. Dosyaları kendi editörünle ya da eklentinin **Dosyalar (Düzenle)** ekranıyla orada düzenle, sonra **Kaydet (Commit)** ile bir kayıt oluştur.

- Bağladığın klasör **boşsa** son kayıt oraya çıkarılır.
- Klasör **doluysa** (ör. var olan kodun) hiçbir dosyaya dokunulmaz: dosyalar Değişiklikler'de görünür, kaydedince projeye girer.
- Eski klasörde kaydedilmemiş değişiklik varsa bağlama yapılmaz (yeni klasöre taşınmazlardı); eski klasöre hiç dokunulmaz.
- Yolu boş bırakırsan proje DeltaX'in kendi klasörüne (`AND_DATA_DIR/DeltaX/projeler/<id>/calisma`) döner.
- Klasör tam yol olmalı; sürücü kökü, ev klasörünün kendisi, DeltaX'in veri klasörü ve başka bir projenin klasörüyle iç içe geçen bir klasör seçilemez.

Kullanıcının klasörüne hiçbir DeltaX dosyası yazılmaz: nesne deposu ve proje bilgisi her zaman AND'ın veri klasöründe durur. Klasör aynı zamanda bir git deposuysa `.git` klasörü her zaman yok sayılır.

### Yok sayma (.gitignore, .deltaxignore)

Çalışma klasörünün her klasöründeki **`.gitignore`**, **`.deltaxignore`** ve eski adıyla **`.projeagignore`** dosyaları bu sırayla okunur; sonra gelen kural öncekini, alt klasördeki kural dosyası üst klasörünkini ezer (desenleri, git'teki gibi, kendi klasörüne görelidir). Bu dosyalardaki desenlere uyan izlenmeyen dosya ve klasörler anlık görüntülerin (Değişiklikler/Kaydet/Gönder) dışında kalır — ör. derleme çıktıları, `node_modules`. Sözdizimi `.gitignore`'unkidir:

| Desen | Anlamı |
|-------|--------|
| `node_modules`, `*.log` | Eğik çizgisiz desen her düzeydeki dosya ya da klasör adıyla eşleşir |
| `/kok.txt`, `src/gizli.txt` | Başta ya da ortada eğik çizgi varsa köke göre tam yol olarak eşleşir |
| `build/` | Sonda eğik çizgi: yalnızca klasörler |
| `**/gecici`, `belgeler/**/*.taslak` | `**` sıfır ya da daha çok klasör |
| `!onemli.log` | Önceki bir kuralın yok saydığını yeniden dahil eder (yok sayılan bir klasörün içindeki dosya yeniden dahil edilemez) |
| `# yorum` | Yorum; `\#` ve `\!` baştaki karakteri kaçırır |

Kural dosyalarının kendisi normal şekilde izlenir, böylece kurallar grup üyeleri arasında da paylaşılır. Yok sayılan klasörlerin içine (izlenen bir dosya barındırmadıkça) hiç girilmez; bu, büyük klasörlerde durumu hızlandırır.

git'teki gibi yok sayma yalnızca izlenmeyen dosyalara uygulanır: son kayıtta olan bir dosya sonradan bir kurala uysa da izlenmeye devam eder (yoksa bir sonraki kayıt onu depodan, çekince de üyelerin klasöründen silerdi). İzlemeyi bırakmak için `deltax izlemeyi-birak <yol…>` (`git rm --cached`): bir sonraki kayıt dosyayı depodan çıkarır, dosya senin klasöründe kalır.

### Birleştirme çakışmaları

Birleştirme git'teki gibi satır düzeyindedir: iki taraf aynı dosyanın **farklı yerlerini** değiştirdiyse dosya kendiliğinden birleşir; iki taraf aynı değişikliği yaptıysa bir kez yazılır. Yalnızca iki tarafın aynı satırları farklı değiştirdiği bölgeler şu işaretlerle yazılır (iki tarafta ortak olan baş ve son satırlar işaretlerin dışında kalır):

```
<<<<<<< YEREL (ana)
(senin sürümün)
=======
(uzak sürüm)
>>>>>>> UZAK (ayşe/ana)
```

- Aynı işaretler ve aynı akış, çakışan bir **kayıt uygulama** (`deltax uygula`, cherry-pick) ve **tersine çevirme** (`deltax tersine-cevir`, revert) için de geçerlidir; üçü de bekleyen işlem olarak durur ve her birinin `--iptal` seçeneği vardır. Bekleyen işlem varken dal değiştirilmez.
- Dosyayı düzenleyip işaretleri kaldırdıktan ya da tarafları çözücüde (aşağıda) seçtikten sonra **Kaydet (Commit)** ile birleştirmeyi tamamla. Kayıt mesajı hazır gelir ("Birleştirme: …"); işaretler hâlâ duran bir dosya varsa kayıt yapılmaz ve hangi dosyalar olduğu yazılır.
- Değişiklikler ekranında birleştirme sürerken çakışan dosyalar işaretlenir; `u` (masaüstünde **Uzaktakini al**) seçili dosyanın uzaktaki sürümünü alır, `a` (**Birleştirmeyi iptal et**) birleştirmeden vazgeçer: birleştirmenin değiştirdiği dosyalar son kayda döner, izlenmeyen dosyalar kalır.
- **Çakışma çözücü**: çakışan dosyada `z` (masaüstünde ve zengin sayfada **Çöz**) dosyanın çakışma bölgelerini tek tek, yerel ve uzak satırları çevresindeki en çok üç bağlam satırıyla gösterir. Her bölge için yerel tarafı (`y`), uzak tarafı (`u`) ya da ikisini (`i`, önce yerel; `x` seçimi kaldırır) al ve `enter` ile kaydet. Seçilmeyen bölgelerin işaretleri kalır; dosya birkaç seferde ya da elle bitirilebilir. Yalnızca bekleyen işlemin çakışan olarak listelediği dosyalar yazılır; dosya bu arada değiştiyse (bölge sayısı tutmuyorsa) hiçbir şey yazılmaz. İkili dosyalar, 2 MiB'tan büyük dosyalar ve işaretleri elle bozulmuş dosyalar çözücüde açılmaz: bir tarafı al ya da bir düzenleyicide düzelt.
- **İkili ya da çok büyük dosyada** işaret yazılmaz: yerel sürüm kalır, dosya çakışan olarak listelenir; gerekirse uzaktakini al.
- Bir taraf dosyayı silip diğeri değiştirdiyse değiştirilmiş sürüm kalır ve dosya çakışan olarak listelenir.
- Çakışmasız birleştirmenin kaydı, birleşik ağaçtır: çalışma klasöründeki izlenmeyen dosyalar kayda girmez.

### Açık depolar ve Keşfet

Bir proje, grubun kurucusu ya da bir yönetici onu herkese açmadıkça grubuna özel kalır. Açık bir
proje, her DeltaX'in AND'ın eklenti P2P kanalı üzerinden paylaştığı **katalogda** listelenir;
**Keşfet** buradaki depoları bulur.

**Projeyi herkese açmak** (proje panelinde `y`, masaüstü araç çubuğunda **Görünürlük**): isteğe
bağlı kısa bir açıklama (en çok 280 harf) ve en çok 8 konu yaz (küçük harf, rakam ve tire; ör.
`go, p2p, cli`). İlk yayın onay ister ve neyin herkese açılacağını tek tek söyler: projenin adı,
açıklaması ve konuları, dallarının ve etiketlerinin adları ve uçları, Peer ID'n. Konular, pull
istekleri, sürüm notları ve grup sohbeti grupta kalır. Yayınlamadan önce geçmişte parola, anahtar ya
da kişisel veri olmadığından emin ol. Kayıt AND kimliğinle imzalanır ve hemen çevrimiçi olan
DeltaX'lere gider; DeltaX açık kaldıkça dallar, etiketler ya da ad değişince kendiliğinden yeniden
imzalanır, yeni gelenler de görsün diye altı saatte bir yeniden yayılır. **Gizle** (ekranda
`ctrl+x`) imzalı bir kaldırma kaydı yayınlar: depo, kaydı alan her katalogdan çıkar. Başkalarının
önceden klonladığı kopyalar kalır — gizlemek geri çağırmak değildir. Bir proje bir kez yayınlanır:
grubun başka bir yöneticisi onu zaten açtıysa kaydı o kişi yönetir.

**Keşfet** (ana menü ya da masaüstü giriş ekranındaki **Keşfet** kartı): DeltaX'inin bildiği açık
depolar; dili, yıldızları, sahibi, son etkinliği ve açıklamasıyla. `/` adda, açıklamada, dilde,
konularda ve sahip adında arar; `konu:go` (ya da `topic:go`) yalnızca konularda arar. `s` sıralamayı
değiştirir (son etkinlik, yıldız, ad), `r` eksik kayıtları çevrimiçi eşlerden ister. `enter`
(masaüstünde satırı seçmek) ayrıntıları gösterir: sahip, açıklama, konular, dil, varsayılan dal,
dallar ve etiketler, son kayıt, yıldızlar, aynalar ve çatallar, çatallandığı depo, sahibin Peer ID'si
ve depo kimliği (masaüstünde kopyalama düğmeleriyle). `g` (**Yazarı gizle**) bir yazarın bütün
depolarını kataloğundan kaldırır ve yenilerini almaz; listede `h` bunu geri alır.

Adlar ve açıklamalar sahibin kendi beyanıdır; bu yüzden sahip her zaman kısa Peer ID'siyle
gösterilir. Sahip gruplarından birindeyse gruptan bildiğin ad ✓ ve **grup arkadaşın** rozetiyle
görünür. Kimse başkasının Peer ID'siyle görünemez: her kayıt sahibince imzalanır, aktaran eşler onu
değiştiremez.

**Yıldızlar ve fork'lar.** `y` (masaüstünde ayrıntıdaki **Yıldızla**) bir depoyu yıldızlar ya da
yıldızını kaldırır; yıldızladığın depoda ayrıntılar bunu söyler. Yıldız, AND kimliğinle imzalanmış
bir kayıttır: her DeltaX'te aynı biçimde sayılır ve kimse senin adına yıldız veremez; kaldırmak da
imzalı bir kayıttır ve yıldızın eski bir kopyası onu geçersiz kılamaz. Listede `f` (masaüstünde
**Yıldızladıkların** süzgeci) yalnızca yıldızladığın depoları gösterir. Bir klondan yayınlanan depo
bir **fork**'tur: liste onu işaretler, ayrıntısı kaynağını gösterir (`u`, masaüstünde **Kaynağı
aç**, kaynağın ayrıntısını açar), kaynağın ayrıntısı da fork'larını listeler.

**Klonlamak** (Keşfet'te deponun ayrıntısında `k`, masaüstünde **Klonla**): klonun hangi grubunun
olacağını seç. Klon o grubun yeni bir projesi olur; grup arkadaşlarına onu sen gönderirsin. Bütün
dallar ve etiketler alınır; sorunlar, pull istekleri ve sürüm notları sahibinin grubunda kalır.
Ayrıntılar depoyu şu an kimin sunabileceğini gösterir (**Erişim**: çevrimiçi olan sahip ve aynalar).
DeltaX önce sahibine, sonra aynalara sorar, çevrimiçi olanlara önce; meşgul olan, kopyası eski kalan
ya da 45 saniye içinde yanıt vermeyen eş geçilir, sıradakine sorulur. Gelen her şey yazılmadan önce
sahibin imzalı kaydıyla karşılaştırılır (bkz. Güvenlik modeli); bu yüzden bir ayna depoyu sunabilir
ama değiştiremez.

Klon kaynağını hatırlar. Keşfet'teki ayrıntısında **Bu bilgisayarda** görünür; `o` (**Projeyi aç**)
onu açar, `k` (**Kaynaktan güncelle**; Uzak Dallar'da `g` ve Uzak sekmesinde bir düğme de) yenileri
ister. Kaynağın dalları **Kaynak** adlı uzak dallar olarak gelir ve bir üyeninkiler gibi birleştirilir
(`m`); güncelleme senin dallarını hiç değiştirmez. Sahibi depoyu gizledikten sonra klonları
kaynaktan güncellenemez.

**Ayna** (klonlarken varsayılan olarak açık; Görünürlük'te `ctrl+r`, Görünürlük diyaloğunda bir
düğme): ayna, depoyu klonlayan başkalarına kendi kopyasını sunar ve imzalı bir ayna kaydı yayınlar;
böylece Peer ID'n depoyu sunanlar arasında görünür. Ayna yalnızca elindeki, sahibin imzaladığı kaydı
sunar — sahibi depoyu gizledikten sonra hiç, isteyenin bildiğinden eski bir kopyayı da hiçbir zaman
sunmaz. Bir klonu herkese açmak onu kaynağının çatalı (fork) olarak listeler.

Komut satırı aynı kataloğu AND olmadan arar: `deltax katalog [arama…] [--yildizli] [--sirala
etkinlik/yildiz/ad]` (bkz. Komut satırı).

### Komut satırı

Aynı program git gibi komut satırından da kullanılır. AND eklentiyi argümansız açar; argümanla (ya da AND'ın dışında) çalıştırılınca komut satırı olur. Kısa bir adla kullanmak için `deltax` adıyla derleyip `PATH`'teki bir klasöre koy (ya da `and-plugin-DeltaX` dosyasının bir kopyasını `deltax` adıyla koy):

```bash
go build -o ~/bin/deltax ./Eklentiler/DeltaX        # AND'ın kök dizininden
go build -o %USERPROFILE%\bin\deltax.exe ./Eklentiler/DeltaX   # Windows
```

Komutlar, kendi klasörüne bağlı projenin klasöründe (ya da alt klasörlerinde) çalıştırılır; proje git'in `.git`'i araması gibi yukarı doğru aranır. `-C <klasör>` başka bir klasörde çalıştırır. Her komutun Türkçe adı ve git'teki karşılığı vardır:

| Komut | git karşılığı | İşlev |
|-------|---------------|-------|
| `deltax durum` | `status` | Kaydedilmemiş değişiklikler (`~` değişti, `+` yeni, `-` silindi) |
| `deltax fark [--hazir] [yol…]` | `diff [--staged]` | Kaydedilmemiş (ya da `--hazir` ile kayda hazırlanmış) değişikliklerin farkı, git'in birleşik fark biçiminde |
| `deltax ekle yol…`, `deltax cikar yol…` | `add`, `restore --staged` | Değişiklikleri kayda hazırla, hazırlıktan çıkar (bkz. Seçerek kaydetme) |
| `deltax izlemeyi-birak yol…` | `untrack` (`rm --cached`) | Kayıtlı dosyaları bir sonraki kayıtta depodan çıkar, klasörde bırak (bkz. Yok sayma) |
| `deltax kaydet -m "mesaj" [-a]` | `commit [-a]` | Değişiklikleri etkin dala kaydet (hazırlık varsa yalnız hazırlananları; `-a` hepsini) |
| `deltax kaydet --duzelt [-m "mesaj"]` | `commit --amend` | Son kaydı çalışma klasörünün şimdiki hâli ve yeni mesajla yeniden yap; son kayıt üyelerle paylaşıldıysa `--zorla` ister |
| `deltax etiket [ad [kayıt] [-m mesaj]]`, `deltax etiket -d ad` | `tag` | Etiketleri listele, bir kayda etiket koy, sil |
| `deltax gunluk [-n N] [--tek-satir] [--grafik [--hepsi]] [kayıt]` | `log` (`--oneline`, `--graph`, `--all`) | Kayıt geçmişi; dal ve etiket adları kaydın yanında, `--grafik` ile dallar ve birleştirmeler çizgilerle |
| `deltax satir-gecmisi yol [kayıt]` | `blame` | Dosyanın her satırını son değiştiren kayıt, yazar ve tarih |
| `deltax sakla [-m mesaj]`, `sakla liste`, `sakla geri [n]`, `sakla uygula [n]`, `sakla sil [n]` | `stash`, `stash list/pop/apply/drop` | Değişiklikleri sakla (klasör son kayda döner), listele, geri getir |
| `deltax goster [kayıt]`, `deltax goster kayıt:yol` | `show`, `show kayıt:yol` | Bir kaydın ayrıntısı ve farkı; `kayıt:yol` ile bir dosyanın o kayıttaki içeriği (klasörse listesi) |
| `deltax ara metin [kayıt] [-b] [-E]` | `grep` | Bir kaydın dosyalarında arar (`-b` yoksa büyük/küçük harf fark etmez; `-E` düzenli ifade); `yol:satır:metin` yazar |
| `deltax agac [kayıt] [yol]` | `ls-tree` | Bir klasörün kayıttaki içeriği ve her girdiyi son değiştiren kayıt |
| `deltax dal [ad [kayıt]]`, `deltax dal -d ad` | `branch` | Dalları listele, oluştur, sil |
| `deltax gec [-c] dal` | `switch`, `checkout` | Dala geç (`-c`: yeni dal açıp geç) |
| `deltax birlestir kaynak`, `deltax birlestir --iptal` | `merge`, `merge --abort` | Bir dalı, bir üyeden gelen ucu (`üye/dal`) ya da bir kaydı birleştir; `--iptal` bekleyen birleştirmeden vazgeçer |
| `deltax uygula kayıt` | `cherry-pick` | Başka bir daldaki tek bir kaydın değişikliğini etkin dala yeni bir kayıt olarak uygula |
| `deltax tersine-cevir kayıt` | `revert` | Bir kaydın değişikliğini geri alan yeni bir kayıt oluştur |
| `deltax geri-al [--uzak] yol…` | `restore [--theirs]` | Dosyaları son kayıttaki hâline döndür; `--uzak` birleştirmede uzaktaki sürümü seçer |
| `deltax uzaklar` | `remotes` | Üyelerden gelen uçlar ve her birinde kaç yeni kayıt olduğu |
| `deltax sikistir`, `deltax dogrula` | `gc`, `fsck` | Eski (sıkıştırılmamış) nesneleri sıkıştır; deponun bütünlüğünü denetle (bozuk ya da eksik nesneler) |
| `deltax sorun [--hepsi] [--etiket e] [--bana]`, `sorun ac başlık [-m açıklama]`, `sorun etiket no etiketler`, `sorun ata no üyeler`, `sorun goster no`, `sorun yorum no -m metin`, `sorun kapat no [-m metin]`, `sorun yeniden-ac no` | `issue` (`list --all`, `new`, `show`, `comment`, `close`, `reopen`) | Projenin sorunları: açık olanları listeler (`--hepsi`: hepsini), yenisini açar, yorumlarıyla gösterir, yorum yazar, kapatır, yeniden açar; `no`, listedeki numara (`#a1b2c3`) ya da başıdır |
| `deltax istek [--hepsi]`, `istek ac başlık [--kaynak dal] [--hedef dal] [-m açıklama]`, `istek goster no`, `istek fark no`, `istek yorum no [--dosya yol --satir n] -m metin`, `istek onayla no`, `istek kontrol no [--guven]`, `istek birlestir no [--sikistir] [--ileri]`, `istek kapat no`, `istek yeniden-ac no` | `pr` (`list --all`, `new --head --base`, `show`, `diff`, `comment`, `approve`, `check [--trust]`, `merge [--squash] [--ff-only]`, `close`, `reopen`) | Birleştirme istekleri: listeler, açar (varsayılan: etkin dal → `ana`), kayıtları ve değişen dosyalarıyla gösterir, farkını yazar, yorum yazar, onaylar, isteğin ucunda kontrolleri çalıştırıp imzalı sonucu ekler (bkz. Kontroller), etkin dala (isteğin hedef dalı olmalı; birleştirme kaydıyla, sıkıştırarak ya da ileri sararak, bkz. Birleştirme istekleri) birleştirir, kapatır, yeniden açar |
| `deltax kontrol [--guven]` | `check [--trust]` | `.deltax/checks.json` kontrollerini çalışma klasöründe, hiçbir şey yayınlamadan çalıştırır; biri kalırsa sıfırdan farklı kodla çıkar (bkz. Kontroller) |
| `deltax surum`, `surum yayinla etiket [kayıt] [-t başlık] [-m notlar]`, `surum goster etiket`, `surum arsiv etiket [-o klasör]`, `surum sil etiket` | `release` (`list`, `create`, `show`, `download`, `delete`) | Sürümler: listeler, yayınlar ya da düzenler (notlar boşsa önceki sürümden bu yana kayıtlardan), önceki sürümden bu yana kayıtlarla gösterir, kaynak kodunu .zip olarak yazar, siler (etiket kalır) |
| `deltax arsiv [kayıt] [-o klasör]` | `archive` | Bir kaydın dosyalarını .zip arşivi olarak yazar |
| `deltax etkinlik` | `activity` | Katkıda bulunanlar, haftalık kayıtlar ve son etkinlik |
| `deltax and-ice-aktar git-klasörü` | `import-and` | Mevcut bir Git deposunun bütün geçmişini, dallarını ve etiketlerini bu projeye getir (bkz. Git köprüsü) |
| `deltax and-disa-aktar klasör [--ciplak]` | `export-and [--bare]` | Bu projenin bütün geçmişini, dallarını ve etiketlerini yeni bir Git deposuna yaz (bkz. Git köprüsü) |
| `deltax and-uzak`, `deltax and-uzak kur [klasör]` | `and-remote`, `and-remote install` | Projenin `and://<grup>/<proje>` adresini yaz; `git clone and://…` çalışsın diye `git-remote-and` köprüsünü kur |
| `deltax projeler` | `projects` | Bu bilgisayardaki projeler ve klasörleri |
| `deltax katalog [arama…] [--yildizli] [--sirala etkinlik/yildiz/ad]` | `explore [--starred] [--sort activity/stars/name]` | Bu bilgisayardaki katalogda herkese açık depoları arar (`konu:x` ya da `topic:x` yalnızca konularda); `--yildizli` yalnızca yıldızladıklarını listeler, fork'ların kaynağı yazılır. Katalog, DeltaX AND'da açıkken güncellenir |
| `deltax yardim [komut]` | `help` | Yardım |

**Kayıt gösterimleri:** `HEAD` (ya da `@`), dal adı, etiket adı, `üye/dal` (üye adı ya da Peer ID'nin başı), en az 4 karakterlik hash başı; sonuna `~N` (N kayıt önce), `^` (ilk ebeveyn) ya da `^2` (ikinci ebeveyn) eklenebilir — ör. `deltax goster ana~2`.

- Kayıtlar, AND açıksa ve Ayarlar'da harici bağlantı açıksa AND kimliğiyle imzalanır; değilse imzasız kaydedilir ve bunu söyler (bkz. İmzalı kayıtlar).
- Komut satırı AND'a bağlanmaz: yerel işlemler doğrudan AND'ın veri klasöründeki depoda yapılır (`AND_DATA_DIR` verilmemişse AND'ın kendi veri klasörü). Gönderme ve çekme ağ gerektirdiği için AND'ın içinden yapılır.
- Kayıtların yazar adı, eklentinin AND'da son açılışında kaydettiği kimlikten (`kimlik.json`) gelir; DeltaX'i AND'da bir kez açman gerekir.
- Arayüzle aynı anda kullanılabilir: değiştiren her işlem projenin kilidini alır ve proje bilgisini diskten taze okur; arayüz de her işlemde ve proje paneline dönüşte diskten tazelenir.
- Çıktı AND'ın dilindedir (`AND_DIL`, yoksa AND'da seçili dil). Terminalde renklidir; `NO_COLOR` rengi kapatır. Grup üyelerinden gelen metinler (mesaj, yazar, dosya yolu ve içeriği) terminale basılmadan önce kaçış dizilerinden temizlenir.
- Çıkış kodu: `0` başarı, `1` hata (çakışmalı birleştirme dahil), `2` yanlış kullanım.

### Git köprüsü (and://)

DeltaX ile Git aynı geçmiş üzerinde çalışabilir. Bunları üç komut bağlar:

- **İçe aktarma:** `deltax and-ice-aktar <git-klasörü>` (`import-and`), mevcut bir Git deposunun kayıtlarını,
  dallarını ve etiketlerini açık projeye getirir. Deponun etkin dalı projenin etkin dalı olur ve çalışma klasörü
  güncellenir (kaydedilmemiş değişiklikleri ezecekse güncellenmez). Sonra yeniden çalıştırılırsa dallar Git'teki
  yeni kayıtlara ileri taşınır. Projede zaten olan bir dal yalnızca
  ileri taşınır: projedeki dalda Git dalının içermediği kayıtlar varsa içe aktarma durur ve **hiçbir şey
  değişmez** (hata, dalların adını söyler). Projede zaten olan bir etiket korunur.
- **Dışa aktarma:** `deltax and-disa-aktar <klasör> [--ciplak]` (`export-and [--bare]`), projenin bütün
  geçmişini, dallarını ve etiketlerini yeni bir Git deposuna yazar. Klasör boş olmalı ya da henüz olmamalı;
  `--ciplak` çıplak (bare) depo oluşturur (ör. bir sunucuda barındırmak için), yoksa etkin dal çıkarılır.
- **Canlı uzak:** `deltax and-uzak` (`and-remote`), projenin adresini yazar: `and://<grup>/<proje>`.
  `deltax and-uzak kur [klasör]` (`and-remote install`), `git-remote-and` dosyasını (eklentinin bir kopyası)
  klasöre kurar, varsayılan klasör eklentinin kendi klasörüdür. O klasör `PATH` içindeyse Git'in kendisi
  projeyle çalışır:

```bash
deltax and-uzak kur ~/bin            # bir kez
git clone and://<grup>/<proje>       # adres: deltax and-uzak
git pull                             # projenin yeni kayıtlarını getirir
git push                             # kayıtlarını DeltaX projesine yazar
```

Köprü nasıl davranır:

- **Bu bilgisayardaki** DeltaX deposunda çalışır (AND'ın veri klasörü ya da `AND_DATA_DIR`). Ağa çıkmaz:
  grupla paylaşmak yine AND'ın içinde DeltaX'ten yapılır.
- `git push`, bir DeltaX dalından kayıt düşürecekse reddedilir: projede henüz çekmediğin kayıtlar varsa
  `fetch first`, dalın gerideyse `non-fast-forward`. `git pull` yapıp yeniden gönder. `git push --force` dalı
  bilerek ezer; var olan bir etiketi taşımanın da tek yolu budur.
- Git'ten gelen kayıtlar `deltax kaydet` gibi AND kimliğinle imzalanır (AND açık, Ayarlar'da harici bağlantı
  açık). Grup yalnızca imzalı kayıt kabul ediyorsa ve imzalanamıyorsa push ya da içe aktarma reddedilir ve
  hiçbir dal değişmez.
- Taşınmayanlar: Git imzaları (GPG/SSH) ve imzalı etiketlerin imzaları, e-posta adresleri (DeltaX yazarın
  adını tutar; dışa aktarmada adres `<Peer ID>@and.local` olur), alt modüller, çalıştırılabilirlik izni ve
  sembolik bağlantılar (bağlantı, hedefini içeren bir dosya olur). Güvenli olmayan yollar (`..`, mutlak
  yollar) atlanır.

---

## Teknik Detaylar

### Sürüm kontrol modeli

İçerik-adresli bir sürüm kontrol modeli: `Blob` (ham içerik), `Agac` (yol → blob hash eşlemi), `Commit` (ağaç + ebeveyn(ler) + yazar/mesaj/zaman). Nesneler `sha256(tip + içerik)` ile adreslenir ve `nesneler/<hash[:2]>/<hash[2:]>` altında tekilleştirilerek ve zlib ile sıkıştırılarak saklanır (sıkışmayan veri — zip, png — ham kalır; eski, sıkıştırılmamış depolar okunmaya devam eder, `deltax sikistir` onları da sıkıştırır). Paketler nesnelerin ham hâlini taşır: ağ biçimi değişmedi, eski üyelerle uyumludur. Değişiklikleri bulmak için her dosya hash'lenir; proje başına bir önbellek (`DURUM_ONBELLEK.json`) boyutu ve değiştirilme zamanı değişmemiş dosyaların yeniden okunmasını önler — büyük klasörlerde durum ve kayıt hızlıdır. Dal geçişi yalnızca iki kayıt arasında değişen izlenen dosyaları yazar ya da siler; kaydedilmemiş bir değişikliği kaybettirecekse yapılmaz. Birleştirmeler ortak atayı bularak (fast-forward veya üç yönlü) uygulanır.

Satır farkı Myers'ın O(ND) algoritmasıyla, doğrusal bellekle hesaplanır (git'in varsayılanı da Myers'tır); toplam iş bir bütçeyle sınırlıdır, bütçe aşılırsa kalan bölge bütünüyle değişmiş sayılır — fark yine doğrudur, yalnızca en kısa olmayabilir. İçeriğinin ilk 8000 baytında NUL bulunan dosya git'teki gibi ikili sayılır.

### Ağ protokolü

| Kanal | Kullanım |
|-------|----------|
| DM (`/and/dm/1.0.0`) | Küçük kontrol mesajları — davet, üye/yönetici listesi güncellemesi, push bildirimi, pull isteği, proje duyurusu ve proje listesi isteği (2.17.0), gruptan ayrılma, grup kapatma. `AND-PROJEAG/1\|`-önekli base64 JSON olarak taşınır (önek: `protokol.DeltaXOnEki`); AND bu önekli mesajları okunmamış sayısına katmaz, Özel Chat göstermez. Grup durumunu değiştirenler (davet ve yanıtı, üye listesi, ayrılma, kapatma) giden kutusuyla gönderilir; push bildirimi ve pull isteği doğrudan gider, çünkü dosya aktarımı iki tarafın da çevrimiçi olmasını gerektirir. Bir mesaj en çok 15 KiB'tır (AND'ın alıcısı 16 KiB'tan büyük paketi atar): proje duyuruları gereken sayıda mesaja bölünür, davete sığmayan projeler üye katılınca duyurulur, tek mesaja sığmayan üye listesi hata verir. Bir üyeye yalnızca bilmediği projeler duyurulur; ağdan alınan bir kayıt çevrimiçi üyelere yeniden duyurulmaz. Gelenler AND'ın DM geçmişinden okunur (bkz. Kalıcılık). |
| Dosya aktarımı (`/and/file/2.0.0`) | Asıl veri — commit/ağaç/blob nesnelerinin, sorun, istek ve sürüm olaylarının ve bunların işaret ettiği kayıtların `projeag-<grupID>-<projeID>-<zaman>.pack` adlı gzip'li tar arşivi. Arşiv, göndermeden önce grup sırrıyla AES-256-GCM ile şifrelenir. Yalnızca sorun olayı taşıyan paket için gönderim bildirimi gitmez; alan taraf paket gelince kendisi bildirir. Paket yalnızca alıcıda olmayanı taşır: alıcının zaten sahip olduğu kayıtların (yeni kayıtların üstüne kurulduğu kayıtların) dosyaları pakete girmez; küçük bir değişiklikten sonraki gönderim bütün anlık görüntüyü değil o değişikliği taşır. DeltaX'i deltayı okuyabildiğini bildiren bir üyeye (gönderim bildiriminin ya da çekme isteğinin `yetenekler` alanı, 2.7.0 ve sonrası), 256 bayttan büyük değişen bir dosya, aynı yoldaki önceki sürümüne göre ikili delta olarak gider — eski sürümden kopyalanacak aralıklar ve yeni baytlar — yeter ki dosyanın yarısından küçük olsun; 64 MiB'tan büyük dosyalar her zaman bütün gider. Eski sürümler bu alanı göndermez ve bütün dosya almaya devam eder. |
| Şifreli ayna (2.13.0) | Denetim iletileri eklenti P2P kanalı `katalog`da doğrudan (asla yayınla değil) gider; türleri `sa_iste` (bir yetkili bir düğümden grubu barındırmasını ister: grubun kimliği ve adı, kurucu, yöneticiler, üyelerin Peer ID'leri ve adları), `sa_yanit` (kabul ya da ret; aynanın nesli ve kotasıyla), `sa_uyeler` (güncel üye listesi), `sa_birak` (barındırmayı bırak ya da bıraktım), `sa_sifirla` (saklananları sil, yeni nesil başlat), `sa_cek` (bir üye imlecinden sonraki paketleri ister) ve `sa_durum`dur (yeni bir şey yok, dolu, meşgul ya da barındırmıyor); hiçbiri grup anahtarını taşımaz. Veri dosya aktarımıyla gider: üye `aynaya-<grupID>-<rastgele>.pack` yükler; bu, bir başlığın (proje kimliği ve adı, yükleyen, zaman) ve ardından grup paketiyle aynı gzip'li tar'ın (deltasız) grup anahtarıyla AES-256-GCM şifrelenmiş hâlidir. Ayna onu geldiği gibi saklar ve numaralar; bir üyenin `sa_cek`ine `aynadan-<grupID>-<rastgele>.pack` gönderir: paketleri (sıra, boyut, yükleyen, zaman) listeleyen açık bir başlık ve ardından şifreli paketlerin kendileri; demet başına en çok 500 paket ya da 64 MiB. Bir ayna aynı anda en çok 2 üyeye, her üyeye 10 saniyede bir sunar. |
| Eklenti P2P kanalı (`katalog`) | Herkese açık katalog (2.8.0 ve sonrası). Her ileti, imzalı kayıtların gzip'lenmiş bir JSON'udur, en çok 46 KiB'tır ve gönderen AND kimliğince imzalanır; AND bir eklentiye dakikada 30 ileti izin verir, DeltaX en çok 3 saniyede bir gönderir. Bir kayıt kanaldaki herkese yayılır; yeni açılan bir DeltaX iki eşten, belli bir andan sonra aldıkları kayıtları doğrudan ister (`iste`), sayfa sayfa (sayfada 200 kayıt, bir eşten 25 sayfa). Eş, bir isteği yalnızca doğrudan isteyenden geldiyse ve her eşe en çok 20 saniyede bir yanıtlar. Eski DeltaX sürümleri kanala katılmaz. Klonlama (2.9.0 ve sonrası): `klon` isteği doğrudan tek bir eşe (sahibe ya da bir aynaya) gider; depoyu, isteyenin bildiği kaydın sıra numarasını ve isteyende zaten olan uçları (en çok 64) taşır. Eş ya `klon_yanit` ile yanıt verir (meşgul, bu depoyu sunmuyor, kopyası eski) ya da depoyu dosya aktarımıyla `projeacik-<depo>-<istek kimliği>.pack` olarak gönderir: grup paketiyle aynı gzip'li tar nesne arşivi; yalnızca isteyende olmayanı taşır, şifrelenmez (depo zaten herkese açıktır) ve ilk girdisi sahibin imzalı kaydıyla istek kimliğidir. Bir eş aynı anda en çok 2 klon sunar, en çok 8 isteği sıraya alır ve her eşten 30 saniyede bir istek kabul eder. |
| Kendi cihazlar (2.16.0) | AND'ın kendi cihazlar kanalı (`and-cihaz-v1`, eklenti API 6): yalnızca aynı kimliği taşıdığını kanıtlamış cihazlar arasında, uçtan uca şifreli. `deltax-cihaz` kanalında bir cihaz özetini gönderir (`ozet`: içerik özeti, değişme ve katılma zamanıyla grupları, çıktığı gruplar, her projenin dal uçları, üyelerin uçları, olay ve etiket kümelerinin özetleri; ileti başına en çok 40 KiB); karşı taraf eksiğini ister (`iste`). Grup bütün kaydıyla gider (`grup`, grup anahtarıyla; iletiye sığmazsa `dxg-<grupID>.json` dosyası), proje `dxc-<grupID>-<projeID>-<zaman>.pack` dosyasıyla: grup paketiyle aynı gzip'li tar (deltalı), grup anahtarıyla şifreli; bütün dalları, üyelerin uçlarını, etiketleri ve farklıysa bütün olayları taşır — isteyenin zaten bildiği geçmiş olmadan — ve projenin kaydını (dallar, etkin dal, üyelerin uçları, üyelere gönderilen uçlar). Bir cihaz özetini değiştiğinde, başka bir cihaz göründüğünde, karşı taraf son özetini bilmiyorsa ve 5 dakikada bir gönderir; özetler ve paketler sırayla gider, eski bir durum yenisinden sonra gelmez. |

### Güvenlik modeli

- **Grup sırrı:** Her grubun 32 baytlık rastgele bir AES anahtarı vardır; yalnızca davet edilen üyelere DM ile iletilir. Paketler bu anahtarla şifrelenir — grubun dışındaki hiç kimse (aynı AND ağına bağlı olsa bile) içeriği çözemez.
- **Bütünlük:** Paket içindeki her nesnenin adı kendi sha256 hash'idir; açılırken hash yeniden hesaplanıp doğrulanır, uyuşmayan girdiler sessizce atlanır. Delta girdisi önce tabanından kurulur (bozuk delta da aynı şekilde atlanır) ve sonuç adıyla doğrulanır; taban alan tarafta yoksa paketin uygulanması, kaydı eksik bırakmak yerine hatayla durur.
- **İmzalı kayıtlar:** Her kayıt, yazarın AND kimliğiyle imzalanır (bkz. İmzalı kayıtlar); kaydın gerçekten o eşten çıktığı ve sonradan değiştirilmediği, yalnızca kayıttaki "Yazar" adına güvenmeden görülür.
- **İmzalı sorunlar ve istekler:** Olayları da aynı biçimde imzalanır; kapatma ve yeniden açma yalnızca açanın, kurucunun ya da bir yöneticinin, onay ve birleştirme yalnızca bir grup üyesinin, isteği güncelleme yalnızca isteği açanın geçerli imzasını taşıyorsa uygulanır (bkz. Sorunlar, Birleştirme istekleri).
- **Kontroller yalnızca onayla çalışır.** Bir isteğin kontrolleri kendiliğinden başlamaz: bir checks.json bir bilgisayarda ancak komutları orada gösterilip onaylandıktan sonra çalışır ve onay dosyanın SHA-256'sına bağlıdır, dosya değişince yeniden sorulur. Kontroller isteğin ucunun geçici bir kopyasında, AND'ın eklenti anahtarı olmadan çalışır; süre dolunca ya da durdurulunca bütün alt süreçleriyle sonlandırılır ve yalnızca her kontrolün adı, sonucu ve süresi yayınlanır — çıktısı asla. Bir sonuç yalnızca bir grup üyesinin geçerli imzasını taşıyorsa ve istek birleşmemişse sayılır (bkz. Kontroller).
- **Otomatik dosya onayı yalnızca grup üyelerinden:** AND'ın dosya aktarım onay akışı korunur. `projeag-` önekli bir dosya yalnızca gönderenin libp2p tarafından doğrulanmış Peer ID'si (`FileConsentReq.SenderID` — sahtecilik yapılamaz) yerel olarak bilinen bir grubun üyesiyse otomatik kabul edilir; aksi halde her zamanki gibi elle onay istenir.
- **Pull isteklerinde hedef doğrulama:** Bir üyenin pull isteğine otomatik yanıt verilirken istekte belirtilen Peer ID, o an yerelde bilinen grup üye listesiyle karşılaştırılır — böylece biri sahte bir hedef Peer ID vererek veriyi grup dışına yönlendiremez. İstenen projenin de isteğin yapıldığı gruba ait olması gerekir: başka bir grubun projesi, kimliği bilinse bile alınamaz.
- **Gelen kimlikler ve sayılar sınırlıdır.** Mesajlardaki grup ve proje kimlikleri dosya yoluna girmeden denetlenir; bir davet gruplar klasörünün dışına yazdıramaz. Yanıt bekleyen en çok 50 davet tutulur (kişi başına 10); duyuru ve paketlerle bir grupta en çok 500 proje açılır.
- **Kurucu ve yönetici doğrulaması.** Davet/roster/kapatma mesajları yalnızca gönderenin peer ID'si zaten bilinen `KurucuPeer` ya da `Yoneticiler` listesiyle eşleşiyorsa kabul edilir — gruba hiç üye olmayan biri sahte bir mesajla rostere el koyamaz.
- **Yalnızca davet edilen katılabilir.** Bir "kabul" yanıtı, ancak o eşe o grup için gerçekten davet gönderilmişse ve yanıt 30 gün içinde geldiyse uygulanır. Gönderilen davetler diskte tutulur; bir davet yanıtlandığında (kabul ya da ret) kullanılmış sayılır.
- **Eski istekler yanıtlanmaz.** DeltaX kapalıyken gelmiş, bir saatten eski bir pull isteğine paket gönderilmez; 30 günden eski bir davet listelenmez.
- **İmzalı katalog kayıtları.** Bir kayıt (açık depo, yıldız, ayna) tam baytları üzerinden yazarının AND kimliğiyle imzalanır; imza, yazarın Peer ID'sindeki açık anahtarla doğrulanır, bu yüzden aktaran biri kayıt uyduramaz ya da değiştiremez. Depo kaydının sahibi onu imzalayandır. Bir kayıt eskisinin yerine yalnızca daha büyük bir sıra numarasıyla geçer; kaldırma kayıtları da aynı şekilde imzalanır ve eski bir kopya depoyu geri getiremesin diye bir yıl tutulur; 10 dakikadan fazla ileri tarihli kayıtlar reddedilir.
- **Katalog sınırları.** Bir kayıt en çok 8 KiB'tır; adlar, açıklamalar ve konuların uzunluğu denetlenir ve denetim karakteri, satır ayırıcı ya da görünmez biçim karakteri (yön değiştiriciler, sıfır genişlikli boşluk, BOM) içeremezler: bir ad başkasını taklit edemez ya da ters görünemez. Katalog en çok 20.000 kayıt, yazar başına en çok 100 depo, 2.000 yıldız ve 200 ayna tutar; kendi kayıtların hiç düşmez. Gizlenen yazarların kayıtları ne saklanır ne aktarılır.
- **Projeyi açmak kısıtlıdır.** Bir projeyi yalnızca grubun kurucusu ya da bir yönetici yayınlayabilir ya da gizleyebilir ve kaydı yalnızca onu yayınlayan kimlik güncelleyebilir ya da gizleyebilir; bu yalnızca arayüzde değil, kaydın imzalandığı yerde denetlenir.
- **Doğrulanan klonlar.** Bir klon paketi yalnızca istendiği eşten, yalnızca o istek sürerken ve en çok 4 GiB'a kadar kabul edilir; başka her `projeacik-` dosyası sorulmadan reddedilir. İlk girdisi, istenen deponun sahibince imzalanmış kaydı ve istek kimliği olmalıdır; kaydın imzası, sahibi ve sıra numarası (bilinenden hiçbir zaman eski olamaz) tek bir nesne yazılmadan önce denetlenir. Her nesne hash'iyle doğrulanır, yalnızca kayıt, ağaç ve dosya nesneleri kabul edilir, açılmış boyut sınırlıdır ve kaydın dal ve etiket uçları bütün geçmişleriyle eksiksiz gelmelidir. Ağaçlardaki yollar `..`, `.git`, `:`, ters bölü, boş parça ya da denetim karakteri içeremez; böylece bir depo kendi klasörünün dışına yazamaz. Bir denetim tutmazsa yeni klon tümüyle silinir, güncelleme de hiçbir dalı değiştirmez.
- **Şifreli ayna içerik görmez.** Paketler üyenin bilgisayarında grup anahtarıyla şifrelenir; aynaya ne anahtar ne de anahtardan türeyen bir şey gider. Ayna bir grubu ancak sahibi kabul edince barındırır, yalnızca grubun güncel üyelerinden (AND'ın dosya aktarımının doğruladığı Peer ID'ye göre, grubun kotası içinde) yükleme alır ve yalnızca onlara sunar. Denetim iletileri yalnızca doğrudan gönderildiyse sayılır; üye listesi, sıfırlama ve bırakma isteği yalnızca grubun kurucusundan ya da yöneticilerinden. Üye bir demeti sormadan alır, ama yalnızca grubunun aynasından, yalnızca bir demet beklerken (en çok 10 dakika) ve en çok 4 GiB. İçindeki her paket grup anahtarıyla denetlenir: şifreli paketin içinde yazan yükleyen, aynanın kaydettiği yükleyenle aynı ve grubun üyesi olmalıdır; bir paket başka bir grubun projesine yazamaz. Ayna paketleri değiştiremez; yalnızca saklamayabilir ya da eski bir paketi yeniden sunabilir; bir üyenin dalının aynadan aldığından daha eski bir ucu yok sayılır.
- **Yalnızca kendi cihazların.** Cihaz eşitlemesi yalnızca AND'ın kendi cihazlar kanalında çalışır; kanal yalnızca aynı kimliğin özel anahtarını taşıdığını kanıtlamış cihazları bağlar ve uçtan uca şifreler; grubun anahtarı cihazdan yalnızca orada çıkar. Gelenler yine denetlenir: kimlikler, dal adları ve hash'ler doğrulanır, nesneler adlarına göre denetlenir, bir dal yalnızca ileri sarılır (yeniden yazılmaz) ve ancak grubun imza kuralı ve dal koruması izin veriyorsa; etkilenen dosyalarda kaydedilmemiş değişiklik olan çalışma klasörünün üzerine asla yazılmaz.
- **Aynalar depoyu değiştiremez.** Ayna yalnızca sahibin imzalı kaydını ve onun gösterdiği nesneleri aktarır; kendi ayna kaydını kendisi imzalar ve bu kayıt yalnızca depoyu sunduğunu söyler.

### Kalıcılık

Tüm veriler `AND_DATA_DIR/DeltaX/` altında yerel olarak saklanır — hiçbir şey merkezi bir sunucuya gönderilmez:

```
DeltaX/
  gruplar/<grupID>.json
  projeler/<projeID>/meta.json       (dallar, aktif dal, uzak dallar, etiketler, üyelere gönderilen uçlar, istek uçları ve sorun olayları, bağlı çalışma klasörünün yolu; bir klonda kaynağı ve aynalık durumu; öbür cihazlarının son eşitlemedeki dal uçları)
  projeler/<projeID>/GORULEN.json    (her sorun, istek ve sürümü en son ne zaman gördüğün; "yeni" işaretleri için)
  projeler/<projeID>/OLAYLAR.json    (sorun, istek ve sürüm olaylarının hash'leri, geliş sırasıyla; olayların kendisi nesne deposundadır)
  projeler/<projeID>/kontrol_guveni.json (bu bilgisayarda çalışmasını onayladığın checks.json içeriklerinin SHA-256'ları)
  projeler/<projeID>/nesneler/…      (içerik-adresli commit/ağaç/blob deposu, zlib ile sıkıştırılmış)
  projeler/<projeID>/DURUM_ONBELLEK.json (dosya boyutu/zamanı → hash önbelleği; silinirse yeniden oluşur)
  projeler/<projeID>/calisma/…       (varsayılan çalışma klasörü — proje kendi klasörüne bağlı değilse)
  projeler/<projeID>/SAKLANANLAR.json (saklanan değişiklikler; her biri bir kayıt nesnesidir)
  projeler/<projeID>/HAZIRLIK.json   (kayda hazırlanmış dosyalar, yalnızca bir şey hazırlanmışsa)
  projeler/<projeID>/ISLEM.json      (çakışmalı bir birleştirme, uygulama ya da tersine çevirme beklerken: türü, karşı taraf, çakışan dosyalar, önerilen mesaj; birleştirmede yanında MERGE_HEAD)
  bekleyen_davetler.json             (sana gelen, henüz yanıtlamadığın davetler)
  gonderilen_davetler.json           (senin gönderdiğin, yanıt bekleyen davetler)
  es_yetenekleri.json                (her üyenin DeltaX'inin paketlerde okuyabildiğini bildirdiği ekler, ör. delta)
  dm_imleci.json                     (AND'ın DM geçmişinde nereye kadar işlendiği)
  kimlik.json                        (adın ve Peer ID'n — komut satırı kayıtlarda yazar olarak kullanır)
  katalog.json                       (herkese açık katalog: alındığı gibi imzalı kayıtlar, her birinin geliş zamanı, gizlenen yazarlar)
  sifreli_ayna/baglantilar.json      (grupların şifreli aynalarıyla durumun: imleç, nesil, son eşitleme, onlara bırakılmayı bekleyen gönderimler)
  sifreli_ayna/gelen_istekler.json   (yanıtını bekleyen grup barındırma istekleri; 7 gün sonra düşer)
  sifreli_ayna/barindirilan/<grupID>/ (ayna olarak: grubun üyeleri, yöneticileri, nesli ve paket dizinini tutan durum.json ile şifreli paketler <n>.pack)
  cihazlar.json                      (aynı hesabın açık olduğu öbür cihazların: ad, platform, son eşitleme)
  silinen_gruplar.json               (çıktığın ya da kapattığın gruplar ve zamanı, 180 gün; başka bir cihaz onları geri getirmesin)
```

DeltaX grup mesajlarını AND'ın DM geçmişinden okur ve nereye kadar işlediğini `dm_imleci.json`'a yazar: kapalıyken gelen mesajlar bir sonraki açılışta sırayla işlenir, aynı mesaj iki kez işlenmez. İlk açılışta önceki mesajlar işlenmez. Geçmişi olmayan eski bir AND'da yalnızca açıkken gelen mesajlar alınır.

---

## Sınırlamalar

- **Kalabalık gruplar.** Üye listesi tek bir özel mesajla gider: yaklaşık 100 üyeden (adların uzunluğuna, dal kurallarına ve aynalara göre değişir) sonra davet ve üye güncellemeleri gönderilemez, DeltaX bunu bildirir.
- **Dosya aktarımı iki tarafın da çevrimiçi olmasını gerektirir.** Grup mesajları (davet, üye listesi, ayrılma, kapatma) çevrimdışı alıcıya bağlandığında iletilir ve DeltaX kapalıyken gelenler kaybolmaz; ama push paketi ve pull isteği ancak karşı taraf o an bağlıyken çalışır; grubun şifreli aynası varsa bu gerekmez (bkz. Şifreli ayna).
- **Şifreli ayna bütün paket saklar.** Aynaya bırakılan paketler dosyaları bütün taşır (delta yok) ve bir ayna grup başına en çok 2 GB saklar; dolunca sıfırlama üyelerin bildiklerini yeniden yüklemesini sağlar. AND'ın arka plan zamanlayıcısı yalnızca masaüstündeki AND'da çalışır: terminalde ya da telefonda çalışan bir ayna ya da üye, DeltaX açıkken eşitlenir.
- **AND'ın DM geçmişi sınırlıdır.** Geçmiş en fazla 300 makine mesajı tutar (insanların mesajlarından ayrı); DeltaX çok uzun süre kapalı kalırsa en eski grup mesajları düşebilir. Üye listesi bir sonraki güncellemede yeniden yakınsar.
- **Kurucu değişmez/devredilemez.** Yalnızca "yönetici" (yedek kurucu) ataması yapılabilir — bkz. Kullanım/"Yönetici ata". Kurucu gruptan "çıkamaz" — yalnızca grubu tamamen kapatabilir.
- **Yeniden adlandırma algılanmaz.** Taşınan ya da adı değişen bir dosya, birleştirmede bir silme ve bir ekleme sayılır; bir taraf dosyayı taşıyıp öbürü değiştirdiyse değişiklik eski yolda kalır. İkili dosyalarda çakışma bütün dosyadır.
- **Büyük dosyalar.** Anlık görüntüye dahil edilecek tekil dosyalar 200 MB, satır farkı için 16 MB ya da 1 milyon satır, gömülü düzenleyiciyle açılabilecek dosyalar için 2 MB sınırı vardır; üzerindekiler atlanır/bildirilir. İkili (binary) dosyaların satır farkı gösterilmez (harici bir editör/dosya yöneticisi kullanılabilir). Gömülü düzenleyici dosyanın satır sonlarını ve sekmelerini olduğu gibi korur; değiştirmeden geri yazamayacağı dosyaları (ikili ya da UTF-8 olmayan, satır sonları karışık ya da denetim karakterli dosyalar ve terminalde 10 000 satırdan uzunlar) açmaz.
- **Sembolik bağlantılar ve dosya izinleri saklanmaz.** Sembolik bağlantılar izlenmez; çalıştırılabilirlik izni (`chmod +x`) kayda girmez.
- **Telefonda klasör ve kontrol yok.** Bkz. Telefonda.
- **Klonlamak çevrimiçi bir eş gerektirir.** Açık bir depo ancak sahibi ya da aynalarından biri AND ağında çevrimiçiyken klonlanabilir ya da güncellenebilir. Katalog yalnızca çevrimiçi olan DeltaX'lere ulaşır; sen yokken yayınlanan kayıtlar, DeltaX'in eşlerinden istediğinde gelir. Klon deponun kayıtlarını, dallarını ve etiketlerini alır; sorunları, istekleri ve sürümleri sahibinin grubunda kalır.
- **Kendi cihazların aynı ağda eşitlenir.** AND öbür cihazlarını yerel ağda bulur; farklı ağlardaki cihazlar birbiriyle eşitlenmez (her biri üyelerin gönderdiklerini yine alır). DeltaX ikisinde de çalışıyor olmalıdır (masaüstünde AND'ın arka plan zamanlayıcısı onu açık tutar). Kayıtlar eşitlenir; çalışma klasöründeki kaydedilmemiş iş eşitlenmez. Bir grup iki cihazda aynı anda değiştirilirse sonraki değişiklik kazanır.

---

## Manifest

```json
{
  "name":        "DeltaX",
  "label":       "DeltaX",
  "version":     "2.20.0",
  "description": "Özel gruplar kurup kendi sürüm kontrol sistemiyle birlikte proje geliştirme — merkezi ağ dışında, yalnızca grup üyeleri arasında uçtan uca şifreli senkronizasyon",
  "author":      "AND",
  "permissions": ["dm", "file", "sign", "p2p", "background"],
  "schedule_seconds": 300,
  "category":    "development",
  "ui":          1,
  "web_ui":      "index.html",
  "requires":    []
}
```

İlk açılışta `dm` (grup mesajları), `file` (proje paketleri), `sign` (kayıtları kimliğinle imzalama), `p2p` (herkese açık katalog ve şifreli aynalar) ve `background` (2.13.0: masaüstündeki AND, DeltaX'i çalışır tutar ve şifreli ayna için `schedule_seconds`'ta bir uyandırır) izinlerini ister; eski bir DeltaX güncellenince AND yeni izni ayrıca sorar. `p2p` olmadan yalnızca Keşfet ve açık depolar kapalıdır; Keşfet bunun nedenini yazar. `ui`, AND masaüstünün DeltaX'i bileşenleriyle açmasını sağlar; `web_ui` zengin proje sayfasıdır (bkz. Zengin proje sayfası).

---

## Kaynak

Kaynak kod: [Eklentiler/DeltaX/](.). Eklenti `eklenti` paketidir: aşağıdaki yollar `eklenti/`
içindedir, `/` ile başlayanlar deponun kökündedir. Kökteki `main.go` yalnızca `eklenti.Main()`'i
çağırır; böylece AND'ın mobil uygulaması aynı paketi kendi sürecine katabilir (`eklenti.New`).

| Dosya | İçerik |
|-------|--------|
| `/main.go` | Program: `and-plugin-DeltaX`, `deltax` komut satırı ve `git-remote-and` (`eklenti.Main`'i çağırır) |
| `main.go` | Manifest (`Manifest`), giriş noktası (`Main`), stiller |
| `gomulu.go` | Telefonda AND'ın kendi sürecinde çalışma (`New`): kimlik bekleme ekranı, klasör ve kontrol sınırları, zengin sayfanın yazıldığı yer |
| `model.go` | Bubble Tea modeli, async komutlar, DM zarf işleme (`zarfIsle`) |
| `isleyiciler.go` | `Update`: mesaj türü başına işleyiciler; bir ekrana girilince özetini tazeler |
| `gecmis.go` | DM geçmişinden okuma, imleç, gönderilen davetlerin defteri |
| `istemci.go` | DeltaX'in kullandığı AND API'si (testlerde sahtesi kullanılır) |
| `keys.go` | Ekran bazlı klavye olayı işleyicileri |
| `view.go` | Ekranların görünümü (AND tasarım sistemi: başlık yolu, listeler, iki sütunlu paneller, diyaloglar) |
| `inceleme.go` | Kaydın değiştirdiği dosyalar ve farkları, değişikliği geri alma, uzak uçtaki yeni kayıt sayısı, fark katlama, göreli zaman |
| `store.go` | Grup/proje kalıcılığı |
| `vcs.go` | İçerik-adresli nesne deposu, dal/commit/diff/birleştirme, günlük araması |
| `fark.go` | Satır farkı (Myers, doğrusal bellek), ikili dosya tespiti |
| `birlestir.go` | Üç yönlü birleştirme (dosya ve satır düzeyinde, diff3), bekleyen birleştirme, iptal, uzaktakini alma |
| `cakisma.go` | Bir dosyanın çakışma işaretlerini bölgelere ayırma ve seçilen tarafları geri yazma |
| `cakisma_ekran.go` | Çakışma çözücü: terminal ekranı, masaüstü görünümü ve zengin sayfanın verisi |
| `delta.go` | İkili delta: bir nesnenin bir tabana göre kopyala/ekle komutlarıyla kodlanması ve sınır denetimiyle yeniden kurulması |
| `paket_delta.go` | Artımlı paketler: alıcının bildiği kayıtlardaki nesnelerin dışarıda bırakılması, delta girdileri, üyelerin bildirdiği yetenekler |
| `etiket.go` | Etiketler, etiketlerin gönderilmesi ve alınması, son kaydı düzeltme, günlük süslemeleri |
| `hazirlik.go` | Seçerek kaydetme: kayda hazırlama, hazırlıktan çıkarma, hazırlanandan ağaç |
| `sakla.go` | Saklama (stash), satır geçmişi (blame), günlük grafiği |
| `imza.go` | Kayıtların AND kimliğiyle imzalanması ve doğrulanması (Peer ID'den açık anahtar) |
| `dal_koruma.go` | Dal koruma kuralları: saklanmaları ve üye listesiyle yayılmaları, kayıtların, birleştirmelerin ve gelen uçların kurallara göre denetlenmesi, çalışma klasörüne dokunmadan ağaç birleştirme |
| `dal_koruma_ekran.go` | Terminaldeki dal koruma ekranı ve masaüstündeki penceresi |
| `istek_yontem.go` | Birleştirme isteği yöntemleri: birleştirme kaydı, sıkıştırma (ve sıkıştırma kaydının sonradan tanınması), ileri sarma |
| `istek_yontem_ekran.go` | Birleştirme yönteminin seçimi: terminal ekranı ve masaüstü penceresi |
| `kontrol.go` | DeltaX Kontrolleri: `.deltax/checks.json`'u okuma, içerik başına onay, kontrolleri bir kaydın geçici kopyasında süre sınırıyla çalıştırma, imzalı sonuç olayı ve rozet |
| `kontrol_surec_unix.go`, `kontrol_surec_windows.go`, `kontrol_surec_diger.go` | Bir kontrolü sistem kabuğuyla başlatma ve bütün alt süreçleriyle durdurma (Unix'te süreç grubu, Windows'ta `taskkill /T`) |
| `sifreli_ayna.go` | Şifreli ayna: denetim iletileri, şifreli paket ve demet biçimleri, aynanın deposu ve kotası, gelen istekler, yüklemenin hazırlanması ve demetin bütün denetimleriyle uygulanması |
| `sifreli_ayna_ag.go` | Modelde şifreli ayna: denetim iletileri, bırakma ve alma, üyelere sunum, dosya onayları, dönemli eşitleme ve arka plan zamanlayıcısı |
| `cihaz_esitle.go` | Kendi cihazlar eşitlemesi: özet, istek ve grup iletileri, projenin kaydını taşıyan paketler, kaydın uygulanması (ileri sarma, ayrışmada uzak uç, yeni ve silinen dallar), grubun değişme ve katılma zamanı, çıkılan gruplar, cihaz kaydı |
| `cihaz_ag.go` | Modelde kendi cihazlar eşitlemesi: cihaz listesi ve özet tiki, yoklama, yanıt kuralı, değişikliklerin ekrana yansıması, Cihazlarım kartı ve terminal satırı |
| `sifreli_ayna_ekran.go` | Şifreli ayna ekranları: grubun aynaları ve ayna ekleme, ana menüde barındırma, masaüstü bölümleri ve penceresi |
| `kontrol_ekran.go` | Arayüzde kontroller: terminalde `c` ve onay, masaüstünde kart, düğme ve onay penceresi, sonucu yayınlama |
| `cli_kontrol.go` | `deltax kontrol` ve `deltax istek kontrol` |
| `bakim.go` | Nesne sıkıştırma (gc), depo doğrulama (fsck), durum önbelleği |
| `depo.go` | Projeyi değiştiren işlemler (kayıt, dal, birleştirme): proje kilidi, diskten taze okuma |
| `cli.go` | Komut satırı (`deltax durum`, `kaydet`, `gunluk` …), kayıt gösterimleri, birleşik fark biçimi |
| `katalog.go` | Herkese açık katalog: imzalı kayıtlar (depo, yıldız, ayna), doğrulama, sınırlar, yerel depo, arama ve sayılar |
| `katalog_ag.go` | AND'ın eklenti P2P kanalında katalog: ileti kodlama, yayma, eksik kayıtları eşlerden isteme, gönderim kuyruğu |
| `acik_depo.go` | Projeyi herkese açmak: kaydını oluşturup imzalama, yetki denetimi, gizleme, dallar değişince yeniden imzalama |
| `kesfet_ekran.go` | Keşfet ve Görünürlük: terminal ekranları, masaüstü sayfası ve diyaloğu, onaylar |
| `acik_klon.go` | Açık depoyu klonlama: katalog kanalındaki istek ve yanıt, paketin hazırlanıp sunulması (sahip ve aynalar), gelen paketin denetlenip uygulanması, kaynaktan güncelleme, ayna kayıtları |
| `yildiz.go` | Yıldızlar ve fork'lar: imzalı yıldız kaydı, Keşfet'ten yıldızlama, yıldızladıkların süzgeci, bir deponun fork'ları ve fork'tan kaynağa geçiş |
| `klon_ekran.go` | Arayüzde klonlama: terminal ekranı ve masaüstü diyaloğu, Keşfet'teki klon satırları ve düğmeleri, kaynaktan güncelleme, Görünürlük'teki aynalık anahtarı |
| `katalog_cli.go` | `deltax katalog` |
| `crypto.go` | Grup sırrı AES-256-GCM şifreleme |
| `sync.go` | DM kontrol protokolü, paket oluşturma/uygulama, push/pull/davet/yönetici |
| `ignore.go` | Yok sayma kuralları (`.gitignore` sözdizimi) ve çalışma klasörünün taranması |
| `klasor.go` | Projeyi kullanıcının seçtiği klasöre bağlama ve klasör denetimi |
| `editor.go` | Gömülü dosya listeleme/okuma/yazma/silme |
| `export.go` | Projeyi `.zip` olarak dışa aktarma |
| `and_kopru.go` | Git köprüsü: Git deposunu içe aktarma, Git'e dışa aktarma, `and://` adresi ve `git-remote-and` uzak yardımcısı (clone, fetch, pull, push) |
| `ceviri.go` | Eklentinin metinlerinin çevirilerini (`ceviri.json`) gömer; arayüz AND'ın dilinde açılır |
| `/internal/dil/` | DeltaX'in kendi sözlüğü: AND'ınkiyle aynı `dil.T`/`dil.F`/`dil.N` çağrıları; DeltaX'in çevirileri AND'ın ortak kataloğuna girmez |
| `webui.go` | Zengin proje sayfası: `assets/ui`'nin gömülmesi ve yazılması, sayfanın ne zaman gösterileceği, klasik/zengin görünüm geçişi, sayfayla mesajlaşma |
| `webui_veri.go` | Sayfanın salt okunur istekleri: klasör içeriği, dosya, dal grafiği, kayıt, fark, etkinlik |
| `webui_konu.go` | Sayfanın Değişiklikler, Sorunlar, Çekme İstekleri ve Sürümler sekmeleri: listeler, ayrıntılar, satır yorumlu istek farkı ve sayfadaki eylemlerin klasik işleyicilerle yürütülmesi |
| `webui_metin.go` | Sayfanın AND'ın dilindeki metinleri (çoğul biçimleriyle) |
| `assets/ui/` | Sayfanın kendisi: `index.html`, `app.js` (sekmeler), `vurgu.js` (sözdizimi renklendirme), `md.js` (Markdown), `app.css` |
| `onizleme_test.go` | Sayfanın önizleme sunucusu (`onizleme` derleme etiketi): tarayıcıda gerçek modele bağlı örnek bir proje — `DELTAX_ONIZLEME=127.0.0.1:8765 go test -tags onizleme -run TestOnizleme ./Eklentiler/DeltaX/eklenti` |

---

## Sürüm Geçmişi

| Sürüm | Değişiklik |
|-------|------------|
| 2.20.0 | Kendiliğinden eşitleme sağlamlaştırıldı. Güvenlik: bir üye başka bir grubun projesini isteyemez; davetteki bozuk bir grup kimliği gruplar klasörünün dışına dosya yazdıramaz; bekleyen davetler ve ağdan açılan projeler sınırlıdır. Aynı kaydı birkaç üye duyurunca içerik yalnızca birinden iner, yanıt gelmezse sıradakinden istenir; en çok dört proje aynı anda çekilir. Çok projeli gruplarda davet ve duyurular AND'ın mesaj sınırına takılıp kaybolmaz; yeniden bağlanan üyeye aynı liste yeniden gönderilmez; birleştirmeyle ve komut satırıyla oluşan kayıtlar da duyurulur. Açık bir dosya sorusu üyelerin paketlerini bekletmez ve 30 saniyede kapanır. Arka plandaki gönderimler kullanıcının işlemini bitmiş göstermez; bildirimi gitmeyen paket gönderilmiş sayılır; adı "proje-" ile başlayan projeler yeniden adlandırılmaz; yarıda kalmış gönderimlerin geçici paketleri silinir |
| 2.19.0 | Yeni kayıtlar çevrimiçi üyelere duyurulur ve kendiliğinden çekilir; dal gerideyse ve çalışma klasörü temizse ileri sarılır. Zengin sayfa gelenleri canlı gösterir |
| 2.18.0 | Grup mesajları gelir gelmez işlenir (DM uyarıcısı); paketler daha hızlı hazırlanır; zaten alınmış bir kayıt için eski gönderim bildirimi gösterilmez |
| 2.17.1 | Gönderilecek paketler AND'ın veri klasörünün dışındaki kullanıcı önbelleğinde hazırlanır (AND veri klasöründen dosya göndermez) |
| 2.17.0 | Kendiliğinden eşitleme: çevrimiçi üyeler gruptaki projelerini birbirine duyurur, eksik projeler çekilir; grup görünümünde **Eşitle** düğmesi. Davet, gruptaki projelerin listesini taşır |
| 2.16.0 | Kendi cihazların: aynı hesabın aynı ağdaki cihazları grupları, projeleri, dalları, etiketleri, sorunları, istekleri ve sürümleri kendiliğinden eşitler (AND'ın kendi cihazlar kanalı, eklenti API 6); ayrışan dallar Uzak Dallar'da cihazın ucu olarak görünür. Giriş ekranında Şimdi eşitle'li Cihazlarım kartı, terminalde Cihazlar satırı ve **e**. Grup son değiştiği ve katıldığın anı hatırlar; çıkılan grup 180 gün hatırlanır |
| 2.15.0 | Zengin sayfa telefonda: küçük üst kısım, hep birleşik fark, kaydırılan kod satırları, parmağa göre düğme ve satırlar, hep görünen seçili sekme, 16 px yazı alanları (iOS yakınlaştırmaz). Bir kaydın imza satırındaki çift ✓ düzeltildi. Sayfa için önizleme sunucusu (`onizleme_test.go`) |
| 2.14.0 | Telefonda: AND'ın Android ve iOS uygulamaları DeltaX'i kendi süreçlerinde çalıştırır (kod `eklenti` paketine taşındı; `eklenti.New`). Orada projeler DeltaX'in kendi klasöründe durur, klasör işlemleri, dışa aktarma ve kontroller kapalıdır, zengin sayfa AND'ın veri klasörüne yazılır. DeltaX'in çevirileri artık AND'ın ortak kataloğuna girmez (kendi sözlüğü, `internal/dil`) |
| 2.13.0 | Şifreli ayna: sürekli açık duran bir DeltaX, grubun paketlerini grup anahtarıyla şifreli olarak, anahtarı hiç almadan saklar ve sonradan açılan üyelere iletir. Kurucu ya da bir yönetici onu Peer ID'siyle ekler (grup panelinde `a` › `n`), sahibi Ana menü › **Şifreli ayna**'da kabul eder; herkese gönderim değişikliği oraya da bırakır, üyeler aynayla 5 dakikada bir, AND'ın arka plan zamanlayıcısı DeltaX'i uyandırınca (yeni `background` izni) ya da `e` ile eşitlenir |
| 2.12.0 | Zorunlu kontroller: korumalı bir dal kontrollerin geçmesini isteyebilir (dal koruması ekranında `c`, masaüstü penceresinde **Birleşmeden önce kontroller geçmeli**); böyle bir istek ancak son kaydındaki rozet geçti derse birleşir. İstek listeleri ✓/✗ gösterir; `.deltax/checks.json`'u değiştiren istek inceleyenlerini uyarır |
| 2.11.0 | DeltaX Kontrolleri: proje testlerini ve denetimlerini `.deltax/checks.json`'da tanımlar; bir istekte `c` (masaüstünde **Kontrolleri çalıştır**, `deltax istek kontrol`) bunları bilgisayarında isteğin ucunun geçici bir kopyasında çalıştırır ve imzalı bir ✓/✗ sonucu ekler; sonuç istekte ve zengin sayfanın listesinde rozet olarak görünür. Bir checks.json ancak komutlarını onayladıktan sonra çalışır (değişince yeniden sorulur), çıktı bilgisayarında kalır; `deltax kontrol` kontrolleri betikler ve git kancaları için çalışma klasöründe çalıştırır |
| 2.10.0 | Yıldızlar ve fork'lar: Keşfet'te `y` (masaüstünde **Yıldızla**) bir depoyu AND kimliğinle imzalanan bir kayıtla yıldızlar ya da yıldızı kaldırır; `f` (**Yıldızladıkların** süzgeci, `deltax katalog --yildizli`) yalnızca yıldızladığın depoları gösterir. Fork'lar listede işaretlenir, bir fork'un ayrıntısı kaynağına götürür (`u`, **Kaynağı aç**), bir deponun ayrıntısı da fork'larını listeler |
| 2.9.0 | Açık depoları klonlama: Keşfet'te `k` (masaüstünde **Klonla**) bir depoyu bütün dalları ve etiketleriyle sahibinden ya da bir aynadan, gruplarından birinin yeni bir projesine alır; her şey yazılmadan önce sahibin imzalı kaydıyla karşılaştırılır, istenmeyen paket reddedilir. Klon kaynağını hatırlar (proje başlığında ve Görünürlük'te görünür) ve yenileri **Kaynaktan güncelle** ile (Keşfet'te `k`, Uzak Dallar'da `g`) Kaynak adlı uzak dallar olarak alır. Klonlayanlar ayna olabilir (varsayılan olarak açık) ve sahibi yokken depoyu sunar; yayınlanan bir klon çatal olarak listelenir |
| 2.8.0 | Açık depolar ve Keşfet: grubun kurucusu ya da bir yönetici bir projeyi, her DeltaX'in AND'ın eklenti P2P kanalı üzerinden paylaştığı kataloğa yayınlar (proje panelinde `y`, masaüstünde Görünürlük). Kayıt sahibince imzalanır, dal ve etiket uçlarını taşır, onlar değişince kendini günceller ve yeniden gizlenebilir; Keşfet (ana menü, masaüstü giriş ekranında bir kart, `deltax katalog`) adda, açıklamada, dilde ve konuda arar, etkinliğe, yıldıza ya da ada göre sıralar ve bir yazarı gizleyebilir. AND'ın yeni `p2p` iznini ister |
| 2.7.0 | Büyük depolar için daha küçük paketler: gönderim ve çekme yalnızca alıcıda olmayanı taşır — eskiden ilkinden sonraki her paket anlık görüntünün değişmeyen bütün dosyalarını da taşıyordu — ve değişen bir dosya, alıcıdaki sürümüne göre ikili delta olarak gider; delta yalnızca DeltaX'i deltayı okuyabildiğini bildiren üyelere gider (eski sürümler bütün dosya almaya devam eder) |
| 2.6.0 | GitHub'daki birleştirme düğmesi gibi istek birleştirme yöntemleri: birleştirme kaydı oluştur (varsayılan), sıkıştırarak birleştir (mesajı isteğin kayıtlarının mesajlarını taşıyan tek kayıt; her üyede birleşmiş tanınır, içeriği tam olarak birleşimse korunan dala da girer) ya da ileri sar; terminalde `b` seçimi açar, masaüstünde pencere, zengin sayfada Birleştir'in yanında seçim, komut satırında `deltax istek birlestir --sikistir/--ileri`. Görsel çakışma çözücü: birleştirme, kayıt uygulama ya da tersine çevirme sırasında bir dosyanın her çakışma bölgesi yerel taraf, uzak taraf ya da ikisi alınarak çözülür (Değişiklikler'de `z`, masaüstünde ve zengin sayfada **Çöz**); seçilmeyen bölgelerin işaretleri kalır |
| 2.5.0 | Dal koruması: grubun kurucusu ya da bir yönetici bir dalı korur (Dallar'da `p`, masaüstünde düğme ve pencere, zengin sayfada Ayarlar); korunan dal silinemez, geçmişi yeniden yazılamaz ve birleştirme isteği, belli sayıda onay (0–10) ve grup üyelerinin imzaladığı kayıtlar isteyebilir. Kurallar üye listesiyle yayılır ve her üye onları kaydederken, birleştirirken, çekerken ve Git push alırken uygular; istekler hâlâ gereken onayları gösterir |
| 2.4.0 | Zengin proje sayfası klasik görünüm yerine kendi Değişiklikler (hazırla, geri al, kaydet, sakla), Sorunlar ve Çekme İstekleri (zaman çizelgesi, yorumlar, etiketler ve atananlar, farkta satır yorumu, onaylama ve birleştirme) ve Sürümler sekmelerini aldı; sayfa yeni projeyi Kod ile açar, klasik görünümden dönünce sekmesini hatırlar. Düzeltmeler: formların kaydet düğmesi kaydın "Kaydet"i yerine "Değişiklikleri kaydet" der; sorunların açık/kapalı durumu çevrilir; ileri sarılarak birleşen bir istek kayıt göstermiyor ve "dosya değiştirmiyor" diyordu — istek artık her zaman birleştirme kaydıyla birleşir, birleşme sonraki bir kayıtta fark edilse de isteğin tabanı bulunur, ileri sarmalar onu yapan bilgisayarda hatırlanır |
| 2.3.0 | Masaüstünde kod barındırma siteleri gibi düzenlenmiş zengin proje sayfası: Kod (sözdizimi renklendirme, README), Geçmiş (dal grafiği, yan yana fark), Etkinlik (yıllık ısı haritası) ve Ayarlar (`and://` adresi, git ile klonlama); klasik görünüme geçiş. Masaüstünde kayıt, dal değişimi ya da çekmeden sonra proje özeti tazelenir |
| 2.2.0 | "düzeltir #no" diyen kayıt mesajı sorunu kapatır; yeni sorun, istek ve sürümler için bildirimler ve "yeni" sayaçları; kodda arama (`deltax ara`, kod gezgininde `/`, masaüstünde arama kutusu); isteklerde satıra yorum; süzgeçli etiketler ve atananlar; masaüstünde dal günlüğü, grafik, kayıt uygulama ve satır geçmişi; imzasız kayıt ve olayları reddeden grup kuralı. Masaüstünde Markdown (README, sorun ve istek metinleri, yorumlar, sürüm notları). Alt klasörlerdeki `.gitignore` dosyaları okunur; kayıtlı bir dosya bir yok sayma kuralına uysa da izlenir (`deltax izlemeyi-birak` izlemeyi bırakır). Düzeltmeler: gömülü düzenleyiciler artık dosyayı değiştirmez (terminal düzenleyicisi sekmeleri boşluğa çeviriyor, CRLF satır sonlarını ikiye katlıyor, 10 000 satırdan sonrasını kesiyor ve 99 satırdan uzun dosyaya satır ekleyemiyordu; masaüstü düzenleyicisi CRLF dosyayı LF kaydediyor, ikili dosyayı bozabiliyordu); imzasız istek onaylanamaz (açan kendi isteğini onaylayabiliyordu); imzalar libp2p'siz doğrulanır (eklenti yaklaşık 6,5 MB küçüldü) |
| 2.1.0 | GitHub gibi: sorunlar (açma, yorumlama, kapatma, yeniden açma; `deltax sorun`) ve birleştirme istekleri (hedef dala göre kayıtlar, değişen dosyalar ve fark, onay, birleştirme, otomatik güncelleme ve "birleşti" durumu; `deltax istek`), kod gezgini (herhangi bir dal, etiket ya da kayıt, girdi başına son kayıt, README; `deltax agac`, `deltax goster kayıt:yol`), sürümler (etiket + önceki sürümden bu yana kayıtlardan oluşan notlar, kaynak kodu .zip; `deltax surum`, `deltax arsiv`) ve etkinlik sayfası (katkıda bulunanlar, haftalık kayıtlar, son etkinlik; `deltax etkinlik`) masaüstünde, terminalde ve komut satırında; isteklerin kayıtlarıyla birlikte şifreli paketlerle giden, çevrimiçi üyelere hemen ulaşan imzalı olaylar |
| 2.0.0 | git gibi: proje kullanıcının kendi klasöründe çalışır (`.gitignore` okunur, dal geçişi izlenmeyen dosyalara dokunmaz); `deltax` komut satırı (durum, fark, kaydet, günlük, dal, geçiş, birleştirme, etiket, saklama, satır geçmişi, kayıt uygulama, tersine çevirme, sıkıştırma, doğrulama); satır düzeyinde üç yönlü birleştirme (diff3), iptal ve uzaktakini alma; Myers farkı (2000 satır sınırı kalktı, ikili dosya tespiti); seçerek kaydetme, etiketler, son kaydı düzeltme, günlük grafiği; kayıtlar yazarın AND kimliğiyle imzalanır (`sign` izni, AND API 3); nesneler sıkıştırılır, durum değişmeyen dosyaları yeniden okumaz |
| 1.8.0 | Arayüz kipi: AND masaüstünde DeltaX AND'ın bileşenleriyle açılır |
| 1.7.1 | Durum dosyaları ve çalışma klasörü atomik yazılır: kayıt sırasında çökme ya da elektrik kesilmesi grup, proje ve nesne dosyalarını bozmaz |
| 1.7.0 | Arayüz AND'ın dilinde (6 dil) |
| 1.6.0 | Yeni görünüm: AND tasarım sistemi (başlık yolu, etkin dal, seçim çubuklu ve pencereli listeler, ana menüde özet ve son kayıtlar, grup panelinde projeler ve üyeler yan yana, proje panelinde durum kartı ve kısayollu işlemler). Kaydın ayrıntısı ve kayıttaki dosya farkı, kayıttan dal açma, değişikliği geri alma, dal silme, uzak uçlarda birleştirilmemiş kayıt sayısı, çevrimiçi herkesten çek isteme, davette bağlı AND düğümü önerileri, katlanmış farklar. Yeni ya da silinen dosyanın farkında çıkan sahte boş satır düzeltildi |
| 1.5.0 | Grup mesajları kaçırılmaz: gelenler AND'ın DM geçmişinden okunur (kapalıyken gelenler açılışta işlenir), grup durumunu değiştirenler giden kutusuyla gider; gönderilen davetler diskte tutulur (30 gün), ret bildirilir; eski pull istekleri yanıtlanmaz; davet ederken Peer ID biçimi, kendini ve mevcut üyeyi davet etme denetlenir; makine mesajları Özel Chat'te ve AND'ın okunmamış sayısında görünmez |
| 1.3.0 | Eklenti adı **ANDSnap**'den **DeltaX**'e değiştirildi (dizin, manifest, veri klasörü `AND_DATA_DIR/DeltaX/` dahil) |
| 1.2.0 | Eklenti adı **proje_ag**'den **ANDSnap**'e değiştirildi (dizin, manifest, veri klasörü `AND_DATA_DIR/ANDSnap/` dahil) |
| 1.1.0 | `.projeagignore`, yönetici (yedek kurucu) ataması, gömülü dosya düzenleyici, günlükte arama, projeyi `.zip` olarak dışa aktarma, AND temasını otomatik uygulama, ana menüde `esc` ile çıkış |
| 1.0.0 | İlk sürüm — gruplar, kendi sürüm kontrol sistemi, uçtan uca şifreli P2P push/pull/birleştirme |
