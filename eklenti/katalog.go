package eklenti

// katalog.go — açık depoların kataloğu: her DeltaX'in yerelde tuttuğu,
// yazarlarınca imzalı kayıtlardan oluşan dizin (bkz. katalog_ag.go: kayıtlar
// AND'ın eklenti P2P kanalında yayılır).
//
// Kayıt türleri: "depo" (sahibin yayınladığı açık depo: ad, açıklama,
// konular, dalların imzalı uçları), "yildiz" (bir kullanıcının bir depoya
// verdiği yıldız) ve "ayna" (bir kullanıcının bir depoyu başkalarına da
// sunduğu). Her kayıt yazarının AND kimliğiyle imzalıdır: imza, kaydın JSON
// metninin kendisi (veri) üzerindedir ve kayıt bu metinle taşınır. Böylece
// kaydı kim aktarırsa aktarsın değiştiremez, ileride eklenecek alanlar da
// eski sürümlerde imzayı bozmaz. Aynı (tür, yazar, sahip, depo) için sırası
// (Sira) büyük olan kayıt eskisinin yerine geçer; silinmiş kayıt (Silindi)
// bir mezar taşıdır ve eski kopyaların geri dönmesini önler.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

const (
	katalogDepo   = "depo"
	katalogYildiz = "yildiz"
	katalogAyna   = "ayna"
)

const (
	// katalogKayitSiniri, bir kaydın imzalı metninin en büyük boyutudur.
	katalogKayitSiniri = 8 << 10
	// katalogGelecekPayi, kayıt zamanının yerel saatin ilerisinde
	// olabileceği en çok süredir (saat kayması); daha ilerisi reddedilir —
	// yoksa ileri tarihli bir kayıt sonraki güncellemeleri engellerdi.
	katalogGelecekPayi = 10 * time.Minute
	// katalogMezarOmru, silinmiş kayıtların (mezar taşlarının) tutulduğu
	// süredir.
	katalogMezarOmru = 365 * 24 * time.Hour
)

// katalogToplamSiniri, yerel katalogdaki en çok kayıttır; dolunca en eski
// (kendi kayıtların dışındaki) kayıt düşer.
var katalogToplamSiniri = 20000

// katalogYazarSiniri, bir yazarın tür başına en çok kaydıdır.
var katalogYazarSiniri = map[string]int{katalogDepo: 100, katalogYildiz: 2000, katalogAyna: 200}

// DepoAdresi, katalogdaki bir depodur: sahibi ve kimliği.
type DepoAdresi struct {
	Sahip string `json:"sahip"`
	Depo  string `json:"depo"`
}

// KatalogKaydi, imzalanan kaydın içeriğidir (bkz. dosyanın başı).
type KatalogKaydi struct {
	Tur     string    `json:"tur"`
	Yazar   string    `json:"yazar"`
	YazarAd string    `json:"yazar_ad,omitempty"`
	Sahip   string    `json:"sahip"`
	Depo    string    `json:"depo"`
	Sira    uint64    `json:"sira"`
	Zaman   time.Time `json:"zaman"`
	Silindi bool      `json:"silindi,omitempty"`

	// Yalnızca "depo" kayıtlarında:
	Ad         string            `json:"ad,omitempty"`
	Aciklama   string            `json:"aciklama,omitempty"`
	Konular    []string          `json:"konular,omitempty"`
	Dil        string            `json:"dil,omitempty"`
	Dallar     map[string]string `json:"dallar,omitempty"`
	Varsayilan string            `json:"varsayilan,omitempty"`
	Etiketler  map[string]string `json:"etiketler,omitempty"`
	SonKayit   time.Time         `json:"son_kayit,omitempty"`
	Kaynak     *DepoAdresi       `json:"kaynak,omitempty"`
}

// imzaliKayit, kaydın taşınan ve saklanan hâlidir: Veri, imzalanan JSON
// metnidir (olduğu gibi), Imza onun imzası.
type imzaliKayit struct {
	Veri string `json:"veri"`
	Imza string `json:"imza"`
}

// adres, kaydın ilgili olduğu depodur.
func (k KatalogKaydi) adres() DepoAdresi { return DepoAdresi{Sahip: k.Sahip, Depo: k.Depo} }

// anahtar, kaydın katalogdaki yeridir: aynı anahtarlı kayıtların en yenisi
// tutulur.
func (k KatalogKaydi) anahtar() string {
	return k.Tur + "|" + k.Yazar + "|" + k.Sahip + "|" + k.Depo
}

var (
	errKatalogImza   = errors.New("katalog kaydının imzası geçersiz")
	errKatalogBicim  = errors.New("katalog kaydı geçersiz")
	errKatalogSinir  = errors.New("yazarın katalog kaydı sınırı dolu")
	errKatalogEski   = errors.New("katalogda daha yeni bir kayıt var")
	errKatalogGizli  = errors.New("yazar gizlendi")
	reKatalogKonusu  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,23}$`)
	katalogDalSiniri = 100
	katalogEtiketMax = 200
)

// katalogMetniGecerli, kullanıcıya gösterilecek kısa bir metnin geçerli
// UTF-8 olduğunu, denetim karakteri içermediğini ve en çok enCok harf
// olduğunu denetler.
func katalogMetniGecerli(s string, enCok int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > enCok {
		return false
	}
	for _, r := range s {
		if gorunmezKarakter(r) {
			return false
		}
	}
	return true
}

// gorunmezKarakter, katalog metninde izin verilmeyen karakterdir: denetim
// karakterleri, satır ve paragraf ayırıcıları ve biçim karakterleri (yön
// değiştiriciler, sıfır genişlikli boşluk, BOM…). Bunlarla bir depo ya da
// kişi adı başkasınınkine benzetilebilir ya da ekranda ters gösterilebilir.
// ZWNJ ve ZWJ (U+200C, U+200D) bazı yazı sistemlerinde ve emojide gerektiği
// için kalır.
func gorunmezKarakter(r rune) bool {
	switch {
	case r == '\u200c' || r == '\u200d':
		return false
	case unicode.IsControl(r), r == '\u2028', r == '\u2029', unicode.Is(unicode.Cf, r):
		return true
	}
	return false
}

// peerGecerli, Peer ID'nin imzası doğrulanabilir bir Ed25519 kimliği olduğudur.
func peerGecerli(peer string) bool {
	_, ok := ed25519PeerAnahtari(peer)
	return ok
}

// denetle, kaydın alanlarının biçimini ve sınırlarını denetler (imzadan
// bağımsız).
func (k KatalogKaydi) denetle(simdi time.Time) error {
	if !peerGecerli(k.Yazar) || !peerGecerli(k.Sahip) || !reRastgeleID.MatchString(k.Depo) ||
		k.Zaman.IsZero() || k.Zaman.After(simdi.Add(katalogGelecekPayi)) || k.Sira == 0 ||
		!katalogMetniGecerli(k.YazarAd, 64) {
		return errKatalogBicim
	}
	switch k.Tur {
	case katalogYildiz, katalogAyna:
		if k.Ad != "" || len(k.Dallar) > 0 || k.Kaynak != nil {
			return errKatalogBicim
		}
		return nil
	case katalogDepo:
	default:
		return errKatalogBicim
	}
	if k.Sahip != k.Yazar {
		return errKatalogBicim
	}
	if k.Silindi {
		return nil
	}
	if strings.TrimSpace(k.Ad) == "" || !katalogMetniGecerli(k.Ad, 64) || !katalogMetniGecerli(k.Aciklama, 280) ||
		!katalogMetniGecerli(k.Dil, 24) || len(k.Konular) > 8 {
		return errKatalogBicim
	}
	for _, konu := range k.Konular {
		if !reKatalogKonusu.MatchString(konu) {
			return errKatalogBicim
		}
	}
	if len(k.Dallar) == 0 || len(k.Dallar) > katalogDalSiniri || k.Dallar[k.Varsayilan] == "" {
		return errKatalogBicim
	}
	for ad, uc := range k.Dallar {
		if dalAdiDenetle(ad) != nil || !reHex64.MatchString(uc) {
			return errKatalogBicim
		}
	}
	if len(k.Etiketler) > katalogEtiketMax {
		return errKatalogBicim
	}
	for ad, uc := range k.Etiketler {
		if etiketAdiDenetle(ad) != nil || !reHex64.MatchString(uc) {
			return errKatalogBicim
		}
	}
	if k.Kaynak != nil && (!peerGecerli(k.Kaynak.Sahip) || !reRastgeleID.MatchString(k.Kaynak.Depo) || *k.Kaynak == k.adres()) {
		return errKatalogBicim
	}
	return nil
}

// coz, imzalı kaydı doğrular ve içeriğini döner.
func (h imzaliKayit) coz(simdi time.Time) (KatalogKaydi, error) {
	var k KatalogKaydi
	if len(h.Veri) == 0 || len(h.Veri) > katalogKayitSiniri || json.Unmarshal([]byte(h.Veri), &k) != nil {
		return k, errKatalogBicim
	}
	if err := k.denetle(simdi); err != nil {
		return k, err
	}
	if imzaDogrula(k.Yazar, h.Imza, []byte(h.Veri)) != imzaGecerli {
		return k, errKatalogImza
	}
	return k, nil
}

// katalogKaydiImzala, kaydı bu sürecin kimliğiyle (Yazar olarak) imzalar.
func katalogKaydiImzala(k KatalogKaydi) (imzaliKayit, error) {
	var veri []byte
	_, imza := veriImzala(func(peer string) []byte {
		k.Yazar = peer
		if k.Tur == katalogDepo {
			k.Sahip = peer
		}
		veri, _ = json.Marshal(k)
		return veri
	})
	if imza == "" {
		if sonImzaHatasi != nil {
			return imzaliKayit{}, sonImzaHatasi
		}
		return imzaliKayit{}, errors.New(dil.T("kaydı imzalamak için AND'ın imza izni gerekiyor"))
	}
	if len(veri) > katalogKayitSiniri {
		return imzaliKayit{}, errors.New(dil.T("katalog kaydı çok büyük: daha az dal ya da etiket yayınla"))
	}
	return imzaliKayit{Veri: string(veri), Imza: imza}, nil
}

// ─── Yerel katalog ──────────────────────────────────────────────────────────

// katalogGirdisi, katalogdaki bir kayıttır.
type katalogGirdisi struct {
	K      KatalogKaydi
	Ham    imzaliKayit
	Alindi time.Time
}

// katalog, yerel katalogdur (DeltaX/katalog.json). Eşzamanlı kullanılabilir.
type katalog struct {
	mu       sync.Mutex
	yol      string
	ben      string
	kayitlar map[string]katalogGirdisi
	gizli    map[string]bool
	degisti  bool
}

type katalogDosyasi struct {
	Kayitlar []katalogDosyaGirdisi `json:"kayitlar"`
	Gizli    []string              `json:"gizli,omitempty"`
}

type katalogDosyaGirdisi struct {
	imzaliKayit
	Alindi time.Time `json:"alindi"`
}

func katalogYolu(dataDir string) string { return filepath.Join(kokDizin(dataDir), "katalog.json") }

// katalogAc, yerel kataloğu okur; ben, bu kullanıcının Peer ID'sidir (kendi
// kayıtları sınırlardan muaftır). Okunamayan ya da geçersiz kayıtlar atlanır.
func katalogAc(dataDir, ben string) *katalog {
	k := &katalog{yol: katalogYolu(dataDir), ben: ben, kayitlar: map[string]katalogGirdisi{}, gizli: map[string]bool{}}
	data, err := os.ReadFile(k.yol)
	if err != nil {
		return k
	}
	var d katalogDosyasi
	if json.Unmarshal(data, &d) != nil {
		return k
	}
	for _, p := range d.Gizli {
		if peerGecerli(p) {
			k.gizli[p] = true
		}
	}
	an := simdi()
	for _, g := range d.Kayitlar {
		var kayit KatalogKaydi
		// Dosya yereldir: imza alınırken doğrulandı; burada yalnızca biçim.
		if len(g.Veri) > katalogKayitSiniri || json.Unmarshal([]byte(g.Veri), &kayit) != nil || kayit.denetle(an.Add(katalogGelecekPayi)) != nil {
			continue
		}
		if eski, ok := k.kayitlar[kayit.anahtar()]; !ok || kayit.Sira > eski.K.Sira {
			k.kayitlar[kayit.anahtar()] = katalogGirdisi{K: kayit, Ham: g.imzaliKayit, Alindi: g.Alindi}
		}
	}
	return k
}

// kaydet, katalog değiştiyse dosyaya yazar.
func (k *katalog) kaydet() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.degisti {
		return nil
	}
	d := katalogDosyasi{Kayitlar: make([]katalogDosyaGirdisi, 0, len(k.kayitlar))}
	for _, g := range k.kayitlar {
		d.Kayitlar = append(d.Kayitlar, katalogDosyaGirdisi{imzaliKayit: g.Ham, Alindi: g.Alindi})
	}
	sort.Slice(d.Kayitlar, func(i, j int) bool { return d.Kayitlar[i].Alindi.Before(d.Kayitlar[j].Alindi) })
	for p := range k.gizli {
		d.Gizli = append(d.Gizli, p)
	}
	sort.Strings(d.Gizli)
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(k.yol), 0o700); err != nil {
		return err
	}
	if err := dosya.AtomikYaz(k.yol, data, 0o600); err != nil {
		return err
	}
	k.degisti = false
	return nil
}

// ekle, imzalı bir kaydı doğrulayıp kataloğa alır; kayıt katalogdakinden
// yeni değilse errKatalogEski döner. Kayıt kataloğu değiştirdiyse true.
func (k *katalog) ekle(h imzaliKayit, alindi time.Time) (KatalogKaydi, bool, error) {
	kayit, err := h.coz(alindi)
	if err != nil {
		return kayit, false, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.gizli[kayit.Yazar] {
		return kayit, false, errKatalogGizli
	}
	anahtar := kayit.anahtar()
	if eski, ok := k.kayitlar[anahtar]; ok {
		if kayit.Sira <= eski.K.Sira {
			return kayit, false, errKatalogEski
		}
	} else if kayit.Yazar != k.ben {
		n := 0
		for _, g := range k.kayitlar {
			if g.K.Yazar == kayit.Yazar && g.K.Tur == kayit.Tur {
				n++
			}
		}
		if n >= katalogYazarSiniri[kayit.Tur] {
			return kayit, false, errKatalogSinir
		}
		if len(k.kayitlar) >= katalogToplamSiniri {
			k.enEskiyiDusurKilitli()
		}
	}
	k.kayitlar[anahtar] = katalogGirdisi{K: kayit, Ham: h, Alindi: alindi}
	k.degisti = true
	return kayit, true, nil
}

// enEskiyiDusurKilitli, kendi kayıtların dışındaki en eski kaydı düşürür.
func (k *katalog) enEskiyiDusurKilitli() {
	var enEski string
	var zaman time.Time
	for a, g := range k.kayitlar {
		if g.K.Yazar == k.ben {
			continue
		}
		if enEski == "" || g.K.Zaman.Before(zaman) {
			enEski, zaman = a, g.K.Zaman
		}
	}
	if enEski != "" {
		delete(k.kayitlar, enEski)
	}
}

// temizle, ömrü dolan mezar taşlarını düşürür.
func (k *katalog) temizle(simdi time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for a, g := range k.kayitlar {
		if g.K.Silindi && simdi.Sub(g.K.Zaman) > katalogMezarOmru {
			delete(k.kayitlar, a)
			k.degisti = true
		}
	}
}

// gizle, bir yazarın kayıtlarını katalogdan çıkarır ve bundan sonra
// gelenleri almaz (aktarmaz da); goster geri alır.
func (k *katalog) gizle(peer string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if peer == "" || peer == k.ben {
		return
	}
	k.gizli[peer] = true
	for a, g := range k.kayitlar {
		if g.K.Yazar == peer {
			delete(k.kayitlar, a)
		}
	}
	k.degisti = true
}

func (k *katalog) goster(peer string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.gizli[peer] {
		delete(k.gizli, peer)
		k.degisti = true
	}
}

// gizliler, gizlenen yazarlardır.
func (k *katalog) gizliler() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []string
	for p := range k.gizli {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// girdi, anahtarı verilen kayıttır.
func (k *katalog) girdi(tur, yazar string, a DepoAdresi) (katalogGirdisi, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	g, ok := k.kayitlar[KatalogKaydi{Tur: tur, Yazar: yazar, Sahip: a.Sahip, Depo: a.Depo}.anahtar()]
	return g, ok
}

// sayfa, alındığı sıraya göre sonra'dan sonra alınmış kayıtlardır (yeni
// katılan bir eşe gönderilmek üzere); en çok enCok kayıt, ardından başka
// kayıt kaldıysa devam true.
func (k *katalog) sayfa(sonra time.Time, enCok int) (out []imzaliKayit, son time.Time, devam bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	var secilen []katalogGirdisi
	for _, g := range k.kayitlar {
		if g.Alindi.After(sonra) {
			secilen = append(secilen, g)
		}
	}
	sort.Slice(secilen, func(i, j int) bool { return secilen[i].Alindi.Before(secilen[j].Alindi) })
	if len(secilen) > enCok {
		secilen, devam = secilen[:enCok], true
	}
	for _, g := range secilen {
		out = append(out, g.Ham)
		son = g.Alindi
	}
	return out, son, devam
}

// kendiKayitlari, bu kullanıcının imzaladığı kayıtlardır (yeniden
// yayınlanmak üzere).
func (k *katalog) kendiKayitlari() []imzaliKayit {
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []imzaliKayit
	for _, g := range k.kayitlar {
		if g.K.Yazar == k.ben {
			out = append(out, g.Ham)
		}
	}
	return out
}

// ─── Sorgular ───────────────────────────────────────────────────────────────

// katalogDepoOzeti, katalogda gösterilen bir depodur.
type katalogDepoOzeti struct {
	K           KatalogKaydi
	Yildiz      int
	Ayna        int
	Fork        int
	Yildizladim bool
}

// Katalog sıralamaları.
const (
	siralaEtkinlik = "etkinlik"
	siralaYildiz   = "yildiz"
	siralaAd       = "ad"
)

// depolar, silinmemiş depoları sorguya uyanlar olarak sıralı döner. Sorgu
// boşluklarla ayrılmış sözcüklerdir; her biri adda, açıklamada, konularda,
// dilde ya da sahibin adında geçmelidir ("konu:x" ya da "topic:x" yalnızca
// konularda arar).
func (k *katalog) depolar(sorgu, sirala string) []katalogDepoOzeti {
	k.mu.Lock()
	sayilar := map[DepoAdresi]*katalogDepoOzeti{}
	var depolar []*katalogDepoOzeti
	for _, g := range k.kayitlar {
		if g.K.Tur == katalogDepo && !g.K.Silindi {
			o := &katalogDepoOzeti{K: g.K}
			sayilar[g.K.adres()] = o
			depolar = append(depolar, o)
		}
	}
	for _, g := range k.kayitlar {
		if g.K.Silindi {
			continue
		}
		var hedef *katalogDepoOzeti
		switch g.K.Tur {
		case katalogYildiz, katalogAyna:
			hedef = sayilar[g.K.adres()]
		case katalogDepo:
			if g.K.Kaynak != nil {
				if o := sayilar[*g.K.Kaynak]; o != nil {
					o.Fork++
				}
			}
			continue
		}
		if hedef == nil {
			continue
		}
		if g.K.Tur == katalogYildiz {
			hedef.Yildiz++
			if g.K.Yazar == k.ben {
				hedef.Yildizladim = true
			}
		} else {
			hedef.Ayna++
		}
	}
	k.mu.Unlock()

	sozcukler := strings.Fields(strings.ToLower(sorgu))
	var out []katalogDepoOzeti
	for _, o := range depolar {
		if depoSorguyaUyar(o.K, sozcukler) {
			out = append(out, *o)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch sirala {
		case siralaYildiz:
			if a.Yildiz != b.Yildiz {
				return a.Yildiz > b.Yildiz
			}
		case siralaAd:
			if x, y := strings.ToLower(a.K.Ad), strings.ToLower(b.K.Ad); x != y {
				return x < y
			}
		}
		if ta, tb := depoEtkinligi(a.K), depoEtkinligi(b.K); !ta.Equal(tb) {
			return ta.After(tb)
		}
		return a.K.anahtar() < b.K.anahtar()
	})
	return out
}

// depoEtkinligi, deponun son etkinlik zamanıdır: son kaydı, yoksa kaydın
// yayınlandığı zaman.
func depoEtkinligi(k KatalogKaydi) time.Time {
	if !k.SonKayit.IsZero() && !k.SonKayit.After(k.Zaman.Add(katalogGelecekPayi)) {
		return k.SonKayit
	}
	return k.Zaman
}

func depoSorguyaUyar(k KatalogKaydi, sozcukler []string) bool {
	for _, s := range sozcukler {
		konu, ok := strings.CutPrefix(s, "konu:")
		if !ok {
			konu, ok = strings.CutPrefix(s, "topic:")
		}
		if ok {
			if !slices.Contains(k.Konular, konu) {
				return false
			}
			continue
		}
		alanlar := []string{k.Ad, k.Aciklama, k.Dil, k.YazarAd, strings.Join(k.Konular, " ")}
		bulundu := false
		for _, a := range alanlar {
			if strings.Contains(strings.ToLower(a), s) {
				bulundu = true
				break
			}
		}
		if !bulundu {
			return false
		}
	}
	return true
}

// depoOzeti, bir deponun katalogdaki özetidir.
func (k *katalog) depoOzeti(a DepoAdresi) (katalogDepoOzeti, bool) {
	for _, o := range k.depolar("", siralaEtkinlik) {
		if o.K.adres() == a {
			return o, true
		}
	}
	return katalogDepoOzeti{}, false
}
