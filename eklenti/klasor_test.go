package eklenti

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testProjesiKur, gerçek bir proje kaydı (meta.json) oluşturur; çalışma
// klasörü DeltaX'in kendi klasörüdür.
func testProjesiKur(t *testing.T) (dataDir string, p Proje) {
	t.Helper()
	dataDir = t.TempDir()
	p, err := projeOlustur(dataDir, "0123456789abcdef", "deneme", "")
	if err != nil {
		t.Fatal(err)
	}
	return dataDir, p
}

func TestProjeCalismaDizini(t *testing.T) {
	dataDir := t.TempDir()
	p := Proje{ID: "0123456789abcdef"}
	if got := p.calismaDizini(dataDir); got != projeCalismaDizini(dataDir, p.ID) {
		t.Errorf("varsayılan çalışma klasörü %q", got)
	}
	disari := filepath.Join(t.TempDir(), "kodum")
	p.CalismaYolu = disari
	if got := p.calismaDizini(dataDir); got != disari {
		t.Errorf("bağlı klasör %q, beklenen %q", got, disari)
	}
}

func TestCalismaKlasoruDogrula(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	baska, err := projeOlustur(dataDir, "0123456789abcdef", "başka", filepath.Join(t.TempDir(), "baska"))
	if err != nil {
		t.Fatal(err)
	}
	dosyaYolu := filepath.Join(t.TempDir(), "dosya.txt")
	yazDosya(t, filepath.Dir(dosyaYolu), "dosya.txt", "x")
	ev, _ := os.UserHomeDir()
	kok := filepath.VolumeName(dataDir) + string(filepath.Separator)

	reddedilenler := map[string]string{
		"göreli yol":                     "kodum/proje",
		"dosya":                          dosyaYolu,
		"sürücü kökü":                    kok,
		"ev klasörü":                     ev,
		"DeltaX'in veri klasörü":         kokDizin(dataDir),
		"DeltaX'in veri klasörünün içi":  filepath.Join(kokDizin(dataDir), "projeler", "x"),
		"veri klasörünü içeren klasör":   dataDir,
		"başka projenin klasörü":         baska.CalismaYolu,
		"başka projenin klasörünün içi":  filepath.Join(baska.CalismaYolu, "alt"),
		"başka projenin klasörünün üstü": filepath.Dir(baska.CalismaYolu),
	}
	for ad, yol := range reddedilenler {
		if _, err := calismaKlasoruDogrula(dataDir, p.ID, yol); err == nil {
			t.Errorf("%s (%s) reddedilmeliydi", ad, yol)
		}
	}

	yeni := filepath.Join(t.TempDir(), "yeni", "proje")
	got, err := calismaKlasoruDogrula(dataDir, p.ID, yeni+string(filepath.Separator))
	if err != nil {
		t.Fatal(err)
	}
	if got != yeni {
		t.Errorf("temizlenmiş yol %q, beklenen %q", got, yeni)
	}
	// Projenin kendi varsayılan klasörü geçerlidir (bağı kaldırmak demektir).
	if _, err := calismaKlasoruDogrula(dataDir, p.ID, projeCalismaDizini(dataDir, p.ID)); err != nil {
		t.Errorf("projenin kendi varsayılan klasörü kabul edilmeli: %v", err)
	}
}

// TestCalismaKlasorunuDegistir_BosKlasoreSonKaydiYazar: kayıtları olan bir
// proje boş bir klasöre bağlanınca son kayıt oraya çıkarılır; eski klasöre
// dokunulmaz.
func TestCalismaKlasorunuDegistir_BosKlasoreSonKaydiYazar(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	eski := p.calismaDizini(dataDir)
	yazDosya(t, eski, "a.txt", "A")
	yazDosya(t, eski, "alt/b.txt", "B")
	head, _ := kayitAl(t, dataDir, p.ID, eski)
	p.Dallar[p.AktifDal] = head
	if err := projeKaydet(dataDir, p); err != nil {
		t.Fatal(err)
	}

	hedef := filepath.Join(t.TempDir(), "kodum")
	yeniP, sonuc, err := calismaKlasorunuDegistir(dataDir, p, hedef)
	if err != nil {
		t.Fatal(err)
	}
	if yeniP.CalismaYolu != hedef || yeniP.calismaDizini(dataDir) != hedef {
		t.Fatalf("CalismaYolu %q", yeniP.CalismaYolu)
	}
	if sonuc.yazilan != 2 || sonuc.doluydu {
		t.Errorf("sonuç %+v", sonuc)
	}
	if got, _ := dosyaOku(t, hedef, "alt/b.txt"); got != "B" {
		t.Errorf("alt/b.txt = %q", got)
	}
	if _, ok := dosyaOku(t, eski, "a.txt"); !ok {
		t.Error("eski klasördeki dosyalar yerinde kalmalı")
	}
	diskteki, err := projeOku(dataDir, p.ID)
	if err != nil || diskteki.CalismaYolu != hedef {
		t.Fatalf("meta.json güncellenmedi: %q %v", diskteki.CalismaYolu, err)
	}
}

// TestCalismaKlasorunuDegistir_DoluKlasoreDokunmaz: içinde dosya olan bir
// klasöre bağlanınca hiçbir dosya yazılmaz ya da silinmez; farklar durumda görünür.
func TestCalismaKlasorunuDegistir_DoluKlasoreDokunmaz(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	hedef := t.TempDir()
	yazDosya(t, hedef, "mevcut.go", "package main")
	yeniP, sonuc, err := calismaKlasorunuDegistir(dataDir, p, hedef)
	if err != nil {
		t.Fatal(err)
	}
	if !sonuc.doluydu || sonuc.yazilan != 0 {
		t.Errorf("sonuç %+v", sonuc)
	}
	d, err := durumHesapla(dataDir, p.ID, yeniP.calismaDizini(dataDir), "")
	if err != nil || len(d.Eklenen) != 1 || d.Eklenen[0] != "mevcut.go" {
		t.Errorf("durum %+v %v", d, err)
	}
}

// TestCalismaKlasorunuDegistir_KaydedilmemisDegisiklikVarsaReddeder: eski
// klasördeki kaydedilmemiş değişiklik yeni klasöre taşınmayacağı için
// bağlama yapılmaz.
func TestCalismaKlasorunuDegistir_KaydedilmemisDegisiklikVarsaReddeder(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	yazDosya(t, p.calismaDizini(dataDir), "kaydedilmedi.txt", "x")
	_, _, err := calismaKlasorunuDegistir(dataDir, p, filepath.Join(t.TempDir(), "yeni"))
	if err == nil || !strings.Contains(err.Error(), "kaydedilmedi.txt") {
		t.Fatalf("kaydedilmemiş değişiklik reddedilmeliydi: %v", err)
	}
}

// TestCalismaKlasorunuDegistir_VarsayilanaDonus: boş yol (ya da varsayılan
// klasörün kendisi) bağı kaldırır.
func TestCalismaKlasorunuDegistir_VarsayilanaDonus(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	p, _, err := calismaKlasorunuDegistir(dataDir, p, filepath.Join(t.TempDir(), "disari"))
	if err != nil {
		t.Fatal(err)
	}
	p, _, err = calismaKlasorunuDegistir(dataDir, p, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.CalismaYolu != "" {
		t.Errorf("bağ kaldırılmalıydı: %q", p.CalismaYolu)
	}
}

// TestProjeOlustur_KendiKlasorunde: proje doğrudan var olan bir klasörde
// oluşturulabilir; içindeki dosyalar ilk kayıtta kaydedilecek yeni dosyalardır.
func TestProjeOlustur_KendiKlasorunde(t *testing.T) {
	dataDir := t.TempDir()
	klasor := t.TempDir()
	yazDosya(t, klasor, "main.go", "package main")
	p, err := projeOlustur(dataDir, "0123456789abcdef", "kod", klasor)
	if err != nil {
		t.Fatal(err)
	}
	if p.calismaDizini(dataDir) != klasor {
		t.Fatalf("çalışma klasörü %q", p.calismaDizini(dataDir))
	}
	if _, err := projeOlustur(dataDir, "0123456789abcdef", "ikinci", klasor); err == nil {
		t.Error("aynı klasöre ikinci proje bağlanamamalı")
	}
}

// TestKlasorDegistir_ProjePaneli: proje panelinde w, klasörü değiştirme
// ekranını açar; kaydedilmemiş değişiklik varken bağlama reddedilir, temiz
// klasörle yapılır ve proje yeni klasörde çalışır.
func TestKlasorDegistir_ProjePaneli(t *testing.T) {
	m, _, _ := ornekProje(t, 140, 40)
	eski := m.calismaDir()
	hedef := filepath.Join(t.TempDir(), "web")

	m = bas(t, m, "w")
	if m.ekran != ekKlasorDegistir {
		t.Fatalf("ekran %v", m.ekran)
	}
	m.klasorIn.SetValue(hedef)
	m = bas(t, m, "enter")
	if !m.isErr || !strings.Contains(m.notice, "stil.css") || m.aktifProje.CalismaYolu != "" {
		t.Fatalf("kaydedilmemiş değişiklikle bağlanmamalıydı: %q", m.notice)
	}

	// Değişiklikleri geri al, yeniden dene.
	yazDosya(t, eski, "stil.css", "body{}\n")
	if err := os.Remove(filepath.Join(eski, "yeni.js")); err != nil {
		t.Fatal(err)
	}
	m = bas(t, m, "enter")
	if m.isErr || m.ekran != ekProjePaneli {
		t.Fatalf("bağlanmalıydı: %q (ekran %v)", m.notice, m.ekran)
	}
	if m.calismaDir() != hedef {
		t.Fatalf("çalışma klasörü %q, beklenen %q", m.calismaDir(), hedef)
	}
	if got, _ := dosyaOku(t, hedef, "index.html"); got != "<h1>Merhaba dünya</h1>\n" {
		t.Errorf("son kayıt çıkarılmadı: %q", got)
	}
}
