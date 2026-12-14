package eklenti

import (
	"strings"
	"testing"
)

// uygulamaKur: temel → ana'da "ana" kaydı, yan'da iki kayıt (y1 a.txt'nin
// sonuna satır ekler, y2 b.txt ekler). Etkin dal ana.
func uygulamaKur(t *testing.T) (dataDir string, p Proje, y1, y2 string) {
	t.Helper()
	dataDir, p = testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "1\n2\n3\n4\n5\n6\n")
	mustKayit(t, dataDir, p.ID, "temel")
	if err := dalOlusturIslemi(dataDir, p.ID, "yan", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "a.txt", "1\n2\n3\n4\n5\n6\nyedi\n")
	y1 = mustKayit(t, dataDir, p.ID, "yedinci satır")
	yazDosya(t, dir, "b.txt", "b\n")
	y2 = mustKayit(t, dataDir, p.ID, "b eklendi")
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "a.txt", "BİR\n2\n3\n4\n5\n6\n")
	mustKayit(t, dataDir, p.ID, "ana değişikliği")
	return dataDir, p, y1, y2
}

func mustKayit(t *testing.T, dataDir, projeID, mesaj string) string {
	t.Helper()
	k, err := kayitOlustur(dataDir, projeID, "ayşe", mesaj)
	if err != nil {
		t.Fatal(err)
	}
	return k.hash
}

// TestKayitUygula: başka daldaki tek bir kaydın değişikliği etkin dala yeni
// bir kayıt olarak uygulanır (git cherry-pick); diğer kayıtlar gelmez.
func TestKayitUygula(t *testing.T) {
	dataDir, p, y1, _ := uygulamaKur(t)
	dir := p.calismaDizini(dataDir)
	b, err := kayitUygulaIslemi(dataDir, p.ID, y1, "ayşe", false)
	if err != nil || len(b.catismalar) != 0 || b.yeniKayit == "" {
		t.Fatalf("%+v %v", b, err)
	}
	if got, _ := dosyaOku(t, dir, "a.txt"); got != "BİR\n2\n3\n4\n5\n6\nyedi\n" {
		t.Errorf("a.txt = %q", got)
	}
	if _, ok := dosyaOku(t, dir, "b.txt"); ok {
		t.Error("uygulanmayan kaydın dosyası gelmemeli")
	}
	c, _ := commitOku(dataDir, p.ID, b.yeniKayit)
	if len(c.Ebeveynler) != 1 || !strings.HasPrefix(c.Mesaj, "yedinci satır") || !strings.Contains(c.Mesaj, kisaHash(y1)) {
		t.Errorf("kayıt %+v", c)
	}
	if _, err := kayitUygulaIslemi(dataDir, p.ID, y1, "ayşe", false); err == nil {
		t.Error("ikinci kez uygulanacak değişiklik yok; hata beklenirdi")
	}
}

// TestKayitTersineCevir: bir kaydın değişikliğini geri alan yeni bir kayıt
// oluşturulur (git revert); sonraki kayıtların değişiklikleri kalır.
func TestKayitTersineCevir(t *testing.T) {
	dataDir, p, y1, _ := uygulamaKur(t)
	dir := p.calismaDizini(dataDir)
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err != nil {
		t.Fatal(err)
	}
	b, err := kayitUygulaIslemi(dataDir, p.ID, y1, "ayşe", true)
	if err != nil || len(b.catismalar) != 0 {
		t.Fatalf("%+v %v", b, err)
	}
	if got, _ := dosyaOku(t, dir, "a.txt"); got != "1\n2\n3\n4\n5\n6\n" {
		t.Errorf("a.txt = %q", got)
	}
	if _, ok := dosyaOku(t, dir, "b.txt"); !ok {
		t.Error("sonraki kaydın dosyası kalmalı")
	}
	c, _ := commitOku(dataDir, p.ID, b.yeniKayit)
	if !strings.Contains(c.Mesaj, "yedinci satır") || !strings.Contains(c.Mesaj, y1) {
		t.Errorf("mesaj %q", c.Mesaj)
	}
}

// TestKayitUygula_Cakisma: çakışan uygulama bekleyen işlem olarak kalır;
// çözülünce tek ebeveynli kayıt oluşur; iptal edilebilir.
func TestKayitUygula_Cakisma(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "x\n")
	mustKayit(t, dataDir, p.ID, "temel")
	if err := dalOlusturIslemi(dataDir, p.ID, "yan", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "a.txt", "yan\n")
	yan := mustKayit(t, dataDir, p.ID, "yan")
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "a.txt", "ana\n")
	head := mustKayit(t, dataDir, p.ID, "ana")

	b, err := kayitUygulaIslemi(dataDir, p.ID, yan, "ayşe", false)
	if err != nil || len(b.catismalar) != 1 {
		t.Fatalf("%+v %v", b, err)
	}
	is, var_ := bekleyenIslemOku(dataDir, p.ID)
	if !var_ || is.Tur != islemUygulama || is.Kayit != yan {
		t.Fatalf("bekleyen işlem %+v", is)
	}
	if _, bekliyor := birlesmeBekleniyorMu(dataDir, p.ID); bekliyor {
		t.Error("uygulama bir birleştirme değildir (ikinci ebeveyn olmamalı)")
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err == nil {
		t.Error("bekleyen işlem varken dal değiştirilmemeli")
	}
	if err := islemiIptalEt(dataDir, p.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := dosyaOku(t, dir, "a.txt"); got != "ana\n" {
		t.Errorf("iptalden sonra a.txt = %q", got)
	}

	if _, err := kayitUygulaIslemi(dataDir, p.ID, yan, "ayşe", false); err != nil {
		t.Fatal(err)
	}
	if err := uzaktakiniAl(dataDir, p.ID, "a.txt"); err != nil {
		t.Fatal(err)
	}
	k, err := kayitOlustur(dataDir, p.ID, "ayşe", "")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := commitOku(dataDir, p.ID, k.hash)
	if len(c.Ebeveynler) != 1 || c.Ebeveynler[0] != head || !strings.HasPrefix(c.Mesaj, "yan") {
		t.Errorf("kayıt %+v", c)
	}
	if _, var_ := bekleyenIslemOku(dataDir, p.ID); var_ {
		t.Error("bekleyen işlem temizlenmeli")
	}
}

func TestKayitUygula_BirlestirmeKaydiReddedilir(t *testing.T) {
	dataDir, p, yan := birlesmeKur(t, map[string]string{"a.txt": "1\n2\n3\n4\n5\n"},
		func(dir string) { yazDosya(t, dir, "a.txt", "BİR\n2\n3\n4\n5\n") },
		func(dir string) { yazDosya(t, dir, "a.txt", "1\n2\n3\n4\nBEŞ\n") })
	b, err := birlestirIslemi(dataDir, p.ID, yan, "ayşe", "yan")
	if err != nil || b.yeniKayit == "" {
		t.Fatal(b, err)
	}
	if _, err := kayitUygulaIslemi(dataDir, p.ID, b.yeniKayit, "ayşe", true); err == nil {
		t.Error("birleştirme kaydı tersine çevrilememeli")
	}
}

func TestCLI_UygulaVeTersineCevir(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "a.txt", "1\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "temel")
	cliTamam(t, dataDir, klasor, "switch", "-c", "yan")
	yazDosya(t, klasor, "b.txt", "b\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "b eklendi")
	cliTamam(t, dataDir, klasor, "switch", "ana")
	icerir(t, cliTamam(t, dataDir, klasor, "cherry-pick", "yan"), "[ana ", "b eklendi")
	if _, ok := dosyaOku(t, klasor, "b.txt"); !ok {
		t.Fatal("b.txt gelmeli")
	}
	icerir(t, cliTamam(t, dataDir, klasor, "revert", "HEAD"), "[ana ")
	if _, ok := dosyaOku(t, klasor, "b.txt"); ok {
		t.Fatal("b.txt tersine çevrilince silinmeli")
	}
}
