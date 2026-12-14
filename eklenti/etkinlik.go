package eklenti

// etkinlik.go — projenin etkinliği (GitHub'daki Insights): katkıda
// bulunanlar (kayıt ve değiştirdikleri dosya sayısı), son haftaların kayıt
// sayıları, özet sayılar ve kayıtlarla sorun/istek/sürüm olaylarından oluşan
// son etkinlik akışı. Yalnızca yerel depoyu okur.

import (
	"sort"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// Katki, bir kişinin kayıtlarıdır. İmzalı kayıtlar Peer ID'ye, imzasızlar
// yazar adına göre toplanır.
type Katki struct {
	Ad    string
	Peer  string // imzalı kayıtların sahibi (yoksa boş)
	Kayit int
	Dosya int // değiştirdiği dosya sayısı (birleştirme kayıtları hariç)
	Ilk   time.Time
	Son   time.Time
}

// HaftaEtkinligi, bir haftadaki kayıt sayısıdır.
type HaftaEtkinligi struct {
	Baslangic time.Time // haftanın pazartesisi (yerel saat)
	Kayit     int
}

// AkisGirdisi, son etkinlik akışının bir satırıdır.
type AkisGirdisi struct {
	TS     time.Time
	Tur    string // "kayit", olaySorun, olayIstek, olaySurum
	Kimlik string // kaydın hash'i, konunun kimliği ya da sürümün etiketi
	Metin  string
}

// Etkinlik, projenin etkinlik özetidir.
type Etkinlik struct {
	ToplamKayit int
	Sinirli     bool // kayıt sınırına ulaşıldı: sayılar en yeni kayıtlarındır
	Katkilar    []Katki
	Haftalar    []HaftaEtkinligi // eskiden yeniye
	// GunBaslangic ve Gunler: etkinlikGunHaftasi haftalık günlük kayıt
	// sayıları (ısı haritası); Gunler[i], GunBaslangic'tan i gün sonrasıdır
	// (bugüne kadar).
	GunBaslangic time.Time
	Gunler       []int
	Akis         []AkisGirdisi // yeniden eskiye
	Dal, Etiket  int
	AcikSorun    int
	AcikIstek    int
	Surum        int
}

const (
	etkinlikKayitSiniri = 3000
	etkinlikHaftaSayisi = 12
	etkinlikGunHaftasi  = 53
	etkinlikAkisSiniri  = 40
)

// haftaBasi, t'nin haftasının pazartesisidir (yerel saat, 00:00).
func haftaBasi(t time.Time) time.Time {
	t = t.Local()
	gun := (int(t.Weekday()) + 6) % 7 // pazartesi 0
	return time.Date(t.Year(), t.Month(), t.Day()-gun, 0, 0, 0, 0, time.Local)
}

// gunNo, t'nin (yerel saatle) bas gününden kaç gün sonra olduğudur; yaz
// saati geçişlerinde de tam gün sayar.
func gunNo(bas, t time.Time) int {
	t = t.Local()
	a := time.Date(bas.Year(), bas.Month(), bas.Day(), 0, 0, 0, 0, time.UTC)
	b := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}

// etkinlikHesapla, projenin etkinliğini bütün dallardaki kayıtlardan ve
// olaylardan çıkarır.
func etkinlikHesapla(dataDir string, p Proje, g Grup, simdi time.Time) Etkinlik {
	e := Etkinlik{Dal: len(p.Dallar), Etiket: len(p.Etiketler)}

	// Bütün dallardan ulaşılabilen kayıtlar (yeniden eskiye, sınırlı).
	var kayitlar []LogGirdisi
	gorulen := map[string]bool{}
	var kuyruk []string
	for _, d := range dalAnahtarlari(p.Dallar) {
		kuyruk = append(kuyruk, p.Dallar[d])
	}
	for len(kuyruk) > 0 {
		h := kuyruk[0]
		kuyruk = kuyruk[1:]
		if h == "" || gorulen[h] {
			continue
		}
		if len(kayitlar) >= etkinlikKayitSiniri {
			e.Sinirli = true
			break
		}
		gorulen[h] = true
		c, err := commitOku(dataDir, p.ID, h)
		if err != nil {
			continue
		}
		kayitlar = append(kayitlar, LogGirdisi{Hash: h, Commit: c})
		kuyruk = append(kuyruk, c.Ebeveynler...)
	}
	sort.SliceStable(kayitlar, func(i, j int) bool { return kayitlar[i].Commit.TS.After(kayitlar[j].Commit.TS) })
	e.ToplamKayit = len(kayitlar)

	// Katkılar ve haftalar.
	katkilar := map[string]*Katki{}
	ilkHafta := haftaBasi(simdi).AddDate(0, 0, -7*(etkinlikHaftaSayisi-1))
	for i := range etkinlikHaftaSayisi {
		e.Haftalar = append(e.Haftalar, HaftaEtkinligi{Baslangic: ilkHafta.AddDate(0, 0, 7*i)})
	}
	e.GunBaslangic = haftaBasi(simdi).AddDate(0, 0, -7*(etkinlikGunHaftasi-1))
	bugun := gunNo(e.GunBaslangic, simdi)
	e.Gunler = make([]int, bugun+1)
	agaclar := map[string]map[string]AgacGirdi{}
	agac := func(kayit string) map[string]AgacGirdi {
		c, err := commitOku(dataDir, p.ID, kayit)
		if err != nil {
			return nil
		}
		if a, ok := agaclar[c.Agac]; ok {
			return a
		}
		a, _ := agacHaritala(dataDir, p.ID, c.Agac)
		if len(agaclar) > 64 {
			clear(agaclar) // bellek sınırlı kalsın
		}
		agaclar[c.Agac] = a
		return a
	}
	for _, k := range kayitlar {
		c := k.Commit
		anahtar, ad, peer := "ad:"+c.Yazar, c.Yazar, ""
		if kayitImzaDurumu(c) == imzaGecerli {
			anahtar, peer = "peer:"+c.YazarPeer, c.YazarPeer
			ad = uyeAdiBul(g, c.YazarPeer)
			if ad == kisaPeer(c.YazarPeer) && c.Yazar != "" {
				ad = c.Yazar
			}
		}
		kt, ok := katkilar[anahtar]
		if !ok {
			kt = &Katki{Ad: ad, Peer: peer, Ilk: c.TS, Son: c.TS}
			katkilar[anahtar] = kt
		}
		kt.Kayit++
		if c.TS.Before(kt.Ilk) {
			kt.Ilk = c.TS
		}
		if c.TS.After(kt.Son) {
			kt.Son = c.TS
		}
		if len(c.Ebeveynler) <= 1 {
			var once map[string]AgacGirdi
			if len(c.Ebeveynler) == 1 {
				once = agac(c.Ebeveynler[0])
			}
			kt.Dosya += len(agacFarki(once, agac(k.Hash)))
		}
		if g := gunNo(e.GunBaslangic, c.TS); g >= 0 && g < len(e.Gunler) {
			e.Gunler[g]++
		}
		if hafta := haftaBasi(c.TS); !hafta.Before(ilkHafta) {
			if i := int(hafta.Sub(ilkHafta).Hours()/24+0.5) / 7; i >= 0 && i < len(e.Haftalar) {
				e.Haftalar[i].Kayit++
			}
		}
	}
	for _, kt := range katkilar {
		e.Katkilar = append(e.Katkilar, *kt)
	}
	sort.Slice(e.Katkilar, func(i, j int) bool {
		if e.Katkilar[i].Kayit != e.Katkilar[j].Kayit {
			return e.Katkilar[i].Kayit > e.Katkilar[j].Kayit
		}
		return strings.ToLower(e.Katkilar[i].Ad) < strings.ToLower(e.Katkilar[j].Ad)
	})

	// Akış: kayıtlar, konuların (yetkisi denetlenmiş) olayları ve sürümler.
	for _, k := range kayitlar[:min(len(kayitlar), etkinlikAkisSiniri)] {
		e.Akis = append(e.Akis, AkisGirdisi{TS: k.Commit.TS, Tur: "kayit", Kimlik: k.Hash,
			Metin: dil.F("%s kayıt ekledi: %s", k.Commit.Yazar, ilkSatir(k.Commit.Mesaj))})
	}
	for _, k := range konulariOku(dataDir, p.ID, g) {
		if k.Durum == durumAcik {
			if k.Tur == olaySorun {
				e.AcikSorun++
			} else {
				e.AcikIstek++
			}
		}
		acti := dil.F("%s bir sorun açtı: %s", k.Yazar, k.Baslik)
		if k.Tur == olayIstek {
			acti = dil.F("%s bir birleştirme isteği açtı: %s", k.Yazar, k.Baslik)
		}
		e.Akis = append(e.Akis, AkisGirdisi{TS: k.Acilis, Tur: k.Tur, Kimlik: k.ID, Metin: acti})
		for _, gi := range k.Gecmis {
			e.Akis = append(e.Akis, AkisGirdisi{TS: gi.TS, Tur: k.Tur, Kimlik: k.ID, Metin: girdiAciklamasi(gi) + " · " + konuNo(k.ID) + " " + k.Baslik})
		}
	}
	surumler := surumleriOku(dataDir, p.ID, g)
	e.Surum = len(surumler)
	for _, s := range surumler {
		e.Akis = append(e.Akis, AkisGirdisi{TS: s.TS, Tur: olaySurum, Kimlik: s.Etiket, Metin: dil.F("%s %s sürümünü yayınladı: %s", s.Yazar, s.Etiket, s.Baslik)})
	}
	sort.SliceStable(e.Akis, func(i, j int) bool { return e.Akis[i].TS.After(e.Akis[j].TS) })
	if len(e.Akis) > etkinlikAkisSiniri {
		e.Akis = e.Akis[:etkinlikAkisSiniri]
	}
	return e
}

// cubuk, n'nin enCok'a göre blok karakterlerden çubuğudur (en çok genislik).
func cubuk(n, enCok, genislik int) string {
	if n <= 0 || enCok <= 0 {
		return ""
	}
	return strings.Repeat("█", max(1, n*genislik/enCok))
}
