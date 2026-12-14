package eklenti

import (
	"strings"
	"testing"
)

// TestSakla: değişiklikler (izlenmeyen yeni dosya dahil) saklanır ve klasör
// son kayda döner; geri getirilince değişiklikler döner, saklanan silinir.
func TestSakla(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "1\n")
	mustKayit(t, dataDir, p.ID, "ilk")
	if _, err := sakla(dataDir, p.ID, "ayşe", ""); err == nil {
		t.Error("değişiklik yokken saklama hata vermeli")
	}
	yazDosya(t, dir, "a.txt", "2\n")
	yazDosya(t, dir, "yeni.txt", "yeni\n")
	s, err := sakla(dataDir, p.ID, "ayşe", "yarım iş")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := dosyaOku(t, dir, "a.txt"); got != "1\n" {
		t.Errorf("saklamadan sonra a.txt = %q", got)
	}
	if _, ok := dosyaOku(t, dir, "yeni.txt"); ok {
		t.Error("saklanan yeni dosya klasörden kalkmalı")
	}
	liste := saklananlariOku(dataDir, p.ID)
	if len(liste) != 1 || liste[0].Kayit != s.Kayit || liste[0].Mesaj != "yarım iş" || liste[0].Dal != "ana" {
		t.Fatalf("saklananlar %+v", liste)
	}
	b, err := saklananiGeriGetir(dataDir, p.ID, 0, true)
	if err != nil || len(b.catismalar) != 0 {
		t.Fatalf("%+v %v", b, err)
	}
	if got, _ := dosyaOku(t, dir, "a.txt"); got != "2\n" {
		t.Errorf("geri getirince a.txt = %q", got)
	}
	if got, _ := dosyaOku(t, dir, "yeni.txt"); got != "yeni\n" {
		t.Errorf("geri getirince yeni.txt = %q", got)
	}
	if len(saklananlariOku(dataDir, p.ID)) != 0 {
		t.Error("geri getirilen saklanan silinmeli")
	}
}

// TestSakla_Cakisma: saklanandan sonra aynı satır kaydedildiyse geri getirme
// çakışma işaretleri yazar ve saklananı silmez.
func TestSakla_Cakisma(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "1\n")
	mustKayit(t, dataDir, p.ID, "ilk")
	yazDosya(t, dir, "a.txt", "saklanan\n")
	if _, err := sakla(dataDir, p.ID, "ayşe", ""); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "a.txt", "kaydedilen\n")
	mustKayit(t, dataDir, p.ID, "ikinci")
	b, err := saklananiGeriGetir(dataDir, p.ID, 0, true)
	if err != nil || len(b.catismalar) != 1 {
		t.Fatalf("%+v %v", b, err)
	}
	if got, _ := dosyaOku(t, dir, "a.txt"); !strings.Contains(got, "<<<<<<< ") || !strings.Contains(got, "saklanan") {
		t.Errorf("a.txt = %q", got)
	}
	if len(saklananlariOku(dataDir, p.ID)) != 1 {
		t.Error("çakışmada saklanan silinmemeli")
	}
	if err := saklananiSil(dataDir, p.ID, 0); err != nil {
		t.Fatal(err)
	}
	if len(saklananlariOku(dataDir, p.ID)) != 0 {
		t.Error("saklanan silinmedi")
	}
}

// TestSatirGecmisi: her satır, onu son değiştiren kayda bağlanır.
func TestSatirGecmisi(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "A\nB\nC\n")
	k1, _ := kayitOlustur(dataDir, p.ID, "ayşe", "ilk")
	yazDosya(t, dir, "a.txt", "A\nB2\nC\n")
	k2, _ := kayitOlustur(dataDir, p.ID, "mehmet", "B değişti")
	yazDosya(t, dir, "b.txt", "başka\n")
	mustKayit(t, dataDir, p.ID, "başka dosya")
	yazDosya(t, dir, "a.txt", "A\nB2\nC\nD\n")
	k4, _ := kayitOlustur(dataDir, p.ID, "zeynep", "D eklendi")
	p, _ = projeOku(dataDir, p.ID)

	satirlar, err := satirGecmisi(dataDir, p.ID, p.Dallar["ana"], "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	beklenen := []struct{ kayit, yazar, metin string }{
		{k1.hash, "ayşe", "A"}, {k2.hash, "mehmet", "B2"}, {k1.hash, "ayşe", "C"}, {k4.hash, "zeynep", "D"},
	}
	if len(satirlar) != len(beklenen) {
		t.Fatalf("%d satır, beklenen %d", len(satirlar), len(beklenen))
	}
	for i, b := range beklenen {
		s := satirlar[i]
		if s.Kayit != b.kayit || s.Commit.Yazar != b.yazar || s.Metin != b.metin {
			t.Errorf("satır %d: %s %s %q; beklenen %s %s %q", i+1, kisaHash(s.Kayit), s.Commit.Yazar, s.Metin, kisaHash(b.kayit), b.yazar, b.metin)
		}
	}
	if _, err := satirGecmisi(dataDir, p.ID, p.Dallar["ana"], "yok.txt"); err == nil {
		t.Error("kayıtta olmayan dosya hata vermeli")
	}
}

// TestGunlukGrafigi: grafik, dalları ve birleştirmeyi çizer; çocuklar
// ebeveynlerinden önce gelir.
func TestGunlukGrafigi(t *testing.T) {
	dataDir, p, yan := birlesmeKur(t, map[string]string{"a.txt": "1\n2\n3\n4\n5\n"},
		func(dir string) { yazDosya(t, dir, "a.txt", "BİR\n2\n3\n4\n5\n") },
		func(dir string) { yazDosya(t, dir, "a.txt", "1\n2\n3\n4\nBEŞ\n") })
	b, err := birlestirIslemi(dataDir, p.ID, yan, "ayşe", "yan")
	if err != nil {
		t.Fatal(err)
	}
	p, _ = projeOku(dataDir, p.ID)
	satirlar := gunlukGrafigi(dataDir, p, []string{b.yeniKayit}, 100)
	var metin strings.Builder
	for _, s := range satirlar {
		metin.WriteString(s.cizgi + " " + s.hash + "\n")
	}
	g := metin.String()
	if !strings.Contains(g, "|\\") || !strings.Contains(g, "|/") {
		t.Errorf("grafikte dallanma/birleşme çizgisi yok:\n%s", g)
	}
	sira := map[string]int{}
	n := 0
	for _, s := range satirlar {
		if s.hash != "" {
			sira[s.hash] = n
			n++
		}
	}
	if n != 4 {
		t.Fatalf("4 kayıt beklenirdi, %d:\n%s", n, g)
	}
	for h, i := range sira {
		c, _ := commitOku(dataDir, p.ID, h)
		for _, e := range c.Ebeveynler {
			if sira[e] <= i {
				t.Errorf("ebeveyn %s çocuğu %s'den önce geldi:\n%s", kisaHash(e), kisaHash(h), g)
			}
		}
	}
}

func TestCLI_SaklaSatirGecmisiGrafik(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "a.txt", "bir\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "ilk")
	yazDosya(t, klasor, "a.txt", "iki\n")
	icerir(t, cliTamam(t, dataDir, klasor, "stash", "-m", "deneme"), "deneme")
	icerir(t, cliTamam(t, dataDir, klasor, "status"), "temiz")
	icerir(t, cliTamam(t, dataDir, klasor, "stash", "list"), "deneme", "ana")
	cliTamam(t, dataDir, klasor, "stash", "pop")
	if got, _ := dosyaOku(t, klasor, "a.txt"); got != "iki\n" {
		t.Errorf("a.txt = %q", got)
	}
	cliTamam(t, dataDir, klasor, "commit", "-m", "ikinci")
	icerir(t, cliTamam(t, dataDir, klasor, "blame", "a.txt"), "ayşe", "iki")
	icerir(t, cliTamam(t, dataDir, klasor, "log", "--graph", "--all"), "* ", "ikinci", "ilk")
}

// TestSatirGecmisi_Birlestirme: birleştirmeyle gelen satır, onu yazan daldaki
// kayda bağlanır (birleştirme kaydına değil).
func TestSatirGecmisi_Birlestirme(t *testing.T) {
	dataDir, p, yan := birlesmeKur(t, map[string]string{"a.txt": "1\n2\n3\n4\n5\n"},
		func(dir string) { yazDosya(t, dir, "a.txt", "BİR\n2\n3\n4\n5\n") },
		func(dir string) { yazDosya(t, dir, "a.txt", "1\n2\n3\n4\nBEŞ\n") })
	b, err := birlestirIslemi(dataDir, p.ID, yan, "ayşe", "yan")
	if err != nil {
		t.Fatal(err)
	}
	satirlar, err := satirGecmisi(dataDir, p.ID, b.yeniKayit, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if satirlar[4].Metin != "BEŞ" || satirlar[4].Kayit != yan {
		t.Errorf("BEŞ satırı %s kaydına bağlandı, beklenen yan ucu %s", kisaHash(satirlar[4].Kayit), kisaHash(yan))
	}
	c, _ := commitOku(dataDir, p.ID, b.yeniKayit)
	if satirlar[0].Metin != "BİR" || satirlar[0].Kayit != c.Ebeveynler[0] {
		t.Errorf("BİR satırı %s kaydına bağlandı", kisaHash(satirlar[0].Kayit))
	}
}
