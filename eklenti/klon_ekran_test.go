package eklenti

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
)

// klonluModel, Keşfet kataloğu dolu, katalog kanalı açık ve harita
// deposunun sahibi (zeynep) çevrimiçi olan örnek modeldir.
func klonluModel(t *testing.T, w, h int) (model, DepoAdresi) {
	t.Helper()
	m, _, _ := ornekProje(t, w, h)
	harita := ornekKatalogEkle(t, m)
	m.katAg = yeniKatalogAgi()
	m.katAg.durum = katalogAcik
	m.cevrimici[harita.Sahip] = true
	return m, harita
}

// ornekKlonEkle, grupta harita deposunun klonu olan bir proje kurar:
// kaynaktan gelen dal Uzak Dallar'da "Kaynak" olarak durur.
func ornekKlonEkle(t *testing.T, m model, harita DepoAdresi, ayna bool) Proje {
	t.Helper()
	p, err := projeOlustur(m.dataDir, m.aktifGrup.ID, "Harita Aracı", "")
	if err != nil {
		t.Fatal(err)
	}
	calisma := projeCalismaDizini(m.dataDir, p.ID)
	yazDosya(t, calisma, "index.html", "<h1>Merhaba</h1>\n")
	k := kaydet(t, m.dataDir, p.ID, calisma, "", "İlk sürüm")
	p.Dallar["ana"] = k
	p.Uzaklar = map[string]string{uzakKaynak + "/ana": k}
	p.Kaynak = &KaynakDepo{Adres: harita, Ad: "Harita Aracı", SahipAd: "zeynep", Sira: 1, Alindi: simdi(), Ayna: ayna}
	if err := projeKaydet(m.dataDir, p); err != nil {
		t.Fatal(err)
	}
	return p
}

// kesfetDeposu, ana menüden Keşfet'e girip harita deposunun ayrıntısını açar.
func kesfetDeposu(t *testing.T, m model, harita DepoAdresi) model {
	t.Helper()
	d := bas(t, m, "esc", "esc", "esc", "down", "down", "down", "enter", "down", "enter")
	if d.ekran != ekKesfetDepo || d.kesfet.secili != harita {
		t.Fatalf("depo ayrıntısı açılmadı: %v %+v", d.ekran, d.kesfet.secili)
	}
	return d
}

// tusla, tuşu işler ama dönen komutları çalıştırmaz: klon isteğinin
// gönderimi ve zaman aşımı testte beklenmez.
func tusla(m model, k tea.KeyMsg) (model, tea.Cmd) {
	mm, cmd := m.Update(k)
	return mm.(model), cmd
}

// TestKlon_Terminal: Keşfet'te başkasının deposu k ile klon ekranını açar;
// grup ve aynalık seçilip enter'la istek başlar ve ayrıntıda durumu görünür.
// Kanal kapalıyken ya da istek sürerken neden söylenir.
func TestKlon_Terminal(t *testing.T) {
	m, harita := klonluModel(t, 120, 40)
	d := kesfetDeposu(t, m, harita)
	metin := ekranMetni(t, d)
	for _, beklenen := range []string{"Erişim", "sahibi çevrimiçi", "klonla"} {
		if !strings.Contains(metin, beklenen) {
			t.Errorf("depo ayrıntısı %q içermeli:\n%s", beklenen, metin)
		}
	}
	kapali := d
	kapali.katAg = yeniKatalogAgi()
	if e := bas(t, kapali, "k"); e.ekran != ekKesfetDepo || !e.isErr || !strings.Contains(e.notice, "Katalog kanalı") {
		t.Fatalf("kapalı kanalda klon açıldı: %v %q", e.ekran, e.notice)
	}

	k := bas(t, d, "k")
	if k.ekran != ekKlon || k.klon.adres != harita || !k.klon.ayna || len(k.klon.gruplar) != 1 {
		t.Fatalf("klon ekranı: %v %+v", k.ekran, k.klon)
	}
	if km := ekranMetni(t, k); !strings.Contains(km, "Proje Ekibi") || !strings.Contains(km, "[✓]") || !strings.Contains(km, "imzalı") {
		t.Errorf("klon ekranı grubu, aynalığı ve notları göstermeli:\n%s", km)
	}
	if e := bas(t, k, "esc"); e.ekran != ekKesfetDepo {
		t.Fatalf("esc: %v", e.ekran)
	}
	k = bas(t, k, "a")
	if k.klon.ayna || !strings.Contains(ekranMetni(t, k), "[ ]") {
		t.Fatal("a aynalığı kapatmadı")
	}
	s, cmd := tusla(k, tusBas("enter"))
	b := tekKlon(t, s)
	if s.ekran != ekKesfetDepo || cmd == nil || b.ayna || b.grupID != m.aktifGrup.ID || b.projeID != "" || b.hedef() != harita.Sahip {
		t.Fatalf("klon başlamadı: %v %+v", s.ekran, b)
	}
	if sm := ekranMetni(t, s); !strings.Contains(sm, "Durum") || !strings.Contains(sm, "sahibinden isteniyor") {
		t.Errorf("ayrıntıda klonun durumu yok:\n%s", sm)
	}
	if e := bas(t, s, "k"); e.ekran != ekKesfetDepo || e.isErr || !strings.Contains(e.notice, "zaten isteniyor") {
		t.Fatalf("süren klonda k: %v %q", e.ekran, e.notice)
	}
}

// TestKlon_KlonlanmisDepo: klonlanmış depoda Keşfet klonu gösterir; k
// kaynaktan günceller, o projeyi açar; projede Uzak Dallar ve Görünürlük
// kaynağı ve aynalığı sunar.
func TestKlon_KlonlanmisDepo(t *testing.T) {
	m, harita := klonluModel(t, 120, 40)
	p := ornekKlonEkle(t, m, harita, true)
	d := kesfetDeposu(t, m, harita)
	metin := ekranMetni(t, d)
	for _, beklenen := range []string{"Bu bilgisayarda", "Harita Aracı · Proje Ekibi", "kaynaktan güncelle", "projeyi aç"} {
		if !strings.Contains(metin, beklenen) {
			t.Errorf("depo ayrıntısı %q içermeli:\n%s", beklenen, metin)
		}
	}
	g, _ := tusla(d, tusBas("k"))
	if b := tekKlon(t, g); g.ekran != ekKesfetDepo || b.projeID != p.ID || b.grupID != "" {
		t.Fatalf("kaynaktan güncelleme: %v %+v", g.ekran, b)
	}

	o := bas(t, d, "o")
	if o.ekran != ekProjePaneli || o.aktifProje == nil || o.aktifProje.ID != p.ID {
		t.Fatalf("klon açılmadı: %v", o.ekran)
	}
	o.katAg = yeniKatalogAgi()
	o.katAg.durum = katalogAcik
	u := bas(t, o, "m")
	if um := ekranMetni(t, u); !strings.Contains(um, "Kaynak") || !strings.Contains(um, "kaynaktan güncelle") {
		t.Errorf("Uzak Dallar kaynağı göstermeli:\n%s", um)
	}
	g, _ = tusla(u, tusBas("g"))
	if b := tekKlon(t, g); b.projeID != p.ID {
		t.Fatalf("Uzak Dallar'dan güncelleme: %+v", b)
	}

	y := bas(t, o, "y")
	ym := ekranMetni(t, y)
	for _, beklenen := range []string{"Kaynak: Harita Aracı · zeynep", "Ayna açık", "ctrl+r"} {
		if !strings.Contains(ym, beklenen) {
			t.Errorf("Görünürlük %q içermeli:\n%s", beklenen, ym)
		}
	}
	if r, cmd := tusla(y, tusBas("ctrl+r")); !r.pending || cmd == nil {
		t.Fatal("ctrl+r aynalığı değiştirmedi")
	}
}

// TestKlon_Arayuz: masaüstünde Keşfet ayrıntısındaki Klonla düğmesi
// diyaloğu açar; form gönderilince istek başlar ve düğme kilitlenir.
// Klonlanmış depoda Projeyi aç ile Kaynaktan güncelle, projede de Uzak
// sekmesi ve Görünürlük'teki aynalık düğmesi çalışır.
func TestKlon_Arayuz(t *testing.T) {
	m, harita := klonluModel(t, 140, 40)
	m.arayuzKipi = true
	d := kesfetDeposu(t, m, harita)
	e := d.Arayuz()
	arayuztest.Denetle(t, e)
	if _, ok := arayuztest.Bul(e, "klonla"); !ok || !ekrandaVar(e, "sahibi çevrimiçi") {
		t.Fatalf("Klonla düğmesi ya da erişim yok: %v", arayuztest.Metinler(e))
	}
	mm, _ := d.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "klonla"})
	k := mm.(model)
	e = k.Arayuz()
	arayuztest.Denetle(t, e)
	if e.Diyalog == nil || e.Diyalog.ID != "klonD" {
		t.Fatalf("klon diyaloğu açılmadı: %+v", e.Diyalog)
	}
	if _, ok := arayuztest.Bul(e, "klonFormu"); !ok {
		t.Fatal("klon formu yok")
	}
	mm, _ = k.olayIsle(arayuz.Olay{Olay: arayuz.OlayGonder, ID: "klonFormu", Degerler: map[string]string{"grup": m.aktifGrup.ID, "ayna": "0"}})
	s := mm.(model)
	b := tekKlon(t, s)
	if s.ekran != ekKesfetDepo || b.ayna || b.grupID != m.aktifGrup.ID {
		t.Fatalf("klon başlamadı: %v %+v", s.ekran, b)
	}
	e = s.Arayuz()
	arayuztest.Denetle(t, e)
	if dg, _ := arayuztest.Bul(e, "klonla"); e.Diyalog != nil || !dg.DevreDisi || !ekrandaVar(e, "sahibinden isteniyor") {
		t.Fatalf("süren klon gösterilmedi: %+v %v", e.Diyalog, arayuztest.Metinler(e))
	}

	// Klonlanmış depo.
	m2, harita2 := klonluModel(t, 140, 40)
	p := ornekKlonEkle(t, m2, harita2, false)
	m2.arayuzKipi = true
	d2 := kesfetDeposu(t, m2, harita2)
	e = d2.Arayuz()
	arayuztest.Denetle(t, e)
	for _, id := range []string{"klonuAc", "kaynaktanGuncelle"} {
		if _, ok := arayuztest.Bul(e, id); !ok {
			t.Errorf("%s düğmesi yok", id)
		}
	}
	mm, _ = d2.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "kaynaktanGuncelle"})
	if b := tekKlon(t, mm.(model)); b.projeID != p.ID {
		t.Fatalf("kaynaktan güncelleme: %+v", b)
	}
	mm, _ = d2.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "klonuAc"})
	o := isle(t, mm.(model), nil)
	if o.ekran != ekProjePaneli || o.aktifProje == nil || o.aktifProje.ID != p.ID {
		t.Fatalf("klon açılmadı: %v", o.ekran)
	}
	if e = o.Arayuz(); !ekrandaVar(e, "kaynak: Harita Aracı") {
		t.Errorf("proje başlığında kaynak yok: %v", arayuztest.Metinler(e))
	}
	o.katAg = yeniKatalogAgi()
	o.katAg.durum = katalogAcik
	mm, cmd := o.olayIsle(arayuz.Olay{Olay: arayuz.OlaySekme, ID: "projeSekmeleri", Deger: "uzak"})
	u := isle(t, mm.(model), cmd)
	e = u.Arayuz()
	arayuztest.Denetle(t, e)
	if _, ok := arayuztest.Bul(e, "kaynaktanGuncelle"); !ok || !ekrandaVar(e, "Kaynak") {
		t.Fatalf("Uzak sekmesinde kaynak yok: %v", arayuztest.Metinler(e))
	}
	mm, _ = u.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "kaynaktanGuncelle"})
	if b := tekKlon(t, mm.(model)); b.projeID != p.ID {
		t.Fatalf("Uzak sekmesinden güncelleme: %+v", b)
	}

	mm, cmd = o.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "gorunurluk"})
	y := isle(t, mm.(model), cmd)
	e = y.Arayuz()
	arayuztest.Denetle(t, e)
	if ad, ok := arayuztest.Bul(e, "aynaDegistir"); !ok || ad.Metin != "Ayna ol" || !ekrandaVar(e, "Ayna kapalı") {
		t.Fatalf("aynalık düğmesi: %v %+v", ok, ad)
	}
	if mm, cmd = y.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "aynaDegistir"}); !mm.(model).pending || cmd == nil {
		t.Fatal("aynalık değişmedi")
	}
}
