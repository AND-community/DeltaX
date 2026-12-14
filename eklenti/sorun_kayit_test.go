package eklenti

import (
	"slices"
	"strings"
	"testing"
)

func TestKapatilanlar(t *testing.T) {
	durumlar := []struct {
		mesaj    string
		beklenen []string
	}{
		{"Menü düzeltildi, düzeltir #abcd, #ef01 ve #1234; ayrıca #9999", []string{"abcd", "ef01", "1234"}},
		{"Fixes #ABCD.", []string{"abcd"}},
		{"Çözer #a1b2c3 (açılış)", []string{"a1b2c3"}},
		{"KAPATIR #beef", []string{"beef"}},
		{"#abcd düzeltir", nil},
		{"düzeltir #xyz1", nil},
		{"düzeltir #abc", nil},
		{"closes #abcd and #dead, see #cafe", []string{"abcd", "dead"}},
	}
	for _, d := range durumlar {
		if got := kapatilanlar(d.mesaj); !slices.Equal(got, d.beklenen) {
			t.Errorf("%q: %v, beklenen %v", d.mesaj, got, d.beklenen)
		}
	}
}

// TestSorunKayitlaKapanir: varsayılan dala giren "düzeltir #no" kaydı, sorunu
// açan ya da yönetici olmayan bir üyenin eliyle de sorunu kapatır; kaydı o
// sorunu anmayan bir kapatma yok sayılır.
func TestSorunKayitlaKapanir(t *testing.T) {
	dataDir, p, _, uye, _ := olayGrubu(t)
	mehmet := yeniTestKimligi(t)
	g, _ := grupOku(dataDir, p.GrupID)
	g.uyeEkleGuncelle(Uye{Ad: "mehmet", PeerID: mehmet.peerID})
	if err := grupKaydet(dataDir, g); err != nil {
		t.Fatal(err)
	}
	var id, diger string
	uye.olarak(t, func() {
		id = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "Çökme", Yazar: "ayşe"})
		diger = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "Başka", Yazar: "ayşe"})
	})
	dir := p.calismaDizini(dataDir)
	ben := Uye{Ad: "mehmet", PeerID: mehmet.peerID}
	var ilgisiz string
	mehmet.olarak(t, func() {
		yazDosya(t, dir, "a.txt", "1\n")
		ilgisiz = mustKayit(t, dataDir, p.ID, "ilgisiz değişiklik")
		// Kaydı sorunu anmayan kapatma yazılabilir ama katlamada sayılmaz.
		if _, err := olayEkle(dataDir, p.ID, Olay{Tur: olayKapat, Hedef: diger, Kayit: ilgisiz, Yazar: "mehmet"}); err != nil {
			t.Fatal(err)
		}
		yazDosya(t, dir, "a.txt", "2\n")
		mustKayit(t, dataDir, p.ID, "Menü onarıldı, düzeltir "+konuNo(id))
		if n := sorunlariKayitlarlaKapat(dataDir, p.ID, g, ben); n != 1 {
			t.Fatalf("kapatılan %d", n)
		}
		if n := sorunlariKayitlarlaKapat(dataDir, p.ID, g, ben); n != 0 {
			t.Errorf("ikinci tarama yeniden kapatmamalı: %d", n)
		}
	})
	for _, k := range konulariOku(dataDir, p.ID, g) {
		switch k.ID {
		case id:
			if k.Durum != durumKapali || len(k.Gecmis) != 1 || !strings.Contains(girdiAciklamasi(k.Gecmis[0]), "kaydıyla kapattı") {
				t.Errorf("kayıtla kapanan: %+v", k)
			}
		case diger:
			if k.Durum != durumAcik {
				t.Errorf("ilgisiz kayıtla kapatma sayılmamalı: %+v", k)
			}
		}
	}
}

// TestIstekKapatacagiSorunlar: bir isteğin kayıtlarındaki "düzeltir #no"
// ayrıntıda gösterilir; istek ana dala birleşince sorun kapanır.
func TestIstekKapatacagiSorunlar(t *testing.T) {
	dataDir, p, kurucu, uye, _ := istekKur(t)
	g, _ := grupOku(dataDir, p.GrupID)
	var sorun, istek string
	uye.olarak(t, func() {
		sorun = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "Eksik dosya", Yazar: "ayşe"})
		yazDosya(t, p.calismaDizini(dataDir), "c.txt", "c\n")
		mustKayit(t, dataDir, p.ID, "c eklendi; closes "+konuNo(sorun))
		var err error
		if istek, err = istekAc(dataDir, p.ID, g, "Özellik", "", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	q, _ := projeOku(dataDir, p.ID)
	konular := konulariOku(dataDir, p.ID, g)
	k, _ := konuBul(konular, istek)
	oz := istekOzetiCikar(dataDir, p.ID, q, k)
	if kap := kapatacagiSorunlar(konular, oz.kayitlar); len(kap) != 1 || kap[0].ID != sorun {
		t.Fatalf("kapatacağı %+v", kap)
	}
	kurucu.olarak(t, func() {
		if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
			t.Fatal(err)
		}
		if _, err := istekBirlestir(dataDir, p.ID, g, k, Uye{Ad: "kurucu", PeerID: kurucu.peerID}, yontemKayit); err != nil {
			t.Fatal(err)
		}
	})
	if s, _ := konuBul(konulariOku(dataDir, p.ID, g), sorun); s.Durum != durumKapali {
		t.Errorf("birleşince sorun kapanmalı: %s", s.Durum)
	}
}
