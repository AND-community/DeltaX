package eklenti

// depo.go — bir projeyi değiştiren işlemler (kayıt, dal, birleştirme). Hem
// arayüz hem komut satırı bu işlevleri kullanır. Her işlem projenin kilidini
// alır ve meta.json'u diskten taze okur: arayüz açıkken komut satırından (ya
// da tersi) yapılan bir değişiklik, bellekte kalmış eski bir kopyayla ezilmez.

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

// kilitBekleme, projenin kilidi başka bir süreçteyken (ör. arayüz bir kayıt
// alırken komut satırı) ne kadar bekleneceğidir.
var kilitBekleme = 10 * time.Second

var (
	errProjeMesgul   = errors.New(dil.K("proje şu an başka bir işlem tarafından kullanılıyor; biraz sonra yeniden dene"))
	errDegisiklikYok = errors.New(dil.K("kaydedilecek değişiklik yok"))
)

// projeKilitle, projenin kilidini alır (bkz. dosya.KilitAl); kilit başka bir
// süreçteyse kilitBekleme kadar yeniden dener. Dönen işlev kilidi bırakır.
func projeKilitle(dataDir, projeID string) (func(), error) {
	dizin := projeKokDizini(dataDir, projeID)
	if _, err := os.Stat(dizin); err != nil {
		return nil, fmt.Errorf(dil.T("proje bulunamadı: %w"), err)
	}
	son := time.Now().Add(kilitBekleme)
	for {
		k, err := dosya.KilitAl(dizin)
		if err == nil {
			return func() { _ = k.Birak() }, nil
		}
		if !errors.Is(err, dosya.ErrKilitli) {
			return nil, err
		}
		if time.Now().After(son) {
			return nil, hataCevir(errProjeMesgul)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// hataCevir, paket düzeyinde tanımlanmış (dil.K ile işaretli) bir hatayı
// etkin dilde döndürür; errors.Is ile karşılaştırılabilir kalır.
func hataCevir(err error) error {
	return &ceviriliHata{asil: err}
}

type ceviriliHata struct{ asil error }

func (h *ceviriliHata) Error() string { return dil.T(h.asil.Error()) }
func (h *ceviriliHata) Unwrap() error { return h.asil }

// projeyiDegistir, kilit altında meta.json'u taze okur, fn'i uygular ve yazar.
func projeyiDegistir(dataDir, projeID string, fn func(*Proje) error) (Proje, error) {
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return Proje{}, err
	}
	defer birak()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return p, err
	}
	if err := fn(&p); err != nil {
		return p, err
	}
	return p, projeKaydet(dataDir, p)
}

// ─── Kayıt ──────────────────────────────────────────────────────────────────

type kayitBilgisi struct {
	hash    string
	atlanan int // çok büyük olduğu için kayda girmeyen dosya sayısı
}

// kayitOlustur, çalışma klasörünün anlık görüntüsünü etkin dala yeni bir
// kayıt olarak ekler. Bekleyen bir birleştirme varsa (MERGE_HEAD) onun ucu
// ikinci ebeveyn olur ve birleştirme tamamlanır; çakışma işaretleri hâlâ
// duran dosya varsa kayıt yapılmaz, mesaj boşsa birleştirme mesajı kullanılır.
func kayitOlustur(dataDir, projeID, yazar, mesaj string) (kayitBilgisi, error) {
	return kayitOlusturSec(dataDir, projeID, yazar, mesaj, false)
}

// bosAgacMi, ağacın hiç dosya içermediğini söyler.
func bosAgacMi(dataDir, projeID, agac string) bool {
	a, err := agacOku(dataDir, projeID, agac)
	return err == nil && len(a.Girdiler) == 0
}

// ─── Dallar ─────────────────────────────────────────────────────────────────

// dalAdiDenetle, bir dal adının kullanılabilir olduğunu doğrular: boşluk,
// eğik çizgi ve kayıt gösteriminde anlamı olan karakterler (~ ^ :) olmaz;
// "-" ile başlayamaz (komut satırında seçenekle karışır); "HEAD" ve ".."
// ayrılmıştır.
func dalAdiDenetle(ad string) error {
	switch {
	case strings.TrimSpace(ad) == "":
		return errors.New(dil.T("Dal adı boş olamaz."))
	case strings.ContainsAny(ad, "/\\ \t~^:?*[@"):
		return errors.New(dil.T("Dal adında boşluk, eğik çizgi ya da ~ ^ : ? * [ @ karakterleri olamaz."))
	case strings.HasPrefix(ad, "-"), ad == "HEAD", strings.Contains(ad, ".."):
		return fmt.Errorf(dil.T("bu dal adı kullanılamaz: %s"), ad)
	}
	return nil
}

// dalOlusturIslemi, kaynak kayıttan (boşsa etkin dalın ucundan) yeni bir dal açar.
func dalOlusturIslemi(dataDir, projeID, ad, kaynak string) error {
	if err := dalAdiDenetle(ad); err != nil {
		return err
	}
	_, err := projeyiDegistir(dataDir, projeID, func(p *Proje) error {
		if _, varMi := p.Dallar[ad]; varMi {
			return errors.New(dil.T("Bu isimde bir dal zaten var."))
		}
		if kaynak == "" {
			kaynak = p.Dallar[p.AktifDal]
		}
		p.Dallar[ad] = kaynak
		return nil
	})
	return err
}

// dalSilIslemi, etkin olmayan bir dalı siler; kayıtlar nesne deposunda kalır.
func dalSilIslemi(dataDir, projeID, ad string) error {
	_, err := projeyiDegistir(dataDir, projeID, func(p *Proje) error {
		if ad == p.AktifDal {
			return errors.New(dil.T("Etkin dal silinemez; önce başka bir dala geç."))
		}
		if _, varMi := p.Dallar[ad]; !varMi {
			return fmt.Errorf(dil.T("böyle bir dal yok: %s"), ad)
		}
		if _, _, ok := projeDalKurali(dataDir, *p, ad); ok {
			return fmt.Errorf(dil.T("%s dalı korumalı: silinemez"), ad)
		}
		delete(p.Dallar, ad)
		return nil
	})
	return err
}

// dalaGecIslemi, etkin dalı hedefDal yapar ve çalışma klasörünü onun ucuna
// getirir. Geçiş kaydedilmemiş bir değişikliği kaybettirecekse yapılmaz ve
// engel olan dosyalar döner.
func dalaGecIslemi(dataDir, projeID, hedefDal string) (engeller []string, err error) {
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return nil, err
	}
	defer birak()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return nil, err
	}
	hedefHead, varMi := p.Dallar[hedefDal]
	if !varMi {
		return nil, fmt.Errorf(dil.T("böyle bir dal yok: %s"), hedefDal)
	}
	if hedefDal == p.AktifDal {
		return nil, fmt.Errorf(dil.T("zaten %s dalındasın"), hedefDal)
	}
	if is, bekliyor := bekleyenIslemOku(dataDir, projeID); bekliyor {
		return nil, errIslemVar(is)
	}
	if err := hazirlikEngeli(dataDir, projeID); err != nil {
		return nil, err
	}
	calisma := p.calismaDizini(dataDir)
	mevcutAgac, err := headTreeOf(dataDir, projeID, p.Dallar[p.AktifDal])
	if err != nil {
		return nil, err
	}
	hedefAgac, err := headTreeOf(dataDir, projeID, hedefHead)
	if err != nil {
		return nil, err
	}
	if engeller, err = dalGecisEngelleri(dataDir, projeID, calisma, mevcutAgac, hedefAgac); err != nil || len(engeller) > 0 {
		return engeller, err
	}
	if err := dalaGec(dataDir, projeID, calisma, mevcutAgac, hedefAgac); err != nil {
		return nil, err
	}
	p.AktifDal = hedefDal
	return nil, projeKaydet(dataDir, p)
}

// ─── Birleştirme ────────────────────────────────────────────────────────────

type birlestirmeBilgisi struct {
	yeniKayit   string   // etkin dalın yeni ucu
	ileriSarma  bool     // birleştirme kaydı gerekmedi: dal uzak uca ilerledi
	zatenGuncel bool     // uzak uç zaten etkin dalın geçmişinde
	catismalar  []string // çakışan dosyalar: elle çözülüp kaydedilecek
}

// birlestirIslemi, uzakHead'i etkin dala birleştirir. kaynakAdi, birleştirme
// kaydının mesajında görünen addır (dal adı ya da "üye/dal").
func birlestirIslemi(dataDir, projeID, uzakHead, yazar, kaynakAdi string) (birlestirmeBilgisi, error) {
	return birlestirIslemiSec(dataDir, projeID, uzakHead, yazar, kaynakAdi, kipOtomatik)
}

// birlestirmeKipi, birleştirmenin ileri sarma ile birleştirme kaydı arasındaki
// seçimidir.
type birlestirmeKipi int

const (
	kipOtomatik birlestirmeKipi = iota // ileri sarılabiliyorsa ileri sar (git merge)
	kipKayitli                         // her zaman birleştirme kaydı (git merge --no-ff)
	kipIleriSar                        // yalnızca ileri sar (git merge --ff-only)
)

// birlestirIslemiSec, birlestirIslemi'dir; kip, dal ileri sarılabildiğinde ne
// olacağını seçer. Boş bir dal kipKayitli'de de ileri sarılır: birleştirme
// kaydının ilk ebeveyni olacak kayıt yoktur. kipIleriSar'da dal ileri
// sarılamıyorsa hiçbir şey değişmez.
func birlestirIslemiSec(dataDir, projeID, uzakHead, yazar, kaynakAdi string, kip birlestirmeKipi) (birlestirmeBilgisi, error) {
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return birlestirmeBilgisi{}, err
	}
	defer birak()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return birlestirmeBilgisi{}, err
	}
	return birlestirKilitli(dataDir, p, uzakHead, yazar, kaynakAdi, kip)
}

// birlestirKilitli, birlestirIslemiSec'in kendisidir: çağıran projenin
// kilidini tutar ve p'yi kilit altında taze okumuştur.
func birlestirKilitli(dataDir string, p Proje, uzakHead, yazar, kaynakAdi string, kip birlestirmeKipi) (birlestirmeBilgisi, error) {
	var b birlestirmeBilgisi
	projeID := p.ID
	if is, bekliyor := bekleyenIslemOku(dataDir, projeID); bekliyor {
		return b, errIslemVar(is)
	}
	if err := hazirlikEngeli(dataDir, projeID); err != nil {
		return b, err
	}
	calisma := p.calismaDizini(dataDir)
	yerelHead := p.Dallar[p.AktifDal]
	yerelAgac, err := headTreeOf(dataDir, projeID, yerelHead)
	if err != nil {
		return b, err
	}
	uzakCommit, err := commitOku(dataDir, projeID, uzakHead)
	if err != nil {
		return b, fmt.Errorf(dil.T("uzak commit bulunamadı — önce Gönder/Çek ile nesneleri al: %w"), err)
	}
	if err := imzaKuraliDenetle(dataDir, p, uzakHead, yerelHead); err != nil {
		return b, err
	}
	temel := ortakAta(dataDir, projeID, yerelHead, uzakHead)
	if yerelHead != "" && temel == uzakHead {
		b.zatenGuncel, b.yeniKayit = true, yerelHead
		return b, nil
	}
	engeller, err := dalGecisEngelleri(dataDir, projeID, calisma, yerelAgac, uzakCommit.Agac)
	if err != nil {
		return b, err
	}
	if len(engeller) > 0 {
		return b, errors.New(dil.F("önce bu dosyalardaki değişiklikleri kaydet: %s", yolListesi(engeller)))
	}
	ileriSarilir := yerelHead == "" || temel == yerelHead
	if kip == kipIleriSar && !ileriSarilir {
		return b, fmt.Errorf(dil.T("%s dalı ileri sarılamaz: dalda birleştirilen uçta olmayan kayıtlar var"), p.AktifDal)
	}
	g, kural, korumali := projeDalKurali(dataDir, p, p.AktifDal)
	if yerelHead == "" || (ileriSarilir && kip != kipKayitli) {
		if err := dalKorumaDenetle(dataDir, p, g, p.AktifDal, yerelHead, uzakHead); err != nil {
			return b, err
		}
		if err := dalaGec(dataDir, projeID, calisma, yerelAgac, uzakCommit.Agac); err != nil {
			return b, err
		}
		p.Dallar[p.AktifDal] = uzakHead
		b.ileriSarma, b.yeniKayit = true, uzakHead
		if err := projeKaydet(dataDir, p); err != nil {
			return b, err
		}
		ileriSarmaKaydet(dataDir, projeID, p.AktifDal, yerelHead, uzakHead)
		return b, nil
	}

	temelAgac, err := headTreeOf(dataDir, projeID, temel)
	if err != nil {
		return b, err
	}
	mesaj := dil.T("Birleştirme: ") + kaynakAdi
	if korumali {
		// Birleşim önce çalışma klasörüne dokunmadan hesaplanır: kayıt
		// kurala uymazsa klasör ve dal olduğu gibi kalır.
		sonuc, catisma, err := agacSafBirlestir(dataDir, projeID, temelAgac, yerelAgac, uzakCommit.Agac)
		if err != nil {
			return b, err
		}
		if !catisma {
			return korumaliDalaBirlestir(dataDir, p, g, sonuc, yerelAgac, yerelHead, uzakHead, yazar, mesaj)
		}
		if kural.istekZorunlu() {
			return b, fmt.Errorf(dil.T("%s dalı korumalı: birleştirme çakışıyor ve çakışmalar korumalı dalda çözülemez — hedef dalı kaynak dala birleştirip çakışmaları orada çöz"), kural.Dal)
		}
		// Doğrudan değişikliğe açık korunan dal: çakışmalar klasörde çözülür,
		// kayıt kaydedilirken denetlenir; gelen kayıtların imzası şimdiden.
		if err := dalImzaDenetle(dataDir, p, g, kural, uzakHead, yerelHead); err != nil {
			return b, err
		}
	}
	sonuc, catismalar, err := birlestirmeUygula(dataDir, projeID, calisma, temelAgac, yerelAgac, uzakCommit.Agac, p.AktifDal, kaynakAdi)
	if err != nil {
		return b, err
	}
	if len(catismalar) > 0 {
		b.catismalar = catismalar
		return b, bekleyenIslemYaz(dataDir, projeID, bekleyenIslem{Tur: islemBirlestirme, Kayit: uzakHead, KarsiAgac: uzakCommit.Agac, Catismalar: catismalar, Mesaj: mesaj})
	}
	// Birleştirme kaydı birleşik ağaçtır, çalışma klasörünün anlık görüntüsü
	// değil: klasördeki izlenmeyen dosyalar kayda girmez.
	yeniAgac, err := agacYaz(dataDir, projeID, sonuc)
	if err != nil {
		return b, err
	}
	hash, err := commitOlustur(dataDir, projeID, yeniAgac, []string{yerelHead, uzakHead}, yazar, mesaj)
	if err != nil {
		return b, err
	}
	p.Dallar[p.AktifDal] = hash
	b.yeniKayit = hash
	return b, projeKaydet(dataDir, p)
}

// korumaliDalaBirlestir, korunan etkin dala çakışmasız birleşimin (sonuc)
// birleştirme kaydını oluşturur; kayıt kurala uyarsa çalışma klasörünü ve
// dalı ona taşır. Çağıran projenin kilidini tutar.
func korumaliDalaBirlestir(dataDir string, p Proje, g Grup, sonuc map[string]AgacGirdi, yerelAgac, yerelHead, uzakHead, yazar, mesaj string) (birlestirmeBilgisi, error) {
	var b birlestirmeBilgisi
	yeniAgac, err := agacYaz(dataDir, p.ID, sonuc)
	if err != nil {
		return b, err
	}
	hash, err := commitOlustur(dataDir, p.ID, yeniAgac, []string{yerelHead, uzakHead}, yazar, mesaj)
	if err != nil {
		return b, err
	}
	if err := dalKorumaDenetle(dataDir, p, g, p.AktifDal, yerelHead, hash); err != nil {
		return b, err
	}
	if err := dalaGec(dataDir, p.ID, p.calismaDizini(dataDir), yerelAgac, yeniAgac); err != nil {
		return b, err
	}
	p.Dallar[p.AktifDal] = hash
	b.yeniKayit = hash
	return b, projeKaydet(dataDir, p)
}

// kayitOlusturSec, kayitOlustur'dur; hepsi, hazırlığı yok sayıp bütün
// çalışma klasörünü kaydeder (git commit -a gibi).
func kayitOlusturSec(dataDir, projeID, yazar, mesaj string, hepsi bool) (kayitBilgisi, error) {
	var b kayitBilgisi
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return b, err
	}
	defer birak()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return b, err
	}
	if err := dogrudanKayitEngeli(dataDir, p); err != nil {
		return b, err
	}
	head := p.Dallar[p.AktifDal]
	calisma := p.calismaDizini(dataDir)
	is, islemVar := bekleyenIslemOku(dataDir, projeID)
	if islemVar {
		if kalan := isaretliDosyalar(calisma, is.Catismalar); len(kalan) > 0 {
			return b, errors.New(dil.F("çakışma işaretleri hâlâ duruyor: %s — dosyaları düzenleyip yeniden kaydet", yolListesi(kalan)))
		}
		if strings.TrimSpace(mesaj) == "" {
			mesaj = is.Mesaj
		}
	}
	if strings.TrimSpace(mesaj) == "" {
		return b, errors.New(dil.T("Kayıt mesajı boş olamaz."))
	}
	headAgac, err := headTreeOf(dataDir, projeID, head)
	if err != nil {
		return b, err
	}
	agac, atlanan, err := kaydedilecekAgac(dataDir, projeID, calisma, headAgac, hepsi)
	if err != nil {
		return b, err
	}
	var ebeveynler []string
	if head != "" {
		ebeveynler = []string{head}
	}
	switch {
	case islemVar && is.Tur == islemBirlestirme:
		ebeveynler = append(ebeveynler, is.Kayit)
	case agac == headAgac || (head == "" && bosAgacMi(dataDir, projeID, agac)):
		// Kayıt uygulama ya da tersine çevirmenin tamamlanması da dahil:
		// değişiklik yoksa kayıt olmaz.
		return b, hataCevir(errDegisiklikYok)
	}
	hash, err := commitOlustur(dataDir, projeID, agac, ebeveynler, yazar, mesaj)
	if err != nil {
		return b, err
	}
	if g, _, ok := projeDalKurali(dataDir, p, p.AktifDal); ok {
		if err := dalKorumaDenetle(dataDir, p, g, p.AktifDal, head, hash); err != nil {
			return b, err
		}
	}
	p.Dallar[p.AktifDal] = hash
	if err := projeKaydet(dataDir, p); err != nil {
		return b, err
	}
	birlesmeTemizle(dataDir, projeID)
	hazirlikBosalt(dataDir, projeID)
	return kayitBilgisi{hash: hash, atlanan: atlanan}, nil
}
