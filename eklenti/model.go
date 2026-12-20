package eklenti

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/pluginapi"
	"github.com/lucian95511/and/ui"
)

// ─── Ekranlar ──────────────────────────────────────────────────────────────

type ekran int

const (
	ekAnaMenu ekran = iota
	ekKimlik
	ekGrupListesi
	ekGrupOlustur
	ekGrupPaneli
	ekUyeDavet
	ekDavetler
	ekProjeOlustur
	ekProjePaneli
	ekDurum
	ekCommitMesaj
	ekGunluk
	ekDallar
	ekYeniDal
	ekKayit
	ekDiff
	ekGonderSecim
	ekUzakDallar
	ekPullIste
	ekDosyaOnay
	ekOnay
	ekYoneticiSecim
	ekDosyaListesi
	ekYeniDosya
	ekDosyaDuzenle
	ekDisaAktar
	ekYardim
	ekKlasorDegistir
	ekEtiketOlustur
	ekSorunlar
	ekSorun
	ekSorunOlustur
	ekSorunYorum
	ekIstekler
	ekIstek
	ekIstekOlustur
	ekGezgin
	ekGezginDosya
	ekGezginRef
	ekSurumler
	ekSurum
	ekSurumOlustur
	ekEtkinlik
	ekGezginAra
	ekGezginSonuc
	ekIstekSatirYorum
	ekKonuEtiket
	ekGrafik
	ekDalKoruma
	ekIstekYontem
	ekCakisma
	ekKesfet
	ekKesfetDepo
	ekAcikDepo
	ekKlon
	ekSifreliAynalar
	ekAynaEkle
	ekAynaBarindir
)

// kisayol, ? yardım kutusunda gösterilen tek bir klavye kısayolunu tanımlar.
type kisayol struct {
	tus      string
	aciklama string
}

// onayTipi, genel onay ekranının (ekOnay) hangi yıkıcı işlem için gösterildiğini belirtir.
type onayTipi int

const (
	onayGrupCikKapat onayTipi = iota
	onayDalDegistir
	onayBirlestir
	onayGeriAl            // çalışma klasöründeki bir değişikliği geri al (m.geriAlYol)
	onayDalSil            // bir dalı sil (m.dallar[m.dalIdx])
	onayBirlesmeIptal     // bekleyen işlemi (birleştirme, uygulama, tersine çevirme) iptal et
	onayTersineCevir      // açık kaydı (m.kayit) tersine çevir
	onayUygula            // açık kaydı (m.kayit) etkin dala uygula (cherry-pick)
	onayKorumaKaldir      // dalın korumasını kaldır (m.koruma)
	onayYazarGizle        // Keşfet'te açık deponun yazarını gizle
	onayGizlemeleriKaldir // Keşfet'te gizlenen bütün yazarları göster
	onayAcikYayinla       // projeyi herkese aç (m.acik.taslak)
	onayAcikGizle         // projenin yayınını kaldır
	onayKontrol           // isteğin checks.json komutlarını onayla ve çalıştır (m.kontrol.bekleyen)
	onayAynaKaldir        // şifreli aynayı gruptan çıkar (m.sa.secili)
	onayAynaSifirla       // şifreli aynanın sakladıklarını sil (m.sa.secili)
	onayBarindirmaBirak   // bu düğümün barındırdığı grubu bırak (m.sa.secili)
)

// bekleyenDavet, kabul edilmemiş bir grup davetidir. store.go'daki
// davetleriKaydet/davetleriYukle ile diske de yazılır — eklenti kapatılıp
// yeniden açılsa (ya da AND yeniden başlasa) bile davet kaybolmaz.
type bekleyenDavet struct {
	GrupID       string       `json:"grup_id"`
	GonderenPeer string       `json:"gonderen_peer"`
	Payload      davetPayload `json:"payload"`
}

// ─── tea.Msg tipleri ─────────────────────────────────────────────────────────

type dmPollResultMsg struct {
	msgs []pluginapi.DMMsg
	err  error
}
type filePollResultMsg struct {
	msgs []pluginapi.FileMsg
	err  error
}
type consentPollResultMsg struct {
	reqs []pluginapi.FileConsentReq
	err  error
}
type peersResultMsg struct {
	peers []pluginapi.PeerInfo
	err   error
}
type basitSonuc struct {
	islem string
	err   error
}
type grupOlusturSonucu struct {
	grup Grup
	err  error
}
type kabulSonucu struct {
	grup Grup
	err  error
}
type projeOlusturSonucu struct {
	proje Proje
	err   error
}
type klasorDegistirSonucu struct {
	projeID string // bkz. commitSonucu'nun doc yorumu
	proje   Proje
	degisim klasorDegisimi
	err     error
}
type durumSonucu struct {
	projeID  string // bkz. commitSonucu'nun doc yorumu
	durum    DurumSonucu
	birlesme birlesmeDurumu
	hazir    map[string]hazirGirdi
	saklanan int
	err      error
}

// birlesmeDurumu, bekleyen (çakışmalı) bir birleştirmenin arayüzdeki hâlidir.
type birlesmeDurumu struct {
	var_       bool
	tur        islemTuru
	catismalar []string // çakışan yollar
	isaretli   []string // hâlâ çakışma işareti taşıyanlar
	mesaj      string   // önerilen kayıt mesajı
}

// birlesmeIslemSonucu, Değişiklikler ekranındaki birleştirme işlemlerinin
// (iptal, uzaktaki sürümü alma) sonucudur.
type birlesmeIslemSonucu struct {
	projeID string
	iptal   bool // true: birleştirme iptal edildi; false: yol için uzaktaki sürüm alındı
	yol     string
	err     error
}
type commitSonucu struct {
	// projeID, bu sonucun HANGİ proje için hesaplandığını taşır. Update()
	// bunu m.aktifProje.ID ile karşılaştırır: kullanıcı bu async işlem
	// sürerken (m.pending==true iken gezinme tuşları pending'i kontrol
	// etmediğinden) başka bir projeye geçmişse, sonuç artık m.aktifProje'ye
	// ait değildir — projeID kontrolü olmadan eski sonuç yanlışlıkla
	// ŞİMDİKİ (farklı) projeye yazılıp diske kaydedilirdi.
	projeID string
	hash    string
	atlanan int
	err     error
}
type gunlukSonucu struct {
	girdiler []LogGirdisi
}
type dalDegistirSonucu struct {
	projeID string // bkz. commitSonucu'nun doc yorumu
	dal     string
	// engeller: geçiş, bu dosyalardaki kaydedilmemiş değişiklikleri
	// kaybettireceği için yapılmadı (bkz. dalGecisEngelleri).
	engeller []string
	err      error
}
type diffSonucu struct {
	satirlar []DiffSatiri
	err      error
}
type pushSonucu struct {
	hedefAd     string
	nesneSayisi int
	err         error
}
type birlestirSonucu struct {
	projeID  string // bkz. commitSonucu'nun doc yorumu
	bilgi    birlestirmeBilgisi
	uzakHash string
	err      error
}
type grupCikKapatSonucu struct {
	kapatildi bool // true: kurucu grubu kapattı, false: üye gruptan çıktı
	agHatasi  error
	err       error
}
type dosyaListesiSonucu struct {
	liste []string
	err   error
}
type dosyaAcSonucu struct {
	rel    string
	icerik string
	err    error
}
type dosyaKaydetSonucu struct {
	err error
}
type dosyaSilSonucu struct {
	rel string
	err error
}
type disaAktarSonucu struct {
	yol string
	err error
}

// projeOzeti, proje panelinin üst kartıdır: aktif dalın son kaydı,
// çalışma klasörünün durumu ve her uzak uçta yerelde olmayan kayıt sayısı.
type projeOzeti struct {
	projeID string
	// bas, özetin hesaplandığı etkin dal ucudur (bkz. projeOzetiGeldi).
	bas      string
	son      *LogGirdisi
	durum    DurumSonucu
	uzakYeni map[string]int
	hata     string
}

type projeOzetiSonucu struct{ ozet projeOzeti }

// kayitDetayi, Günlük'te açılan bir kaydın ayrıntısıdır.
type kayitDetayi struct {
	hash          string
	commit        Commit
	degisiklikler []DosyaDegisikligi
	idx           int
	etkinDalda    bool // kayıt etkin dalın geçmişinde (uygulanamaz)
}

type kayitSonucu struct {
	projeID string
	detay   kayitDetayi
	err     error
}

type geriAlSonucu struct {
	projeID string
	yol     string
	err     error
}

// sonKayit, ana menüdeki "Son kayıtlar" listesinin bir satırıdır.
type sonKayit struct {
	grup, proje     string
	grupID, projeID string
	LogGirdisi
}

type sonKayitlarSonucu struct{ kayitlar []sonKayit }

// ─── Model ────────────────────────────────────────────────────────────────────

type model struct {
	client   istemci
	identity pluginapi.IdentityInfo
	dataDir  string

	// kat, açık depoların yerel kataloğu; katAg onun ağ durumu (bkz.
	// katalog.go, katalog_ag.go). Testlerin kurduğu modellerde nil olabilir.
	kat   *katalog
	katAg *katalogAgi
	// sa, şifreli aynanın durumudur (bkz. sifreli_ayna_ag.go).
	sa *sAyna
	// cihaz, kendi cihazlar eşitlemesinin durumudur (bkz. cihaz_ag.go).
	// Testlerin kurduğu modellerde nil olabilir.
	cihaz *cihazDurumu
	// kontrol, isteklerin kontrollerinin (yerel CI) çalışma durumu (bkz.
	// kontrol_ekran.go). Testlerin kurduğu modellerde nil olabilir.
	kontrol *kontrolEkrani
	// kesfet, Keşfet ekranının; acik, projenin görünürlük ekranının durumu
	// (bkz. kesfet_ekran.go).
	kesfet kesfetDurumu
	acik   acikFormu
	// klon, açık depoyu klonlama ekranının durumudur (bkz. klon_ekran.go).
	klon klonFormu

	ekran   ekran
	w, h    int
	notice  string
	isErr   bool
	pending bool

	menuIdx int

	gruplar        []Grup
	grupIdx        int
	aktifGrup      *Grup
	grupAdIn       textinput.Model
	grupAramaAktif bool
	grupAramaIn    textinput.Model

	uyeDavetIn textinput.Model

	bekleyenDavetler []bekleyenDavet
	davetIdx         int

	// gonderilenDavetler: mDavetYanit işleyicisi bir "kabul"ü yalnızca
	// gerçekten davet edilmiş bir eşten gelirse uygular (bkz. davetDefteri).
	gonderilenDavetler davetDefteri

	// imlec: DM geçmişinde nereye kadar işlendiği (bkz. gecmis.go).
	imlec      dmImleci
	canliDMKip bool

	projeler   []Proje
	projeIdx   int
	aktifProje *Proje
	projeAdIn  textinput.Model
	// klasorIn: projenin çalışma klasörü (yeni projede ikinci alan, Çalışma
	// Klasörü ekranında tek alan); projeOdak, yeni proje ekranında odaktaki
	// alandır (0 ad, 1 klasör).
	klasorIn  textinput.Model
	projeOdak int

	projePanelIdx int

	durum DurumSonucu
	// durumProje, durum alanlarının (durum, birlesme, hazir, saklanan) hangi
	// projenin olduğudur (zengin sayfa eski bir projenin durumunu göstermesin).
	durumProje string
	durumIdx   int
	geriAlYol  string
	// birlesme: Değişiklikler ekranı açıldığında okunan bekleyen birleştirme.
	birlesme birlesmeDurumu
	// hazir: kayda hazırlanmış yollar (bkz. hazirlik.go).
	hazir map[string]hazirGirdi
	// saklanan: saklanmış değişiklik sayısı (bkz. sakla.go).
	saklanan int

	// ozet: proje panelinin üst kartı (bkz. projeOzetiCmd); nil iken hesaplanıyor.
	ozet *projeOzeti
	// projeSonKayit: grup panelinde her projenin son kaydı (proje ID → kayıt).
	projeSonKayit map[string]LogGirdisi
	// sonKayitlar: ana menüdeki, tüm projelerin en yeni kayıtları.
	sonKayitlar []sonKayit
	// esler: bağlı eşler (davet ekranında AND düğümleri önerilir).
	esler    []pluginapi.PeerInfo
	oneriIdx int

	commitMsgIn textinput.Model

	gunluk           []LogGirdisi
	gunlukIdx        int
	gunlukAramaAktif bool
	gunlukAramaIn    textinput.Model
	kayit            kayitDetayi

	yeniDalIn textinput.Model
	// etiketIn, etiketMesajIn: açık kayda (m.kayit) konacak etiketin adı ve
	// (masaüstünde) isteğe bağlı mesajı.
	etiketIn      textinput.Model
	etiketMesajIn textinput.Model
	dalIdx        int
	dallar        []string
	// dalSon: Dallar ekranında her dalın son kaydı.
	dalSon map[string]LogGirdisi
	// dalKaynak: yeni dalın başlayacağı kayıt; boşsa aktif dalın son kaydı.
	dalKaynak string
	koruma    korumaTaslagi // dal koruması ekranında düzenlenen kural
	// cakisma, çakışma çözücüde açık dosyadır (bkz. cakisma_ekran.go).
	cakisma cakismaTaslagi

	diffVP      viewport.Model
	diffBaslik  string
	diffGeri    ekran
	diffEklenen int
	diffSilinen int

	pushIdx   int
	pullIdx   int
	uyelerHar []Uye // aktif grubun kendisi hariç üyeleri (push/pull hedef listesi)

	yoneticiHar []Uye
	yoneticiIdx int

	cevrimici map[string]bool

	uzakAnahtarlari []string
	uzakIdx         int

	pendingConsent *pluginapi.FileConsentReq
	onayOnceki     ekran

	sonCatismalar []string

	dosyaListesi    []string
	dosyaIdx        int
	dosyaSilOnayi   string // 'd' ikinci kez basılana kadar silme onayı bekleyen dosya
	dosyaDuzenleYol string
	// dosyaDuzenleBicim: açık dosyanın düzenleyicideki metnini dosyaya geri
	// çevirme biçimi (satır sonu, sekme işareti; bkz. duzenlemeyeHazirla).
	dosyaDuzenleBicim duzenlemeBicimi
	dosyaDuzenleTA    textarea.Model
	yeniDosyaIn       textinput.Model

	disaAktarIn textinput.Model

	spinner spinner.Model

	yardimGeriEkran ekran

	onayTip       onayTipi
	onayGeriEkran ekran

	// arayuzKipi: DeltaX AND masaüstünde arayüz kipinde çalışıyor (bkz.
	// arayuz.go); AND'ın merhaba mesajıyla açılır.
	arayuzKipi bool
	// arayuzSurum: AND'ın merhabada bildirdiği arayüz protokolü sürümü.
	arayuzSurum int
	// web: zengin proje sayfasının (Web UI) durumu (bkz. webui.go).
	web        webDurumu
	webVeriRev uint64
	// gomulu: DeltaX AND'ın kendi sürecinde (telefonda) çalışıyor; klasör
	// işlemleri ve kontrol çalıştırma kapalıdır (bkz. gomulu.go).
	gomulu bool
	// sonSekme: arayüzde proje görünümünün son açılan sekmesi (ekDurum,
	// ekGunluk…); proje yeniden açılınca ya da bir işlemden sonra o açılır.
	sonSekme ekran
	// diffSatirlar: son farkın satırları (arayüz farkı kendisi çizer).
	diffSatirlar []DiffSatiri
	// duzenleyiciIcerik: arayüzdeki düzenleyicide açık dosyanın metni
	// (duzenlemeyeHazirla'dan geçmiş: satır sonları "\n").
	duzenleyiciIcerik string

	// sorun: sorunlar ekranlarının durumu (bkz. sorun_ekran.go).
	sorun sorunDurumu
	// gezgin: kod gezgininin durumu (bkz. gezgin_ekran.go).
	gezgin gezginDurumu
	// surum: sürüm ekranlarının durumu (bkz. surum_ekran.go).
	surum surumDurumu
	// etkinlik: etkinlik sayfasının durumu (bkz. etkinlik_ekran.go).
	etkinlik etkinlikDurumu
	// gorulen: etkin projede görülen konu/sürüm etkinlikleri; projeYeni:
	// grup panelinde projelerin yeni etkinlik sayıları (bkz. gorulen.go).
	gorulen   gorulenKayit
	projeYeni map[string]int
	// arama: kod gezginindeki arama (bkz. arama_ekran.go).
	arama aramaDurumu
	// gunlukDal: Günlükte gösterilen dal (boş: etkin dal); grafik: dal
	// grafiğinin metni (bkz. gecmis_ekran.go).
	gunlukDal          string
	grafik             string
	sonProjeListeYanit map[string]time.Time
	sonOtomatikCek     map[string]time.Time
	sonGrupEsitle      map[string]time.Time
}

func newModel(c istemci, id pluginapi.IdentityInfo, dataDir string) model {
	grupAdIn := textinput.New()
	grupAdIn.Placeholder = dil.T("Grup adı…")
	grupAdIn.CharLimit = 80

	grupAramaIn := textinput.New()
	grupAramaIn.Placeholder = dil.T("Ara (grup/kurucu adı)…")
	grupAramaIn.CharLimit = 100

	uyeDavetIn := textinput.New()
	uyeDavetIn.Placeholder = dil.T("Davet edilecek kişinin peer ID'si (12D3Koo…)")
	uyeDavetIn.CharLimit = 128

	projeAdIn := textinput.New()
	projeAdIn.Placeholder = dil.T("Proje adı…")
	projeAdIn.CharLimit = 80

	klasorIn := textinput.New()
	klasorIn.Placeholder = dil.T("Klasörün tam yolu (boş: DeltaX'in kendi klasörü)…")
	klasorIn.CharLimit = 400

	commitMsgIn := textinput.New()
	commitMsgIn.Placeholder = dil.T("Kayıt (commit) mesajı…")
	commitMsgIn.CharLimit = 200

	yeniDalIn := textinput.New()
	yeniDalIn.Placeholder = dil.T("Yeni dal adı…")
	yeniDalIn.CharLimit = 60

	etiketIn := textinput.New()
	etiketIn.Placeholder = dil.T("Etiket adı (ör. v1.0)…")
	etiketIn.CharLimit = 60
	etiketMesajIn := textinput.New()
	etiketMesajIn.CharLimit = 200

	yeniDosyaIn := textinput.New()
	yeniDosyaIn.Placeholder = dil.T("Göreli dosya yolu (ör. src/ana.go)…")
	yeniDosyaIn.CharLimit = 240

	gunlukAramaIn := textinput.New()
	gunlukAramaIn.Placeholder = dil.T("Ara (mesaj/yazar/hash)…")
	gunlukAramaIn.CharLimit = 100

	disaAktarIn := textinput.New()
	disaAktarIn.Placeholder = dil.T("Hedef klasör…")
	disaAktarIn.CharLimit = 300
	disaAktarIn.SetValue(varsayilanDisaAktarKlasoru())

	dosyaDuzenleTA := textarea.New()
	dosyaDuzenleTA.ShowLineNumbers = true
	// Varsayılan MaxHeight (99) satır sayısını da sınırlar: daha uzun bir
	// dosyada Enter yeni satır açmazdı.
	dosyaDuzenleTA.MaxHeight = 0

	sp := spinner.New(spinner.WithSpinner(spinner.Dot))

	// Giriş kutuları ve düzenleyici AND'ın etkin temasıyla çizilir.
	for _, in := range []*textinput.Model{&grupAdIn, &grupAramaIn, &uyeDavetIn, &projeAdIn, &klasorIn, &commitMsgIn, &etiketIn, &etiketMesajIn,
		&yeniDalIn, &yeniDosyaIn, &gunlukAramaIn, &disaAktarIn} {
		ui.StyleInput(in)
	}
	ui.StyleTextarea(&dosyaDuzenleTA)

	return model{
		client:             c,
		identity:           id,
		dataDir:            dataDir,
		ekran:              ekAnaMenu,
		grupAdIn:           grupAdIn,
		grupAramaIn:        grupAramaIn,
		uyeDavetIn:         uyeDavetIn,
		projeAdIn:          projeAdIn,
		klasorIn:           klasorIn,
		commitMsgIn:        commitMsgIn,
		yeniDalIn:          yeniDalIn,
		etiketIn:           etiketIn,
		etiketMesajIn:      etiketMesajIn,
		yeniDosyaIn:        yeniDosyaIn,
		dosyaDuzenleTA:     dosyaDuzenleTA,
		gunlukAramaIn:      gunlukAramaIn,
		disaAktarIn:        disaAktarIn,
		cevrimici:          map[string]bool{},
		spinner:            sp,
		gruplar:            gruplariListele(dataDir),
		bekleyenDavetler:   davetleriYukle(dataDir),
		gonderilenDavetler: davetDefteriniOku(dataDir, time.Now()),
		imlec:              imleciOku(dataDir),
		sorun:              yeniSorunDurumu(),
		gezgin:             yeniGezginDurumu(),
		surum:              yeniSurumDurumu(),
		arama:              yeniAramaDurumu(),
		kat:                katalogAc(dataDir, id.PeerID),
		katAg:              yeniKatalogAgi(),
		sa:                 yeniSAyna(dataDir, time.Now()),
		cihaz:              yeniCihazDurumu(dataDir),
		kontrol:            &kontrolEkrani{},
		kesfet:             yeniKesfetDurumu(),
		acik:               yeniAcikFormu(),
		sonProjeListeYanit: map[string]time.Time{},
		sonOtomatikCek:     map[string]time.Time{},
		sonGrupEsitle:      map[string]time.Time{},
	}
}

func (m model) kendiUye() Uye {
	return Uye{Ad: m.identity.Name, PeerID: m.identity.PeerID, PubKey: m.identity.PubKey}
}

func (m model) calismaDir() string {
	return m.aktifProje.calismaDizini(m.dataDir)
}

// projeyiTazele, etkin projeyi diskten yeniden okur: komut satırından ya da
// bir arka plan işleminden gelen değişiklikler (dal uçları, etkin dal)
// arayüzde de görünsün, bellekteki eski kopya hiçbir yerde kullanılmasın.
func (m model) projeyiTazele() model {
	if m.aktifProje == nil {
		return m
	}
	if p, err := projeOku(m.dataDir, m.aktifProje.ID); err == nil {
		*m.aktifProje = p
	}
	return m
}

// projeSonucuGuncelMi, projeID (bir arka plan komutunu başlatırken sabitlenen
// proje) hâlâ m.aktifProje ile eşleşiyor mu diye bakar. Gezinme tuşları
// (proje/grup listesine dönüp başka bir proje seçmek gibi) m.pending'i
// kontrol etmediğinden, bir işlem sürerken kullanıcı başka bir projeye
// geçebilir — bu durumda gelen sonuç artık m.aktifProje'ye ait değildir ve
// commitSonucu/dalDegistirSonucu/birlestirSonucu gibi diske yazan
// işleyicilerin bunu uygulaması, o an görüntülenen (farklı) projenin
// dosyasını yanlış veriyle ezerdi.
func (m model) projeSonucuGuncelMi(projeID string) bool {
	return m.aktifProje != nil && m.aktifProje.ID == projeID
}

// bildirGuncelle, arka plandan (zarfIsle, filePollResultMsg) gelen bir
// BİLGİLENDİRME mesajının, kullanıcının henüz görmediği bir HATA mesajının
// üzerine sessizce yazılmasını engeller — sürekli dönen DM/dosya yoklaması bir
// hatayı okumaya fırsat bulamadan değiştirmesin diye. Yeni mesaj kendisi bir
// hataysa (hata=true) her zaman gösterilir; iki hata arasında en yenisi kazanır.
func (m model) bildirGuncelle(mesaj string, hata bool) model {
	if m.isErr && !hata {
		return m
	}
	m.notice, m.isErr = mesaj, hata
	return m
}

// kisayollarIcin, verilen ekranda geçerli olan klavye kısayollarını döndürür
// — ? yardım kutusunun (bkz. Update/viewYardim) tek veri kaynağıdır. Yalnızca
// metin girişi OLMAYAN liste/menü ekranları kapsanır: bir ekran burada yoksa
// (nil döner) o ekranda ? sıradan bir tuş olarak metne yazılır/yok sayılır ve
// yardım kutusu hiç açılmaz.
func (m model) kisayollarIcin(e ekran) []kisayol {
	switch e {
	case ekAnaMenu:
		if m.cihazGorunur() {
			return []kisayol{{"↑/↓, j/k", dil.T("menüde gez")}, {"enter", dil.T("seç")}, {"e", dil.T("kendi cihazlarınla şimdi eşitle")}, {"q, esc", dil.T("çıkış")}}
		}
		return []kisayol{{"↑/↓, j/k", dil.T("menüde gez")}, {"enter", dil.T("seç")}, {"q, esc", dil.T("çıkış")}}
	case ekKimlik:
		return []kisayol{{"esc", dil.T("geri")}}
	case ekGrupListesi:
		return []kisayol{{"↑/↓", dil.T("grup seç")}, {"enter", dil.T("grubu aç")}, {"/", dil.T("ara")}, {"r", dil.T("yenile")}, {"esc", dil.T("geri")}}
	case ekGrupPaneli:
		ks := []kisayol{{"↑/↓", dil.T("proje seç")}, {"enter", dil.T("projeyi aç")}, {"n", dil.T("yeni proje")}}
		if m.aktifGrup != nil {
			if m.aktifGrup.yetkiliMi(m.identity.PeerID) {
				ks = append(ks, kisayol{"i", dil.T("üye davet et")})
			}
			if m.aktifGrup.benKurucuMuyum(m.identity.PeerID) {
				ks = append(ks, kisayol{"y", dil.T("yönetici ata/kaldır")})
			}
			ks = append(ks, kisayol{"a", dil.T("şifreli aynalar")})
			if m.aktifGrup.yetkiliMi(m.identity.PeerID) {
				ks = append(ks, kisayol{"s", dil.T("imza kuralını aç ya da kapat")})
				ks = append(ks, kisayol{"x", dil.T("grubu kapat")})
			} else {
				ks = append(ks, kisayol{"x", dil.T("gruptan çık")})
			}
		}
		return append(ks, kisayol{"r", dil.T("yenile")}, kisayol{"esc", dil.T("geri")})
	case ekDavetler:
		return []kisayol{{"↑/↓", dil.T("davet seç")}, {"a", dil.T("kabul et")}, {"r", dil.T("reddet")}, {"esc", dil.T("geri")}}
	case ekProjePaneli:
		ks := []kisayol{{"↑/↓", dil.T("işlem seç")}, {"enter", dil.T("çalıştır")}}
		for _, is := range projeIslemleri {
			ks = append(ks, kisayol{is.tus, dil.T(is.ad)})
		}
		return append(ks, kisayol{"esc", dil.T("geri")})
	case ekDurum:
		ks := []kisayol{{"↑/↓", dil.T("dosya seç")}, {"enter", dil.T("farkı göster")}, {dil.T("boşluk"), dil.T("kayda hazırla ya da hazırlıktan çıkar")}, {"g", dil.T("değişikliği geri al")}, {"c", dil.T("kaydet (commit)")}}
		if m.birlesme.var_ {
			ks = append(ks, kisayol{"z", dil.T("çakışmaları çözücüde çöz")}, kisayol{"u", dil.T("uzaktaki sürümü al")}, kisayol{"a", dil.T("bekleyen işlemi iptal et")})
		}
		ks = append(ks, kisayol{"s", dil.T("değişiklikleri sakla")}, kisayol{"p", dil.T("en son saklananı geri getir")})
		return append(ks, kisayol{"r", dil.T("yenile")}, kisayol{"esc", dil.T("geri")})
	case ekGunluk:
		if m.gunlukAramaAktif {
			return nil
		}
		return []kisayol{{"↑/↓", dil.T("kayıt seç")}, {"enter", dil.T("kaydın ayrıntısı")}, {"/", dil.T("ara")}, {"d", dil.T("başka bir dalın günlüğü")}, {"v", dil.T("dal grafiği")}, {"esc", dil.T("geri")}}
	case ekKayit:
		return []kisayol{{"↑/↓", dil.T("dosya seç")}, {"enter", dil.T("dosyanın bu kayıttaki farkı")}, {"b", dil.T("bu kayıttan yeni dal")}, {"r", dil.T("bu kaydı tersine çevir (revert)")}, {"t", dil.T("bu kayda etiket koy")}, {"g", dil.T("bu kayıttaki dosyalara gözat")}, {"u", dil.T("bu kaydı etkin dala uygula (cherry-pick)")}, {"esc", dil.T("günlüğe dön")}}
	case ekSorunlar:
		return []kisayol{{"↑/↓", dil.T("sorun seç")}, {"enter", dil.T("sorunu aç")}, {"n", dil.T("yeni sorun")}, {"e", dil.T("etikete göre süz")}, {"b", dil.T("yalnızca bana atananlar")}, {"r", dil.T("yenile")}, {"esc", dil.T("geri")}}
	case ekSorun:
		return []kisayol{{"↑/↓", dil.T("kaydır")}, {"y", dil.T("yorum yaz")}, {"e", dil.T("etiketleri değiştir")}, {"a", dil.T("kendini ata ya da atamayı kaldır")}, {"x", dil.T("sorunu kapat ya da yeniden aç")}, {"esc", dil.T("listeye dön")}}
	case ekGezgin:
		return []kisayol{{"↑/↓", dil.T("dosya ya da klasör seç")}, {"enter", dil.T("klasöre gir ya da dosyayı aç")}, {"⌫, ←", dil.T("üst klasöre çık")}, {"t", dil.T("başka bir dal, etiket ya da kayıt")}, {"/", dil.T("bu kayıttaki dosyalarda ara")}, {"r", dil.T("yenile")}, {"esc", dil.T("geri")}}
	case ekGezginSonuc:
		return []kisayol{{"↑/↓", dil.T("sonuç seç")}, {"enter", dil.T("dosyayı eşleşen satırda aç")}, {"/", dil.T("yeni arama")}, {"esc", dil.T("gezgine dön")}}
	case ekGezginDosya:
		return []kisayol{{"↑/↓, pgup/pgdn", dil.T("kaydır")}, {"b", dil.T("satır geçmişi (her satırı son değiştiren kayıt)")}, {"esc", dil.T("klasöre dön")}}
	case ekEtkinlik:
		return []kisayol{{"↑/↓", dil.T("kaydır")}, {"r", dil.T("yenile")}, {"esc", dil.T("geri")}}
	case ekSurumler:
		return []kisayol{{"↑/↓", dil.T("sürüm seç")}, {"enter", dil.T("sürümü aç")}, {"n", dil.T("yeni sürüm")}, {"r", dil.T("yenile")}, {"esc", dil.T("geri")}}
	case ekSurum:
		ks := []kisayol{{"↑/↓", dil.T("kaydır")}, {"a", dil.T("kaynak kodunu .zip olarak dışa aktar")}, {"g", dil.T("bu sürümün dosyalarına gözat")}}
		if s, ok := m.acikSurum(); ok && m.surumDuzenleyebilirMi(s) {
			ks = append(ks, kisayol{"e", dil.T("sürümü düzenle")}, kisayol{"x", dil.T("sürümü sil (iki kez)")})
		}
		return append(ks, kisayol{"esc", dil.T("listeye dön")})
	case ekIstekler:
		return []kisayol{{"↑/↓", dil.T("istek seç")}, {"enter", dil.T("isteği aç")}, {"n", dil.T("yeni istek")}, {"e", dil.T("etikete göre süz")}, {"b", dil.T("yalnızca bana atananlar")}, {"r", dil.T("yenile")}, {"esc", dil.T("geri")}}
	case ekIstek:
		return []kisayol{{"↑/↓", dil.T("kaydır")}, {"f, enter", dil.T("isteğin bütün farkı")}, {"y", dil.T("yorum yaz")}, {"o", dil.T("onayla")}, {"l", dil.T("bir dosyanın satırına yorum yaz")}, {"e", dil.T("etiketleri değiştir")}, {"a", dil.T("kendini ata ya da atamayı kaldır")}, {"b", dil.T("etkin dala birleştir")}, {"c", dil.T("kontrolleri çalıştır ya da durdur")}, {"x", dil.T("isteği kapat ya da yeniden aç")}, {"esc", dil.T("listeye dön")}}
	case ekDallar:
		return []kisayol{{"↑/↓", dil.T("dal seç")}, {"enter", dil.T("dala geç")}, {"n", dil.T("yeni dal")}, {"d", dil.T("dalı sil")}, {"p", dil.T("koruma")}, {"esc", dil.T("geri")}}
	case ekCakisma:
		return []kisayol{{"y", dil.T("yerel hâli al")}, {"u", dil.T("uzaktaki hâli al")}, {"i", dil.T("ikisini de al (önce yerel)")}, {"x", dil.T("seçimi kaldır")}, {"← →", dil.T("önceki ya da sonraki çakışma")}, {"enter", dil.T("çözümü kaydet")}, {"esc", dil.T("geri")}}
	case ekIstekYontem:
		return []kisayol{{"↑/↓", dil.T("yöntem seç")}, {"enter", dil.T("birleştir")}, {"esc", dil.T("geri")}}
	case ekKesfet:
		if m.kesfet.aramaAktif {
			return nil
		}
		return []kisayol{{"↑/↓", dil.T("depo seç")}, {"enter", dil.T("deponun ayrıntısı")}, {"/", dil.T("ara (konu:x yalnızca konularda)")}, {"s", dil.T("sıralamayı değiştir")}, {"y", dil.T("yıldızla ya da yıldızı kaldır")}, {"f", dil.T("yalnızca yıldızladıklarını göster ya da hepsini")}, {"r", dil.T("kataloğu eşlerden yenile")}, {"h", dil.T("gizlenen yazarları yeniden göster")}, {"esc", dil.T("geri")}}
	case ekKesfetDepo:
		return []kisayol{{"k", dil.T("klonla ya da klonu kaynaktan güncelle")}, {"o", dil.T("klonu aç")}, {"y", dil.T("yıldızla ya da yıldızı kaldır")}, {"u", dil.T("fork'un kaynağına git")}, {"g", dil.T("yazarın bütün depolarını gizle")}, {"esc", dil.T("listeye dön")}}
	case ekKlon:
		return []kisayol{{"↑/↓", dil.T("grup seç")}, {"a", dil.T("aynalığı aç ya da kapat")}, {"enter", dil.T("klonla")}, {"esc", dil.T("vazgeç")}}
	case ekDalKoruma:
		return []kisayol{{"i", dil.T("istek")}, {"+ -", dil.T("onay")}, {"c", dil.T("kontroller")}, {"s", dil.T("imza")}, {"enter", dil.T("kaydet")}, {"x", dil.T("korumayı kaldır")}, {"esc", dil.T("geri")}}
	case ekDiff:
		return []kisayol{{"↑/↓, pgup/pgdn", dil.T("kaydır")}, {"esc", dil.T("geri")}}
	case ekGonderSecim:
		return []kisayol{{"↑/↓", dil.T("üye seç")}, {"enter", dil.T("gönder")}, {"a", dil.T("çevrimiçi herkese gönder")}, {"esc", dil.T("geri")}}
	case ekUzakDallar:
		return []kisayol{{"↑/↓", dil.T("uç seç")}, {"enter", dil.T("birleştir")}, {"esc", dil.T("geri")}}
	case ekPullIste:
		return []kisayol{{"↑/↓", dil.T("üye seç")}, {"enter", dil.T("çek isteği gönder")}, {"a", dil.T("çevrimiçi herkesten iste")}, {"esc", dil.T("geri")}}
	case ekYoneticiSecim:
		return []kisayol{{"↑/↓", dil.T("üye seç")}, {"enter", dil.T("yönetici yap/kaldır")}, {"esc", dil.T("geri")}}
	case ekDosyaListesi:
		return []kisayol{{"↑/↓", dil.T("dosya seç")}, {"enter", dil.T("düzenle")}, {"n", dil.T("yeni dosya")}, {"d", dil.T("sil (iki kez bas)")}, {"esc", dil.T("geri")}}
	}
	return nil
}

// ─── Init ─────────────────────────────────────────────────────────────────────

func (m model) Init() tea.Cmd {
	return tea.Batch(
		textinput.Blink,
		gecmisCekCmd(m.client, m.imlec.ID),
		dmUyariciCmd(m.client),
		filePollCmd(m.client),
		consentPollCmd(m.client),
		peersPollCmd(m.client),
		sonKayitlarCmd(m.dataDir),
		m.katalogBaslat(),
		m.cihazBaslat(),
	)
}

// projeIslemi, proje panelindeki bir işlemdir; tus, listede seçmeden doğrudan
// çalıştıran kısayoldur.
type projeIslemi struct {
	tus, ad, aciklama string
}

var projeIslemleri = []projeIslemi{
	{"d", dil.K("Değişiklikler"), dil.K("kaydedilmemiş değişiklikler, farklar, geri alma")},
	{"c", dil.K("Kaydet (Commit)"), dil.K("çalışma klasörünün anlık görüntüsünü al")},
	{"l", dil.K("Günlük"), dil.K("kayıt geçmişi ve her kaydın ayrıntısı")},
	{"g", dil.K("Kod"), dil.K("kayıtlı dosyaları bir dalda, etikette ya da kayıtta gez")},
	{"b", dil.K("Dallar"), dil.K("dal oluştur, geç, sil")},
	{"p", dil.K("Gönder (Push)"), dil.K("yeni kayıtları üyelere gönder")},
	{"m", dil.K("Uzak Dallar (Birleştir)"), dil.K("üyelerden gelen değişiklikleri birleştir")},
	{"u", dil.K("Üyeden Çek İste (Pull)"), dil.K("bir üyeden değişikliklerini iste")},
	{"s", dil.K("Sorunlar"), dil.K("hata ve istek kayıtları: aç, yorumla, kapat")},
	{"i", dil.K("Birleştirme İstekleri"), dil.K("bir dalın değişikliklerini incelet, onaylat, birleştir")},
	{"v", dil.K("Sürümler"), dil.K("etiketlere notlu sürüm yayınla, kaynak kodunu arşivle")},
	{"a", dil.K("Etkinlik"), dil.K("katkıda bulunanlar, haftalık kayıtlar, son etkinlik")},
	{"f", dil.K("Dosyalar (Düzenle)"), dil.K("AND'dan çıkmadan dosya düzenle")},
	{"y", dil.K("Görünürlük (Açık depo)"), dil.K("projeyi herkese açık katalogda yayınla ya da gizle")},
	{"o", dil.K("Çalışma Klasörünü Aç"), dil.K("dosya yöneticisinde aç")},
	{"w", dil.K("Çalışma Klasörünü Değiştir"), dil.K("projeyi kendi klasörüne bağla")},
	{"e", dil.K("Dışa Aktar (.zip)"), dil.K("tüm geçmişi tek dosyaya paketle")},
}

// projeOzetiCmd, proje panelinin üst kartını hesaplar: son kayıt, çalışma
// klasörünün durumu ve her uzak uçta yerelde olmayan kayıt sayısı.
func projeOzetiCmd(dataDir string, p Proje, calismaDir string) tea.Cmd {
	head := p.Dallar[p.AktifDal]
	uzaklar := make(map[string]string, len(p.Uzaklar))
	for k, v := range p.Uzaklar {
		uzaklar[k] = v
	}
	return func() tea.Msg {
		oz := projeOzeti{projeID: p.ID, bas: head, uzakYeni: map[string]int{}}
		headTree, err := headTreeOf(dataDir, p.ID, head)
		if err != nil {
			oz.hata = describeErr(err)
			return projeOzetiSonucu{oz}
		}
		if head != "" {
			if c, err := commitOku(dataDir, p.ID, head); err == nil {
				oz.son = &LogGirdisi{Hash: head, Commit: c}
			}
		}
		if oz.durum, err = durumHesapla(dataDir, p.ID, calismaDir, headTree); err != nil {
			oz.hata = describeErr(err)
		}
		yerel := atalariTopla(dataDir, p.ID, head)
		for k, h := range uzaklar {
			oz.uzakYeni[k] = yeniKayitSay(dataDir, p.ID, yerel, h)
		}
		return projeOzetiSonucu{oz}
	}
}

// sonKayitlarCmd, tüm grupların tüm projelerinden en yeni kayıtları toplar
// (ana menüdeki "Son kayıtlar").
func sonKayitlarCmd(dataDir string) tea.Cmd {
	return func() tea.Msg {
		var out []sonKayit
		for _, g := range gruplariListele(dataDir) {
			for _, p := range projeleriListele(dataDir, g.ID) {
				for _, k := range gunlukAl(dataDir, p.ID, p.Dallar[p.AktifDal], 3) {
					out = append(out, sonKayit{grup: g.Ad, proje: p.Ad, grupID: g.ID, projeID: p.ID, LogGirdisi: k})
				}
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Commit.TS.After(out[j].Commit.TS) })
		if len(out) > 6 {
			out = out[:6]
		}
		return sonKayitlarSonucu{kayitlar: out}
	}
}

// sonKayitlari, projelerin aktif dallarının son kayıtlarıdır (grup paneli).
func sonKayitlari(dataDir string, projeler []Proje) map[string]LogGirdisi {
	out := map[string]LogGirdisi{}
	for _, p := range projeler {
		if k := gunlukAl(dataDir, p.ID, p.Dallar[p.AktifDal], 1); len(k) > 0 {
			out[p.ID] = k[0]
		}
	}
	return out
}

func kayitCmd(dataDir, projeID, hash string) tea.Cmd {
	return func() tea.Msg {
		c, dd, err := kayitDegisiklikleri(dataDir, projeID, hash)
		return kayitSonucu{projeID: projeID, detay: kayitDetayi{hash: hash, commit: c, degisiklikler: dd}, err: err}
	}
}

func kayitDiffCmd(dataDir, projeID, hash, yol string) tea.Cmd {
	return func() tea.Msg {
		satirlar, err := kayitDosyaFarki(dataDir, projeID, hash, yol)
		return diffSonucu{satirlar: satirlar, err: err}
	}
}

func geriAlCmd(dataDir, projeID, calismaDir, head, yol string) tea.Cmd {
	return func() tea.Msg {
		headTree, err := headTreeOf(dataDir, projeID, head)
		if err == nil {
			err = degisikligiGeriAl(dataDir, projeID, calismaDir, headTree, yol)
		}
		return geriAlSonucu{projeID: projeID, yol: yol, err: err}
	}
}

// ─── Async komutlar ───────────────────────────────────────────────────────────

func dmPollCmd(c istemci) tea.Cmd {
	return func() tea.Msg {
		msgs, err := c.PollDM()
		return dmPollResultMsg{msgs: msgs, err: err}
	}
}

func dmPollCmdAfter(c istemci) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(2 * time.Second)
		msgs, err := c.PollDM()
		return dmPollResultMsg{msgs: msgs, err: err}
	}
}

func filePollCmd(c istemci) tea.Cmd {
	return func() tea.Msg {
		msgs, err := c.PollFile()
		return filePollResultMsg{msgs: msgs, err: err}
	}
}

func filePollCmdAfter(c istemci) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(2 * time.Second)
		msgs, err := c.PollFile()
		return filePollResultMsg{msgs: msgs, err: err}
	}
}

func consentPollCmd(c istemci) tea.Cmd {
	return func() tea.Msg {
		reqs, err := c.PollConsent()
		return consentPollResultMsg{reqs: reqs, err: err}
	}
}

func peersPollCmd(c istemci) tea.Cmd {
	return func() tea.Msg {
		peers, err := c.Peers()
		return peersResultMsg{peers: peers, err: err}
	}
}

func peersPollCmdAfter(c istemci) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(5 * time.Second)
		peers, err := c.Peers()
		return peersResultMsg{peers: peers, err: err}
	}
}

func onayCmd(c istemci, transferID string, accept bool) tea.Cmd {
	return func() tea.Msg {
		return basitSonuc{islem: "onay", err: c.RespondConsent(transferID, accept)}
	}
}

func grupOlusturCmd(dataDir, ad string, kendi Uye) tea.Cmd {
	return func() tea.Msg {
		sir, err := sirUret()
		if err != nil {
			return grupOlusturSonucu{err: err}
		}
		g := Grup{
			ID: rastgeleID(), Ad: ad, Sir: sir,
			KurucuAd: kendi.Ad, KurucuPeer: kendi.PeerID,
			Uyeler: []Uye{kendi}, OlusturmaTS: time.Now().UTC(), Katildi: simdi().UTC(),
		}
		if err := grupKaydet(dataDir, g); err != nil {
			return grupOlusturSonucu{err: err}
		}
		return grupOlusturSonucu{grup: g}
	}
}

func davetGonderCmd(c istemci, dataDir, hedefPeer string, g Grup, kendi Uye) tea.Cmd {
	return func() tea.Msg {
		return basitSonuc{islem: "davet", err: davetGonderProjeli(c, dataDir, hedefPeer, g, kendi)}
	}
}

func projeDuyuruCmd(c istemci, g Grup, p Proje, kendi Uye) tea.Cmd {
	return func() tea.Msg {
		_ = projeDuyuruGonder(c, g, p, kendi)
		return nil
	}
}

func projeDuyuruCevrimiciCmd(c istemci, g Grup, p Proje, kendi Uye, cevrimici map[string]bool) tea.Cmd {
	var hedefler []string
	for _, u := range g.Uyeler {
		if u.PeerID != "" && u.PeerID != kendi.PeerID && cevrimici[u.PeerID] {
			hedefler = append(hedefler, u.PeerID)
		}
	}
	if len(hedefler) == 0 {
		return nil
	}
	return func() tea.Msg {
		_ = projeDuyuruCevrimiciGonder(c, g, p, kendi, hedefler)
		return nil
	}
}

func projeDuyuruGrupCmd(c istemci, dataDir string, g Grup, kendi Uye) tea.Cmd {
	return func() tea.Msg {
		_ = projeDuyuruGrupGonder(c, dataDir, g, kendi)
		return nil
	}
}

func projeDuyuruTekUyeCmd(c istemci, dataDir string, g Grup, hedefPeer string, kendi Uye) tea.Cmd {
	return func() tea.Msg {
		_ = projeDuyuruTekUyeGonder(c, dataDir, g, hedefPeer, kendi)
		return nil
	}
}

func projeListeIsteTekUyeCmd(c istemci, g Grup, hedefPeer string, kendi Uye) tea.Cmd {
	return func() tea.Msg {
		_ = projeListeIsteTekUyeGonder(c, g, hedefPeer, kendi)
		return nil
	}
}

func otomatikPullCmd(c istemci, hedefUye Uye, g Grup, p Proje, kendi Uye) tea.Cmd {
	return func() tea.Msg {
		_ = pullIste(c, hedefUye, g, p, kendi)
		return nil
	}
}

func (m model) grupProjeleriniEsitleCmd(g Grup, zorla bool) (tea.Cmd, int) {
	if !zorla && m.sonGrupEsitle != nil {
		if son, ok := m.sonGrupEsitle[g.ID]; ok && time.Since(son) < 20*time.Second {
			return nil, 0
		}
	}
	var cmds []tea.Cmd
	sayisi := 0
	kendi := m.kendiUye()
	for _, u := range g.Uyeler {
		if u.PeerID == "" || u.PeerID == m.identity.PeerID || !m.cevrimici[u.PeerID] {
			continue
		}
		sayisi++
		cmds = append(cmds,
			projeListeIsteTekUyeCmd(m.client, g, u.PeerID, kendi),
			projeDuyuruTekUyeCmd(m.client, m.dataDir, g, u.PeerID, kendi),
		)
	}
	if sayisi > 0 && m.sonGrupEsitle != nil {
		m.sonGrupEsitle[g.ID] = time.Now()
	}
	if len(cmds) == 0 {
		return nil, sayisi
	}
	return tea.Batch(cmds...), sayisi
}

func (m model) eksikProjeleriOtomatikCekCmd(g Grup, gonderenPeer string, ozetler []projeOzetPayload) tea.Cmd {
	if gonderenPeer == "" || gonderenPeer == m.identity.PeerID {
		return nil
	}
	var cmds []tea.Cmd
	kendi := m.kendiUye()
	hedef := Uye{PeerID: gonderenPeer}
	for _, oz := range ozetler {
		if !reHex64.MatchString(oz.SonKayit) {
			continue
		}
		p, err := projeOku(m.dataDir, oz.ID)
		if err != nil || p.GrupID != g.ID || (oz.AktifDal != "" && oz.AktifDal != p.AktifDal) || p.Dallar[p.AktifDal] == oz.SonKayit || nesneVarMi(m.dataDir, p.ID, oz.SonKayit) {
			continue
		}
		anahtar := p.ID + "\x00" + gonderenPeer + "\x00" + oz.SonKayit
		if m.sonOtomatikCek != nil {
			if son, ok := m.sonOtomatikCek[anahtar]; ok && time.Since(son) < 30*time.Second {
				continue
			}
			m.sonOtomatikCek[anahtar] = time.Now()
		}
		cmds = append(cmds, otomatikPullCmd(m.client, hedef, g, p, kendi))
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func kabulCmd(c istemci, dataDir string, davet bekleyenDavet, kendi Uye, kabul bool) tea.Cmd {
	return func() tea.Msg {
		if !kabul {
			return kabulSonucu{err: davetYanitGonder(c, davet.GonderenPeer, davet.GrupID, false, kendi)}
		}
		g := Grup{
			ID: davet.GrupID, Ad: davet.Payload.GrupAd, Sir: davet.Payload.Sir,
			KurucuAd: davet.Payload.Kurucu.Ad, KurucuPeer: davet.Payload.Kurucu.PeerID,
			Yoneticiler: davet.Payload.Yoneticiler,
			Uyeler:      davet.Payload.Uyeler, OlusturmaTS: time.Now().UTC(), Katildi: simdi().UTC(),
		}
		if davet.Payload.ImzaZorunlu != nil {
			g.ImzaZorunlu = *davet.Payload.ImzaZorunlu
		}
		if davet.Payload.DalKurallari != nil {
			g.DalKurallari = dalKurallariniTemizle(*davet.Payload.DalKurallari)
		}
		if davet.Payload.Aynalar != nil {
			g.Aynalar = saUyeleriTemizle(*davet.Payload.Aynalar)
		}
		g.uyeEkleGuncelle(kendi)
		if err := grupKaydet(dataDir, g); err != nil {
			return kabulSonucu{err: err}
		}
		_ = projeOzetlerindenUygula(dataDir, g.ID, davet.Payload.Projeler)
		err := davetYanitGonder(c, davet.GonderenPeer, davet.GrupID, true, kendi)
		return kabulSonucu{grup: g, err: err}
	}
}

func rosterYayinCmd(c istemci, g Grup, kendi Uye) tea.Cmd {
	return func() tea.Msg {
		// Aynalar da güncel üye listesini alır: çıkarılan üye artık
		// aynadan alamaz.
		if g.yetkiliMi(kendi.PeerID) {
			veri := saIletisi(saUyeler, saUyelerMesaji(g))
			for _, a := range g.Aynalar {
				_ = c.P2PSend(a.PeerID, katalogKanali, veri)
			}
		}
		if hatalar := uyeGuncellemesiYayinla(c, g, kendi); len(hatalar) > 0 {
			return basitSonuc{islem: "roster", err: fmt.Errorf(dil.T("%d üyeye ulaşılamadı"), len(hatalar))}
		}
		return basitSonuc{islem: "roster"}
	}
}

// grupTerkEtCmd, gruptan ayrılma ya da (kurucu/yönetici durumunda) grubu
// tamamen kapatma işlemini yürütür: önce ilgili taraflar ağ üzerinden
// bilgilendirilir (en iyi çaba — ulaşılamayanlar agHatasi olarak
// raporlanır), ardından grubun yerel kaydı silinir. Grubun proje verileri
// (nesneler, çalışma klasörü) kasıtlı olarak diskte bırakılır.
func grupTerkEtCmd(c istemci, dataDir string, g Grup, kendi Uye) tea.Cmd {
	return func() tea.Msg {
		kapatildi := g.yetkiliMi(kendi.PeerID)
		var agHatasi error
		if kapatildi {
			if hatalar := grupKapatBildir(c, g, kendi); len(hatalar) > 0 {
				agHatasi = fmt.Errorf(dil.T("%d üyeye ulaşılamadı"), len(hatalar))
			}
		} else if hatalar := ayrilBildir(c, g, kendi); len(hatalar) > 0 {
			agHatasi = fmt.Errorf(dil.T("%d yetkiliye ulaşılamadı"), len(hatalar))
		}
		if err := grupSil(dataDir, g.ID); err != nil {
			return grupCikKapatSonucu{kapatildi: kapatildi, err: err}
		}
		return grupCikKapatSonucu{kapatildi: kapatildi, agHatasi: agHatasi}
	}
}

func projeOlusturCmd(dataDir, grupID, ad, klasor string) tea.Cmd {
	return func() tea.Msg {
		p, err := projeOlustur(dataDir, grupID, ad, klasor)
		return projeOlusturSonucu{proje: p, err: err}
	}
}

// uygulamaSonucu, bir kaydı tersine çevirmenin (ya da uygulamanın) sonucudur.
type uygulamaSonucu struct {
	projeID string
	bilgi   birlestirmeBilgisi
	err     error
}

func tersineCevirCmd(dataDir, projeID, hash, yazar string) tea.Cmd {
	return func() tea.Msg {
		b, err := kayitUygulaIslemi(dataDir, projeID, hash, yazar, true)
		return uygulamaSonucu{projeID: projeID, bilgi: b, err: err}
	}
}

// saklamaSonucu, Değişiklikler'de saklamanın ya da geri getirmenin sonucudur.
type saklamaSonucu struct {
	projeID    string
	geri       bool
	catismalar []string
	err        error
}

func saklaCmd(dataDir, projeID, yazar string) tea.Cmd {
	return func() tea.Msg {
		_, err := sakla(dataDir, projeID, yazar, "")
		return saklamaSonucu{projeID: projeID, err: err}
	}
}

func geriGetirCmd(dataDir, projeID string) tea.Cmd {
	return func() tea.Msg {
		b, err := saklananiGeriGetir(dataDir, projeID, 0, true)
		return saklamaSonucu{projeID: projeID, geri: true, catismalar: b.catismalar, err: err}
	}
}

// hazirlikSonucu, Değişiklikler'de bir dosyayı hazırlamanın ya da
// hazırlıktan çıkarmanın sonucudur.
type hazirlikSonucu struct {
	projeID string
	yol     string
	cikar   bool
	err     error
}

func hazirlikCmd(dataDir, projeID, yol string, cikar bool) tea.Cmd {
	return func() tea.Msg {
		var err error
		if cikar {
			_, err = hazirliktanCikar(dataDir, projeID, []string{yol})
		} else {
			_, err = hazirla(dataDir, projeID, []string{yol})
		}
		return hazirlikSonucu{projeID: projeID, yol: yol, cikar: cikar, err: err}
	}
}

func birlesmeIptalCmd(dataDir, projeID string) tea.Cmd {
	return func() tea.Msg {
		return birlesmeIslemSonucu{projeID: projeID, iptal: true, err: islemiIptalEt(dataDir, projeID)}
	}
}

func uzaktakiniAlCmd(dataDir, projeID, yol string) tea.Cmd {
	return func() tea.Msg {
		return birlesmeIslemSonucu{projeID: projeID, yol: yol, err: uzaktakiniAl(dataDir, projeID, yol)}
	}
}

func klasorDegistirCmd(dataDir string, p Proje, yol string) tea.Cmd {
	return func() tea.Msg {
		yeni, degisim, err := calismaKlasorunuDegistir(dataDir, p, yol)
		return klasorDegistirSonucu{projeID: p.ID, proje: yeni, degisim: degisim, err: err}
	}
}

func durumCmd(dataDir, projeID, calismaDir, head string) tea.Cmd {
	return func() tea.Msg {
		headTree, err := headTreeOf(dataDir, projeID, head)
		if err != nil {
			return durumSonucu{projeID: projeID, err: err}
		}
		d, err := durumHesapla(dataDir, projeID, calismaDir, headTree)
		s := durumSonucu{projeID: projeID, durum: d, err: err, hazir: hazirlikOku(dataDir, projeID),
			saklanan: len(saklananlariOku(dataDir, projeID))}
		if is, var_ := bekleyenIslemOku(dataDir, projeID); var_ {
			s.birlesme = birlesmeDurumu{var_: true, tur: is.Tur, catismalar: is.Catismalar,
				isaretli: isaretliDosyalar(calismaDir, is.Catismalar), mesaj: is.Mesaj}
		}
		return s
	}
}

// headTreeOf, head commit'inin ağaç hash'ini döndürür. head=="" GEÇERLİ bir
// durumdur (henüz hiç kayıt yok / ortak ata bulunamadı — boş ağaç). Ancak
// head boş DEĞİLKEN commitOku başarısız olursa (ör. bozuk/eksik nesne
// dosyası), bu ayrı bir durumdur ve eskiden ikisi de aynı şekilde ""
// döndürülüyordu — çağıran taraf bunu "boş ağaç" sanıp örneğin dalaGec'i
// çalışma dizinini tamamen SİLİP hiçbir şey geri yazmadan (sessiz veri
// kaybı) çağırabiliyordu. Şimdi ikinci durum bir hata olarak ayrıştırılıyor.
func headTreeOf(dataDir, projeID, head string) (string, error) {
	if head == "" {
		return "", nil
	}
	c, err := commitOku(dataDir, projeID, head)
	if err != nil {
		return "", fmt.Errorf(dil.T("commit %s okunamadı: %w"), kisaHash(head), err)
	}
	return c.Agac, nil
}

func commitCmd(dataDir, projeID, yazar, mesaj string) tea.Cmd {
	return func() tea.Msg {
		k, err := kayitOlustur(dataDir, projeID, yazar, mesaj)
		return commitSonucu{projeID: projeID, hash: k.hash, atlanan: k.atlanan, err: err}
	}
}

func gunlukCmd(dataDir, projeID, head string) tea.Cmd {
	return func() tea.Msg {
		return gunlukSonucu{girdiler: gunlukAl(dataDir, projeID, head, 200)}
	}
}

func dalDegistirCmd(dataDir, projeID, hedefDal string) tea.Cmd {
	return func() tea.Msg {
		engeller, err := dalaGecIslemi(dataDir, projeID, hedefDal)
		return dalDegistirSonucu{projeID: projeID, dal: hedefDal, engeller: engeller, err: err}
	}
}

func diffCmd(dataDir, projeID, calismaDir, head, yol string) tea.Cmd {
	return func() tea.Msg {
		headTree, err := headTreeOf(dataDir, projeID, head)
		if err != nil {
			return diffSonucu{err: err}
		}
		satirlar, err := dosyaFarkiHesapla(dataDir, projeID, calismaDir, headTree, yol)
		return diffSonucu{satirlar: satirlar, err: err}
	}
}

func dosyaListesiCmd(calismaDir string) tea.Cmd {
	return func() tea.Msg {
		liste, err := dosyaListesiOku(calismaDir)
		return dosyaListesiSonucu{liste: liste, err: err}
	}
}

func dosyaAcCmd(calismaDir, rel string) tea.Cmd {
	return func() tea.Msg {
		icerik, err := dosyaIcerigiOku(calismaDir, rel)
		return dosyaAcSonucu{rel: rel, icerik: icerik, err: err}
	}
}

func dosyaKaydetCmd(calismaDir, rel, icerik string) tea.Cmd {
	return func() tea.Msg {
		return dosyaKaydetSonucu{err: dosyaIcerigiYaz(calismaDir, rel, icerik)}
	}
}

func dosyaSilCmd(calismaDir, rel string) tea.Cmd {
	return func() tea.Msg {
		return dosyaSilSonucu{rel: rel, err: dosyaSil(calismaDir, rel)}
	}
}

func disaAktarCmd(dataDir, projeID, projeAd, hedefKlasor string) tea.Cmd {
	return func() tea.Msg {
		yol, err := projeDisaAktar(dataDir, projeID, projeAd, hedefKlasor)
		return disaAktarSonucu{yol: yol, err: err}
	}
}

func pushCmd(c istemci, dataDir string, g Grup, p Proje, hedefUye Uye, bilinenBaslangic string) tea.Cmd {
	return func() tea.Msg {
		n, err := pushYap(c, dataDir, g, p, hedefUye, bilinenBaslangic)
		return pushSonucu{hedefAd: hedefUye.Ad, nesneSayisi: n, err: err}
	}
}

func pullIsteCmd(c istemci, hedefUye Uye, g Grup, p Proje, kendi Uye) tea.Cmd {
	return func() tea.Msg {
		return basitSonuc{islem: "pull_iste", err: pullIste(c, hedefUye, g, p, kendi)}
	}
}

func birlestirCmd(dataDir, projeID, uzakHead, yazar, kaynakAdi string) tea.Cmd {
	return func() tea.Msg {
		b, err := birlestirIslemi(dataDir, projeID, uzakHead, yazar, kaynakAdi)
		return birlestirSonucu{projeID: projeID, bilgi: b, uzakHash: uzakHead, err: err}
	}
}

// yolListesi, dosya yollarını bir bildirim satırına sığacak biçimde yazar:
// en çok üç yol, fazlası "+N dosya" olarak.
func yolListesi(yollar []string) string {
	if len(yollar) <= 3 {
		return safe(strings.Join(yollar, ", "))
	}
	return safe(strings.Join(yollar[:3], ", ")) + dil.F(" +%d dosya", len(yollar)-3)
}

// ─── DM protokol zarfı işleme ───────────────────────────────────────────────

// zarfIsle, gelen bir kontrol mesajını işler. verifiedSender, bu DM'in
// GERÇEKTEN geldiği, libp2p bağlantısıyla kriptografik olarak doğrulanmış
// peer ID'sidir (bkz. pluginapi.DMMsg.VerifiedPeerID) — z.Payload içindeki
// herhangi bir "gönderen" alanı ise yalnızca göndericinin kendi beyanıdır ve
// tek başına ASLA yetki kanıtı olarak kullanılmamalıdır. Her dal, yetki
// kontrolünün yanı sıra, payload'ın iddia ettiği kimliğin verifiedSender'la
// eşleştiğini de doğrular; aksi halde herhangi bir peer, payload'a başka
// birinin (ör. gerçek kurucunun) peer ID'sini yazarak onun yerine geçebilir.
//
// alindi, mesajın bu düğüme ulaştığı andır (AND'ın kendi saatiyle; gönderen
// bunu belirleyemez). DeltaX kapalıyken gelen mesajlar geçmişten sonradan
// işlendiği için bazı türler yaşına göre atlanır.
func (m model) zarfIsle(z kontrolZarfi, verifiedSender string, alindi time.Time) (model, tea.Cmd) {
	switch z.Tip {
	case mDavet, mUyeGuncelle:
		var dp davetPayload
		if json.Unmarshal(z.Payload, &dp) != nil {
			return m, nil
		}
		if dp.Gonderen.PeerID != verifiedSender {
			return m, nil
		}
		if g, err := grupOku(m.dataDir, z.GrupID); err == nil {
			// Zaten bildiğimiz bir grup için gelen güncelleme, yalnızca zaten
			// güvendiğimiz bir yetkilinin (kurucu ya da yönetici) peer
			// ID'siyle eşleşiyorsa kabul edilir.
			if !g.yetkiliMi(dp.Gonderen.PeerID) {
				return m, nil
			}
			g.Uyeler = dp.Uyeler
			g.Yoneticiler = dp.Yoneticiler
			g.Ad = dp.GrupAd
			if dp.ImzaZorunlu != nil {
				g.ImzaZorunlu = *dp.ImzaZorunlu
			}
			if dp.DalKurallari != nil {
				g.DalKurallari = dalKurallariniTemizle(*dp.DalKurallari)
			}
			if dp.Aynalar != nil {
				m.aynalarDegisti(g, saUyeleriTemizle(*dp.Aynalar))
				g.Aynalar = saUyeleriTemizle(*dp.Aynalar)
			}
			_ = grupKaydet(m.dataDir, g)
			if m.aktifGrup != nil && m.aktifGrup.ID == g.ID {
				*m.aktifGrup = g
			}
			var cmd tea.Cmd
			if projeOzetlerindenUygula(m.dataDir, g.ID, dp.Projeler) > 0 {
				m, cmd = m.gelenVeriyiYansit(g.ID, "")
			}
			if pullCmd := m.eksikProjeleriOtomatikCekCmd(g, verifiedSender, dp.Projeler); pullCmd != nil {
				cmd = tea.Batch(cmd, pullCmd)
			}
			m = m.bildirGuncelle(dil.F("\"%s\" grubunun üye listesi güncellendi.", safe(dp.GrupAd)), false)
			return m, cmd
		}
		if z.Tip == mUyeGuncelle {
			return m, nil
		}
		// Davet eden, bu kadar eski bir davetin kabulünü artık tanımaz.
		if time.Since(alindi) > davetGecerlilik {
			return m, nil
		}
		for _, d := range m.bekleyenDavetler {
			if d.GrupID == z.GrupID {
				return m, nil
			}
		}
		m.bekleyenDavetler = append(m.bekleyenDavetler, bekleyenDavet{GrupID: z.GrupID, GonderenPeer: dp.Gonderen.PeerID, Payload: dp})
		_ = davetleriKaydet(m.dataDir, m.bekleyenDavetler)
		m = m.bildirGuncelle(dil.F("Yeni grup daveti: %s (davet eden: %s)", safe(dp.GrupAd), safe(dp.Gonderen.Ad)), false)
		return m, nil

	case mDavetYanit:
		var yp davetYanitPayload
		if json.Unmarshal(z.Payload, &yp) != nil {
			return m, nil
		}
		if yp.Uye.PeerID != verifiedSender {
			return m, nil
		}
		// Bu grup için gerçekten bu peer'a bir davet gönderdiğimizi
		// doğrula — aksi halde davet edilmemiş biri bile, kendi gerçek
		// kimliğiyle "kabul ediyorum" diyerek gruba katılabilirdi (hiçbir
		// zaman gönderilmemiş bir daveti "kabul etmek"). bkz. davetDefteri.
		if !m.gonderilenDavetler.gecerli(z.GrupID, verifiedSender, alindi) {
			return m, nil
		}
		g, err := grupOku(m.dataDir, z.GrupID)
		if err != nil || !g.yetkiliMi(m.identity.PeerID) {
			return m, nil
		}
		// Yanıt ne olursa olsun davet kullanılmıştır: reddeden biri sonradan
		// aynı davetle "kabul" edemez.
		m.gonderilenDavetler.sil(z.GrupID, verifiedSender)
		m.gonderilenDavetler.kaydet(m.dataDir)
		if !yp.Kabul {
			m = m.bildirGuncelle(dil.F("%s \"%s\" grubuna davetini reddetti.", safe(yp.Uye.Ad), safe(g.Ad)), false)
			return m, nil
		}
		g.uyeEkleGuncelle(yp.Uye)
		_ = grupKaydet(m.dataDir, g)
		if m.aktifGrup != nil && m.aktifGrup.ID == g.ID {
			*m.aktifGrup = g
		}
		m = m.bildirGuncelle(dil.F("%s \"%s\" grubuna katıldı.", safe(yp.Uye.Ad), safe(g.Ad)), false)
		return m, tea.Batch(
			rosterYayinCmd(m.client, g, m.kendiUye()),
			projeDuyuruGrupCmd(m.client, m.dataDir, g, m.kendiUye()),
			m.cihazHemenEsitle(false),
		)

	case mPushBildir:
		var bp pushBildirPayload
		if json.Unmarshal(z.Payload, &bp) == nil {
			uyeYetenekleriniAl(m.dataDir, z.GrupID, verifiedSender, bp.Yetenekler)
			if !(reHex64.MatchString(bp.HeadHash) && nesneVarMi(m.dataDir, z.ProjeID, bp.HeadHash)) {
				m = m.bildirGuncelle(dil.F("Bir üye değişiklik gönderiyor (%s, %d nesne) — kabul edilince Uzak Dallar'da görünecek.", safe(bp.Dal), bp.NesneSayisi), false)
			}
		}
		return m, nil

	case mPullIstek:
		var pp pullIstekPayload
		if json.Unmarshal(z.Payload, &pp) != nil {
			return m, nil
		}
		if pp.Isteyen.PeerID != verifiedSender {
			return m, nil
		}
		uyeYetenekleriniAl(m.dataDir, z.GrupID, verifiedSender, pp.Yetenekler)
		// Gönderim, isteyenin şu an çevrimiçi olmasını gerektirir: DeltaX
		// kapalıyken gelmiş eski bir istek yanıtlanmaz.
		if time.Since(alindi) > pullGecerlilik {
			return m, nil
		}
		g, gerr := grupOku(m.dataDir, z.GrupID)
		p, perr := projeOku(m.dataDir, z.ProjeID)
		if gerr != nil || perr != nil || !g.uyeMi(pp.Isteyen.PeerID) {
			return m, nil
		}
		return m, pushCmd(m.client, m.dataDir, g, p, pp.Isteyen, pp.BilinenHash)

	case mAyril:
		var ap ayrilPayload
		if json.Unmarshal(z.Payload, &ap) != nil {
			return m, nil
		}
		// ayrilBildir yalnızca kendi ayrılışını bildirmek için kullanılır
		// (bkz. sync.go'nun doc yorumu) — bu yüzden ap.Uye, DM'i GERÇEKTEN
		// gönderen peer'la eşleşmelidir; aksi halde herhangi bir peer,
		// başka bir üyeyi keyfi olarak "ayrılmış" gösterip attırabilirdi.
		if ap.Uye.PeerID != verifiedSender {
			return m, nil
		}
		g, err := grupOku(m.dataDir, z.GrupID)
		if err != nil || !g.yetkiliMi(m.identity.PeerID) || !g.uyeMi(ap.Uye.PeerID) {
			return m, nil
		}
		g.uyeCikar(ap.Uye.PeerID)
		g.yoneticiDurumunuDegistir(ap.Uye, false) // ayrılan bir yöneticiyse listeden de düşür
		_ = grupKaydet(m.dataDir, g)
		if m.aktifGrup != nil && m.aktifGrup.ID == g.ID {
			*m.aktifGrup = g
		}
		m = m.bildirGuncelle(dil.F("%s \"%s\" grubundan ayrıldı.", safe(ap.Uye.Ad), safe(g.Ad)), false)
		return m, rosterYayinCmd(m.client, g, m.kendiUye())

	case mGrupKapat:
		var kp grupKapatPayload
		if json.Unmarshal(z.Payload, &kp) != nil {
			return m, nil
		}
		if kp.Gonderen.PeerID != verifiedSender {
			return m, nil
		}
		g, err := grupOku(m.dataDir, z.GrupID)
		if err != nil || !g.yetkiliMi(kp.Gonderen.PeerID) {
			return m, nil
		}
		_ = grupSil(m.dataDir, g.ID)
		if m.aktifGrup != nil && m.aktifGrup.ID == g.ID {
			m.aktifGrup = nil
			m.aktifProje = nil
			m.ekran = ekGrupListesi
		}
		m.gruplar = gruplariListele(m.dataDir)
		m.notice = dil.F("\"%s\" grubu kurucusu tarafından kapatıldı.", safe(g.Ad))
		m.isErr = true
		return m, nil

	case mProjeDuyuru:
		var pd projeDuyuruPayload
		if json.Unmarshal(z.Payload, &pd) != nil {
			return m, nil
		}
		if pd.Gonderen.PeerID != verifiedSender {
			return m, nil
		}
		g, err := grupOku(m.dataDir, z.GrupID)
		if err != nil || !g.uyeMi(verifiedSender) {
			return m, nil
		}
		degisen := projeOzetlerindenUygula(m.dataDir, g.ID, pd.Projeler)
		pullCmd := m.eksikProjeleriOtomatikCekCmd(g, verifiedSender, pd.Projeler)
		if degisen > 0 {
			var cmd tea.Cmd
			m, cmd = m.gelenVeriyiYansit(g.ID, "")
			m = m.bildirGuncelle(dil.F("\"%s\" grubunun proje listesi güncellendi.", safe(g.Ad)), false)
			return m, tea.Batch(cmd, pullCmd)
		}
		if pullCmd != nil {
			return m, pullCmd
		}
		return m, nil

	case mProjeListeIste:
		var pl projeListeIstePayload
		if json.Unmarshal(z.Payload, &pl) != nil {
			return m, nil
		}
		if pl.Isteyen.PeerID != verifiedSender || time.Since(alindi) > pullGecerlilik {
			return m, nil
		}
		g, err := grupOku(m.dataDir, z.GrupID)
		if err != nil || !g.uyeMi(verifiedSender) {
			return m, nil
		}
		anahtar := g.ID + "\x00" + verifiedSender
		if m.sonProjeListeYanit != nil {
			if son, ok := m.sonProjeListeYanit[anahtar]; ok && time.Since(son) < 15*time.Second {
				return m, nil
			}
			m.sonProjeListeYanit[anahtar] = time.Now()
		}
		return m, projeDuyuruTekUyeCmd(m.client, m.dataDir, g, verifiedSender, m.kendiUye())
	}
	return m, nil
}

// ─── Update ───────────────────────────────────────────────────────────────────

// diffMetni, farkı değişmeyen uzun bölümleri katlanmış olarak yazar (bkz.
// diffKatla): eklenen satırlar yeşil "+", silinenler kırmızı "−", bağlam
// soluk, katlanan bölümler "⋯ N satır aynı".
func diffMetni(satirlar []DiffSatiri) string {
	var sb strings.Builder
	for _, s := range diffKatla(satirlar, diffBaglam) {
		switch s.Tip {
		case '+':
			sb.WriteString(stAdd.Render("+ " + safe(s.Metin)))
		case '-':
			sb.WriteString(stDel.Render("− " + safe(s.Metin)))
		case '@':
			sb.WriteString(ui.S.Subtle.Render("  " + s.Metin))
		default:
			sb.WriteString(stDim.Render("  " + safe(s.Metin)))
		}
		sb.WriteByte('\n')
	}
	if len(satirlar) == 0 {
		sb.WriteString(stMuted.Render(dil.T("İki taraf da boş: gösterilecek fark yok.")) + "\n")
	}
	return sb.String()
}
