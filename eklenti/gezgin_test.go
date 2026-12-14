package eklenti

import (
	"errors"
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz/arayuztest"
)

// gezginProjesi, iki kayıtlı bir proje kurar: ilk kayıt bütün dosyaları
// ekler, ikincisi yalnızca src/a.go'yu değiştirir.
func gezginProjesi(t *testing.T) (dataDir string, p Proje, ilk, ikinci string) {
	t.Helper()
	dataDir, p = testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "README.md", "# Proje\nAçıklama\n")
	yazDosya(t, dir, "c.txt", "c\n")
	yazDosya(t, dir, "src/a.go", "package a\n")
	yazDosya(t, dir, "src/ic/b.go", "package ic\n")
	yazDosya(t, dir, "bin.dat", "a\x00b")
	ilk = mustKayit(t, dataDir, p.ID, "ilk")
	yazDosya(t, dir, "src/a.go", "package a\n\nfunc A() {}\n")
	ikinci = mustKayit(t, dataDir, p.ID, "a değişti")
	p, _ = projeOku(dataDir, p.ID)
	return dataDir, p, ilk, ikinci
}

func TestGezginKlasorVeSonKayit(t *testing.T) {
	dataDir, p, ilk, ikinci := gezginProjesi(t)
	kayit, _, agac, err := gezginAgaci(dataDir, p, "")
	if err != nil || kayit != ikinci {
		t.Fatalf("%s %v", kayit, err)
	}
	kok, ok := klasorIcerigi(agac, "")
	var adlar []string
	for _, g := range kok {
		adlar = append(adlar, g.Ad)
	}
	if !ok || strings.Join(adlar, ",") != "src,bin.dat,c.txt,README.md" || !kok[0].Klasor || kok[0].Boyut != 2 {
		t.Fatalf("kök %v %+v", adlar, kok)
	}
	son := sonDegistirenler(dataDir, p.ID, kayit, "", kok)
	if son["src"].Hash != ikinci || son["c.txt"].Hash != ilk || son["README.md"].Hash != ilk {
		t.Errorf("son kayıtlar: src %s, c.txt %s, README %s", kisaHash(son["src"].Hash), kisaHash(son["c.txt"].Hash), kisaHash(son["README.md"].Hash))
	}
	src, ok := klasorIcerigi(agac, "/src/")
	if !ok || len(src) != 2 || src[0].Ad != "ic" || src[1].Ad != "a.go" {
		t.Fatalf("src %+v", src)
	}
	if son := sonDegistirenler(dataDir, p.ID, kayit, "src", src); son["ic"].Hash != ilk || son["a.go"].Hash != ikinci {
		t.Errorf("src son kayıtlar %v", son)
	}
	if _, ok := klasorIcerigi(agac, "yok"); ok {
		t.Error("olmayan klasör")
	}
	if _, err := gezginDosyaOku(dataDir, p.ID, agac["bin.dat"]); !errors.Is(err, errIkiliGosterilmez) {
		t.Errorf("ikili: %v", err)
	}
	if r, ok := readmeBul(kok); !ok || r.Ad != "README.md" {
		t.Errorf("readme %+v", r)
	}
	if _, _, eski, err := gezginAgaci(dataDir, p, "HEAD~1"); err != nil || eski["src/a.go"].Hash == agac["src/a.go"].Hash {
		t.Errorf("HEAD~1 ağacı: %v", err)
	}
	if gezginKlasoru("./") != "" || gezginKlasoru("\\src\\ic\\") != "src/ic" || ustKlasor("src/ic") != "src" || ustKlasor("src") != "" {
		t.Error("yol biçimleme")
	}
}

func TestCLI_AgacVeDosyaGoster(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "README.md", "# Proje\n")
	yazDosya(t, klasor, "src/a.go", "package a\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "ilk")
	yazDosya(t, klasor, "src/a.go", "package a // yeni\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "a değişti")

	icerir(t, cliTamam(t, dataDir, klasor, "agac"), "src/", "1 dosya", "a değişti", "README.md", "ilk")
	icerir(t, cliTamam(t, dataDir, klasor, "ls-tree", "src"), "a.go", "a değişti")
	icerir(t, cliTamam(t, dataDir, klasor, "agac", "HEAD~1", "src"), "a.go", "ilk")
	if c := cliTamam(t, dataDir, klasor, "goster", "HEAD:src/a.go"); c != "package a // yeni\n" {
		t.Errorf("HEAD:src/a.go = %q", c)
	}
	if c := cliTamam(t, dataDir, klasor, "show", "HEAD~1:src/a.go"); c != "package a\n" {
		t.Errorf("HEAD~1:src/a.go = %q", c)
	}
	icerir(t, cliTamam(t, dataDir, klasor, "goster", "HEAD:src"), "a.go")
	if _, h, kod := cli(t, dataDir, klasor, "goster", "HEAD:yok.txt"); kod != 1 || !strings.Contains(h, "yok.txt") {
		t.Errorf("olmayan dosya: %d %q", kod, h)
	}
}

// TestGezginEkrani: terminalde kökü listeler, dosyayı açar, başka bir kayda
// geçer ve Günlük'ten bir kaydın dosyalarına gözatar.
func TestGezginEkrani(t *testing.T) {
	m, k1, _ := ornekProje(t, 100, 30)
	m = bas(t, m, "g")
	ekran := ekranMetni(t, m)
	if m.ekran != ekGezgin || !strings.Contains(ekran, "index.html") || !strings.Contains(ekran, "Başlık güncellendi") {
		t.Fatalf("gezgin: %v\n%s", m.ekran, ekran)
	}
	m = bas(t, m, "enter")
	if m.ekran != ekGezginDosya || !strings.Contains(ekranMetni(t, m), "Merhaba dünya") {
		t.Fatalf("dosya: %v\n%s", m.ekran, ekranMetni(t, m))
	}
	m = bas(t, m, "esc", "t", kisaHash(k1), "enter")
	if m.ekran != ekGezgin || m.gezgin.kayit != k1 {
		t.Fatalf("başka kayıt: %v %q %q", m.ekran, kisaHash(m.gezgin.kayit), m.notice)
	}
	if m = bas(t, m, "enter"); !strings.Contains(ekranMetni(t, m), "<h1>Merhaba</h1>") {
		t.Errorf("eski içerik:\n%s", ekranMetni(t, m))
	}
	m = bas(t, m, "esc", "t", "yokboyle", "enter")
	if m.ekran != ekGezginRef || !m.isErr {
		t.Errorf("geçersiz gösterim: %v %q", m.ekran, m.notice)
	}
	m = bas(t, m, "esc", "esc", "l", "down", "enter", "g")
	if m.ekran != ekGezgin || m.gezgin.kayit != k1 {
		t.Errorf("günlükten gözat: %v %s", m.ekran, kisaHash(m.gezgin.kayit))
	}
}

// TestArayuz_KodSekmesi: masaüstünde README, klasöre girip çıkma, dosya
// içeriği ve başka bir kayda geçme.
func TestArayuz_KodSekmesi(t *testing.T) {
	s := arayuzSurucusu(t)
	dir := projeKur(t, s)
	yazDosya(t, dir, "README.md", "# Deneme\n\nBu bir **deneme** projesi.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n")
	yazDosya(t, dir, "src/a.go", "package a\n")
	arayuzdenKaydet(t, s, "ilk")
	s.Yurut(s.SekmeSec("projeSekmeleri", "kod"), 4)
	k := listeOgeleri(t, s.Ekran(), "gezgin")
	if len(k) != 2 || k[0].Baslik != "src/" || k[1].Baslik != "README.md" {
		t.Fatalf("kök: %+v", k)
	}
	// README markdown olarak çizilir: başlık, kalın parça, tablo.
	if !ekrandaVar(s.Ekran(), "Deneme") || !ekrandaVar(s.Ekran(), "projesi.") || ekrandaVar(s.Ekran(), "**") || ekrandaVar(s.Ekran(), "# Deneme") {
		t.Errorf("README: %v", arayuztest.Metinler(s.Ekran()))
	}
	if _, ok := arayuztest.Bul(s.Ekran(), "readme:tablo1"); !ok {
		t.Error("README tablosu çizilmedi")
	}
	arayuztest.Denetle(t, s.Ekran())
	s.Yurut(s.Sec("gezgin", "src"), 4)
	if k := listeOgeleri(t, s.Ekran(), "gezgin"); len(k) != 2 || k[0].ID != ".." || k[1].Baslik != "a.go" {
		t.Fatalf("src: %+v", k)
	}
	s.Yurut(s.Sec("gezgin", "src/a.go"), 2)
	if m := modeli(s); m.gezgin.icerik != "package a\n" || m.ekran != ekGezginDosya {
		t.Fatalf("dosya: %v", arayuztest.Metinler(s.Ekran()))
	}
	s.Yurut(s.Sec("gezgin", ".."), 4)
	if k := listeOgeleri(t, s.Ekran(), "gezgin"); len(k) != 2 || k[0].Baslik != "src/" {
		t.Fatalf("üst klasör: %+v", k)
	}
	s.Yurut(s.Tikla("gezginRefAc"), 2)
	if d := s.Ekran().Diyalog; d == nil || d.ID != "gezginRefD" {
		t.Fatalf("diyalog: %+v", d)
	}
	s.Yurut(s.FormGonder("gezginRefFormu", map[string]string{"ref": "yokboyle"}), 2)
	if s.Ekran().Diyalog == nil || !modeli(s).isErr {
		t.Errorf("geçersiz gösterimde diyalog açık kalmalı")
	}
	s.Yurut(s.FormGonder("gezginRefFormu", map[string]string{"ref": "HEAD"}), 4)
	if s.Ekran().Diyalog != nil || modeli(s).ekran != ekGezgin {
		t.Errorf("geçerli gösterim: %v", modeli(s).ekran)
	}
	arayuztest.Denetle(t, s.Ekran())
}
