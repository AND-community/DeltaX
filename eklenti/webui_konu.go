package eklenti

// webui_konu.go — zengin proje sayfasının Değişiklikler, Sorunlar, Çekme
// İstekleri ve Sürümler sekmeleri. Okumalar (konular, konu, istekFark,
// surumler, surum, calismaFarki) webui_veri.go gibi diskten yapılır;
// Değişiklikler listesi ise modelin durumundan gelir, çünkü sayfadaki
// işlemler (hazırla, geri al, kaydet…) o listeye göre çalışır. İşlemler
// sayfadan {tur:"olay"} olarak gelir ve masaüstü bileşenlerinin olayları gibi
// işlenir; sayfa olaya hangi konu, sürüm ya da dosya için olduğunu ekler,
// webBaglamiKur modelde önce onu açar.

import (
	"errors"
	"fmt"
	"hash/fnv"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

const (
	// webSurumNotSiniri, sürüm listesinde bir sürümün notlarından giden en
	// çok bayttır; webSurumNotToplami listedeki bütün notların toplamıdır
	// (aşılınca kalan sürümlerin notları ayrıntıda okunur).
	webSurumNotSiniri  = 6 << 10
	webSurumNotToplami = 384 << 10
	// webDegisiklikSiniri, Değişiklikler listesinin en çok dosyasıdır.
	webDegisiklikSiniri = 5000
)

// ── Sorunlar ve birleştirme istekleri ───────────────────────────────────────

// webKonuOzeti, bir sorunun ya da isteğin listede görünen özetidir.
type webKonuOzeti struct {
	ID        string    `json:"id"`
	No        string    `json:"no"`
	Tur       string    `json:"tur"`
	Baslik    string    `json:"baslik"`
	Durum     string    `json:"durum"`
	Yazar     string    `json:"yazar"`
	Acilis    time.Time `json:"acilis"`
	Son       time.Time `json:"son"`
	Yorum     int       `json:"yorum"`
	Etiketler []string  `json:"etiketler"`
	Atananlar []string  `json:"atananlar"` // adlar
	Yeni      bool      `json:"yeni,omitempty"`
	Bana      bool      `json:"bana,omitempty"`  // bana atanmış
	Benim     bool      `json:"benim,omitempty"` // benim açtığım
	// Yalnızca isteklerde:
	Kaynak string `json:"kaynak,omitempty"`
	Hedef  string `json:"hedef,omitempty"`
	Onay   int    `json:"onay,omitempty"`
	// Kontrol: isteğin güncel ucundaki kontrollerin rozeti (gecti ya da
	// kaldi; bkz. kontrol.go), çalışmadıysa boş.
	Kontrol string `json:"kontrol,omitempty"`
}

type webKonularCevabi struct {
	Konular   []webKonuOzeti `json:"konular"`
	Etiketler []string       `json:"etiketler"` // bu türde kullanılan etiketler
}

func konuTuruMu(tur string) bool { return tur == olaySorun || tur == olayIstek }

func safeListe(liste []string) []string {
	out := make([]string, 0, len(liste))
	for _, s := range liste {
		out = append(out, safe(s))
	}
	return out
}

func webKonuOzetiCikar(b webBaglam, k Konu) webKonuOzeti {
	o := webKonuOzeti{ID: k.ID, No: konuNo(k.ID), Tur: k.Tur, Baslik: safe(k.Baslik), Durum: k.Durum, Yazar: safe(k.Yazar),
		Acilis: k.Acilis, Son: k.Son, Yorum: k.yorumSayisi(), Etiketler: safeListe(k.Etiketler), Atananlar: []string{},
		Yeni: konuYeniMi(k, b.gorulen, b.ben), Bana: slices.Contains(k.Atananlar, b.ben.PeerID),
		Benim: k.YazarPeer != "" && k.YazarPeer == b.ben.PeerID}
	for _, p := range k.Atananlar {
		o.Atananlar = append(o.Atananlar, safe(uyeAdiBul(b.g, p)))
	}
	if k.Tur == olayIstek {
		o.Kaynak, o.Hedef, o.Onay = safe(k.KaynakDal), safe(k.HedefDal), len(k.Onaylayanlar)
		if _, gecti, varMi := k.kontrolDurumu(); varMi {
			o.Kontrol = kontrolKaldi
			if gecti {
				o.Kontrol = kontrolGecti
			}
		}
	}
	return o
}

// webKonular, projenin sorunları ya da istekleridir (önce açık olanlar, son
// etkinliği yeni olan önce; süzmeyi sayfa yapar).
func webKonular(b webBaglam, tur string) (webKonularCevabi, error) {
	if !konuTuruMu(tur) {
		return webKonularCevabi{}, errors.New(dil.T("bilinmeyen istek"))
	}
	konular := konulariOku(b.dataDir, b.p.ID, b.g)
	out := webKonularCevabi{Konular: []webKonuOzeti{}, Etiketler: safeListe(kullanilanEtiketler(konular, tur))}
	for _, k := range konular {
		if k.Tur == tur {
			out.Konular = append(out.Konular, webKonuOzetiCikar(b, k))
		}
	}
	return out, nil
}

// webKonuBul, kimliği tam olarak id olan konudur.
func webKonuBul(konular []Konu, id string) (Konu, error) {
	for _, k := range konular {
		if k.ID == id {
			return k, nil
		}
	}
	return Konu{}, fmt.Errorf(dil.T("konu bulunamadı: %s"), safe(konuNo(id)))
}

type webKonuGirdisi struct {
	Tur      string    `json:"tur"`
	Yazar    string    `json:"yazar"`
	TS       time.Time `json:"ts"`
	Imza     string    `json:"imza,omitempty"`
	Aciklama string    `json:"aciklama"`
	Metin    string    `json:"metin,omitempty"`
	Kayit    string    `json:"kayit,omitempty"`
	Yol      string    `json:"yol,omitempty"`
	Satir    int       `json:"satir,omitempty"`
	Alinti   string    `json:"alinti,omitempty"`
	Gecti    *bool     `json:"gecti,omitempty"`
}

type webUye struct {
	Peer string `json:"peer"`
	Ad   string `json:"ad"`
}

// webKonuYetkisi, bu kullanıcının konuda yapabildikleridir (bkz.
// konuOlayiDenetle); düğmeler buna göre gösterilir.
type webKonuYetkisi struct {
	Kapat     bool `json:"kapat,omitempty"`
	YenidenAc bool `json:"yenidenAc,omitempty"`
	Onayla    bool `json:"onayla,omitempty"`
	Birlestir bool `json:"birlestir,omitempty"`
	Bilgi     bool `json:"bilgi,omitempty"` // etiketler ve atananlar
}

type webIstekDosyasi struct {
	Yol   string `json:"yol"`
	Tip   string `json:"tip"`
	Yorum int    `json:"yorum,omitempty"`
}

type webKonuBaglantisi struct {
	ID     string `json:"id"`
	No     string `json:"no"`
	Baslik string `json:"baslik"`
}

// webIstekAyrintisi, bir birleştirme isteğinin inceleme bilgileridir.
type webIstekAyrintisi struct {
	Uc    string `json:"uc"`
	Taban string `json:"taban,omitempty"`
	Eksik bool   `json:"eksik,omitempty"`
	// TabanBilinmiyor: istek ileri sarılarak birleşti, birleşmeden önceki
	// hedef bilinmiyor; kayıtlar ve dosyalar boştur (bkz. istekOzeti).
	TabanBilinmiyor bool                `json:"tabanBilinmiyor,omitempty"`
	AktifDal        string              `json:"aktifDal"`
	Hedefte         bool                `json:"hedefte,omitempty"`
	Kayitlar        []webKayitOzeti     `json:"kayitlar"`
	KayitSinirli    bool                `json:"kayitSinirli,omitempty"`
	Dosyalar        []webIstekDosyasi   `json:"dosyalar"`
	Onaylayanlar    []string            `json:"onaylayanlar"`
	Kapanacak       []webKonuBaglantisi `json:"kapanacak"`
	BirlesenKayit   string              `json:"birlesenKayit,omitempty"`
	// OnayDurumu, hedef dal onay istiyorsa "Gereken onaylar: 1/2" metnidir;
	// OnayEksik, onaylar yetmediği için birleştirilemediğidir (bkz. dal_koruma.go).
	OnayDurumu string `json:"onayDurumu,omitempty"`
	OnayEksik  bool   `json:"onayEksik,omitempty"`
	// Yontemler, açık isteğin kullanılabilen birleştirme yöntemleridir
	// (bkz. istek_yontem.go).
	Yontemler []webIstekYontemi `json:"yontemler,omitempty"`
	// Kontrol, isteğin DeltaX Kontrolleri (checks.json + çalışma durumu + son rapor) bilgisidir.
	Kontrol *webIstekKontrolu `json:"kontrol,omitempty"`
}

type webKontrolAdimi struct {
	Ad      string `json:"ad"`
	Komut   string `json:"komut"`
	Sonuc   string `json:"sonuc"`
	SonucAd string `json:"sonucAd"`
	Sure    string `json:"sure,omitempty"`
	Cikti   string `json:"cikti,omitempty"`
}

type webKontrolRaporu struct {
	Baslik  string            `json:"baslik"`
	Kayit   string            `json:"kayit"`
	Adimlar []webKontrolAdimi `json:"adimlar"`
}

type webIstekKontrolu struct {
	Suruyor        bool              `json:"suruyor,omitempty"`
	Calisiyor      bool              `json:"calisiyor,omitempty"`
	Ad             string            `json:"ad,omitempty"`
	Simdiki        int               `json:"simdiki,omitempty"`
	Toplam         int               `json:"toplam,omitempty"`
	IlerlemeMetin  string            `json:"ilerlemeMetin,omitempty"`
	Durum          string            `json:"durum,omitempty"`
	Metin          string            `json:"metin,omitempty"`
	VarMi          bool              `json:"varMi,omitempty"`
	Hata           string            `json:"hata,omitempty"`
	Degisiyor      bool              `json:"degisiyor,omitempty"`
	DegisiyorMetin string            `json:"degisiyorMetin,omitempty"`
	Ozet           string            `json:"ozet,omitempty"`
	Guvenli        bool              `json:"guvenli,omitempty"`
	Gomulu         bool              `json:"gomulu,omitempty"`
	GomuluUyari    string            `json:"gomuluUyari,omitempty"`
	OnayBaslik     string            `json:"onayBaslik,omitempty"`
	OnayMetin      string            `json:"onayMetin,omitempty"`
	Rapor          *webKontrolRaporu `json:"rapor,omitempty"`
}

// webIstekYontemi, sayfanın birleştirme yöntemi seçimindeki bir seçenektir.
type webIstekYontemi struct {
	Deger    string `json:"deger"`
	Ad       string `json:"ad"`
	Aciklama string `json:"aciklama"`
}

type webKonuCevabi struct {
	webKonuOzeti
	Metin        string             `json:"metin"`
	Imza         string             `json:"imza,omitempty"`
	ImzaAciklama string             `json:"imzaAciklama"`
	Gecmis       []webKonuGirdisi   `json:"gecmis"`
	Uyeler       []webUye           `json:"uyeler"`
	AtananPeer   []string           `json:"atananPeer"`
	Kullanilan   []string           `json:"kullanilan"` // projede bu türde kullanılan etiketler
	Yetki        webKonuYetkisi     `json:"yetki"`
	Istek        *webIstekAyrintisi `json:"istek,omitempty"`
}

// webKonu, bir sorunun ya da isteğin ayrıntısıdır: açıklaması, zaman
// çizelgesi, yetkiler ve (isteklerde) kayıtları ile değişen dosyaları.
func webKonu(b webBaglam, id string) (webKonuCevabi, error) {
	konular := konulariOku(b.dataDir, b.p.ID, b.g)
	k, err := webKonuBul(konular, id)
	if err != nil {
		return webKonuCevabi{}, err
	}
	out := webKonuCevabi{webKonuOzeti: webKonuOzetiCikar(b, k), Metin: safe(strings.TrimSpace(k.Metin)),
		Imza: imzaKodu(k.Imza), ImzaAciklama: safe(imzaDurumAciklamasi(b.g, k.YazarPeer, k.Imza)),
		Gecmis: []webKonuGirdisi{}, Uyeler: []webUye{}, AtananPeer: append([]string{}, k.Atananlar...),
		Kullanilan: safeListe(kullanilanEtiketler(konular, k.Tur))}
	for _, e := range k.Gecmis {
		girdi := webKonuGirdisi{Tur: e.Tur, Yazar: safe(e.Yazar), TS: e.TS, Imza: imzaKodu(e.Imza),
			Aciklama: safe(girdiAciklamasi(e)), Metin: safe(strings.TrimSpace(e.Metin)), Kayit: e.Kayit,
			Yol: safe(e.Yol), Satir: e.Satir, Alinti: safe(e.Alinti)}
		if e.Tur == olayKontrol {
			ok := len(kontrolKaydi{Sonuclar: e.Kontroller}.kalanlar()) == 0
			girdi.Gecti = &ok
		}
		out.Gecmis = append(out.Gecmis, girdi)
	}
	for _, u := range b.g.Uyeler {
		out.Uyeler = append(out.Uyeler, webUye{Peer: u.PeerID, Ad: safe(uyeAdiBul(b.g, u.PeerID))})
	}
	izin := func(tur string) bool { return konuOlayiDenetle(k, b.g, b.ben.PeerID, Olay{Tur: tur}) == nil }
	out.Yetki = webKonuYetkisi{Kapat: k.Durum == durumAcik && izin(olayKapat), YenidenAc: k.Durum == durumKapali && izin(olayYenidenAc),
		Bilgi: izin(olayEtiketle)}
	if k.Tur != olayIstek {
		return out, nil
	}
	oz := istekOzetiCikar(b.dataDir, b.p.ID, b.p, k)
	ia := &webIstekAyrintisi{Uc: k.Uc, Taban: oz.taban, Eksik: oz.eksik, TabanBilinmiyor: oz.tabanBilinmiyor, AktifDal: safe(b.p.AktifDal), Hedefte: b.p.AktifDal == k.HedefDal,
		Kayitlar: []webKayitOzeti{}, KayitSinirli: len(oz.kayitlar) >= istekKayitSiniri, Dosyalar: []webIstekDosyasi{},
		Onaylayanlar: []string{}, Kapanacak: []webKonuBaglantisi{}, BirlesenKayit: k.BirlesenKayit}
	for _, c := range oz.kayitlar {
		ia.Kayitlar = append(ia.Kayitlar, *kayitOzeti(c.Hash, c.Commit))
	}
	yorumlar := map[string]int{}
	for _, e := range k.Gecmis {
		if e.Tur == olayYorum && e.Yol != "" {
			yorumlar[e.Yol]++
		}
	}
	for _, d := range oz.dosyalar {
		ia.Dosyalar = append(ia.Dosyalar, webIstekDosyasi{Yol: safe(d.Yol), Tip: string(d.Tip), Yorum: yorumlar[d.Yol]})
	}
	for _, peer := range k.Onaylayanlar {
		ia.Onaylayanlar = append(ia.Onaylayanlar, safe(uyeAdiBul(b.g, peer)))
	}
	if k.Durum == durumAcik {
		for _, s := range kapatacagiSorunlar(konular, oz.kayitlar) {
			ia.Kapanacak = append(ia.Kapanacak, webKonuBaglantisi{ID: s.ID, No: konuNo(s.ID), Baslik: safe(s.Baslik)})
		}
	}
	out.Istek = ia
	out.Yetki.Onayla = izin(olayOnay)
	if metin, yeterli := istekOnayDurumu(b.g, b.p.ID, k); metin != "" && k.Durum == durumAcik {
		ia.OnayDurumu, ia.OnayEksik = metin, !yeterli
	}
	if k.Durum == durumAcik && !oz.eksik {
		for _, y := range istekYontemleri {
			if y == yontemIleri && !istekIleriSarilirMi(b.dataDir, b.p, k) {
				continue
			}
			ia.Yontemler = append(ia.Yontemler, webIstekYontemi{Deger: string(y), Ad: y.adi(), Aciklama: y.aciklamasi()})
		}
	}
	out.Yetki.Birlestir = k.Durum == durumAcik && !oz.eksik && ia.Hedefte && !ia.OnayEksik
	ia.Kontrol = webIstekKontroluOlustur(b, k, oz)
	return out, nil
}

func webIstekKontroluOlustur(b webBaglam, k Konu, oz istekOzeti) *webIstekKontrolu {
	simdiZaman := b.simdi
	if simdiZaman.IsZero() {
		simdiZaman = simdi()
	}
	wk := &webIstekKontrolu{
		Calisiyor: b.kontrolCalisiyor,
		Suruyor:   b.kontrolCalisiyor && b.kontrolIstek == k.ID,
		VarMi:     oz.kontrol.varMi,
		Degisiyor: k.Durum == durumAcik && oz.kontrolDegisiyor(),
		Gomulu:    b.gomulu,
	}
	if wk.Suruyor {
		wk.Ad = safe(b.kontrolAd)
		wk.Simdiki = b.kontrolSimdiki
		wk.Toplam = b.kontrolToplam
		wk.IlerlemeMetin = dil.F("⟳ Kontroller çalışıyor: %s (%d/%d)", wk.Ad, b.kontrolSimdiki+1, b.kontrolToplam)
	}
	if son, gecti, varMi := k.kontrolDurumu(); varMi {
		wk.Durum = kontrolKaldi
		if gecti {
			wk.Durum = kontrolGecti
		}
		wk.Metin = safe(kontrolRozetMetni(son, gecti, safe(uyeAdiBul(b.g, son.Peer)), simdiZaman))
	} else if oz.kontrol.hata != nil && k.Durum == durumAcik {
		wk.Hata = describeErr(oz.kontrol.hata)
	}
	if wk.Degisiyor {
		wk.DegisiyorMetin = kontrolDegisiyorMetni()
	}
	if wk.Gomulu && oz.kontrol.varMi && k.Durum == durumAcik {
		wk.GomuluUyari = gomuluKontrolUyarisi()
	}
	if oz.kontrol.varMi && oz.kontrol.hata == nil && k.Durum == durumAcik && oz.kontrol.d.Ozet != "" {
		kisa := oz.kontrol.d.Ozet
		if len(kisa) > 16 {
			kisa = kisa[:16]
		}
		wk.Ozet = kisa
		wk.Guvenli = kontrolGuveniliMi(b.dataDir, b.p.ID, oz.kontrol.d.Ozet)
		if !wk.Guvenli {
			baslik, satirlar := kontrolOnaySatirlari(b.ben.PeerID, k, oz.kontrol.d)
			wk.OnayBaslik = baslik
			wk.OnayMetin = strings.Join(satirlar, "\n")
		}
	}
	if b.kontrolRapor != nil && b.kontrolRaporIstek == k.ID {
		rapor := &webKontrolRaporu{
			Baslik:  dil.F("Bu bilgisayardaki son çalıştırma (%s)", kisa7(b.kontrolRapor.kayit)),
			Kayit:   kisa7(b.kontrolRapor.kayit),
			Adimlar: make([]webKontrolAdimi, 0, len(b.kontrolRapor.calismalar)),
		}
		for _, c := range b.kontrolRapor.calismalar {
			adim := webKontrolAdimi{
				Ad:      safe(c.Ad),
				Komut:   safe(c.komut),
				Sonuc:   c.Sonuc,
				SonucAd: kontrolSonucAdi(c.Sonuc),
			}
			if c.Sonuc != kontrolIptal {
				adim.Sure = kontrolSuresi(c.SureMs)
			}
			if c.Sonuc == kontrolKaldi || c.Sonuc == kontrolZamanAsimi {
				if cikti := ciktiSonu(c.cikti, 40); len(cikti) > 0 {
					adim.Cikti = safe(strings.Join(cikti, "\n"))
				}
			}
			rapor.Adimlar = append(rapor.Adimlar, adim)
		}
		wk.Rapor = rapor
	}
	if !wk.Suruyor && wk.Durum == "" && !wk.VarMi && !wk.Degisiyor && wk.Rapor == nil && wk.Hata == "" {
		return nil
	}
	return wk
}

// webSatirYorumu, isteğin bir dosyasının satırına yazılmış yorumdur. Guncel:
// yorum isteğin şimdiki ucuna yazıldı, satır farkın yeni tarafındaki satırdır.
type webSatirYorumu struct {
	Satir  int       `json:"satir"`
	Yazar  string    `json:"yazar"`
	TS     time.Time `json:"ts"`
	Imza   string    `json:"imza,omitempty"`
	Metin  string    `json:"metin"`
	Alinti string    `json:"alinti,omitempty"`
	Guncel bool      `json:"guncel,omitempty"`
}

type webIstekFarkCevabi struct {
	webFarkCevabi
	Tip            string           `json:"tip"`
	Yorumlar       []webSatirYorumu `json:"yorumlar"`
	Yorumlanabilir bool             `json:"yorumlanabilir,omitempty"`
}

// webIstekFarki, isteğin bir dosyasının birleşme tabanından isteğin ucuna
// farkı ve o dosyaya yazılmış satır yorumlarıdır.
func webIstekFarki(b webBaglam, id, yol string) (webIstekFarkCevabi, error) {
	k, err := webKonuBul(konulariOku(b.dataDir, b.p.ID, b.g), id)
	if err != nil {
		return webIstekFarkCevabi{}, err
	}
	if k.Tur != olayIstek {
		return webIstekFarkCevabi{}, errors.New(dil.T("bilinmeyen istek"))
	}
	oz := istekOzetiCikar(b.dataDir, b.p.ID, b.p, k)
	if oz.eksik {
		return webIstekFarkCevabi{}, errors.New(dil.T("isteğin kayıtları bu bilgisayarda yok — isteği açan üyeden çek iste"))
	}
	if oz.tabanBilinmiyor {
		return webIstekFarkCevabi{}, errors.New(tabanBilinmiyorMetni())
	}
	yol = gezginKlasoru(yol)
	i := slices.IndexFunc(oz.dosyalar, func(d DosyaDegisikligi) bool { return d.Yol == yol })
	if i < 0 {
		return webIstekFarkCevabi{}, fmt.Errorf(dil.T("%s bu isteğin değiştirdiği dosyalardan değil"), safe(yol))
	}
	out := webIstekFarkCevabi{Tip: string(oz.dosyalar[i].Tip), Yorumlar: []webSatirYorumu{}}
	satirlar, err := kayitlarArasiDosyaFarki(b.dataDir, b.p.ID, oz.taban, k.Uc, yol)
	switch {
	case errors.Is(err, errIkiliDosya):
		out.webFarkCevabi = webFarkCevabi{Yol: safe(yol), Satirlar: []webFarkSatiri{}, Ikili: true}
	case err != nil:
		return webIstekFarkCevabi{}, err
	default:
		out.webFarkCevabi = webFarkSatirlari(yol, satirlar)
	}
	out.Yorumlanabilir = k.Durum == durumAcik && out.Tip != "-" && !out.Ikili
	for _, e := range dosyaYorumlari(k, yol) {
		out.Yorumlar = append(out.Yorumlar, webSatirYorumu{Satir: e.Satir, Yazar: safe(e.Yazar), TS: e.TS, Imza: imzaKodu(e.Imza),
			Metin: safe(strings.TrimSpace(e.Metin)), Alinti: safe(e.Alinti), Guncel: e.Kayit == k.Uc})
	}
	return out, nil
}

// ── Sürümler ────────────────────────────────────────────────────────────────

type webSurumOzeti struct {
	Etiket         string    `json:"etiket"`
	Kayit          string    `json:"kayit"`
	Baslik         string    `json:"baslik"`
	Yazar          string    `json:"yazar"`
	TS             time.Time `json:"ts"`
	Guncelleme     time.Time `json:"guncelleme"`
	KayitTS        time.Time `json:"kayitTs"`
	Imza           string    `json:"imza,omitempty"`
	EnSon          bool      `json:"enSon,omitempty"`
	Yeni           bool      `json:"yeni,omitempty"`
	Duzenleyebilir bool      `json:"duzenleyebilir,omitempty"`
	Notlar         string    `json:"notlar"`
	Kirpildi       bool      `json:"kirpildi,omitempty"`
}

type webSurumlerCevabi struct {
	Surumler []webSurumOzeti `json:"surumler"`
}

func webSurumOzetiCikar(b webBaglam, s Surum, enSon bool, notSiniri int) webSurumOzeti {
	o := webSurumOzeti{Etiket: safe(s.Etiket), Kayit: s.Kayit, Baslik: safe(s.Baslik), Yazar: safe(s.Yazar), TS: s.TS,
		Guncelleme: s.Guncelleme, KayitTS: s.KayitTS, Imza: imzaKodu(s.Imza), EnSon: enSon,
		Yeni:           surumYeniMi(s, b.gorulen, b.ben),
		Duzenleyebilir: s.YazarPeer == b.ben.PeerID || b.g.yetkiliMi(b.ben.PeerID)}
	o.Notlar, o.Kirpildi = metinKes(safe(strings.TrimSpace(s.Notlar)), notSiniri)
	return o
}

// webSurumler, projenin sürümleridir (kaydı en yeni olan önce); uzun notlar
// kısaltılır, tamamı ayrıntıda okunur.
func webSurumler(b webBaglam) webSurumlerCevabi {
	out := webSurumlerCevabi{Surumler: []webSurumOzeti{}}
	kalan := webSurumNotToplami
	for i, s := range surumleriOku(b.dataDir, b.p.ID, b.g) {
		o := webSurumOzetiCikar(b, s, i == 0, min(webSurumNotSiniri, max(kalan, 0)))
		kalan -= len(o.Notlar)
		out.Surumler = append(out.Surumler, o)
	}
	return out
}

type webSurumCevabi struct {
	webSurumOzeti
	ImzaAciklama string          `json:"imzaAciklama"`
	Onceki       string          `json:"onceki,omitempty"`
	Kayitlar     []webKayitOzeti `json:"kayitlar"`
	Arsiv        string          `json:"arsiv"`
}

// webSurum, bir sürümün bütün notları ve önceki sürümden bu yana kayıtlarıdır.
func webSurum(b webBaglam, etiket string) (webSurumCevabi, error) {
	surumler := surumleriOku(b.dataDir, b.p.ID, b.g)
	s, err := surumBul(surumler, etiket)
	if err != nil {
		return webSurumCevabi{}, err
	}
	out := webSurumCevabi{webSurumOzeti: webSurumOzetiCikar(b, s, len(surumler) > 0 && surumler[0].Etiket == s.Etiket, webMetinSiniri),
		ImzaAciklama: safe(imzaDurumAciklamasi(b.g, s.YazarPeer, s.Imza)), Kayitlar: []webKayitOzeti{},
		Arsiv: safe(surumArsivAdi(b.p.Ad, s.Etiket))}
	onceki, var_, kayitlar := surumDegisiklikleri(b.dataDir, b.p.ID, surumler, s)
	if var_ {
		out.Onceki = safe(onceki.Etiket)
	}
	for _, k := range kayitlar {
		out.Kayitlar = append(out.Kayitlar, *kayitOzeti(k.Hash, k.Commit))
	}
	return out, nil
}

// ── Değişiklikler ───────────────────────────────────────────────────────────

type webCalismaDosyasi struct {
	Yol      string `json:"yol"`
	Tip      string `json:"tip"`
	Hazir    bool   `json:"hazir,omitempty"`
	Cakisma  bool   `json:"cakisma,omitempty"`  // bekleyen birleştirmenin çakışan dosyası
	Isaretli bool   `json:"isaretli,omitempty"` // çakışma işaretleri hâlâ duruyor
}

type webDegisikliklerCevabi struct {
	// Yuklendi: durum bu proje için hesaplandı (yoksa sayfa bekler; durum
	// gelince proje özetiyle haber alır).
	Yuklendi     bool                `json:"yuklendi"`
	Dal          string              `json:"dal"`
	Dosyalar     []webCalismaDosyasi `json:"dosyalar"`
	Sinirli      bool                `json:"sinirli,omitempty"`
	Hazir        int                 `json:"hazir"`
	Birlesme     string              `json:"birlesme,omitempty"` // bekleyen birleştirmenin uyarısı
	BirlesmeHata bool                `json:"birlesmeHata,omitempty"`
	Saklanan     int                 `json:"saklanan"`
	Mesaj        string              `json:"mesaj"` // kayıt mesajı taslağı
}

// webDegisiklikleri, çalışma klasörünün modeldeki durumudur: sayfanın
// işlemleri bu listeye göre çalışır.
func (m model) webDegisiklikleri() webDegisikliklerCevabi {
	p := m.aktifProje
	out := webDegisikliklerCevabi{Dal: safe(p.AktifDal), Dosyalar: []webCalismaDosyasi{}}
	if m.durumProje != p.ID {
		return out
	}
	out.Yuklendi = true
	out.Hazir, out.Saklanan, out.Mesaj = len(m.hazir), m.saklanan, safe(m.commitMsgIn.Value())
	for _, d := range degisiklikListesi(m.durum) {
		if len(out.Dosyalar) >= webDegisiklikSiniri {
			out.Sinirli = true
			break
		}
		_, hazir := m.hazir[d.Yol]
		w := webCalismaDosyasi{Yol: safe(d.Yol), Tip: string(d.Tip), Hazir: hazir}
		if m.birlesme.var_ {
			w.Cakisma = slices.Contains(m.birlesme.catismalar, d.Yol)
			w.Isaretli = slices.Contains(m.birlesme.isaretli, d.Yol)
		}
		out.Dosyalar = append(out.Dosyalar, w)
	}
	if m.birlesme.var_ {
		out.Birlesme, out.BirlesmeHata = safe(m.birlesmeUyarisi()), len(m.birlesme.isaretli) > 0
	}
	return out
}

// webCalismaFarki, çalışma klasöründeki bir dosyanın son kayda göre farkıdır.
func webCalismaFarki(b webBaglam, yol string) (webFarkCevabi, error) {
	yol = gezginKlasoru(yol)
	if yol == "" || !filepath.IsLocal(filepath.FromSlash(yol)) {
		return webFarkCevabi{}, fmt.Errorf(dil.T("dosya bulunamadı: %s"), safe(yol))
	}
	headTree, err := headTreeOf(b.dataDir, b.p.ID, b.p.Dallar[b.p.AktifDal])
	if err != nil {
		return webFarkCevabi{}, err
	}
	satirlar, err := dosyaFarkiHesapla(b.dataDir, b.p.ID, b.p.calismaDizini(b.dataDir), headTree, yol)
	if errors.Is(err, errIkiliDosya) {
		return webFarkCevabi{Yol: safe(yol), Satirlar: []webFarkSatiri{}, Ikili: true}, nil
	}
	if err != nil {
		return webFarkCevabi{}, err
	}
	return webFarkSatirlari(yol, satirlar), nil
}

// ── Model ───────────────────────────────────────────────────────────────────

// webKonuAc, sayfanın açtığı ya da üzerinde işlem yaptığı konuyu modelde
// açar (masaüstündeki listeden seçmek gibi: görüldü sayılır, istekte özet
// çıkar). Konu zaten açıksa bir şey yapmaz.
func (m model) webKonuAc(id string) model {
	k, err := webKonuBul(m.sorun.konular, id)
	if err != nil {
		m = m.konulariYukle()
		if k, err = webKonuBul(m.sorun.konular, id); err != nil {
			return m
		}
	}
	acik := m.sorun.acik == k.ID
	switch {
	case k.Tur == olayIstek && acik && istekEkraniMi(m.ekran):
	case k.Tur == olayIstek:
		m = m.istegiAc(k.ID)
	case acik && (m.ekran == ekSorun || m.ekran == ekSorunYorum):
	default:
		m.sorun.acik, m.sorun.kaydir = k.ID, 0
		m.notice = ""
		m.ekran = ekSorun
		m = m.acikOgeyiGorulduSay()
	}
	return m
}

// webSurumAc, sayfanın açtığı ya da üzerinde işlem yaptığı sürümü modelde
// açar.
func (m model) webSurumAc(etiket string) model {
	if _, err := surumBul(m.surum.surumler, etiket); err != nil {
		m = m.surumleriYukle()
		if _, err := surumBul(m.surum.surumler, etiket); err != nil {
			return m
		}
	}
	if m.surum.acik == etiket && m.ekran == ekSurum {
		return m
	}
	return m.surumuAc(etiket)
}

// webBaglamiKur, sayfanın olayının bağlamını (konu, sürüm, dosya) modelde
// kurar: olay, masaüstündeki gibi açık konuya ya da sürüme uygulanır.
func (m model) webBaglamiKur(w webMesaji) model {
	if m.aktifProje == nil {
		return m
	}
	if w.Konu != "" {
		m = m.webKonuAc(w.Konu)
		if w.Yol != "" && m.sorun.acik == w.Konu {
			m.sorun.dosya = gezginKlasoru(w.Yol)
		}
	}
	if w.Etiket != "" {
		m = m.webSurumAc(w.Etiket)
	}
	return m
}

// webVeriDamgasi, sayfanın sekmelerinde gösterilen verinin (konular,
// sürümler, görülenler, çalışma klasörünün durumu) özetidir: değişince proje
// özeti sayfaya yeniden gider, sayfa açık sekmesini yeniler.
func (m model) webVeriDamgasi() string {
	h := fnv.New64a()
	for _, k := range m.sorun.konular {
		fmt.Fprintf(h, "k%s|%s|%d|%d|%s|%d|%q|%q\n", k.ID, k.Durum, k.Son.UnixNano(), len(k.Gecmis), k.Uc, len(k.Onaylayanlar), k.Etiketler, k.Atananlar)
	}
	for _, s := range m.surum.surumler {
		fmt.Fprintf(h, "s%q|%s|%d|%q\n", s.Etiket, s.Kayit, s.Guncelleme.UnixNano(), s.Baslik)
	}
	anahtarlar := make([]string, 0, len(m.gorulen))
	for a := range m.gorulen {
		anahtarlar = append(anahtarlar, a)
	}
	sort.Strings(anahtarlar)
	for _, a := range anahtarlar {
		fmt.Fprintf(h, "g%q|%d\n", a, m.gorulen[a].UnixNano())
	}
	fmt.Fprintf(h, "d%s|%q|%q|%q\n", m.durumProje, m.durum.Degisen, m.durum.Eklenen, m.durum.Silinen)
	hazir := make([]string, 0, len(m.hazir))
	for y := range m.hazir {
		hazir = append(hazir, y)
	}
	sort.Strings(hazir)
	fmt.Fprintf(h, "h%q|b%v|%q|%q|%d|r%d\n", hazir, m.birlesme.var_, m.birlesme.catismalar, m.birlesme.isaretli, m.saklanan, m.webVeriRev)
	if m.kontrol != nil {
		raporBilgi := ""
		if m.kontrol.rapor != nil {
			raporBilgi = fmt.Sprintf("%s:%d", m.kontrol.rapor.kayit, len(m.kontrol.rapor.calismalar))
		}
		fmt.Fprintf(h, "ctl%v|%s|%d|%d|%s|%s\n", m.kontrol.calisiyor, m.kontrol.istek, m.kontrol.simdiki, m.kontrol.toplam, m.kontrol.raporIstek, raporBilgi)
	}
	return fmt.Sprintf("%016x", h.Sum64())
}
