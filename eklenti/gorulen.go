package eklenti

// gorulen.go — bildirimler ve "yeni" işaretleri: her proje için konu ve
// sürüm başına en son görülen etkinlik zamanı (GORULEN.json). Başkasının
// son etkinliği görülmemiş konu ve sürümler "yeni" sayılır; sekmeler ve
// proje listesi bunların sayısını gösterir. Bir paketle olay gelince
// açıklayıcı bir bildirim çıkar (masaüstünde AND'ın köşe bildirimi).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/internal/dosya"
)

// gorulenKayit, anahtar (konu kimliği ya da "surum:"+etiket) → görülen son
// etkinlik zamanıdır.
type gorulenKayit map[string]time.Time

func gorulenYolu(dataDir, projeID string) string {
	return filepath.Join(projeKokDizini(dataDir, projeID), "GORULEN.json")
}

func surumAnahtari(etiket string) string { return "surum:" + etiket }

// gorulenHazirla, projenin görülen kaydını okur. Dosya yoksa (özellik ilk
// kez çalışıyor) bugüne kadarki her şey görülmüş sayılır ve dosya yazılır:
// eski konular bir anda "yeni" görünmesin.
func gorulenHazirla(dataDir, projeID string, g Grup) gorulenKayit {
	kayit := gorulenKayit{}
	data, err := os.ReadFile(gorulenYolu(dataDir, projeID))
	if err == nil && json.Unmarshal(data, &kayit) == nil {
		return kayit
	}
	if !os.IsNotExist(err) && err != nil {
		return kayit
	}
	for _, k := range konulariOku(dataDir, projeID, g) {
		kayit[k.ID] = k.Son
	}
	for _, s := range surumleriOku(dataDir, projeID, g) {
		kayit[surumAnahtari(s.Etiket)] = s.Guncelleme
	}
	_ = gorulenYaz(dataDir, projeID, kayit)
	return kayit
}

func gorulenYaz(dataDir, projeID string, kayit gorulenKayit) error {
	data, err := json.Marshal(kayit)
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(gorulenYolu(dataDir, projeID), data, 0o600)
}

// benMiyim, peer/ad ikilisinin bu kullanıcı olup olmadığıdır (imzasız
// etkinlikte ada bakılır).
func benMiyim(peer, ad string, ben Uye) bool {
	if peer != "" {
		return peer == ben.PeerID
	}
	return ad != "" && ad == ben.Ad
}

// konuYeniMi, konunun son etkinliği başkasınınsa ve görülmemişse doğrudur.
func konuYeniMi(k Konu, gorulen gorulenKayit, ben Uye) bool {
	peer, ad := k.YazarPeer, k.Yazar
	if n := len(k.Gecmis); n > 0 {
		peer, ad = k.Gecmis[n-1].YazarPeer, k.Gecmis[n-1].Yazar
	}
	if benMiyim(peer, ad, ben) {
		return false
	}
	return k.Son.After(gorulen[k.ID])
}

// surumYeniMi, sürüm başkasınınsa ve son hâli görülmemişse doğrudur.
func surumYeniMi(s Surum, gorulen gorulenKayit, ben Uye) bool {
	return s.YazarPeer != ben.PeerID && s.Guncelleme.After(gorulen[surumAnahtari(s.Etiket)])
}

// projeYeniSayisi, projedeki yeni konu ve sürüm sayısıdır.
func projeYeniSayisi(dataDir, projeID string, g Grup, ben Uye) int {
	gorulen := gorulenHazirla(dataDir, projeID, g)
	n := 0
	for _, k := range konulariOku(dataDir, projeID, g) {
		if konuYeniMi(k, gorulen, ben) {
			n++
		}
	}
	for _, s := range surumleriOku(dataDir, projeID, g) {
		if surumYeniMi(s, gorulen, ben) {
			n++
		}
	}
	return n
}

// olayBildirimi, gelen olaylar için kısa bir bildirim metnidir: tek bir
// (başkasının) olayı anlatır, birden çoksa sayısını söyler; bildirilecek
// bir şey yoksa boştur.
func olayBildirimi(dataDir, projeID string, g Grup, hashler []string, ben Uye) string {
	var olaylar []Olay
	for _, h := range hashler {
		if o, err := olayOku(dataDir, projeID, h); err == nil && !benMiyim(o.YazarPeer, o.Yazar, ben) {
			olaylar = append(olaylar, o)
		}
	}
	switch len(olaylar) {
	case 0:
		return ""
	case 1:
	default:
		return dil.F("%d yeni sorun/istek etkinliği alındı.", len(olaylar))
	}
	o := olaylar[0]
	switch o.Tur {
	case olaySorun:
		return dil.F("%s bir sorun açtı: %s", o.Yazar, o.Baslik)
	case olayIstek:
		return dil.F("%s bir birleştirme isteği açtı: %s", o.Yazar, o.Baslik)
	case olaySurum:
		return dil.F("%s %s sürümünü yayınladı: %s", o.Yazar, o.Etiket, o.Baslik)
	case olaySurumSil:
		return dil.F("%d yeni sorun/istek etkinliği alındı.", 1)
	}
	metin := girdiAciklamasi(KonuGirdisi{Tur: o.Tur, Yazar: o.Yazar, Kayit: o.Kayit})
	if k, err := konuBul(konulariOku(dataDir, projeID, g), o.Hedef); err == nil {
		metin += " · " + konuNo(k.ID) + " " + k.Baslik
	}
	return metin
}

// ─── Model ──────────────────────────────────────────────────────────────────

// gorulenleriYukle, etkin projenin görülen kaydını okur.
func (m model) gorulenleriYukle() model {
	if m.aktifProje != nil {
		m.gorulen = gorulenHazirla(m.dataDir, m.aktifProje.ID, m.grup())
	}
	return m
}

// gorulduIsaretle, bir konunun ya da sürümün ts'ye kadarki etkinliğini
// görülmüş sayar.
func (m model) gorulduIsaretle(anahtar string, ts time.Time) model {
	if m.aktifProje == nil || !ts.After(m.gorulen[anahtar]) {
		return m
	}
	yeni := make(gorulenKayit, len(m.gorulen)+1)
	for k, v := range m.gorulen {
		yeni[k] = v
	}
	yeni[anahtar] = ts
	m.gorulen = yeni
	_ = gorulenYaz(m.dataDir, m.aktifProje.ID, yeni)
	return m
}

// acikOgeyiGorulduSay, ayrıntısı açık konuyu ya da sürümü görülmüş sayar.
func (m model) acikOgeyiGorulduSay() model {
	switch m.ekran {
	case ekSorun, ekIstek, ekSorunYorum:
		if k, ok := m.acikSorun(); ok {
			m = m.gorulduIsaretle(k.ID, k.Son)
		}
	case ekSurum:
		if s, ok := m.acikSurum(); ok {
			m = m.gorulduIsaretle(surumAnahtari(s.Etiket), s.Guncelleme)
		}
	}
	return m
}

// yeniKonuSayisi, verilen türdeki yeni konuların sayısıdır.
func (m model) yeniKonuSayisi(tur string) int {
	n := 0
	for _, k := range m.sorun.konular {
		if k.Tur == tur && konuYeniMi(k, m.gorulen, m.kendiUye()) {
			n++
		}
	}
	return n
}

func (m model) yeniSurumSayisi() int {
	n := 0
	for _, s := range m.surum.surumler {
		if surumYeniMi(s, m.gorulen, m.kendiUye()) {
			n++
		}
	}
	return n
}

// projeYenileriHesapla, grup panelindeki projelerin yeni etkinlik sayılarıdır.
func (m model) projeYenileriHesapla() model {
	m.projeYeni = map[string]int{}
	if m.aktifGrup == nil {
		return m
	}
	for _, p := range m.projeler {
		if n := projeYeniSayisi(m.dataDir, p.ID, *m.aktifGrup, m.kendiUye()); n > 0 {
			m.projeYeni[p.ID] = n
		}
	}
	return m
}

// olayBildir, gelen olaylar için bildirim gösterir (masaüstünde köşe
// bildirimi de); bildirilecek bir şey yoksa false döner.
func (m model) olayBildir(projeID string, hashler []string) (model, tea.Cmd, bool) {
	g, err := grupOku(m.dataDir, m.projeGrubu(projeID))
	if err != nil {
		return m, nil, false
	}
	metin := olayBildirimi(m.dataDir, projeID, g, hashler, m.kendiUye())
	if metin == "" {
		return m, nil, false
	}
	m = m.bildirGuncelle(safe(metin), false)
	if m.arayuzKipi {
		return m, arayuz.Bildir(safe(metin), "bilgi"), true
	}
	return m, nil, true
}

// projeGrubu, projenin grup kimliğidir.
func (m model) projeGrubu(projeID string) string {
	if p, err := projeOku(m.dataDir, projeID); err == nil {
		return p.GrupID
	}
	return ""
}
