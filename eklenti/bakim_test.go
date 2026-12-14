package eklenti

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestNesneSikistirma: metin nesneleri sıkıştırılarak yazılır ve aynen okunur;
// sıkışmayan veri ham kalır; eski (ham) nesneler okunmaya devam eder.
func TestNesneSikistirma(t *testing.T) {
	dataDir, projeID, _ := yeniTestProjesi(t)
	metin := []byte(strings.Repeat("aynı satır tekrar tekrar\n", 2000))
	h, err := nesneYaz(dataDir, projeID, 'B', metin)
	if err != nil {
		t.Fatal(err)
	}
	yol, _ := nesneYolu(dataDir, projeID, h)
	if fi, _ := os.Stat(yol); fi.Size() >= int64(len(metin))/10 {
		t.Errorf("metin nesnesi sıkıştırılmadı: %d bayt", fi.Size())
	}
	if tip, veri, err := nesneOku(dataDir, projeID, h); err != nil || tip != 'B' || string(veri) != string(metin) {
		t.Fatalf("okunan farklı: %v", err)
	}

	rasgele := make([]byte, 4096)
	_, _ = rand.Read(rasgele)
	h2, _ := nesneYaz(dataDir, projeID, 'B', rasgele)
	yol2, _ := nesneYolu(dataDir, projeID, h2)
	if ham, _ := os.ReadFile(yol2); len(ham) != len(rasgele)+1 || ham[0] != 'B' {
		t.Errorf("sıkışmayan veri ham saklanmalı (%d bayt)", len(ham))
	}

	// Eski biçim: dosya doğrudan tip + içerik.
	eski := blobHash([]byte("eski"))
	eskiYol, _ := nesneYolu(dataDir, projeID, eski)
	_ = os.MkdirAll(filepath.Dir(eskiYol), 0o700)
	if err := os.WriteFile(eskiYol, append([]byte{'B'}, "eski"...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, veri, err := nesneOku(dataDir, projeID, eski); err != nil || string(veri) != "eski" {
		t.Fatalf("eski nesne okunamadı: %v", err)
	}
}

// TestPaket_SikistirilmisNesneler: paket ham içerikle gider (ağ biçimi
// değişmez) ve alan tarafta doğrulanır.
func TestPaket_SikistirilmisNesneler(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	yazDosya(t, p.calismaDizini(dataDir), "a.txt", strings.Repeat("sıkışır\n", 1000))
	k := mustKayit(t, dataDir, p.ID, "ilk")
	paket, n, err := paketOlustur(dataDir, p.ID, paketManifest{Dal: "ana", HeadHash: k}, map[string]bool{})
	if err != nil || n != 3 {
		t.Fatalf("paket: %d nesne, %v", n, err)
	}
	alan := t.TempDir()
	_, sayi, err := paketUygula(alan, p.ID, paket)
	if err != nil || sayi != 3 {
		t.Fatalf("uygulanan %d, %v", sayi, err)
	}
	if _, veri, err := nesneOku(alan, p.ID, k); err != nil || !strings.Contains(string(veri), "ilk") {
		t.Fatalf("alan tarafta kayıt okunamadı: %v", err)
	}
}

// TestNesneleriSikistir: eski ham nesneler sıkıştırılır, okunabilir kalır.
func TestNesneleriSikistir(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	icerik := strings.Repeat("eski düz nesne\n", 500)
	h := blobHash([]byte(icerik))
	yol, _ := nesneYolu(dataDir, p.ID, h)
	_ = os.MkdirAll(filepath.Dir(yol), 0o700)
	if err := os.WriteFile(yol, append([]byte{'B'}, icerik...), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := nesneleriSikistir(dataDir, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.sikistirilan != 1 || s.kazanc <= 0 {
		t.Errorf("sonuç %+v", s)
	}
	if _, veri, err := nesneOku(dataDir, p.ID, h); err != nil || string(veri) != icerik {
		t.Fatalf("sıkıştırılan nesne okunamadı: %v", err)
	}
	if s2, _ := nesneleriSikistir(dataDir, p.ID); s2.sikistirilan != 0 {
		t.Error("ikinci çalıştırma bir şey yapmamalı")
	}
}

// TestDepoyuDogrula: bozuk ya da eksik nesneler bulunur.
func TestDepoyuDogrula(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "a\n")
	yazDosya(t, dir, "b.txt", "b\n")
	mustKayit(t, dataDir, p.ID, "ilk")
	if r, err := depoyuDogrula(dataDir, p.ID); err != nil || len(r.sorunlar) != 0 || r.nesne == 0 {
		t.Fatalf("sağlam depo: %+v %v", r, err)
	}
	bozuk, _ := nesneYolu(dataDir, p.ID, blobHash([]byte("a\n")))
	if err := os.WriteFile(bozuk, []byte("Bbozuk"), 0o600); err != nil {
		t.Fatal(err)
	}
	eksik, _ := nesneYolu(dataDir, p.ID, blobHash([]byte("b\n")))
	_ = os.Remove(eksik)
	r, err := depoyuDogrula(dataDir, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.sorunlar) != 2 {
		t.Fatalf("2 sorun bekleniyordu: %v", r.sorunlar)
	}
}

// TestDurumOnbellegi: boyutu ve zamanı değişmeyen dosya yeniden okunmaz;
// değişen dosya (aynı boyutta bile) fark edilir.
func TestDurumOnbellegi(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "aaaa\n")
	yazDosya(t, dir, "b.txt", "bbbb\n")
	eski := time.Now().Add(-time.Hour)
	for _, ad := range []string{"a.txt", "b.txt"} {
		if err := os.Chtimes(filepath.Join(dir, ad), eski, eski); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := durumHesapla(dataDir, p.ID, dir, ""); err != nil {
		t.Fatal(err)
	}
	once := dosyaOkumaSayaci.Load()
	if _, err := durumHesapla(dataDir, p.ID, dir, ""); err != nil {
		t.Fatal(err)
	}
	if n := dosyaOkumaSayaci.Load() - once; n != 0 {
		t.Errorf("değişmeyen dosyalar yeniden okundu (%d okuma)", n)
	}

	k := mustKayit(t, dataDir, p.ID, "ilk") // ilk kayıt nesneleri yazmak için okur

	// Aynı boyutta değişiklik, zamanı değişince fark edilir; sonraki kayıt
	// yalnızca değişen dosyayı okur (durum 1, kayıt 1 okuma; b.txt hiç).
	once = dosyaOkumaSayaci.Load()
	yazDosya(t, dir, "a.txt", "AAAA\n")
	agac := mustAgac(t, dataDir, p.ID, k)
	d, _ := durumHesapla(dataDir, p.ID, dir, agac)
	if len(d.Degisen) != 1 || d.Degisen[0] != "a.txt" {
		t.Errorf("değişiklik görülmedi: %+v", d)
	}
	mustKayit(t, dataDir, p.ID, "ikinci")
	if n := dosyaOkumaSayaci.Load() - once; n != 2 {
		t.Errorf("yalnızca değişen dosya okunmalıydı: %d okuma, 2 beklenirdi", n)
	}
}

func TestCLI_SikistirDogrula(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "a.txt", strings.Repeat("x\n", 100))
	cliTamam(t, dataDir, klasor, "commit", "-m", "ilk")
	icerir(t, cliTamam(t, dataDir, klasor, "fsck"), "sağlam")
	cliTamam(t, dataDir, klasor, "gc")
}
