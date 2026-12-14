package eklenti

import (
	"strings"
	"testing"
)

// TestImzaKurali: kural açıkken imzasız kayıt oluşmaz (saklama muaf),
// imzasız uç birleştirilmez, imzasız olay yazılmaz ve yok sayılır.
func TestImzaKurali(t *testing.T) {
	dataDir, p, kurucu, uye, _ := olayGrubu(t)
	g, _ := grupOku(dataDir, p.GrupID)
	dir := p.calismaDizini(dataDir)

	// Kural kapalıyken imzasız bir sorun ve bir yan dalda imzasız kayıt.
	imzasizSorun := mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "imzasız", Yazar: "biri"})
	yazDosya(t, dir, "a.txt", "1\n")
	kurucu.olarak(t, func() { mustKayit(t, dataDir, p.ID, "ilk (imzalı)") })
	if err := dalOlusturIslemi(dataDir, p.ID, "yan", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "b.txt", "2\n")
	imzasizKayit := mustKayit(t, dataDir, p.ID, "imzasız kayıt")
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}

	// Yetkisiz kişi kuralı değiştiremez; kurucu açar.
	if _, err := imzaKuraliniDegistir(dataDir, g, Uye{Ad: "ayşe", PeerID: uye.peerID}, true); err == nil {
		t.Fatal("üye kuralı değiştirememeli")
	}
	g, err := imzaKuraliniDegistir(dataDir, g, Uye{Ad: "kurucu", PeerID: kurucu.peerID}, true)
	if err != nil || !g.ImzaZorunlu {
		t.Fatal(err)
	}

	yazDosya(t, dir, "a.txt", "değişti\n")
	if _, err := kayitOlustur(dataDir, p.ID, "x", "imzasız olamaz"); err == nil || !strings.Contains(err.Error(), "yalnızca imzalı") {
		t.Errorf("imzasız kayıt: %v", err)
	}
	if _, err := sakla(dataDir, p.ID, "x", ""); err != nil {
		t.Errorf("saklama kuraldan muaf olmalı: %v", err)
	}
	if _, err := birlestirIslemi(dataDir, p.ID, imzasizKayit, "kurucu", "yan"); err == nil || !strings.Contains(err.Error(), kisaHash(imzasizKayit)) {
		t.Errorf("imzasız uç birleştirilmemeli: %v", err)
	}
	if _, err := olayEkle(dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "yine imzasız", Yazar: "biri"}); err == nil {
		t.Error("imzasız sorun yazılmamalı")
	}
	for _, k := range konulariOku(dataDir, p.ID, g) {
		if k.ID == imzasizSorun {
			t.Error("kural açıkken imzasız sorun yok sayılmalı")
		}
	}
	kurucu.olarak(t, func() {
		if _, err := saklananiGeriGetir(dataDir, p.ID, 0, true); err != nil {
			t.Fatal(err)
		}
		if _, err := kayitOlustur(dataDir, p.ID, "kurucu", "imzalı olur"); err != nil {
			t.Errorf("imzalı kayıt: %v", err)
		}
	})
	// Kural üye listesiyle yayılır; eski sürümün (alansız) yükü kuralı bozmaz.
	if dp := davetPayloadOlustur(g, Uye{}); dp.ImzaZorunlu == nil || !*dp.ImzaZorunlu {
		t.Error("yükte kural yok")
	}
}
