package eklenti

// cihaz_esitle.go — aynı kimliğin öbür cihazlarıyla ("kendi cihazlar")
// grupların ve projelerin eşitlenmesi.
//
// Bir üyenin gönderdiği paket kimliğin yalnızca bir cihazına ulaşır; kendi
// cihazlar ise birbirine üye gibi paket gönderemez (aynı Peer ID). Bu
// dosyadaki protokol AND'ın kendi cihazlar kanalında çalışır (bkz.
// cihaz_ag.go): kanal yalnızca aynı kimliği kanıtlamış cihazlar arasındadır
// ve uçtan uca şifrelidir; grubun anahtarı yalnızca bu kanaldan geçer.
//
// Akış çekmedir: her cihaz özetini (gruplar, silinen gruplar, projelerin dal
// uçları, olay ve etiket özetleri) gönderir; alan taraf eksiğini ister; karşı
// taraf grubun tam kaydını ve projenin eksik nesnelerini (grup anahtarıyla
// şifreli paket) gönderir.
//
// Dallar uzak izleme gibi işler: yerel dal karşıdakinin atasıysa ileri
// sarılır; ayrışmışsa (ya da ileri sarmayı kaydedilmemiş değişiklik, imza
// kuralı ya da dal koruması engellerse) karşının ucu "cihaz:<id>/<dal>" uzak
// ucu olur ve birleştirmeyi kullanıcı yapar. Karşıda yeni açılan dal burada
// da açılır; burada silinmiş bir dal geri gelmez; karşıda silinen dal, burada
// o günden beri ilerlememişse burada da silinir. Gruplarda son değişen kayıt
// kazanır; bir cihazda çıkılan grup öbürlerinde de silinir.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

const (
	// cihazKanali, DeltaX'in kendi cihazlar kanalındaki adıdır.
	cihazKanali = "deltax-cihaz"
	// cihazSurumu, iletilerin biçimidir; başka sürümdeki ileti yok sayılır.
	cihazSurumu = 1
	// cihazUzakOneki, öbür kendi cihazın uçlarının Uzaklar'daki önekidir
	// ("cihaz:<id>/<dal>").
	cihazUzakOneki = "cihaz:"
	// cihazPaketOneki ve cihazGrupOneki, kanaldan gelen dosyaların adlarıdır.
	cihazPaketOneki = "dxc-"
	cihazGrupOneki  = "dxg-"
	// cihazAzamiIleti, bir iletinin JSON'unun üst sınırıdır (AND 48 KiB taşır).
	cihazAzamiIleti = 40 << 10
	// cihazAzamiGrupDosyasi, dosyayla gelen grup kaydının üst sınırıdır.
	cihazAzamiGrupDosyasi = 4 << 20

	cihazOzet = "ozet"
	cihazIste = "iste"
	cihazGrup = "grup"

	// alinanProjeAdi, adı bilinmeden alınmış projenin yer tutucusudur (bkz.
	// pushPaketiIsle).
	alinanProjeAdi = "(alınan proje)"
)

var reCihazKimligi = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

// cihazGonderMu, özetin ve paketlerin hazırlanıp gönderilmesini sıraya
// koyar: karşı cihaz durumları gönderildikleri sırada, yani hiçbir zaman
// eskisi yenisinden sonra gelmeyecek biçimde alır.
var cihazGonderMu sync.Mutex

// cihazMesaji, kanaldaki iletidir.
type cihazMesaji struct {
	V   int    `json:"v"`
	Tur string `json:"tur"`
	// ozet: Iz gönderenin özetinin izidir, Bildigi gönderenin alandan en
	// son aldığı özetin izi (alanın yanıtlaması gerekip gerekmediği).
	Iz       string               `json:"iz,omitempty"`
	Bildigi  string               `json:"bildigi,omitempty"`
	Gruplar  []cihazGrupOzeti     `json:"gruplar,omitempty"`
	Silinen  map[string]time.Time `json:"silinen,omitempty"`
	Projeler []cihazProjeKaydi    `json:"projeler,omitempty"`
	// iste
	IsteGrup  []string           `json:"iste_grup,omitempty"`
	IsteProje []cihazProjeIstegi `json:"iste_proje,omitempty"`
	// grup
	Grup *Grup `json:"grup,omitempty"`
}

// cihazGrupOzeti, bir grubun özetteki hâlidir.
type cihazGrupOzeti struct {
	ID         string    `json:"id"`
	Ozet       string    `json:"ozet"`
	Guncelleme time.Time `json:"guncelleme,omitzero"`
	Katildi    time.Time `json:"katildi,omitzero"`
}

// cihazProjeKaydi, bir projenin öbür kendi cihaza giden kaydıdır. Çalışma
// klasörü, yayın ve kaynak bilgisi cihaza özgüdür, gitmez.
type cihazProjeKaydi struct {
	ID          string            `json:"id"`
	GrupID      string            `json:"grup"`
	Ad          string            `json:"ad"`
	OlusturmaTS time.Time         `json:"olusturma_ts"`
	AktifDal    string            `json:"aktif_dal"`
	Dallar      map[string]string `json:"dallar"`
	Uzaklar     map[string]string `json:"uzaklar,omitempty"`
	OlayOzeti   string            `json:"olay_ozeti,omitempty"`
	EtiketOzeti string            `json:"etiket_ozeti,omitempty"`
	// Gonderilen yalnızca pakettedir (özette yer kaplamasın).
	Gonderilen map[string]string `json:"gonderilen,omitempty"`
}

// cihazProjeIstegi, eksik bir projenin istenmesidir: Bilinen, isteyende
// bulunan uçlardır (paket bunların atalarını taşımaz).
type cihazProjeIstegi struct {
	ID      string   `json:"id"`
	Bilinen []string `json:"bilinen,omitempty"`
	Olaylar bool     `json:"olaylar,omitempty"`
}

func cihazKimligiGecerli(id string) bool { return reCihazKimligi.MatchString(id) }

// ─── Özet ───────────────────────────────────────────────────────────────────

// grupIcerikOzeti, grubun Guncelleme dışındaki içeriğinin özetidir.
func grupIcerikOzeti(g Grup) string {
	g.Guncelleme = time.Time{}
	data, _ := json.Marshal(g)
	t := sha256.Sum256(data)
	return hex.EncodeToString(t[:16])
}

// olayKumeOzeti, olay kümesinin (sırasız) özetidir; olay yoksa boştur.
func olayKumeOzeti(olaylar []string) string {
	if len(olaylar) == 0 {
		return ""
	}
	sirali := slices.Clone(olaylar)
	sort.Strings(sirali)
	t := sha256.Sum256([]byte(strings.Join(slices.Compact(sirali), "\n")))
	return hex.EncodeToString(t[:16])
}

// etiketOzeti, etiket adları ve kayıtlarının özetidir; etiket yoksa boştur.
func etiketOzeti(etiketler map[string]Etiket) string {
	if len(etiketler) == 0 {
		return ""
	}
	var b strings.Builder
	for _, ad := range slices.Sorted(maps.Keys(etiketler)) {
		b.WriteString(ad + "\x00" + etiketler[ad].Kayit + "\n")
	}
	t := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(t[:16])
}

// cihazKaydiYap, projenin kaydıdır; paketIcin doluysa Gonderilen de girer.
func cihazKaydiYap(dataDir string, p Proje, paketIcin bool) cihazProjeKaydi {
	k := cihazProjeKaydi{ID: p.ID, GrupID: p.GrupID, Ad: p.Ad, OlusturmaTS: p.OlusturmaTS, AktifDal: p.AktifDal,
		Dallar: maps.Clone(p.Dallar), OlayOzeti: olayKumeOzeti(olayDizini(dataDir, p.ID)), EtiketOzeti: etiketOzeti(p.Etiketler)}
	if k.Dallar == nil {
		k.Dallar = map[string]string{}
	}
	for a, v := range p.Uzaklar {
		if strings.HasPrefix(a, cihazUzakOneki) {
			continue // öbür cihazların uçları bu cihaza özgüdür
		}
		if k.Uzaklar == nil {
			k.Uzaklar = map[string]string{}
		}
		k.Uzaklar[a] = v
	}
	if paketIcin {
		k.Gonderilen = maps.Clone(p.Gonderilen)
	}
	return k
}

// cihazOzetiHazirla, bu cihazın özet iletilerini (her biri cihazAzamiIleti
// altında) ve özetin izini döndürür: iz değişmediyse gönderilecek yeni bir
// şey yoktur.
func cihazOzetiHazirla(dataDir string) ([]cihazMesaji, string) {
	gruplar := gruplariListele(dataDir)
	var ozetler []cihazGrupOzeti
	var projeler []cihazProjeKaydi
	for _, g := range gruplar {
		ozetler = append(ozetler, cihazGrupOzeti{ID: g.ID, Ozet: grupIcerikOzeti(g), Guncelleme: g.Guncelleme, Katildi: g.Katildi})
		for _, p := range projeleriListele(dataDir, g.ID) {
			projeler = append(projeler, cihazKaydiYap(dataDir, p, false))
		}
	}
	sort.Slice(ozetler, func(i, j int) bool { return ozetler[i].ID < ozetler[j].ID })
	sort.Slice(projeler, func(i, j int) bool { return projeler[i].ID < projeler[j].ID })
	silinen := silinenGruplar(dataDir)

	tum, _ := json.Marshal(cihazMesaji{V: cihazSurumu, Tur: cihazOzet, Gruplar: ozetler, Silinen: silinen, Projeler: projeler})
	t := sha256.Sum256(tum)
	return cihazOzetSayfalari(ozetler, silinen, projeler), hex.EncodeToString(t[:16])
}

// cihazOzetSayfalari, özeti iletilere böler. Her ileti kendi başına
// işlenebilir: gruplar ve silinenler ilk iletidedir (projeler gruplarından
// önce gelmesin), projeler sığdıkları kadar.
func cihazOzetSayfalari(gruplar []cihazGrupOzeti, silinen map[string]time.Time, projeler []cihazProjeKaydi) []cihazMesaji {
	const pay = 256 // zarfın kendisi (iz ve bildiği dahil)
	var sayfalar []cihazMesaji
	sayfa := cihazMesaji{V: cihazSurumu, Tur: cihazOzet, Silinen: silinen}
	boyut := pay + 48*len(silinen)
	kapat := func() {
		sayfalar = append(sayfalar, sayfa)
		sayfa = cihazMesaji{V: cihazSurumu, Tur: cihazOzet}
		boyut = pay
	}
	for _, g := range gruplar {
		data, _ := json.Marshal(g)
		if boyut+len(data)+1 > cihazAzamiIleti && (len(sayfa.Gruplar) > 0 || len(sayfa.Silinen) > 0) {
			kapat()
		}
		sayfa.Gruplar = append(sayfa.Gruplar, g)
		boyut += len(data) + 1
	}
	for _, p := range projeler {
		data, _ := json.Marshal(p)
		if len(data)+pay > cihazAzamiIleti {
			// Çok sayıda üye ucu: uçlar paketle gelir.
			p.Uzaklar = nil
			if data, _ = json.Marshal(p); len(data)+pay > cihazAzamiIleti {
				continue // dalları bile sığmayan proje eşitlenmez
			}
		}
		if boyut+len(data)+1 > cihazAzamiIleti {
			kapat()
		}
		sayfa.Projeler = append(sayfa.Projeler, p)
		boyut += len(data) + 1
	}
	if len(sayfa.Gruplar) > 0 || len(sayfa.Projeler) > 0 || len(sayfa.Silinen) > 0 || len(sayfalar) == 0 {
		kapat()
	}
	return sayfalar
}

// ─── Özetin işlenmesi ───────────────────────────────────────────────────────

// cihazOzetSonucu, karşı cihazın özetinin burada yol açtıklarıdır.
type cihazOzetSonucu struct {
	iste     [][]byte // karşıya gidecek istek iletileri
	silinen  []string // burada silinen gruplar
	projeler []cihazUygulamaSonucu
}

// cihazOzetiIsle, karşı cihazın bir özet iletisini işler: silinen grupları
// siler, eksik ya da eski grupları ve nesnesi eksik projeleri ister; nesnesi
// burada olan projelerin dallarını hemen uygular.
func cihazOzetiIsle(dataDir, cihazID, cihazAdi, yazar string, o cihazMesaji) cihazOzetSonucu {
	return cihazOzetiIsleGruplu(dataDir, cihazID, cihazAdi, yazar, o, map[string]bool{})
}

// cihazOzetiIsleGruplu, birden çok sayfaya bölünmüş cihaz özetleri arasında
// istenenGruplar kümesini paylaşarak grup ve proje isteklerini eşgüdümler.
func cihazOzetiIsleGruplu(dataDir, cihazID, cihazAdi, yazar string, o cihazMesaji, istenenGrup map[string]bool) cihazOzetSonucu {
	if istenenGrup == nil {
		istenenGrup = map[string]bool{}
	}
	var s cihazOzetSonucu
	for id, an := range o.Silinen {
		if !reRastgeleID.MatchString(id) {
			continue
		}
		if g, err := grupOku(dataDir, id); err == nil {
			// Karşıda çıkıldıktan sonra burada yeniden katılınmadıysa.
			if g.Katildi.Before(an) && grupSilZamanla(dataDir, id, an) == nil {
				s.silinen = append(s.silinen, id)
			}
			continue
		}
		silinenGrupKaydet(dataDir, id, an) // üçüncü bir cihaza da gitsin
	}
	sort.Strings(s.silinen)

	yerelSilinen := silinenGruplar(dataDir)
	var isteGrup []string
	for _, r := range o.Gruplar {
		if !reRastgeleID.MatchString(r.ID) || istenenGrup[r.ID] {
			continue
		}
		g, err := grupOku(dataDir, r.ID)
		if err != nil {
			if an, silindi := yerelSilinen[r.ID]; silindi && !r.Katildi.After(an) {
				continue // burada çıkıldı: karşıda da silinecek
			}
		} else if !grupKarsidakiYeniMi(g, r.Guncelleme, r.Ozet) {
			continue
		}
		istenenGrup[r.ID] = true
		isteGrup = append(isteGrup, r.ID)
	}

	var isteProje []cihazProjeIstegi
	for _, r := range o.Projeler {
		if !reRastgeleID.MatchString(r.ID) || !reRastgeleID.MatchString(r.GrupID) {
			continue
		}
		if _, err := grupOku(dataDir, r.GrupID); err != nil && !istenenGrup[r.GrupID] {
			continue
		}
		p, err := projeOku(dataDir, r.ID)
		if err != nil {
			if os.IsNotExist(err) {
				isteProje = append(isteProje, cihazProjeIstegi{ID: r.ID, Olaylar: r.OlayOzeti != ""})
			}
			continue
		}
		if p.GrupID != r.GrupID {
			continue
		}
		olayFarki := r.OlayOzeti != "" && r.OlayOzeti != olayKumeOzeti(olayDizini(dataDir, p.ID))
		etiketFarki := r.EtiketOzeti != "" && r.EtiketOzeti != etiketOzeti(p.Etiketler)
		if olayFarki || etiketFarki || cihazNesneEksik(dataDir, r) {
			isteProje = append(isteProje, cihazProjeIstegi{ID: r.ID, Bilinen: yerelUclar(p), Olaylar: olayFarki})
			continue
		}
		if u, err := cihazKaydiniUygula(dataDir, cihazID, cihazAdi, yazar, r, nil); err == nil && u.degisti {
			s.projeler = append(s.projeler, u)
		}
	}
	s.iste = cihazIstekSayfalari(isteGrup, isteProje)
	return s
}

// grupKarsidakiYeniMi, karşıdaki grup kaydının buradakinden yeni olduğudur:
// son değişen kazanır, aynı anda değişmişse (ya da ikisi de zamansızsa)
// özeti büyük olan; böylece iki cihaz aynı kayıtta buluşur.
func grupKarsidakiYeniMi(yerel Grup, guncelleme time.Time, ozet string) bool {
	yerelOzet := grupIcerikOzeti(yerel)
	if yerelOzet == ozet {
		return false
	}
	if !guncelleme.Equal(yerel.Guncelleme) {
		return guncelleme.After(yerel.Guncelleme)
	}
	return ozet > yerelOzet
}

// cihazNesneEksik, kayıttaki uçlardan burada nesnesi olmayan var mı.
func cihazNesneEksik(dataDir string, r cihazProjeKaydi) bool {
	for _, uclar := range []map[string]string{r.Dallar, r.Uzaklar} {
		for _, uc := range uclar {
			if reHex64.MatchString(uc) && !nesneVarMi(dataDir, r.ID, uc) {
				return true
			}
		}
	}
	return false
}

// yerelUclar, projenin burada bulunan dal ve uzak uçlarıdır (paket
// isteğinde: karşı taraf bunların atalarını göndermez).
func yerelUclar(p Proje) []string {
	var out []string
	for _, uclar := range []map[string]string{p.Dallar, p.Uzaklar} {
		for _, uc := range uclar {
			if reHex64.MatchString(uc) {
				out = append(out, uc)
			}
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// cihazIstekSayfalari, istekleri iletilere böler.
func cihazIstekSayfalari(gruplar []string, projeler []cihazProjeIstegi) [][]byte {
	if len(gruplar) == 0 && len(projeler) == 0 {
		return nil
	}
	const pay = 256
	var sayfalar [][]byte
	sayfa := cihazMesaji{V: cihazSurumu, Tur: cihazIste, IsteGrup: gruplar}
	boyut := pay + 20*len(gruplar)
	for _, p := range projeler {
		// Bilinen uçlar paketi küçültmek içindir: sığmazsa kırpılır.
		if sinir := (cihazAzamiIleti - pay - 128) / 67; len(p.Bilinen) > sinir {
			p.Bilinen = p.Bilinen[:sinir]
		}
		data, _ := json.Marshal(p)
		if boyut+len(data)+1 > cihazAzamiIleti {
			veri, _ := json.Marshal(sayfa)
			sayfalar = append(sayfalar, veri)
			sayfa = cihazMesaji{V: cihazSurumu, Tur: cihazIste}
			boyut = pay
		}
		sayfa.IsteProje = append(sayfa.IsteProje, p)
		boyut += len(data) + 1
	}
	veri, _ := json.Marshal(sayfa)
	return append(sayfalar, veri)
}

// ─── Kaydın uygulanması ─────────────────────────────────────────────────────

// cihazUygulamaSonucu, öbür cihazdan gelen bir proje kaydının burada
// yaptıklarıdır.
type cihazUygulamaSonucu struct {
	projeID, grupID, ad string
	yeni                bool     // proje bu cihazda yeni açıldı
	ilerleyen           []string // ileri sarılan ya da yeni açılan dallar
	ayrisan             []string // uzak uç olarak kalan dallar
	engel               string   // etkin dalın ileri sarılamama nedeni
	degisti             bool
	nesne               int
	olaylar             []string
}

// cihazKaydiniUygula, öbür cihazdan gelen proje kaydını uygular (bkz.
// dosyanın başı). Kaydın uçlarının nesneleri burada olmalıdır; olmayan uç
// atlanır, bir sonraki eşitlemede paketle gelir. etiketler pakettendir.
func cihazKaydiniUygula(dataDir, cihazID, cihazAdi, yazar string, r cihazProjeKaydi, etiketler map[string]Etiket) (cihazUygulamaSonucu, error) {
	s := cihazUygulamaSonucu{projeID: r.ID, grupID: r.GrupID}
	if !reRastgeleID.MatchString(r.ID) || !reRastgeleID.MatchString(r.GrupID) || !cihazKimligiGecerli(cihazID) {
		return s, errors.New(dil.T("geçersiz cihaz kaydı"))
	}
	g, err := grupOku(dataDir, r.GrupID)
	if err != nil {
		return s, err
	}
	if _, err := os.Stat(projeMetaYolu(dataDir, r.ID)); os.IsNotExist(err) {
		if err := cihazProjesiAc(dataDir, r); err != nil {
			return s, err
		}
		s.yeni, s.degisti = true, true
	}

	birak, err := projeKilitle(dataDir, r.ID)
	if err != nil {
		return s, err
	}
	defer birak()
	p, err := projeOku(dataDir, r.ID)
	if err != nil {
		return s, err
	}
	if p.GrupID != r.GrupID {
		return s, errors.New(dil.T("proje başka bir grubun"))
	}
	if (p.Ad == alinanProjeAdi || p.Ad == dil.T(alinanProjeAdi)) && strings.TrimSpace(r.Ad) != "" && r.Ad != p.Ad {
		p.Ad, s.degisti = projeAdiTemizle(r.Ad), true
	}
	s.ad = p.Ad

	onceki := p.CihazUclari[cihazID]
	gorulen := map[string]string{} // karşının geçerli dalları: yeni taban
	uzak := map[string]string{}    // karşının uzak uç olarak kalan dalları
	aktifHedef := ""
	for _, dal := range slices.Sorted(maps.Keys(r.Dallar)) {
		uc := r.Dallar[dal]
		if dalAdiDenetle(dal) != nil || (uc != "" && (!reHex64.MatchString(uc) || !nesneVarMi(dataDir, p.ID, uc))) {
			continue
		}
		yerel, varMi := p.Dallar[dal]
		if !varMi {
			if eski, gordu := onceki[dal]; gordu {
				// Burada silinmiş: geri gelmez; o günden beri karşıda
				// ilerlediyse yeni kayıtlar uzak uç olarak görünür. Taban
				// silindiği andaki uçta kalır: uzak uç sonraki eşitlemelerde
				// de görünsün.
				gorulen[dal] = eski
				if uc != "" && uc != eski {
					uzak[dal] = uc
				}
				continue
			}
			if _, etiket := p.Etiketler[dal]; etiket {
				if uc != "" {
					uzak[dal] = uc // ad burada bir etiketin
				}
				continue
			}
			// Karşıda yeni açılmış dal burada da açılır. Açılamazsa tabana
			// girmez: bir sonraki eşitlemede yeniden denenir.
			if uc != "" {
				if err := cihazIleriSarilabilir(dataDir, p, g, dal, "", uc); err != nil {
					uzak[dal] = uc
					s.ayrisan = append(s.ayrisan, dal)
					continue
				}
			}
			p.Dallar[dal] = uc
			gorulen[dal] = uc
			s.ilerleyen = append(s.ilerleyen, dal)
			s.degisti = true
			continue
		}
		gorulen[dal] = uc
		if uc == "" || yerel == uc {
			continue
		}
		taban := ortakAta(dataDir, p.ID, yerel, uc)
		if yerel != "" && taban == uc {
			continue // burası önde: karşı bizden alır
		}
		if yerel != "" && taban != yerel {
			uzak[dal] = uc
			s.ayrisan = append(s.ayrisan, dal)
			continue
		}
		if dal == p.AktifDal {
			aktifHedef = uc // çalışma klasörüyle birlikte, aşağıda
			continue
		}
		if err := cihazIleriSarilabilir(dataDir, p, g, dal, yerel, uc); err != nil {
			uzak[dal] = uc
			s.ayrisan = append(s.ayrisan, dal)
			continue
		}
		p.Dallar[dal] = uc
		ileriSarmaKaydet(dataDir, p.ID, dal, yerel, uc)
		s.ilerleyen = append(s.ilerleyen, dal)
		s.degisti = true
	}
	// Karşıda silinen dallar, burada o günden beri ilerlemediyse burada da
	// silinir (etkin dal ve korunan dal hariç).
	for _, dal := range slices.Sorted(maps.Keys(onceki)) {
		if _, hala := r.Dallar[dal]; hala {
			continue
		}
		if yerel, varMi := p.Dallar[dal]; !varMi || yerel != onceki[dal] || dal == p.AktifDal ||
			dalKorumaDenetle(dataDir, p, g, dal, yerel, "") != nil {
			continue
		}
		delete(p.Dallar, dal)
		s.degisti = true
	}

	if cihazUclariniBirlestir(dataDir, p.ID, &p.Uzaklar, r.Uzaklar, uzakAnahtariGecerli) {
		s.degisti = true
	}
	if cihazUclariniBirlestir(dataDir, p.ID, &p.Gonderilen, r.Gonderilen, gonderilenAnahtariGecerli) {
		s.degisti = true
	}
	if gelenEtiketleriAl(dataDir, &p, etiketler) > 0 {
		s.degisti = true
	}

	// Bu cihazın uzak uçları her seferinde yeniden kurulur: ileri sarılan ya
	// da karşıda silinen dalın eski uzak ucu kalmaz.
	onek := cihazUzakOneki + cihazID + "/"
	eskiUzak := map[string]string{}
	for k, v := range p.Uzaklar {
		if strings.HasPrefix(k, onek) {
			eskiUzak[strings.TrimPrefix(k, onek)] = v
			delete(p.Uzaklar, k)
		}
	}
	if aktifHedef != "" {
		uzak[p.AktifDal] = aktifHedef // ileri sarılınca aşağıda kalkar
	}
	for dal, uc := range uzak {
		if p.Uzaklar == nil {
			p.Uzaklar = map[string]string{}
		}
		p.Uzaklar[onek+dal] = uc
	}
	if !maps.Equal(eskiUzak, uzak) {
		s.degisti = true
	}
	kaydet := s.degisti
	if !maps.Equal(p.CihazUclari[cihazID], gorulen) || p.CihazUclari[cihazID] == nil {
		if p.CihazUclari == nil {
			p.CihazUclari = map[string]map[string]string{}
		}
		p.CihazUclari[cihazID] = gorulen
		kaydet = true
	}
	if kaydet {
		if err := projeKaydet(dataDir, p); err != nil {
			return s, err
		}
	}

	if aktifHedef != "" {
		dal := p.AktifDal
		b, err := birlestirKilitli(dataDir, p, aktifHedef, yazar, cihazAdi+"/"+dal, kipIleriSar)
		if err != nil {
			// Uzak uç olarak kalır (yukarıda yazıldı); neden gösterilir.
			s.ayrisan = append(s.ayrisan, dal)
			s.engel = err.Error()
			return s, nil
		}
		if q, err := projeOku(dataDir, p.ID); err == nil {
			delete(q.Uzaklar, onek+dal)
			if err := projeKaydet(dataDir, q); err != nil {
				return s, err
			}
		}
		if b.ileriSarma {
			s.ilerleyen = append(s.ilerleyen, dal)
			s.degisti = true
		}
	}
	return s, nil
}

// cihazProjesiAc, bu cihazda olmayan projenin iskeletini kaydın bilgisiyle
// açar (çalışma klasörü DeltaX'in veri klasöründe).
func cihazProjesiAc(dataDir string, r cihazProjeKaydi) error {
	aktif := r.AktifDal
	if _, varMi := r.Dallar[aktif]; !varMi || dalAdiDenetle(aktif) != nil {
		aktif = "ana"
	}
	ts := r.OlusturmaTS.UTC()
	if ts.IsZero() {
		ts = simdi().UTC()
	}
	ad := projeAdiTemizle(r.Ad)
	if ad == "" {
		ad = alinanProjeAdi
	}
	p := Proje{ID: r.ID, GrupID: r.GrupID, Ad: ad, OlusturmaTS: ts, Dallar: map[string]string{aktif: ""}, AktifDal: aktif}
	if err := os.MkdirAll(projeNesneDizini(dataDir, p.ID), 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(projeCalismaDizini(dataDir, p.ID), 0o700); err != nil {
		return err
	}
	return projeKaydet(dataDir, p)
}

// projeAdiTemizle, başka cihazdan gelen proje adını tek satıra indirir.
func projeAdiTemizle(ad string) string {
	ad = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, ad)
	ad = strings.TrimSpace(ad)
	if r := []rune(ad); len(r) > 120 {
		ad = string(r[:120])
	}
	return ad
}

// cihazIleriSarilabilir, etkin olmayan dalın yerel'den uc'a ileri
// sarılmasına grubun imza kuralının ve dalın korumasının izin verdiğidir.
func cihazIleriSarilabilir(dataDir string, p Proje, g Grup, dal, yerel, uc string) error {
	if err := imzaKuraliDenetle(dataDir, p, uc, yerel); err != nil {
		return err
	}
	return dalKorumaDenetle(dataDir, p, g, dal, yerel, uc)
}

// cihazUclariniBirlestir, karşının uç kümesini (Uzaklar ya da Gonderilen)
// buradakine katar: burada olmayan ya da buradakinin ilerisindeki uç alınır.
func cihazUclariniBirlestir(dataDir, projeID string, hedef *map[string]string, gelen map[string]string, gecerli func(string) bool) bool {
	degisti := false
	for _, k := range slices.Sorted(maps.Keys(gelen)) {
		v := gelen[k]
		if strings.HasPrefix(k, cihazUzakOneki) || !gecerli(k) || !reHex64.MatchString(v) || !nesneVarMi(dataDir, projeID, v) {
			continue
		}
		yerel := (*hedef)[k]
		if yerel == v || (yerel != "" && ortakAta(dataDir, projeID, yerel, v) != yerel) {
			continue
		}
		if *hedef == nil {
			*hedef = map[string]string{}
		}
		(*hedef)[k] = v
		degisti = true
	}
	return degisti
}

// uzakAnahtariGecerli, "üye/dal" biçiminde bir Uzaklar anahtarıdır.
func uzakAnahtariGecerli(k string) bool {
	uye, dal, ok := strings.Cut(k, "/")
	return ok && uyeAnahtariGecerli(uye) && dalAdiDenetle(dal) == nil
}

// gonderilenAnahtariGecerli, "üye/dal" ya da "üye/#uç" biçiminde bir
// Gonderilen anahtarıdır.
func gonderilenAnahtariGecerli(k string) bool {
	uye, sag, ok := strings.Cut(k, "/")
	if !ok || !uyeAnahtariGecerli(uye) {
		return false
	}
	if h, isaretli := strings.CutPrefix(sag, "#"); isaretli {
		return reHex64.MatchString(h)
	}
	return dalAdiDenetle(sag) == nil
}

func uyeAnahtariGecerli(uye string) bool {
	if uye == "" || len(uye) > 128 {
		return false
	}
	for _, r := range uye {
		if r <= ' ' || r == 0x7f || r == '/' {
			return false
		}
	}
	return true
}

// ─── Grup ───────────────────────────────────────────────────────────────────

// cihazGrubuUygula, öbür cihazdan gelen grup kaydını, buradakinden yeniyse
// (ve burada daha sonra silinmediyse) yazar.
func cihazGrubuUygula(dataDir string, g Grup) (bool, error) {
	if !reRastgeleID.MatchString(g.ID) || strings.TrimSpace(g.Sir) == "" {
		return false, errors.New(dil.T("geçersiz grup kaydı"))
	}
	if yerel, err := grupOku(dataDir, g.ID); err == nil {
		if !grupKarsidakiYeniMi(yerel, g.Guncelleme, grupIcerikOzeti(g)) {
			return false, nil
		}
	} else if an, silindi := silinenGruplar(dataDir)[g.ID]; silindi && !g.Katildi.After(an) {
		return false, nil // burada çıkıldı ve karşıda sonradan katılınmadı
	}
	return true, grupYaz(dataDir, g)
}

// cihazGrubuGonder, grubun tam kaydını (anahtarıyla) öbür cihaza gönderir;
// iletiye sığmazsa dosyayla.
func cihazGrubuGonder(c istemci, dataDir, cihazID string, g Grup) error {
	veri, err := json.Marshal(cihazMesaji{V: cihazSurumu, Tur: cihazGrup, Grup: &g})
	if err != nil {
		return err
	}
	if len(veri) <= cihazAzamiIleti {
		return c.OwnDeviceSend(cihazID, cihazKanali, veri)
	}
	return cihazDosyasiGonder(c, dataDir, cihazID, cihazGrupOneki+g.ID+".json", veri)
}

// cihazDosyasiGonder, veriyi geçici bir dosyadan öbür cihaza gönderir.
func cihazDosyasiGonder(c istemci, dataDir, cihazID, ad string, veri []byte) error {
	gecici := gecicilerDizini(dataDir)
	if err := os.MkdirAll(gecici, 0o700); err != nil {
		return err
	}
	dizin, err := os.MkdirTemp(gecici, "cihaz-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dizin) //nolint:errcheck
	yol := filepath.Join(dizin, ad)
	if err := os.WriteFile(yol, veri, 0o600); err != nil {
		return err
	}
	return c.OwnDeviceSendFile(cihazID, cihazKanali, yol)
}

// ─── İstek ve paket ─────────────────────────────────────────────────────────

// cihazIstegiIsle, öbür cihazın isteğini karşılar: grupların tam kaydını ve
// projelerin paketlerini gönderir. Çağıran cihazGonderMu'yu tutar.
func cihazIstegiIsle(c istemci, dataDir, cihazID string, o cihazMesaji) error {
	var hatalar []error
	for _, id := range o.IsteGrup {
		if !reRastgeleID.MatchString(id) {
			continue
		}
		g, err := grupOku(dataDir, id)
		if err != nil {
			continue
		}
		if err := cihazGrubuGonder(c, dataDir, cihazID, g); err != nil {
			hatalar = append(hatalar, err)
		}
	}
	for _, ist := range o.IsteProje {
		if !reRastgeleID.MatchString(ist.ID) {
			continue
		}
		p, err := projeOku(dataDir, ist.ID)
		if err != nil {
			continue
		}
		g, err := grupOku(dataDir, p.GrupID)
		if err != nil {
			continue // grubu burada yok: proje eşitlenmez
		}
		paket, err := cihazPaketiYap(dataDir, p, ist)
		if err != nil {
			hatalar = append(hatalar, err)
			continue
		}
		sifreli, err := sirliSifrele(g.Sir, paket)
		if err != nil {
			hatalar = append(hatalar, err)
			continue
		}
		ad := fmt.Sprintf("%s%s-%s-%d.pack", cihazPaketOneki, g.ID, p.ID, time.Now().UnixNano())
		if err := cihazDosyasiGonder(c, dataDir, cihazID, ad, sifreli); err != nil {
			hatalar = append(hatalar, err)
		}
	}
	return errors.Join(hatalar...)
}

// cihazPaketiYap, projenin karşıda eksik nesnelerini (bütün dalların, üye
// uçlarının ve etiketlerin; istenmişse olayların ve olayların kayıtlarının)
// ve kaydını taşıyan paketi yapar.
func cihazPaketiYap(dataDir string, p Proje, ist cihazProjeIstegi) ([]byte, error) {
	kayit := cihazKaydiYap(dataDir, p, true)
	var kokler []string
	for _, uclar := range []map[string]string{kayit.Dallar, kayit.Uzaklar} {
		for _, uc := range uclar {
			kokler = append(kokler, uc)
		}
	}
	for _, e := range p.Etiketler {
		kokler = append(kokler, e.Kayit)
	}
	var olaylar []string
	if ist.Olaylar {
		olaylar = olayDizini(dataDir, p.ID)
		kokler = append(kokler, olayKayitlari(dataDir, p.ID, olaylar)...)
	}
	var gecerli []string
	for _, k := range kokler {
		if reHex64.MatchString(k) && nesneVarMi(dataDir, p.ID, k) {
			gecerli = append(gecerli, k)
		}
	}
	sort.Strings(gecerli)
	bilinen := map[string]bool{}
	for _, h := range ist.Bilinen {
		if reHex64.MatchString(h) && !bilinen[h] && nesneVarMi(dataDir, p.ID, h) {
			maps.Copy(bilinen, atalariTopla(dataDir, p.ID, h))
		}
	}
	manifest := paketManifest{Dal: p.AktifDal, HeadHash: p.Dallar[p.AktifDal], Etiketler: p.Etiketler, Cihaz: &kayit}
	veri, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	paket, _, err := paketYazHam(dataDir, p.ID, veri, slices.Compact(gecerli), bilinen, olaylar, true)
	return paket, err
}

// cihazPaketAdiAyristir, "dxc-<grup>-<proje>-<ts>.pack" adından grup ve
// proje kimliklerini çıkarır.
func cihazPaketAdiAyristir(ad string) (grupID, projeID string, ok bool) {
	govde, ok := strings.CutPrefix(filepath.Base(ad), cihazPaketOneki)
	if !ok {
		return "", "", false
	}
	parcalar := strings.Split(strings.TrimSuffix(govde, ".pack"), "-")
	if len(parcalar) != 3 || !reRastgeleID.MatchString(parcalar[0]) || !reRastgeleID.MatchString(parcalar[1]) {
		return "", "", false
	}
	return parcalar[0], parcalar[1], true
}

// cihazPaketiIsle, öbür cihazdan gelen paketi çözer, nesnelerini yazar ve
// kaydını uygular.
func cihazPaketiIsle(dataDir, cihazID, cihazAdi, yazar, yol, ad string) (cihazUygulamaSonucu, error) {
	grupID, projeID, ok := cihazPaketAdiAyristir(ad)
	if !ok {
		return cihazUygulamaSonucu{}, errors.New(dil.T("cihaz paketi değil"))
	}
	s := cihazUygulamaSonucu{projeID: projeID, grupID: grupID}
	g, err := grupOku(dataDir, grupID)
	if err != nil {
		return s, fmt.Errorf(dil.T("bilinmeyen grup: %w"), err)
	}
	if p, err := projeOku(dataDir, projeID); err == nil && p.GrupID != grupID {
		return s, errors.New(dil.T("proje başka bir grubun"))
	}
	sifreli, err := os.ReadFile(yol)
	if err != nil {
		return s, err
	}
	acik, err := sirliCoz(g.Sir, sifreli)
	if err != nil {
		return s, fmt.Errorf(dil.T("paket çözülemedi (yanlış grup anahtarı olabilir): %w"), err)
	}
	manifest, n, err := paketUygula(dataDir, projeID, acik)
	if err != nil {
		return s, err
	}
	if manifest.Cihaz == nil || manifest.Cihaz.ID != projeID || manifest.Cihaz.GrupID != grupID {
		return s, errors.New(dil.T("geçersiz cihaz kaydı"))
	}
	s, err = cihazKaydiniUygula(dataDir, cihazID, cihazAdi, yazar, *manifest.Cihaz, manifest.Etiketler)
	s.nesne, s.olaylar = n, manifest.AlinanOlaylar
	if n > 0 {
		s.degisti = true
	}
	return s, err
}

// ─── Kendi cihazların kaydı ─────────────────────────────────────────────────

// cihazKaydi, bir kendi cihazın burada bilinenleridir: adı (uzak uçların
// adlarında) ve onunla son eşitleme anı.
type cihazKaydi struct {
	Ad          string    `json:"ad"`
	Platform    string    `json:"platform,omitempty"`
	SonEsitleme time.Time `json:"son_esitleme,omitzero"`
}

var cihazKayitMu sync.Mutex

func cihazKayitYolu(dataDir string) string { return filepath.Join(kokDizin(dataDir), "cihazlar.json") }

// cihazKayitlari, kendi cihazların kaydıdır (kimlik → kayıt).
func cihazKayitlari(dataDir string) map[string]cihazKaydi {
	cihazKayitMu.Lock()
	defer cihazKayitMu.Unlock()
	return cihazKayitlariOkuKilitli(dataDir)
}

func cihazKayitlariOkuKilitli(dataDir string) map[string]cihazKaydi {
	out := map[string]cihazKaydi{}
	if data, err := os.ReadFile(cihazKayitYolu(dataDir)); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	for id := range out {
		if !cihazKimligiGecerli(id) {
			delete(out, id)
		}
	}
	cihazAdlari.Store(maps.Clone(out))
	return out
}

// cihazAdlari, kendi cihazların son okunan kaydıdır: uzak uçların adları
// her çizimde diskten okunmasın (bkz. uyeAdi, uyeAdiBul).
var cihazAdlari atomic.Value // map[string]cihazKaydi

func cihazAdlariAl() map[string]cihazKaydi {
	k, _ := cihazAdlari.Load().(map[string]cihazKaydi)
	return k
}

// cihazKaydiGuncelle, kimliğin kaydını fn ile değiştirir; değişmediyse
// dosyaya dokunmaz. Güncel kayıtları döndürür.
func cihazKaydiGuncelle(dataDir, id string, fn func(*cihazKaydi)) map[string]cihazKaydi {
	cihazKayitMu.Lock()
	defer cihazKayitMu.Unlock()
	liste := cihazKayitlariOkuKilitli(dataDir)
	if !cihazKimligiGecerli(id) || dataDir == "" {
		return liste
	}
	eski := liste[id]
	yeni := eski
	fn(&yeni)
	if yeni == eski {
		return liste
	}
	liste[id] = yeni
	cihazAdlari.Store(maps.Clone(liste))
	if err := os.MkdirAll(kokDizin(dataDir), 0o700); err == nil {
		if data, err := json.Marshal(liste); err == nil {
			_ = dosya.AtomikYaz(cihazKayitYolu(dataDir), data, 0o600)
		}
	}
	return liste
}

// cihazAdiBul, kendi cihazın gösterilecek adıdır.
func cihazAdiBul(id string) string {
	if k, ok := cihazAdlariAl()[id]; ok && strings.TrimSpace(k.Ad) != "" {
		return safe(k.Ad)
	}
	return dil.F("cihaz %s", kisaPeer(id))
}

// uzakCihazAdi, "cihaz:<id>" uzak anahtarının üye kısmıysa cihazın adını
// ("Dizüstü (cihazın)") verir.
func uzakCihazAdi(peer string) (string, bool) {
	id, ok := strings.CutPrefix(peer, cihazUzakOneki)
	if !ok {
		return "", false
	}
	return dil.F("%s (cihazın)", cihazAdiBul(id)), true
}
