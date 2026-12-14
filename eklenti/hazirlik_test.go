package eklenti

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func agacIcerigi(t *testing.T, dataDir, projeID, hash string) map[string]string {
	t.Helper()
	c, err := commitOku(dataDir, projeID, hash)
	if err != nil {
		t.Fatal(err)
	}
	agac, err := agacHaritala(dataDir, projeID, c.Agac)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for yol, g := range agac {
		_, data, _ := nesneOku(dataDir, projeID, g.Hash)
		out[yol] = string(data)
	}
	return out
}

// TestHazirlik_SecerekKaydet: yalnızca hazırlanan dosyalar (hazırlandıkları
// andaki içerikleriyle) kaydedilir; diğer değişiklikler klasörde kalır.
func TestHazirlik_SecerekKaydet(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "a1\n")
	yazDosya(t, dir, "b.txt", "b1\n")
	yazDosya(t, dir, "c.txt", "c1\n")
	mustKayit(t, dataDir, p.ID, "temel")

	yazDosya(t, dir, "a.txt", "a2\n")
	yazDosya(t, dir, "b.txt", "b2\n")
	if err := os.Remove(filepath.Join(dir, "c.txt")); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "alt/x.txt", "x\n")
	yazDosya(t, dir, "alt/y.txt", "y\n")
	if _, err := hazirla(dataDir, p.ID, []string{"a.txt", "c.txt", "alt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := hazirla(dataDir, p.ID, []string{"degismedi.txt"}); err == nil {
		t.Error("değişmemiş yol hazırlanamamalı")
	}
	yazDosya(t, dir, "a.txt", "a3 (hazırlıktan sonra)\n")
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err == nil {
		t.Log("zaten ana dalında")
	}
	if err := dalOlusturIslemi(dataDir, p.ID, "yan", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err == nil || !strings.Contains(err.Error(), "hazır") {
		t.Errorf("hazırlık varken dal değiştirilmemeli: %v", err)
	}

	k := mustKayit(t, dataDir, p.ID, "seçerek")
	got := agacIcerigi(t, dataDir, p.ID, k)
	want := map[string]string{"a.txt": "a2\n", "b.txt": "b1\n", "alt/x.txt": "x\n", "alt/y.txt": "y\n"}
	if len(got) != len(want) {
		t.Fatalf("ağaç %v, beklenen %v", got, want)
	}
	for yol, icerik := range want {
		if got[yol] != icerik {
			t.Errorf("%s = %q, beklenen %q", yol, got[yol], icerik)
		}
	}
	if len(hazirlikOku(dataDir, p.ID)) != 0 {
		t.Error("kayıttan sonra hazırlık boşalmalı")
	}
	d, _ := durumHesapla(dataDir, p.ID, dir, mustAgac(t, dataDir, p.ID, k))
	if strings.Join(d.Degisen, ",") != "a.txt,b.txt" {
		t.Errorf("kalan değişiklikler %+v", d)
	}
}

func mustAgac(t *testing.T, dataDir, projeID, hash string) string {
	t.Helper()
	a, err := headTreeOf(dataDir, projeID, hash)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestHazirliktanCikar(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "a\n")
	yazDosya(t, dir, "b.txt", "b\n")
	if _, err := hazirla(dataDir, p.ID, []string{"."}); err != nil {
		t.Fatal(err)
	}
	if len(hazirlikOku(dataDir, p.ID)) != 2 {
		t.Fatal("hepsi hazırlanmalı")
	}
	if _, err := hazirliktanCikar(dataDir, p.ID, []string{"b.txt"}); err != nil {
		t.Fatal(err)
	}
	h := mustKayit(t, dataDir, p.ID, "yalnız a")
	if got := agacIcerigi(t, dataDir, p.ID, h); len(got) != 1 || got["a.txt"] != "a\n" {
		t.Errorf("ağaç %v", got)
	}
}

func TestCLI_EkleCikarKaydet(t *testing.T) {
	dataDir, klasor, p := cliKur(t)
	yazDosya(t, klasor, "a.txt", "1\n")
	yazDosya(t, klasor, "b.txt", "1\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "temel")
	yazDosya(t, klasor, "a.txt", "2\n")
	yazDosya(t, klasor, "b.txt", "2\n")
	cliTamam(t, dataDir, klasor, "add", "a.txt")
	c := cliTamam(t, dataDir, klasor, "status")
	icerir(t, c, "Kayda hazır", "~ a.txt", "Kayda hazır değil", "~ b.txt")
	icerir(t, cliTamam(t, dataDir, klasor, "diff", "--staged"), "+++ b/a.txt", "+2")
	cliTamam(t, dataDir, klasor, "commit", "-m", "yalnız a")
	p, _ = projeOku(dataDir, p.ID)
	if got := agacIcerigi(t, dataDir, p.ID, p.Dallar["ana"]); got["b.txt"] != "1\n" || got["a.txt"] != "2\n" {
		t.Errorf("ağaç %v", got)
	}
	cliTamam(t, dataDir, klasor, "add", "b.txt")
	cliTamam(t, dataDir, klasor, "restore", "--staged", "b.txt")
	if len(hazirlikOku(dataDir, p.ID)) != 0 {
		t.Error("restore --staged hazırlıktan çıkarmalı")
	}
	yazDosya(t, klasor, "c.txt", "yeni\n")
	cliTamam(t, dataDir, klasor, "add", "c.txt")
	cliTamam(t, dataDir, klasor, "commit", "-a", "-m", "hepsi")
	icerir(t, cliTamam(t, dataDir, klasor, "status"), "temiz")
}
