package eklenti

import (
	"archive/zip"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurumYasami(t *testing.T) {
	dataDir, p, kurucu, uye, yabanci := olayGrubu(t)
	g, _ := grupOku(dataDir, p.GrupID)
	dir := p.calismaDizini(dataDir)
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	var k1, k2 string
	kurucu.olarak(t, func() {
		yazDosya(t, dir, "a.txt", "a\n")
		k1 = mustKayit(t, dataDir, p.ID, "ilk")
		s, err := surumYayinla(dataDir, p.ID, g, "v1.0", "", "", "", ben)
		if err != nil || s.Kayit != k1 || s.Baslik != "v1.0" || !strings.Contains(s.Notlar, "ilk") {
			t.Fatalf("v1.0 %+v %v", s, err)
		}
		yazDosya(t, dir, "b.txt", "b\n")
		k2 = mustKayit(t, dataDir, p.ID, "ikinci")
		s, err = surumYayinla(dataDir, p.ID, g, "v1.1", "", "Bahar", "", ben)
		if err != nil || s.Kayit != k2 || !strings.Contains(s.Notlar, "v1.0") || !strings.Contains(s.Notlar, "ikinci") || strings.Contains(s.Notlar, "ilk") {
			t.Fatalf("v1.1 %+v %v", s, err)
		}
		if _, err := surumYayinla(dataDir, p.ID, g, "v1.0", "HEAD", "", "", ben); err == nil || !strings.Contains(err.Error(), "başka bir kayıtta") {
			t.Errorf("etiket başka kayıtta: %v", err)
		}
	})
	surumler := surumleriOku(dataDir, p.ID, g)
	if len(surumler) != 2 || surumler[0].Etiket != "v1.1" || surumler[1].Etiket != "v1.0" {
		t.Fatalf("sıra %+v", surumler)
	}
	if onceki, var_, kayitlar := surumDegisiklikleri(dataDir, p.ID, surumler, surumler[0]); !var_ || onceki.Etiket != "v1.0" || len(kayitlar) != 1 || kayitlar[0].Hash != k2 {
		t.Errorf("değişiklikler %v %+v %d", var_, onceki, len(kayitlar))
	}
	if q, _ := projeOku(dataDir, p.ID); q.Etiketler["v1.0"].Kayit != k1 || q.Etiketler["v1.1"].Kayit != k2 {
		t.Errorf("etiketler %+v", q.Etiketler)
	}

	uye.olarak(t, func() {
		if _, err := surumYayinla(dataDir, p.ID, g, "v1.1", "", "başka", "", Uye{Ad: "ayşe", PeerID: uye.peerID}); err == nil {
			t.Error("üye başkasının sürümünü düzenleyememeli")
		}
		if err := surumSil(dataDir, p.ID, g, "v1.0", Uye{Ad: "ayşe", PeerID: uye.peerID}); err == nil {
			t.Error("üye başkasının sürümünü silememeli")
		}
	})
	yabanci.olarak(t, func() {
		if _, err := surumYayinla(dataDir, p.ID, g, "v9", "", "", "", Uye{Ad: "y", PeerID: yabanci.peerID}); err == nil {
			t.Error("yabancı sürüm yayınlayamamalı")
		}
	})
	// İmzasız: sürüm yazılmaz, etiket de bırakılmaz.
	if _, err := surumYayinla(dataDir, p.ID, g, "v3", "", "", "", ben); err == nil {
		t.Error("imzasız sürüm")
	}
	if q, _ := projeOku(dataDir, p.ID); q.Etiketler["v3"].Kayit != "" {
		t.Error("imzasız sürüm etiket bırakmamalı")
	}

	kurucu.olarak(t, func() {
		s, err := surumYayinla(dataDir, p.ID, g, "v1.1", "", "Yaz", "elle not", ben)
		if err != nil || s.Baslik != "Yaz" || s.Notlar != "elle not" || !s.Guncelleme.After(s.TS) && !s.Guncelleme.Equal(s.TS) {
			t.Fatalf("düzenleme %+v %v", s, err)
		}
	})

	yol, err := kaynakArsivi(dataDir, p.ID, k2, surumArsivAdi("Kod", "v1.1"), t.TempDir())
	if err != nil || filepath.Base(yol) != "Kod-v1.1.zip" {
		t.Fatalf("arşiv %q %v", yol, err)
	}
	zr, err := zip.OpenReader(yol)
	if err != nil {
		t.Fatal(err)
	}
	icerik := map[string]string{}
	for _, f := range zr.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		r.Close()
		icerik[f.Name] = string(b)
	}
	zr.Close()
	if len(icerik) != 2 || icerik["Kod-v1.1/a.txt"] != "a\n" || icerik["Kod-v1.1/b.txt"] != "b\n" {
		t.Errorf("arşiv içeriği %v", icerik)
	}

	// Sürüm olayı ve kaydı paketle gider.
	c := &dosyaYakalayan{}
	q, _ := projeOku(dataDir, p.ID)
	if _, err := olaylariGonder(c, dataDir, g, q, Uye{Ad: "ayşe", PeerID: uye.peerID}); err != nil {
		t.Fatal(err)
	}
	acik, err := sirliCoz(g.Sir, c.dosyalar[0])
	if err != nil {
		t.Fatal(err)
	}
	alan := t.TempDir()
	if err := projeKaydet(alan, Proje{ID: p.ID, GrupID: p.GrupID, Dallar: map[string]string{"ana": ""}, AktifDal: "ana"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := paketUygula(alan, p.ID, acik); err != nil {
		t.Fatal(err)
	}
	if s := surumleriOku(alan, p.ID, g); len(s) != 2 || s[0].Baslik != "Yaz" || !nesneVarMi(alan, p.ID, s[0].Kayit) {
		t.Fatalf("alan tarafta sürümler %+v", s)
	}

	kurucu.olarak(t, func() {
		if err := surumSil(dataDir, p.ID, g, "v1.0", ben); err != nil {
			t.Fatal(err)
		}
	})
	if s := surumleriOku(dataDir, p.ID, g); len(s) != 1 || s[0].Etiket != "v1.1" {
		t.Errorf("silmeden sonra %+v", s)
	}
	if q, _ := projeOku(dataDir, p.ID); q.Etiketler["v1.0"].Kayit != k1 {
		t.Error("sürüm silinince etiket kalmalı")
	}
}

func TestCLI_Surum(t *testing.T) {
	dataDir, klasor, _ := cliSorunKur(t)
	icerir(t, cliTamam(t, dataDir, klasor, "surum"), "Henüz sürüm yok")
	yazDosya(t, klasor, "a.txt", "bir\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "ilk kayıt")
	icerir(t, cliTamam(t, dataDir, klasor, "release", "create", "v1.0", "-t", "İlk sürüm"), "Sürüm yayınlandı", "v1.0", "İlk sürüm")
	icerir(t, cliTamam(t, dataDir, klasor, "surum"), "◆ v1.0", "İlk sürüm", "en son")
	icerir(t, cliTamam(t, dataDir, klasor, "surum", "goster", "v1.0"), "ayşe yayınladı", "ilk kayıt", "Kayıtlar (1)")
	hedef := t.TempDir()
	icerir(t, cliTamam(t, dataDir, klasor, "surum", "arsiv", "v1.0", "-o", hedef), filepath.Join(hedef, "Kod-v1.0.zip"))
	icerir(t, cliTamam(t, dataDir, klasor, "archive", "-o", hedef), ".zip")
	icerir(t, cliTamam(t, dataDir, klasor, "etiket"), "v1.0")
	icerir(t, cliTamam(t, dataDir, klasor, "surum", "sil", "v1.0"), "silindi")
	icerir(t, cliTamam(t, dataDir, klasor, "surum"), "Henüz sürüm yok")
	if _, _, kod := cli(t, dataDir, klasor, "surum", "goster", "v9"); kod != 1 {
		t.Errorf("olmayan sürüm: %d", kod)
	}
}
