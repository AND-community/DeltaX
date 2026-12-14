package eklenti

import (
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz/arayuztest"
)

func TestKodAra(t *testing.T) {
	dataDir, p, _, _ := gezginProjesi(t)
	ara := func(ref, sorgu string, s aramaSecenekleri) aramaSonuclari {
		t.Helper()
		r, err := kodAra(dataDir, p, ref, sorgu, s)
		if err != nil {
			t.Fatalf("%q: %v", sorgu, err)
		}
		return r
	}
	if r := ara("", "package", aramaSecenekleri{}); len(r.Sonuclar) != 2 || r.Dosya != 2 || r.Sonuclar[0] != (AramaSonucu{"src/a.go", 1, "package a"}) {
		t.Errorf("package: %+v", r)
	}
	if r := ara("", "PACKAGE", aramaSecenekleri{}); len(r.Sonuclar) != 2 {
		t.Errorf("harf duyarsız: %+v", r.Sonuclar)
	}
	if r := ara("", "PACKAGE", aramaSecenekleri{harfDuyarli: true}); len(r.Sonuclar) != 0 {
		t.Errorf("harf duyarlı: %+v", r.Sonuclar)
	}
	if r := ara("", `func [A-Z]\(`, aramaSecenekleri{duzenli: true}); len(r.Sonuclar) != 1 || r.Sonuclar[0].Satir != 3 {
		t.Errorf("düzenli ifade: %+v", r.Sonuclar)
	}
	if r := ara("", "a.go", aramaSecenekleri{}); len(r.Sonuclar) != 1 || r.Sonuclar[0].Satir != 0 || r.Sonuclar[0].Yol != "src/a.go" {
		t.Errorf("dosya adı: %+v", r.Sonuclar)
	}
	if r := ara("HEAD~1", "func", aramaSecenekleri{}); len(r.Sonuclar) != 0 {
		t.Errorf("eski kayıtta func yok: %+v", r.Sonuclar)
	}
	if r := ara("", "b", aramaSecenekleri{}); strings.Contains(strings.Join(sonucYollari(r), ","), "bin.dat:") {
		t.Errorf("ikili dosyada satır aranmamalı: %+v", r.Sonuclar)
	}
	if _, err := kodAra(dataDir, p, "", "  ", aramaSecenekleri{}); err == nil {
		t.Error("boş sorgu")
	}
	if _, err := kodAra(dataDir, p, "", "(", aramaSecenekleri{duzenli: true}); err == nil {
		t.Error("geçersiz düzenli ifade")
	}
}

func sonucYollari(r aramaSonuclari) []string {
	var out []string
	for _, s := range r.Sonuclar {
		if s.Satir > 0 {
			out = append(out, s.Yol+":")
		} else {
			out = append(out, s.Yol)
		}
	}
	return out
}

func TestCLI_Ara(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "src/a.go", "package a\n\nfunc A() {}\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "ilk")
	if c := cliTamam(t, dataDir, klasor, "grep", "func"); c != "src/a.go:3:func A() {}\n" {
		t.Errorf("grep çıktısı %q", c)
	}
	if _, _, kod := cli(t, dataDir, klasor, "ara", "-b", "PACKAGE"); kod != 1 {
		t.Errorf("eşleşme yokken kod %d", kod)
	}
	icerir(t, cliTamam(t, dataDir, klasor, "ara", "-E", "^package", "HEAD"), "src/a.go:1:package a")
}

func TestAramaEkrani(t *testing.T) {
	m, _, _ := ornekProje(t, 100, 30)
	m = bas(t, m, "g", "/", "Merhaba", "enter")
	if m.ekran != ekGezginSonuc || m.arama.sonuc == nil || len(m.arama.sonuc.Sonuclar) != 1 || !strings.Contains(ekranMetni(t, m), "index.html:1") {
		t.Fatalf("sonuçlar: %v\n%s", m.ekran, ekranMetni(t, m))
	}
	m = bas(t, m, "enter")
	if m.ekran != ekGezginDosya || m.gezgin.dosya != "index.html" {
		t.Fatalf("dosya: %v %q", m.ekran, m.gezgin.dosya)
	}
	if m = bas(t, m, "esc"); m.ekran != ekGezginSonuc {
		t.Errorf("dosyadan sonuçlara dönülmeli: %v", m.ekran)
	}
	if m = bas(t, m, "esc", "enter", "esc"); m.ekran != ekGezgin {
		t.Errorf("gezginden açılan dosya gezgine dönmeli: %v", m.ekran)
	}
}

func TestArayuz_KodArama(t *testing.T) {
	s := arayuzSurucusu(t)
	dir := projeKur(t, s)
	yazDosya(t, dir, "src/a.go", "package a\n")
	yazDosya(t, dir, "b.txt", "başka\n")
	arayuzdenKaydet(t, s, "ilk")
	s.Yurut(s.SekmeSec("projeSekmeleri", "kod"), 4)
	s.Yurut(s.FormGonder("aramaFormu", map[string]string{"sorgu": "package"}), 4)
	k := listeOgeleri(t, s.Ekran(), "aramaSonuclari")
	if len(k) != 1 || k[0].Baslik != "src/a.go" || k[0].Sag != "1" {
		t.Fatalf("sonuçlar %+v", k)
	}
	s.Yurut(s.Sec("aramaSonuclari", k[0].ID), 4)
	if m := modeli(s); m.ekran != ekGezginDosya || m.gezgin.icerik != "package a\n" {
		t.Fatalf("dosya: %v %q", m.ekran, m.gezgin.icerik)
	}
	s.Yurut(s.FormGonder("aramaFormu", map[string]string{"sorgu": "yokboylebirsey"}), 4)
	if !ekrandaVar(s.Ekran(), "Eşleşme yok.") {
		t.Errorf("boş sonuç: %v", arayuztest.Metinler(s.Ekran()))
	}
	s.Yurut(s.Tikla("aramaKapat"), 2)
	if modeli(s).ekran != ekGezgin {
		t.Errorf("kapat: %v", modeli(s).ekran)
	}
	arayuztest.Denetle(t, s.Ekran())
}
