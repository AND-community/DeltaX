package eklenti

import (
	"strings"
	"testing"
)

func TestCLI_Istek(t *testing.T) {
	dataDir, klasor, p := cliSorunKur(t)
	yazDosya(t, klasor, "a.txt", "bir\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "ilk")
	cliTamam(t, dataDir, klasor, "gec", "-c", "ozellik")
	yazDosya(t, klasor, "b.txt", "yeni\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "özellik")

	icerir(t, cliTamam(t, dataDir, klasor, "istek"), "Açık birleştirme isteği yok")
	icerir(t, cliTamam(t, dataDir, klasor, "pr", "new", "Yeni", "özellik", "-m", "açıklama"), "Birleştirme isteği açıldı", "ozellik → ana")
	g, _ := grupOku(dataDir, p.GrupID)
	no := konuNo(konulariOku(dataDir, p.ID, g)[0].ID)
	icerir(t, cliTamam(t, dataDir, klasor, "istek"), no, "Yeni özellik", "ozellik → ana")
	icerir(t, cliTamam(t, dataDir, klasor, "istek", "goster", no), "Yeni özellik", "açıklama", "ozellik", "Kayıtlar (1)", "özellik", "Değişen dosyalar (1)", "+ b.txt")
	icerir(t, cliTamam(t, dataDir, klasor, "istek", "fark", no), "+++ b/b.txt", "+yeni")

	if _, h, kod := cli(t, dataDir, klasor, "istek", "onayla", no); kod != 1 || !strings.Contains(h, "kendi") {
		t.Errorf("kendi isteğini onaylama: %d %q", kod, h)
	}
	if _, h, kod := cli(t, dataDir, klasor, "istek", "birlestir", no); kod != 1 || !strings.Contains(h, "hedef dal") {
		t.Errorf("hedef dalda değilken birleştirme: %d %q", kod, h)
	}
	yazDosya(t, klasor, "c.txt", "üç\n")
	icerir(t, cliTamam(t, dataDir, klasor, "kaydet", "-m", "ek"), "1 sorun ya da isteğin durumu güncellendi")
	icerir(t, cliTamam(t, dataDir, klasor, "istek", "goster", no), "Kayıtlar (2)", "yeni kayıtlar ekledi")

	cliTamam(t, dataDir, klasor, "gec", "ana")
	// ana ileri sarılabilir ama istek birleştirme kaydıyla birleşir; birleşmiş
	// isteğin kayıtları ve dosyaları görünmeye devam eder.
	if c := cliTamam(t, dataDir, klasor, "istek", "birlestir", no); !strings.Contains(c, "birleştirildi") || strings.Contains(c, "ileri sarıldı") {
		t.Errorf("birleştirme çıktısı: %q", c)
	}
	icerir(t, cliTamam(t, dataDir, klasor, "istek", "--hepsi"), no, "birleşti")
	icerir(t, cliTamam(t, dataDir, klasor, "istek", "goster", no), "Kayıtlar (2)", "Değişen dosyalar (2)", "+ b.txt", "+ c.txt")
	if _, h, kod := cli(t, dataDir, klasor, "istek", "kapat", no); kod != 1 || !strings.Contains(h, "birleştirilmiş") {
		t.Errorf("birleşmiş isteği kapatma: %d %q", kod, h)
	}
}
