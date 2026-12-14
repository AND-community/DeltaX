package eklenti

import (
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/arayuz"
)

func TestGorulenVeYeni(t *testing.T) {
	dataDir, p, kurucu, uye, _ := olayGrubu(t)
	g, _ := grupOku(dataDir, p.GrupID)
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	var eski, yeni string
	uye.olarak(t, func() {
		eski = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "Eski", Yazar: "ayşe"})
	})
	// İlk kez: eski konular görülmüş sayılır.
	gorulen := gorulenHazirla(dataDir, p.ID, g)
	if n := projeYeniSayisi(dataDir, p.ID, g, ben); n != 0 {
		t.Fatalf("ilk açılışta yeni %d", n)
	}
	uye.olarak(t, func() {
		yeni = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "Yeni", Yazar: "ayşe", TS: time.Now().UTC().Add(time.Second)})
		mustOlay(t, dataDir, p.ID, Olay{Tur: olayYorum, Hedef: eski, Metin: "ek bilgi", Yazar: "ayşe", TS: time.Now().UTC().Add(time.Second)})
	})
	if n := projeYeniSayisi(dataDir, p.ID, g, ben); n != 2 {
		t.Fatalf("başkasının iki etkinliği: %d", n)
	}
	// Kendi yorumum konuyu yeni yapmaz.
	kurucu.olarak(t, func() {
		mustOlay(t, dataDir, p.ID, Olay{Tur: olayYorum, Hedef: eski, Metin: "bakıyorum", Yazar: "kurucu", TS: time.Now().UTC().Add(2 * time.Second)})
	})
	for _, k := range konulariOku(dataDir, p.ID, g) {
		if got, want := konuYeniMi(k, gorulen, ben), k.ID == yeni; got != want {
			t.Errorf("%s yeni mi: %v", k.Baslik, got)
		}
	}
	// Görülünce yeni olmaz.
	k, _ := konuBul(konulariOku(dataDir, p.ID, g), yeni)
	gorulen[k.ID] = k.Son
	if err := gorulenYaz(dataDir, p.ID, gorulen); err != nil {
		t.Fatal(err)
	}
	if n := projeYeniSayisi(dataDir, p.ID, g, ben); n != 0 {
		t.Errorf("görüldükten sonra yeni %d", n)
	}
}

func TestOlayBildirimi(t *testing.T) {
	dataDir, p, kurucu, uye, _ := olayGrubu(t)
	g, _ := grupOku(dataDir, p.GrupID)
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	var id, yorum, benim string
	uye.olarak(t, func() {
		id = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "Çökme", Yazar: "ayşe"})
		yorum = mustOlay(t, dataDir, p.ID, Olay{Tur: olayYorum, Hedef: id, Metin: "x", Yazar: "ayşe"})
	})
	kurucu.olarak(t, func() {
		benim = mustOlay(t, dataDir, p.ID, Olay{Tur: olayYorum, Hedef: id, Metin: "y", Yazar: "kurucu"})
	})
	if m := olayBildirimi(dataDir, p.ID, g, []string{id}, ben); m != "ayşe bir sorun açtı: Çökme" {
		t.Errorf("açılış: %q", m)
	}
	if m := olayBildirimi(dataDir, p.ID, g, []string{yorum}, ben); m != "ayşe yorum yaptı · "+konuNo(id)+" Çökme" {
		t.Errorf("yorum: %q", m)
	}
	if m := olayBildirimi(dataDir, p.ID, g, []string{benim}, ben); m != "" {
		t.Errorf("kendi olayım bildirilmemeli: %q", m)
	}
	if m := olayBildirimi(dataDir, p.ID, g, []string{id, yorum, benim}, ben); !strings.Contains(m, "2") {
		t.Errorf("çoklu: %q", m)
	}
}

// TestBildirimArayuzde: masaüstünde gelen olay köşe bildirimi olur; sekme
// sayacı ve proje listesi yeni etkinliği gösterir, konu açılınca söner.
func TestBildirimArayuzde(t *testing.T) {
	m, _, _ := ornekProje(t, 120, 40)
	m = bas(t, m, "s", "esc") // görülen kaydı oluşsun
	ayse := yeniTestKimligi(t)
	g := *m.aktifGrup
	g.uyeEkleGuncelle(Uye{Ad: "ayşe", PeerID: ayse.peerID})
	if err := grupKaydet(m.dataDir, g); err != nil {
		t.Fatal(err)
	}
	m.aktifGrup = &g
	var id string
	ayse.olarak(t, func() {
		id = mustOlay(t, m.dataDir, m.aktifProje.ID, Olay{Tur: olaySorun, Baslik: "Menü bozuk", Yazar: "ayşe", TS: time.Now().UTC().Add(time.Second)})
	})
	masaustu := m
	masaustu.arayuzKipi = true
	m2, cmd, ok := masaustu.olayBildir(m.aktifProje.ID, []string{id})
	if !ok || cmd == nil || !strings.Contains(m2.notice, "Menü bozuk") {
		t.Fatalf("bildirim: %v %q", ok, m2.notice)
	}
	if b, ok := cmd().(arayuz.Bildirim); !ok || !strings.Contains(b.Metin, "ayşe bir sorun açtı") {
		t.Fatalf("köşe bildirimi %#v", cmd())
	}
	m = bas(t, m, "esc")
	if m.ekran != ekGrupPaneli || m.projeYeni[m.aktifProje.ID] != 1 || !strings.Contains(ekranMetni(t, m), "1 yeni") {
		t.Fatalf("proje listesi: %v %v", m.ekran, m.projeYeni)
	}
	m = bas(t, m, "enter")
	if m.yeniKonuSayisi(olaySorun) != 1 {
		t.Fatalf("sekme sayacı %d", m.yeniKonuSayisi(olaySorun))
	}
	m = bas(t, m, "s")
	if !strings.Contains(ekranMetni(t, m), "● yeni") {
		t.Errorf("listede yeni işareti yok:\n%s", ekranMetni(t, m))
	}
	m = bas(t, m, "enter")
	if m.yeniKonuSayisi(olaySorun) != 0 {
		t.Errorf("açılan konu yeni kalmamalı")
	}
}
