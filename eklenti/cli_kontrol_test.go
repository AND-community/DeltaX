package eklenti

import (
	"strings"
	"testing"
)

// TestCLI_Kontrol: deltax kontrol, onaylanmamış checks.json'un komutlarını
// yazıp --guven ister; onaydan sonra çalışma klasöründe çalışır ve bir
// kontrol kalırsa sıfırdan farklı kodla çıkar. istek kontrol, isteğin ucunu
// geçici klasörde çalıştırıp imzalı sonucu isteğe ekler; rozet istek
// ayrıntısında görünür.
func TestCLI_Kontrol(t *testing.T) {
	dataDir, klasor, p := cliSorunKur(t)
	yazDosya(t, klasor, "a.txt", "bir\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "ilk")

	if _, h, kod := cli(t, dataDir, klasor, "kontrol"); kod != 1 || !strings.Contains(h, ".deltax/checks.json yok") {
		t.Fatalf("checks.json yokken: %d %q", kod, h)
	}
	yazDosya(t, klasor, kontrolDosyasiYolu, string(kontrolJSON(t, map[string]any{"name": "birim", "run": "echo merhaba"})))
	c, h, kod := cli(t, dataDir, klasor, "kontrol")
	if kod != 1 || !strings.Contains(h, "--guven") {
		t.Fatalf("onaysız çalıştı: %d %q %q", kod, h, c)
	}
	icerir(t, c, "henüz onaylanmadı", "• birim: echo merhaba (10 dk)")
	icerir(t, cliTamam(t, dataDir, klasor, "check", "--trust"), "▸ birim: echo merhaba", "✓ birim · geçti", "Kontrollerin hepsi geçti.")
	// Onay hatırlanır; kalan kontrol çıkış kodunu sıfırdan farklı yapar.
	icerir(t, cliTamam(t, dataDir, klasor, "kontrol"), "✓ birim")
	yazDosya(t, klasor, kontrolDosyasiYolu, string(kontrolJSON(t, map[string]any{"name": "birim", "run": "echo merhaba"},
		map[string]any{"name": "denetim", "run": "echo deneme-ciktisi && exit 3"})))
	if _, _, kod := cli(t, dataDir, klasor, "kontrol"); kod != 1 {
		t.Fatalf("değişen checks.json yeniden onay istemedi: %d", kod)
	}
	c, h, kod = cli(t, dataDir, klasor, "kontrol", "--guven")
	if kod != 1 || !strings.Contains(h, "kontroller kaldı: denetim") {
		t.Fatalf("kalan kontrol: %d %q", kod, h)
	}
	icerir(t, c, "✗ denetim · kaldı (çıkış 3)", "│ deneme-ciktisi")

	// İstek: checks.json'lu ozellik dalından ana'ya.
	cliTamam(t, dataDir, klasor, "gec", "-c", "ozellik")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "kontroller")
	cliTamam(t, dataDir, klasor, "istek", "ac", "Kontrollü")
	g, _ := grupOku(dataDir, p.GrupID)
	no := konuNo(konulariOku(dataDir, p.ID, g)[0].ID)
	c, h, kod = cli(t, dataDir, klasor, "pr", "check", no)
	if kod != 1 || !strings.Contains(h, "kontroller kaldı: denetim") {
		t.Fatalf("istek kontrolü: %d %q %q", kod, h, c)
	}
	icerir(t, c, "geçici bir klasörde kontrol ediliyor", "✗ denetim · kaldı (çıkış 3)", "İmzalı sonuç isteğe eklendi.")
	k := konulariOku(dataDir, p.ID, g)[0]
	if len(k.Kontroller) != 1 || k.Kontroller[0].Kayit != k.Uc || k.Kontroller[0].gecti() {
		t.Fatalf("isteğe eklenen sonuç: %+v", k.Kontroller)
	}
	icerir(t, cliTamam(t, dataDir, klasor, "istek", "goster", no), "✗ Kontroller kaldı: denetim · ayşe · ", "ayşe kontrolleri çalıştırdı: denetim kaldı")
	if _, h, kod := cli(t, dataDir, klasor, "istek", "kontrol"); kod == 0 || !strings.Contains(h, "kontrol <no> [--guven]") {
		t.Errorf("numarasız: %d %q", kod, h)
	}
}
