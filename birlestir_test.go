package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUcluBirlestir(t *testing.T) {
	temel := "1\n2\n3\n4\n5\n6\n7\n8\n"
	vakalar := []struct {
		ad                 string
		yerel, uzak, sonuc string
		catisma            bool
	}{
		{"farklı yerler", "1\nİKİ\n3\n4\n5\n6\n7\n8\n", "1\n2\n3\n4\n5\n6\nYEDİ\n8\n", "1\nİKİ\n3\n4\n5\n6\nYEDİ\n8\n", false},
		{"aynı değişiklik", "1\nX\n3\n4\n5\n6\n7\n8\n", "1\nX\n3\n4\n5\n6\n7\n8\n", "1\nX\n3\n4\n5\n6\n7\n8\n", false},
		{"yalnız uzak", temel, "0\n" + temel + "9\n", "0\n" + temel + "9\n", false},
		{"ekleme ve silme", "1\n2\n3\n4\n5\n6\n7\n8\nson\n", "2\n3\n4\n5\n6\n7\n8\n", "2\n3\n4\n5\n6\n7\n8\nson\n", false},
		{"çakışma", "1\n2\n3\nYEREL\n5\n6\n7\n8\n", "1\n2\n3\nUZAK\n5\n6\n7\n8\n",
			"1\n2\n3\n<<<<<<< YEREL (ana)\nYEREL\n=======\nUZAK\n>>>>>>> UZAK (mehmet/ana)\n5\n6\n7\n8\n", true},
		{"ortak baş ve son kırpılır", "1\n2\n3\nA\nYEREL\nB\n5\n6\n7\n8\n", "1\n2\n3\nA\nUZAK\nB\n5\n6\n7\n8\n",
			"1\n2\n3\nA\n<<<<<<< YEREL (ana)\nYEREL\n=======\nUZAK\n>>>>>>> UZAK (mehmet/ana)\nB\n5\n6\n7\n8\n", true},
	}
	for _, v := range vakalar {
		got, catisma := ucluBirlestir([]byte(temel), []byte(v.yerel), []byte(v.uzak), "ana", "mehmet/ana")
		if string(got) != v.sonuc || catisma != v.catisma {
			t.Errorf("%s:\n%s(çakışma %v)\nbeklenen:\n%s(çakışma %v)", v.ad, got, catisma, v.sonuc, v.catisma)
		}
	}
}

// TestUcluBirlestir_SatirSonu: dosyanın sonundaki satır sonu da bir değişiklik
// sayılır ve korunur; işaretler her zaman kendi satırlarında durur.
func TestUcluBirlestir_SatirSonu(t *testing.T) {
	got, catisma := ucluBirlestir([]byte("a"), []byte("a\nb"), []byte("a"), "y", "u")
	if string(got) != "a\nb" || catisma {
		t.Errorf("sonuç %q çakışma %v", got, catisma)
	}
	got, catisma = ucluBirlestir([]byte("z"), []byte("x"), []byte("y"), "y", "u")
	if string(got) != "<<<<<<< YEREL (y)\nx\n=======\ny\n>>>>>>> UZAK (u)\n" || !catisma {
		t.Errorf("sonuç %q çakışma %v", got, catisma)
	}
	// Temeli olmayan (iki tarafta da yeni) dosya.
	got, catisma = ucluBirlestir(nil, []byte("ortak\nyerel\n"), []byte("ortak\nuzak\n"), "y", "u")
	if !catisma || !strings.HasPrefix(string(got), "ortak\n<<<<<<< ") {
		t.Errorf("sonuç %q çakışma %v", got, catisma)
	}
}

// birlesmeKur, "ana" ve "yan" dallarını ortak bir temelden ayırır; ana dal
// etkin kalır. degistir, her dalın çalışma klasörünü kayıttan önce düzenler.
func birlesmeKur(t *testing.T, temel map[string]string, ana, yan func(dir string)) (dataDir string, p Proje, yanUc string) {
	t.Helper()
	dataDir, p = testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	for yol, icerik := range temel {
		yazDosya(t, dir, yol, icerik)
	}
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "temel"); err != nil {
		t.Fatal(err)
	}
	if err := dalOlusturIslemi(dataDir, p.ID, "yan", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err != nil {
		t.Fatal(err)
	}
	yan(dir)
	k, err := kayitOlustur(dataDir, p.ID, "mehmet", "yan")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	ana(dir)
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "ana"); err != nil {
		t.Fatal(err)
	}
	return dataDir, p, k.hash
}

// TestBirlestirIslemi_AyniDosyaFarkliYerler: iki taraf aynı dosyanın farklı
// satırlarını değiştirince çakışma olmaz; birleştirme kaydı izlenmeyen
// dosyaları içermez.
func TestBirlestirIslemi_AyniDosyaFarkliYerler(t *testing.T) {
	temel := "1\n2\n3\n4\n5\n6\n7\n8\n"
	dataDir, p, yan := birlesmeKur(t, map[string]string{"a.txt": temel},
		func(dir string) { yazDosya(t, dir, "a.txt", "1\nANA\n3\n4\n5\n6\n7\n8\n") },
		func(dir string) { yazDosya(t, dir, "a.txt", "1\n2\n3\n4\n5\n6\nYAN\n8\n") })
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "izlenmeyen.txt", "benim notlarım")
	b, err := birlestirIslemi(dataDir, p.ID, yan, "ayşe", "yan")
	if err != nil || len(b.catismalar) != 0 || b.yeniKayit == "" {
		t.Fatalf("%+v %v", b, err)
	}
	if got, _ := dosyaOku(t, dir, "a.txt"); got != "1\nANA\n3\n4\n5\n6\nYAN\n8\n" {
		t.Errorf("a.txt = %q", got)
	}
	c, _ := commitOku(dataDir, p.ID, b.yeniKayit)
	agac, _ := agacHaritala(dataDir, p.ID, c.Agac)
	if _, var_ := agac["izlenmeyen.txt"]; var_ {
		t.Error("birleştirme kaydına izlenmeyen dosya girmemeli")
	}
	if _, ok := dosyaOku(t, dir, "izlenmeyen.txt"); !ok {
		t.Error("izlenmeyen dosya yerinde kalmalı")
	}
	if !strings.Contains(c.Mesaj, "yan") {
		t.Errorf("birleştirme mesajı %q", c.Mesaj)
	}
}

// TestBirlestirIslemi_Cakisma: çakışan satırlar işaretlenir; işaretler
// kalkmadan kayıt alınamaz; çözülünce iki ebeveynli kayıt oluşur ve mesaj
// boş bırakılırsa birleştirme mesajı kullanılır.
func TestBirlestirIslemi_Cakisma(t *testing.T) {
	dataDir, p, yan := birlesmeKur(t, map[string]string{"a.txt": "x\n", "b.txt": "b\n"},
		func(dir string) { yazDosya(t, dir, "a.txt", "ana\n") },
		func(dir string) { yazDosya(t, dir, "a.txt", "yan\n"); yazDosya(t, dir, "b.txt", "B\n") })
	dir := p.calismaDizini(dataDir)
	b, err := birlestirIslemi(dataDir, p.ID, yan, "ayşe", "yan")
	if err != nil || len(b.catismalar) != 1 || b.catismalar[0] != "a.txt" {
		t.Fatalf("%+v %v", b, err)
	}
	if got, _ := dosyaOku(t, dir, "a.txt"); got != "<<<<<<< YEREL (ana)\nana\n=======\nyan\n>>>>>>> UZAK (yan)\n" {
		t.Errorf("a.txt = %q", got)
	}
	if got, _ := dosyaOku(t, dir, "b.txt"); got != "B\n" {
		t.Errorf("çakışmayan değişiklik uygulanmalı: b.txt = %q", got)
	}
	if liste := catismalariOku(dataDir, p.ID); len(liste) != 1 {
		t.Errorf("çakışma listesi %v", liste)
	}
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", ""); err == nil || !strings.Contains(err.Error(), "a.txt") {
		t.Fatalf("işaretler dururken kayıt reddedilmeli: %v", err)
	}
	yazDosya(t, dir, "a.txt", "ikisi\n")
	k, err := kayitOlustur(dataDir, p.ID, "ayşe", "")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := commitOku(dataDir, p.ID, k.hash)
	if len(c.Ebeveynler) != 2 || c.Ebeveynler[1] != yan || !strings.Contains(c.Mesaj, "yan") {
		t.Errorf("kayıt %+v", c)
	}
	if _, bekliyor := birlesmeBekleniyorMu(dataDir, p.ID); bekliyor || len(catismalariOku(dataDir, p.ID)) != 0 {
		t.Error("birleştirme durumu temizlenmeli")
	}
}

// TestBirlestirIslemi_IkiliVeSilmeCakismalari: ikili dosyaya işaret yazılmaz
// (yerel sürüm kalır); bir tarafın silip diğerinin değiştirdiği dosya
// değiştirilmiş hâliyle kalır.
func TestBirlestirIslemi_IkiliVeSilmeCakismalari(t *testing.T) {
	dataDir, p, yan := birlesmeKur(t, map[string]string{"resim.bin": "\x00temel", "s.txt": "s\n", "d.txt": "d\n"},
		func(dir string) {
			yazDosya(t, dir, "resim.bin", "\x00ana")
			_ = os.Remove(filepath.Join(dir, "s.txt"))
			yazDosya(t, dir, "d.txt", "ana değiştirdi\n")
		},
		func(dir string) {
			yazDosya(t, dir, "resim.bin", "\x00yan")
			yazDosya(t, dir, "s.txt", "yan değiştirdi\n")
			_ = os.Remove(filepath.Join(dir, "d.txt"))
		})
	dir := p.calismaDizini(dataDir)
	b, err := birlestirIslemi(dataDir, p.ID, yan, "ayşe", "yan")
	if err != nil || strings.Join(b.catismalar, ",") != "d.txt,resim.bin,s.txt" {
		t.Fatalf("%+v %v", b, err)
	}
	if got, _ := dosyaOku(t, dir, "resim.bin"); got != "\x00ana" {
		t.Errorf("resim.bin = %q", got)
	}
	if got, _ := dosyaOku(t, dir, "s.txt"); got != "yan değiştirdi\n" {
		t.Errorf("s.txt = %q", got)
	}
	if got, _ := dosyaOku(t, dir, "d.txt"); got != "ana değiştirdi\n" {
		t.Errorf("d.txt = %q", got)
	}
	// Uzaktaki sürümü seç (git restore --theirs).
	if err := uzaktakiniAl(dataDir, p.ID, "resim.bin"); err != nil {
		t.Fatal(err)
	}
	if got, _ := dosyaOku(t, dir, "resim.bin"); got != "\x00yan" {
		t.Errorf("uzaktaki sürüm alınmadı: %q", got)
	}
	if err := uzaktakiniAl(dataDir, p.ID, "d.txt"); err != nil {
		t.Fatal(err)
	}
	if _, ok := dosyaOku(t, dir, "d.txt"); ok {
		t.Error("uzakta silinen dosya uzaktaki sürüm seçilince silinmeli")
	}
}

// TestBirlesmeyiIptalEt: iptal, çalışma klasörünü birleştirmeden önceki
// hâline (son kayıt) döndürür ve birleştirme durumunu temizler; izlenmeyen
// dosyalar kalır.
func TestBirlesmeyiIptalEt(t *testing.T) {
	dataDir, p, yan := birlesmeKur(t, map[string]string{"a.txt": "x\n"},
		func(dir string) { yazDosya(t, dir, "a.txt", "ana\n") },
		func(dir string) { yazDosya(t, dir, "a.txt", "yan\n"); yazDosya(t, dir, "yeni.txt", "yan\n") })
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "izlenmeyen.txt", "u")
	if b, err := birlestirIslemi(dataDir, p.ID, yan, "ayşe", "yan"); err != nil || len(b.catismalar) != 1 {
		t.Fatalf("%+v %v", b, err)
	}
	if err := birlesmeyiIptalEt(dataDir, p.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := dosyaOku(t, dir, "a.txt"); got != "ana\n" {
		t.Errorf("a.txt = %q", got)
	}
	if _, ok := dosyaOku(t, dir, "yeni.txt"); ok {
		t.Error("birleştirmenin getirdiği dosya kalkmalı")
	}
	if _, ok := dosyaOku(t, dir, "izlenmeyen.txt"); !ok {
		t.Error("izlenmeyen dosya kalmalı")
	}
	if _, bekliyor := birlesmeBekleniyorMu(dataDir, p.ID); bekliyor {
		t.Error("MERGE_HEAD temizlenmeli")
	}
	if err := birlesmeyiIptalEt(dataDir, p.ID); err == nil {
		t.Error("bekleyen birleştirme yokken iptal hata vermeli")
	}
}

// TestCLI_BirlestirmeCakismasi: komut satırında çakışma, çözüm ve iptal.
func TestCLI_BirlestirmeCakismasi(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "a.txt", "x\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "temel")
	cliTamam(t, dataDir, klasor, "switch", "-c", "yan")
	yazDosya(t, klasor, "a.txt", "yan\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "yan")
	cliTamam(t, dataDir, klasor, "switch", "ana")
	yazDosya(t, klasor, "a.txt", "ana\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "ana")

	c, _, kod := cli(t, dataDir, klasor, "merge", "yan")
	if kod != 1 || !strings.Contains(c, "a.txt") {
		t.Fatalf("çakışma: kod %d, çıktı %q", kod, c)
	}
	icerir(t, cliTamam(t, dataDir, klasor, "status"), "Birleştirme sürüyor", "a.txt")
	cliTamam(t, dataDir, klasor, "merge", "--abort")
	if got, _ := dosyaOku(t, klasor, "a.txt"); got != "ana\n" {
		t.Errorf("iptalden sonra a.txt = %q", got)
	}

	cli(t, dataDir, klasor, "merge", "yan")
	cliTamam(t, dataDir, klasor, "restore", "--theirs", "a.txt")
	if got, _ := dosyaOku(t, klasor, "a.txt"); got != "yan\n" {
		t.Errorf("--theirs sonrası a.txt = %q", got)
	}
	icerir(t, cliTamam(t, dataDir, klasor, "commit"), "[ana ")
	icerir(t, cliTamam(t, dataDir, klasor, "log", "-n", "1"), "Birleştirme:")
}
