package eklenti

// olay.go — sorunlar (GitHub'daki issue) ve birleştirme istekleri (pull
// request). İkisi de değiştirilemez "olay" nesnelerinden oluşur: bir konuyu
// açan olay (sorun ya da istek) ve ona bağlı yorum, kapatma, yeniden açma,
// onay, güncelleme ve birleşti olayları. Olaylar kayıtlar gibi içerik
// adreslidir ('O' tipli nesneler), yazarın AND kimliğiyle imzalanır ve aynı
// şifreli paketlerle grup üyelerine gider; eski DeltaX'ler onları saklar ama
// yok sayar. Bir konunun hâli, olaylarının zaman sırasıyla katlanmasından
// çıkar (konulariOku). Durum değiştiren olaylar yalnızca geçerli imzalı ve
// yetkili kişiden kabul edilir: kapatma/yeniden açma konuyu açan ya da
// grubun kurucusu/bir yöneticisi; onay, isteği açan dışında bir grup üyesi;
// güncelleme isteği açan; "birleşti" bir grup üyesi.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

// Olay türleri.
const (
	olaySorun     = "sorun"      // sorun açar
	olayIstek     = "istek"      // birleştirme isteği açar
	olayYorum     = "yorum"      // konuya yorum
	olayKapat     = "kapat"      // konuyu kapatır
	olayYenidenAc = "yeniden_ac" // kapalı konuyu yeniden açar
	olayOnay      = "onay"       // isteği onaylar
	olayGuncelle  = "guncelle"   // isteğin ucunu (kaynak dalın yeni ucu) değiştirir
	olayBirlesti  = "birlesti"   // istek birleştirildi (Kayit: birleştirme kaydı)
	olayKontrol   = "kontrol"    // isteğin bir kaydındaki kontrollerin sonucu (bkz. kontrol.go)
)

// Konu durumları.
const (
	durumAcik     = "acik"
	durumKapali   = "kapali"
	durumBirlesti = "birlesti"
)

// olayNesnesi, olayların nesne deposundaki tip baytıdır.
const olayNesnesi = 'O'

const (
	maxBaslik = 200
	maxMetin  = 20000
)

// Olay, değiştirilemez bir sorun/istek olayıdır.
type Olay struct {
	Tur       string `json:"tur"`
	Hedef     string `json:"hedef,omitempty"` // bağlı olduğu konu (açan olayın hash'i)
	Baslik    string `json:"baslik,omitempty"`
	Metin     string `json:"metin,omitempty"`
	KaynakDal string `json:"kaynak_dal,omitempty"`
	HedefDal  string `json:"hedef_dal,omitempty"`
	Kayit     string `json:"kayit,omitempty"`  // isteğin ucu, birleştirme kaydı ya da sürümün kaydı
	Etiket    string `json:"etiket,omitempty"` // sürüm olaylarında etiket (bkz. surum.go)
	Yol       string `json:"yol,omitempty"`    // satır yorumunun dosyası (bkz. satir_yorum.go)
	Satir     int    `json:"satir,omitempty"`  // satır yorumunun satırı (Kayit'teki dosyada)
	// Konunun yeni etiketleri ve atananları (bkz. konu_etiket.go).
	KonuEtiketleri []string `json:"konu_etiketleri,omitempty"`
	Atananlar      []string `json:"atananlar,omitempty"`
	// Kontrol olaylarında (bkz. kontrol.go): sonuçlar, checks.json'un
	// SHA-256'sı ve kontrollerin çalıştığı ortam (işletim sistemi/mimari).
	Kontroller     []kontrolSonucu `json:"kontroller,omitempty"`
	KontrolDosyasi string          `json:"kontrol_dosyasi,omitempty"`
	Ortam          string          `json:"ortam,omitempty"`
	Yazar          string          `json:"yazar"`
	TS             time.Time       `json:"ts"`
	YazarPeer      string          `json:"yazar_peer,omitempty"`
	Imza           string          `json:"imza,omitempty"`
}

func acanOlayMi(tur string) bool { return tur == olaySorun || tur == olayIstek }

// durumDegistirenMi, yalnızca imzalıyken geçerli olan olaylardır.
func durumDegistirenMi(tur string) bool { return tur != olayYorum && !acanOlayMi(tur) }

func bilinenOlayMi(tur string) bool {
	switch tur {
	case olaySorun, olayIstek, olayYorum, olayKapat, olayYenidenAc, olayOnay, olayGuncelle, olayBirlesti, olaySurum, olaySurumSil, olayEtiketle, olayAta, olayKontrol:
		return true
	}
	return false
}

// olayImzaVerisi, imzalanan baytlardır: olayın Imza alanı boş JSON'u.
func olayImzaVerisi(o Olay) []byte {
	o.Imza = ""
	data, _ := json.Marshal(o)
	return data
}

// olayImzaDurumu, olayın imzasını yazarın Peer ID'sinden çıkan anahtarla
// doğrular (bkz. imzaDogrula).
func olayImzaDurumu(o Olay) imzaDurumu {
	return imzaDogrula(o.YazarPeer, o.Imza, olayImzaVerisi(o))
}

// ─── Olay dizini ────────────────────────────────────────────────────────────
//
// OLAYLAR.json, projenin bütün olaylarının hash'leridir (geliş sırasıyla, eki
// yalnızca sona yapılır). Konular bu dizinden okunur; gönderilecek yeni
// olaylar da dizindeki sıraya göre bulunur (bkz. pushYap).

func olayDizinYolu(dataDir, projeID string) string {
	return filepath.Join(projeKokDizini(dataDir, projeID), "OLAYLAR.json")
}

// olayDizini, projenin olaylarının hash'leridir.
func olayDizini(dataDir, projeID string) []string {
	var liste []string
	if data, err := os.ReadFile(olayDizinYolu(dataDir, projeID)); err == nil {
		_ = json.Unmarshal(data, &liste)
	}
	return liste
}

// olaylariDizineEkle, yeni olay hash'lerini dizinin sonuna ekler. Çağıran,
// projenin kilidini tutmalıdır.
func olaylariDizineEkle(dataDir, projeID string, hashler ...string) error {
	liste := olayDizini(dataDir, projeID)
	var gorulen = make(map[string]bool, len(liste))
	for _, h := range liste {
		gorulen[h] = true
	}
	eklendi := false
	for _, h := range hashler {
		if reHex64.MatchString(h) && !gorulen[h] {
			gorulen[h] = true
			liste = append(liste, h)
			eklendi = true
		}
	}
	if !eklendi {
		return nil
	}
	data, err := json.Marshal(liste)
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(olayDizinYolu(dataDir, projeID), data, 0o600)
}

// olayEkle, yeni bir olayı (imzalayarak) depoya yazar ve dizine ekler;
// olayın hash'ini döndürür.
func olayEkle(dataDir, projeID string, o Olay) (string, error) {
	o.Baslik = strings.TrimSpace(o.Baslik)
	o.Metin = strings.TrimSpace(o.Metin)
	switch {
	case !bilinenOlayMi(o.Tur):
		return "", fmt.Errorf("bilinmeyen olay türü: %s", o.Tur)
	case surumOlayiMi(o.Tur) && etiketAdiDenetle(o.Etiket) != nil:
		return "", etiketAdiDenetle(o.Etiket)
	case o.Tur == olaySurum && !reHex64.MatchString(o.Kayit):
		return "", fmt.Errorf(dil.T("bilinmeyen kayıt ya da dal: %s"), kisaHash(o.Kayit))
	case acanOlayMi(o.Tur) && o.Baslik == "":
		return "", errors.New(dil.T("başlık boş olamaz"))
	case !acanOlayMi(o.Tur) && !surumOlayiMi(o.Tur) && !reHex64.MatchString(o.Hedef):
		return "", errors.New(dil.T("bilinmeyen sorun ya da istek"))
	case (o.Yol != "" || o.Satir != 0) && (o.Tur != olayYorum || o.Satir < 1 || !gecerliGoreliYol(o.Yol)):
		return "", errors.New(dil.T("geçersiz satır yorumu"))
	case o.Tur == olayYorum && o.Metin == "":
		return "", errors.New(dil.T("yorum boş olamaz"))
	case o.Tur == olayKontrol && (!reHex64.MatchString(o.Kayit) || !kontrolSonuclariGecerli(o.Kontroller)):
		return "", errors.New(dil.T("geçersiz kontrol sonucu"))
	case len([]rune(o.Baslik)) > maxBaslik || len(o.Metin) > maxMetin:
		return "", errors.New(dil.T("başlık ya da metin çok uzun"))
	}
	if o.TS.IsZero() {
		o.TS = time.Now().UTC()
	}
	olayImzala(&o)
	if o.Imza == "" && !durumDegistirenMi(o.Tur) && projeImzaZorunluMu(dataDir, projeID) {
		return "", errors.New(dil.T("bu grup yalnızca imzalı sorun ve yorumları kabul ediyor ama imza alınamadı"))
	}
	if durumDegistirenMi(o.Tur) && o.Imza == "" {
		// İmzasız durum değişikliğini kimse (kendimiz dahil) uygulamaz.
		return "", errors.New(dil.T("bu işlem AND kimliğinle imzalanmalı ama imza alınamadı — AND açık olmalı; komut satırındaysan Ayarlar'da harici bağlantı da açık olmalı"))
	}
	data, err := json.Marshal(o)
	if err != nil {
		return "", err
	}
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return "", err
	}
	defer birak()
	h, err := nesneYaz(dataDir, projeID, olayNesnesi, data)
	if err != nil {
		return "", err
	}
	return h, olaylariDizineEkle(dataDir, projeID, h)
}

// ─── Konular ────────────────────────────────────────────────────────────────

// KonuGirdisi, bir konunun açılıştan sonraki geçmişinde görünen bir olaydır.
type KonuGirdisi struct {
	Hash      string
	Tur       string
	Yazar     string
	YazarPeer string
	Imza      imzaDurumu
	Metin     string
	Kayit     string
	TS        time.Time
	// Satır yorumlarında: dosya, satır ve satırın yorumlandığı kayıttaki metni.
	Yol    string
	Satir  int
	Alinti string
	// Kontrol olaylarında sonuçlar (bkz. kontrol.go).
	Kontroller []kontrolSonucu
}

// Konu, bir sorunun ya da birleştirme isteğinin olaylarından çıkan hâlidir.
type Konu struct {
	ID        string // açan olayın hash'i
	Tur       string // olaySorun ya da olayIstek
	Baslik    string
	Metin     string
	Yazar     string
	YazarPeer string
	Imza      imzaDurumu
	Acilis    time.Time
	Son       time.Time // son etkinlik
	Durum     string
	// Yalnızca isteklerde:
	KaynakDal     string
	HedefDal      string
	Uc            string   // kaynak dalın (son güncellemedeki) ucu
	Onaylayanlar  []string // onaylayanların Peer ID'leri (son güncellemeden sonra)
	BirlesenKayit string
	// Etiketler ve atananlar (Peer ID; bkz. konu_etiket.go).
	Etiketler []string
	Atananlar []string
	// Kontrol sonuçları (yalnızca isteklerde; bkz. kontrol.go), geliş sırasıyla.
	Kontroller []kontrolKaydi
	Gecmis     []KonuGirdisi
}

// olayKaydi, katlamada kullanılan, imzası doğrulanmış bir olaydır.
type olayKaydi struct {
	hash string
	o    Olay
	imza imzaDurumu
	// kayitla: kapatma olayının kaydı bu depoda var ve mesajı konuyu
	// kapatıyor (bkz. sorun_kayit.go).
	kayitla bool
}

// konulariOku, projenin konularını olaylarından kurar: önce açık olanlar,
// her grupta son etkinliği en yeni olan önce.
func konulariOku(dataDir, projeID string, g Grup) []Konu {
	konular := map[string]*Konu{}
	bagli := map[string][]olayKaydi{}
	for _, h := range olayDizini(dataDir, projeID) {
		tip, payload, err := nesneOku(dataDir, projeID, h)
		if err != nil || tip != olayNesnesi {
			continue
		}
		var o Olay
		if json.Unmarshal(payload, &o) != nil || !bilinenOlayMi(o.Tur) {
			continue
		}
		k := olayKaydi{hash: h, o: o, imza: olayImzaDurumu(o)}
		if g.ImzaZorunlu && (k.imza != imzaGecerli || !g.uyeMi(o.YazarPeer)) {
			continue // kural: imzasız ya da grup dışından olay yok sayılır
		}
		if o.Tur == olayKapat && reHex64.MatchString(o.Kayit) {
			if c, err := commitOku(dataDir, projeID, o.Kayit); err == nil {
				k.kayitla = kaydinKapattigi(c.Mesaj, o.Hedef)
			}
		}
		if acanOlayMi(o.Tur) {
			konular[h] = &Konu{ID: h, Tur: o.Tur, Baslik: o.Baslik, Metin: o.Metin, Yazar: o.Yazar, YazarPeer: o.YazarPeer,
				Imza: k.imza, Acilis: o.TS, Son: o.TS, Durum: durumAcik, KaynakDal: o.KaynakDal, HedefDal: o.HedefDal, Uc: o.Kayit}
			continue
		}
		bagli[o.Hedef] = append(bagli[o.Hedef], k)
	}
	out := make([]Konu, 0, len(konular))
	for id, k := range konular {
		olaylar := bagli[id]
		sort.Slice(olaylar, func(i, j int) bool {
			if !olaylar[i].o.TS.Equal(olaylar[j].o.TS) {
				return olaylar[i].o.TS.Before(olaylar[j].o.TS)
			}
			return olaylar[i].hash < olaylar[j].hash
		})
		for _, ok := range olaylar {
			if olayUygula(k, ok, g) {
				girdi := KonuGirdisi{Hash: ok.hash, Tur: ok.o.Tur, Yazar: ok.o.Yazar, YazarPeer: ok.o.YazarPeer,
					Imza: ok.imza, Metin: ok.o.Metin, Kayit: ok.o.Kayit, TS: ok.o.TS}
				if ok.o.Tur == olayYorum && ok.o.Yol != "" {
					girdi.Yol, girdi.Satir = ok.o.Yol, ok.o.Satir
					girdi.Alinti = satirAlintisi(dataDir, projeID, ok.o.Kayit, ok.o.Yol, ok.o.Satir)
				}
				if ok.o.Tur == olayKontrol {
					girdi.Kontroller = ok.o.Kontroller
				}
				k.Gecmis = append(k.Gecmis, girdi)
				if ok.o.TS.After(k.Son) {
					k.Son = ok.o.TS
				}
			}
		}
		out = append(out, *k)
	}
	sort.Slice(out, func(i, j int) bool {
		ai, aj := out[i].Durum == durumAcik, out[j].Durum == durumAcik
		if ai != aj {
			return ai
		}
		if !out[i].Son.Equal(out[j].Son) {
			return out[i].Son.After(out[j].Son)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// olayUygula, bağlı bir olayı konuya uygular; olay geçerli (yetkili) değilse
// konuyu değiştirmez ve false döner.
func olayUygula(k *Konu, ok olayKaydi, g Grup) bool {
	o := ok.o
	imzali := ok.imza == imzaGecerli
	yazarMi := imzali && k.Imza == imzaGecerli && o.YazarPeer == k.YazarPeer
	switch o.Tur {
	case olayYorum:
		return strings.TrimSpace(o.Metin) != ""
	case olayKapat, olayYenidenAc:
		// Kapatmayı konuyu açan, yetkili ya da konuyu kapatan bir kaydı
		// gösteren bir grup üyesi yapabilir. Zaten kapalıyı kapatmak (ya da
		// açığı açmak) geçmişe girmez.
		kayitla := o.Tur == olayKapat && ok.kayitla && imzali && g.uyeMi(o.YazarPeer)
		if k.Durum == durumBirlesti || !(yazarMi || (imzali && g.yetkiliMi(o.YazarPeer)) || kayitla) {
			return false
		}
		if (o.Tur == olayKapat) == (k.Durum == durumKapali) {
			return false
		}
		if o.Tur == olayKapat {
			k.Durum = durumKapali
		} else {
			k.Durum = durumAcik
		}
		return true
	case olayOnay:
		// İmzasız isteğin açanı doğrulanamaz: onay sayılsaydı açan kendi
		// isteğini onaylayabilirdi.
		if k.Tur != olayIstek || k.Durum != durumAcik || !imzali || k.Imza != imzaGecerli || !g.uyeMi(o.YazarPeer) || o.YazarPeer == k.YazarPeer {
			return false
		}
		for _, p := range k.Onaylayanlar {
			if p == o.YazarPeer {
				return false
			}
		}
		k.Onaylayanlar = append(k.Onaylayanlar, o.YazarPeer)
		return true
	case olayGuncelle:
		if k.Tur != olayIstek || k.Durum == durumBirlesti || !yazarMi || !reHex64.MatchString(o.Kayit) {
			return false
		}
		k.Uc = o.Kayit
		k.Onaylayanlar = nil // eski onaylar yeni ucu kapsamaz
		return true
	case olayBirlesti:
		if k.Tur != olayIstek || k.Durum == durumBirlesti || !imzali || !g.uyeMi(o.YazarPeer) {
			return false
		}
		k.Durum = durumBirlesti
		k.BirlesenKayit = o.Kayit
		return true
	case olayEtiketle:
		if !imzali || !g.uyeMi(o.YazarPeer) {
			return false
		}
		etiketler, err := konuEtiketleriniAyristir(strings.Join(o.KonuEtiketleri, ","))
		if err != nil {
			return false
		}
		k.Etiketler = etiketler
		return true
	case olayAta:
		if !imzali || !g.uyeMi(o.YazarPeer) {
			return false
		}
		var atananlar []string
		for _, p := range o.Atananlar {
			if g.uyeMi(p) && !slices.Contains(atananlar, p) {
				atananlar = append(atananlar, p)
			}
		}
		k.Atananlar = atananlar
		return true
	case olayKontrol:
		// Sonucu isteğin bir kaydında kontrolleri çalıştıran üye imzalar;
		// rozet yalnızca isteğin güncel ucundaki sonuçlardan çıkar.
		if k.Tur != olayIstek || k.Durum == durumBirlesti || !imzali || !g.uyeMi(o.YazarPeer) ||
			!reHex64.MatchString(o.Kayit) || !kontrolSonuclariGecerli(o.Kontroller) {
			return false
		}
		k.Kontroller = append(k.Kontroller, kontrolKaydi{Peer: o.YazarPeer, Yazar: o.Yazar, Kayit: o.Kayit,
			Ozet: o.KontrolDosyasi, Ortam: o.Ortam, TS: o.TS, Sonuclar: o.Kontroller})
		return true
	}
	return false
}

// konuBul, kimliği ya da kimliğinin başıyla (en az 4 karakter) bir konuyu bulur.
func konuBul(konular []Konu, onek string) (Konu, error) {
	onek = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(onek), "#"))
	if len(onek) < 4 {
		return Konu{}, fmt.Errorf(dil.T("bilinmeyen sorun ya da istek: %s"), onek)
	}
	var bulunan []Konu
	for _, k := range konular {
		if strings.HasPrefix(k.ID, onek) {
			bulunan = append(bulunan, k)
		}
	}
	switch len(bulunan) {
	case 0:
		return Konu{}, fmt.Errorf(dil.T("bilinmeyen sorun ya da istek: %s"), onek)
	case 1:
		return bulunan[0], nil
	}
	return Konu{}, fmt.Errorf(dil.T("%s birden çok konuya uyuyor; daha uzun yaz"), onek)
}

// konuNo, konunun kısa gösterimidir (#a1b2c3).
func konuNo(id string) string {
	if len(id) > 6 {
		id = id[:6]
	}
	return "#" + id
}

// konuOlayiDenetle, peer'in k konusuna o olayını eklemesinin bir etkisi olup
// olmayacağını önceden söyler: etkisiz olay (yetkisiz kapatma, zaten kapalı
// konuyu kapatma…) hiç yazılmasın, kullanıcı da nedenini bilsin.
func konuOlayiDenetle(k Konu, g Grup, peer string, o Olay) error {
	if o.Tur == olayYorum {
		return nil
	}
	switch {
	case k.Durum == durumBirlesti && o.Tur != olayEtiketle && o.Tur != olayAta:
		return errors.New(dil.T("birleştirilmiş bir istek değiştirilemez"))
	case o.Tur == olayKapat && k.Durum == durumKapali:
		return fmt.Errorf(dil.T("%s zaten kapalı"), konuNo(k.ID))
	case o.Tur == olayYenidenAc && k.Durum == durumAcik:
		return fmt.Errorf(dil.T("%s zaten açık"), konuNo(k.ID))
	}
	o.YazarPeer = peer
	kopya := k
	kopya.Onaylayanlar = append([]string(nil), k.Onaylayanlar...)
	if olayUygula(&kopya, olayKaydi{o: o, imza: imzaGecerli, kayitla: o.Tur == olayKapat && o.Kayit != ""}, g) {
		return nil
	}
	switch {
	case o.Tur == olayKapat || o.Tur == olayYenidenAc:
		return errors.New(dil.T("bunu yalnızca konuyu açan, grubun kurucusu ya da bir yönetici yapabilir"))
	case o.Tur == olayOnay && k.Imza != imzaGecerli:
		return errors.New(dil.T("imzasız bir istek onaylanamaz: açanı doğrulanamıyor"))
	case o.Tur == olayOnay && peer == k.YazarPeer:
		return errors.New(dil.T("kendi isteğini onaylayamazsın"))
	case o.Tur == olayOnay && slices.Contains(k.Onaylayanlar, peer):
		return errors.New(dil.T("bu isteği zaten onayladın"))
	case o.Tur == olayGuncelle:
		return errors.New(dil.T("isteği yalnızca açan güncelleyebilir"))
	case o.Tur == olayKontrol && k.Tur != olayIstek:
		return errors.New(dil.T("kontroller yalnızca birleştirme isteklerinde çalışır"))
	case !g.uyeMi(peer):
		return errors.New(dil.T("bunu yalnızca grup üyeleri yapabilir"))
	}
	return errors.New(dil.T("bu işlem için yetkin yok"))
}

// konuyaOlayEkle, denetledikten sonra konuya bir olay ekler.
func konuyaOlayEkle(dataDir, projeID string, g Grup, k Konu, peer string, o Olay) (string, error) {
	if err := konuOlayiDenetle(k, g, peer, o); err != nil {
		return "", err
	}
	o.Hedef = k.ID
	return olayEkle(dataDir, projeID, o)
}

// durumAdi, konu durumunun gösterilen adıdır.
func durumAdi(d string) string {
	switch d {
	case durumKapali:
		return dil.T("kapalı")
	case durumBirlesti:
		return dil.T("birleşti")
	}
	return dil.T("açık")
}

// girdiAciklamasi, konu geçmişindeki bir olayın tek satırlık özetidir.
func girdiAciklamasi(e KonuGirdisi) string {
	switch e.Tur {
	case olayKapat:
		if e.Kayit != "" {
			return dil.F("%s, %s kaydıyla kapattı", e.Yazar, kisaHash(e.Kayit))
		}
		return dil.F("%s kapattı", e.Yazar)
	case olayYenidenAc:
		return dil.F("%s yeniden açtı", e.Yazar)
	case olayOnay:
		return dil.F("%s onayladı", e.Yazar)
	case olayGuncelle:
		return dil.F("%s yeni kayıtlar ekledi", e.Yazar)
	case olayBirlesti:
		return dil.F("%s birleştirdi", e.Yazar)
	case olayEtiketle:
		return dil.F("%s etiketleri değiştirdi", e.Yazar)
	case olayAta:
		return dil.F("%s atananları değiştirdi", e.Yazar)
	case olayKontrol:
		c := kontrolKaydi{Sonuclar: e.Kontroller}
		if c.gecti() {
			return dil.F("%s kontrolleri çalıştırdı: hepsi geçti (%s)", e.Yazar, kisaHash(e.Kayit))
		}
		return dil.F("%s kontrolleri çalıştırdı: %s kaldı (%s)", e.Yazar, strings.Join(c.kalanlar(), ", "), kisaHash(e.Kayit))
	}
	if e.Yol != "" {
		return dil.F("%s, %s satırına yorum yaptı", e.Yazar, fmt.Sprintf("%s:%d", e.Yol, e.Satir))
	}
	return dil.F("%s yorum yaptı", e.Yazar)
}

// olayOku, depodaki bir olayı okur.
func olayOku(dataDir, projeID, h string) (Olay, error) {
	var o Olay
	tip, payload, err := nesneOku(dataDir, projeID, h)
	if err != nil {
		return o, err
	}
	if tip != olayNesnesi {
		return o, fmt.Errorf("%s bir olay değil", h)
	}
	return o, json.Unmarshal(payload, &o)
}

// yorumSayisi, konunun yorum sayısıdır.
func (k Konu) yorumSayisi() int {
	n := 0
	for _, e := range k.Gecmis {
		if e.Tur == olayYorum {
			n++
		}
	}
	return n
}
