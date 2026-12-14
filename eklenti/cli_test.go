package eklenti

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// cliKur, komut satırı testleri için kimliği kaydedilmiş bir veri klasörü ve
// kendi klasörüne bağlı bir proje kurar.
func cliKur(t *testing.T) (dataDir, klasor string, p Proje) {
	t.Helper()
	dataDir = t.TempDir()
	if err := kimligiKaydet(dataDir, Uye{Ad: "ayşe", PeerID: pKurucu}); err != nil {
		t.Fatal(err)
	}
	g := testGrubu(t, dataDir, Uye{Ad: "mehmet", PeerID: pUye})
	klasor = filepath.Join(t.TempDir(), "kod")
	p, err := projeOlustur(dataDir, g.ID, "Kod", klasor)
	if err != nil {
		t.Fatal(err)
	}
	return dataDir, klasor, p
}

// cli, komutu cwd klasöründe çalıştırır.
func cli(t *testing.T, dataDir, cwd string, args ...string) (cikti, hata string, kod int) {
	t.Helper()
	var c, h bytes.Buffer
	kod = cliCalistir(args, cliOrtam{dataDir: dataDir, cwd: cwd, cikti: &c, hata: &h})
	return c.String(), h.String(), kod
}

// cliTamam, komutun başarıyla bittiğini doğrular ve çıktısını döndürür.
func cliTamam(t *testing.T, dataDir, cwd string, args ...string) string {
	t.Helper()
	c, h, kod := cli(t, dataDir, cwd, args...)
	if kod != 0 {
		t.Fatalf("deltax %s: kod %d, hata %q, çıktı %q", strings.Join(args, " "), kod, h, c)
	}
	return c
}

func icerir(t *testing.T, metin string, parcalar ...string) {
	t.Helper()
	for _, p := range parcalar {
		if !strings.Contains(metin, p) {
			t.Errorf("çıktıda %q yok:\n%s", p, metin)
		}
	}
}

func TestCLI_ProjeDisindaHata(t *testing.T) {
	dataDir, _, _ := cliKur(t)
	_, h, kod := cli(t, dataDir, t.TempDir(), "durum")
	if kod != 1 || !strings.Contains(h, "DeltaX projesi") {
		t.Fatalf("kod %d, hata %q", kod, h)
	}
}

func TestCLI_YardimVeBilinmeyenKomut(t *testing.T) {
	dataDir, _, _ := cliKur(t)
	c := cliTamam(t, dataDir, t.TempDir(), "yardim")
	icerir(t, c, "durum", "status", "kaydet", "commit", "gunluk", "log", "birlestir", "merge")
	if _, h, kod := cli(t, dataDir, t.TempDir(), "uydurma"); kod != 2 || !strings.Contains(h, "uydurma") {
		t.Fatalf("bilinmeyen komut: kod %d, hata %q", kod, h)
	}
}

func TestCLI_Projeler(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	c := cliTamam(t, dataDir, t.TempDir(), "projects")
	icerir(t, c, "Kod", klasor, "ana")
}

// TestCLI_DurumKaydetGunluk: alt klasörden de proje bulunur; durum, kaydet ve
// günlük git'teki gibi çalışır.
func TestCLI_DurumKaydetGunluk(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "a.txt", "bir\n")
	yazDosya(t, klasor, "alt/b.txt", "iki\n")
	alt := filepath.Join(klasor, "alt")

	icerir(t, cliTamam(t, dataDir, alt, "status"), "+ a.txt", "+ alt/b.txt")
	c := cliTamam(t, dataDir, alt, "kaydet", "-m", "ilk kayıt")
	icerir(t, c, "[ana ", "ilk kayıt")
	icerir(t, cliTamam(t, dataDir, klasor, "durum"), "temiz")
	if _, _, kod := cli(t, dataDir, klasor, "commit", "-m", "boş"); kod != 1 {
		t.Error("değişiklik yokken kayıt hata vermeli")
	}
	if _, _, kod := cli(t, dataDir, klasor, "commit"); kod != 2 {
		t.Error("mesajsız kayıt kullanım hatası vermeli")
	}
	yazDosya(t, klasor, "a.txt", "bir\nüç\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "ikinci")
	g := cliTamam(t, dataDir, klasor, "log")
	icerir(t, g, "ilk kayıt", "ikinci", "ayşe")
	if strings.Index(g, "ikinci") > strings.Index(g, "ilk kayıt") {
		t.Error("günlük en yeni kayıtla başlamalı")
	}
	if tek := cliTamam(t, dataDir, klasor, "log", "-n", "1", "--oneline"); strings.Count(strings.TrimSpace(tek), "\n") != 0 || !strings.Contains(tek, "ikinci") {
		t.Errorf("tek satırlık günlük: %q", tek)
	}
}

func TestCLI_Fark(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "a.txt", "bir\niki\nüç\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "ilk")
	yazDosya(t, klasor, "a.txt", "bir\nİKİ\nüç\n")
	c := cliTamam(t, dataDir, klasor, "diff")
	icerir(t, c, "--- a/a.txt", "+++ b/a.txt", "@@ -1,3 +1,3 @@", "-iki", "+İKİ", " bir")
	if c := cliTamam(t, dataDir, klasor, "diff", "olmayan.txt"); strings.TrimSpace(c) != "" {
		t.Errorf("değişmeyen yol için fark boş olmalı: %q", c)
	}
}

func TestCLI_DalGecBirlestir(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "a.txt", "ana\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "ilk")
	cliTamam(t, dataDir, klasor, "branch", "yan")
	icerir(t, cliTamam(t, dataDir, klasor, "branch"), "* ana", "  yan")
	cliTamam(t, dataDir, klasor, "switch", "yan")
	yazDosya(t, klasor, "b.txt", "yan\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "yan kaydı")
	cliTamam(t, dataDir, klasor, "gec", "ana")
	if _, ok := dosyaOku(t, klasor, "b.txt"); ok {
		t.Fatal("ana dalda b.txt olmamalı")
	}
	icerir(t, cliTamam(t, dataDir, klasor, "merge", "yan"), "ileri")
	if got, _ := dosyaOku(t, klasor, "b.txt"); got != "yan\n" {
		t.Errorf("b.txt = %q", got)
	}
	cliTamam(t, dataDir, klasor, "checkout", "-c", "yeni")
	icerir(t, cliTamam(t, dataDir, klasor, "status"), "yeni")
	cliTamam(t, dataDir, klasor, "gec", "ana")
	cliTamam(t, dataDir, klasor, "branch", "-d", "yeni")
	if c := cliTamam(t, dataDir, klasor, "branch"); strings.Contains(c, "yeni") {
		t.Errorf("dal silinmedi: %s", c)
	}
}

func TestCLI_GeriAlVeGoster(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "a.txt", "asıl\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "asıl sürüm")
	yazDosya(t, klasor, "a.txt", "bozuk\n")
	cliTamam(t, dataDir, klasor, "restore", "a.txt")
	if got, _ := dosyaOku(t, klasor, "a.txt"); got != "asıl\n" {
		t.Errorf("a.txt = %q", got)
	}
	icerir(t, cliTamam(t, dataDir, klasor, "show"), "asıl sürüm", "ayşe", "+++ b/a.txt", "+asıl")
}

func TestCLI_KayitGosterimleri(t *testing.T) {
	dataDir, klasor, p := cliKur(t)
	yazDosya(t, klasor, "a.txt", "1\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "bir")
	yazDosya(t, klasor, "a.txt", "2\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "iki")
	p, _ = projeOku(dataDir, p.ID)
	head := p.Dallar["ana"]
	c, _ := commitOku(dataDir, p.ID, head)
	for ref, beklenen := range map[string]string{"HEAD": head, "@": head, "ana": head, "HEAD~1": c.Ebeveynler[0], "ana^": c.Ebeveynler[0], head[:7]: head} {
		got, err := kayitCoz(dataDir, p, ref)
		if err != nil || got != beklenen {
			t.Errorf("kayitCoz(%q) = %q, %v; beklenen %q", ref, got, err, beklenen)
		}
	}
	for _, ref := range []string{"HEAD~5", "yok", "zzzz"} {
		if _, err := kayitCoz(dataDir, p, ref); err == nil {
			t.Errorf("kayitCoz(%q) hata vermeli", ref)
		}
	}
	icerir(t, cliTamam(t, dataDir, klasor, "show", "HEAD~1"), "bir")
}

func TestCLI_UzaklarVeUzaktanBirlestirme(t *testing.T) {
	dataDir, klasor, p := cliKur(t)
	yazDosya(t, klasor, "a.txt", "1\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "bir")
	yazDosya(t, klasor, "a.txt", "2\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "iki")
	p, _ = projeOku(dataDir, p.ID)
	uzak := p.Dallar["ana"]
	c, _ := commitOku(dataDir, p.ID, uzak)
	if _, err := projeyiDegistir(dataDir, p.ID, func(p *Proje) error {
		p.Dallar["ana"] = c.Ebeveynler[0]
		p.Uzaklar = map[string]string{pUye + "/ana": uzak}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cliTamam(t, dataDir, klasor, "restore", "a.txt")
	icerir(t, cliTamam(t, dataDir, klasor, "remotes"), "mehmet/ana", "1")
	icerir(t, cliTamam(t, dataDir, klasor, "merge", "mehmet/ana"), "ileri")
	if got, _ := dosyaOku(t, klasor, "a.txt"); got != "2\n" {
		t.Errorf("a.txt = %q", got)
	}
}

func TestCLI_KimlikYoksaKayitYok(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	if err := kimligiKaydet(dataDir, Uye{}); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, klasor, "a.txt", "1\n")
	if _, h, kod := cli(t, dataDir, klasor, "commit", "-m", "x"); kod != 1 || !strings.Contains(h, "AND") {
		t.Fatalf("kimliksiz kayıt: kod %d, hata %q", kod, h)
	}
}

// TestBirlesikFark: git'in birleşik fark biçimi (bağlam 3, tek satırlık
// aralıkta sayı yazılmaz).
func TestBirlesikFark(t *testing.T) {
	eski := []byte("1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n")
	yeni := []byte("1\n2\n3\n4\nBEŞ\n6\n7\n8\n9\n10\n")
	var b bytes.Buffer
	birlesikFarkYaz(&b, "a/x", "b/x", satirDiff(eski, yeni), false)
	beklenen := "--- a/x\n+++ b/x\n@@ -2,7 +2,7 @@\n 2\n 3\n 4\n-5\n+BEŞ\n 6\n 7\n 8\n"
	if b.String() != beklenen {
		t.Errorf("fark:\n%s\nbeklenen:\n%s", b.String(), beklenen)
	}
	b.Reset()
	birlesikFarkYaz(&b, "/dev/null", "b/y", satirDiff(nil, []byte("tek")), false)
	if !strings.Contains(b.String(), "@@ -0,0 +1 @@\n+tek\n") {
		t.Errorf("yeni dosya farkı:\n%s", b.String())
	}
}
