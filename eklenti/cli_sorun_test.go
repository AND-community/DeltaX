package eklenti

import (
	"strings"
	"testing"
)

// cliSorunKur, kimliği imzalayıcının kimliği olan ve o kimliğin grubun
// kurucusu olduğu bir komut satırı projesi kurar.
func cliSorunKur(t *testing.T) (dataDir, klasor string, p Proje) {
	t.Helper()
	dataDir, klasor, p = cliKur(t)
	peerID := testImzalayicisi(t)
	if err := kimligiKaydet(dataDir, Uye{Ad: "ayşe", PeerID: peerID}); err != nil {
		t.Fatal(err)
	}
	g, _ := grupOku(dataDir, p.GrupID)
	g.KurucuPeer = peerID
	g.uyeEkleGuncelle(Uye{Ad: "ayşe", PeerID: peerID})
	if err := grupKaydet(dataDir, g); err != nil {
		t.Fatal(err)
	}
	return dataDir, klasor, p
}

func TestCLI_Sorun(t *testing.T) {
	dataDir, klasor, p := cliSorunKur(t)
	icerir(t, cliTamam(t, dataDir, klasor, "sorun"), "Açık sorun yok")
	icerir(t, cliTamam(t, dataDir, klasor, "issue", "new", "Açılışta", "çöküyor", "-m", "Windows 11"), "Sorun açıldı", "Açılışta çöküyor")
	g, _ := grupOku(dataDir, p.GrupID)
	no := konuNo(konulariOku(dataDir, p.ID, g)[0].ID)
	icerir(t, cliTamam(t, dataDir, klasor, "sorun"), no, "Açılışta çöküyor", "açık", "ayşe")
	cliTamam(t, dataDir, klasor, "sorun", "yorum", no, "-m", "sürüm 2")
	cliTamam(t, dataDir, klasor, "sorun", "kapat", strings.TrimPrefix(no, "#"), "düzeltildi")
	icerir(t, cliTamam(t, dataDir, klasor, "sorun"), "Açık sorun yok")
	icerir(t, cliTamam(t, dataDir, klasor, "sorun", "--hepsi"), no, "kapalı", "1 yorum")
	icerir(t, cliTamam(t, dataDir, klasor, "sorun", "goster", no),
		"Açılışta çöküyor", "Windows 11", "ayşe yorum yaptı", "sürüm 2", "ayşe kapattı", "düzeltildi", "✓ ayşe imzaladı")

	if _, h, kod := cli(t, dataDir, klasor, "sorun", "kapat", no); kod != 1 || !strings.Contains(h, "zaten kapalı") {
		t.Errorf("kapalıyı kapatma: kod %d, %q", kod, h)
	}
	if _, h, kod := cli(t, dataDir, klasor, "sorun", "goster", "zzzz"); kod != 1 || !strings.Contains(h, "bilinmeyen") {
		t.Errorf("bilinmeyen sorun: kod %d, %q", kod, h)
	}
	if _, _, kod := cli(t, dataDir, klasor, "sorun", "ac"); kod != 2 {
		t.Errorf("başlıksız sorun kullanım hatası olmalı: %d", kod)
	}
	cliTamam(t, dataDir, klasor, "sorun", "yeniden-ac", no)
	icerir(t, cliTamam(t, dataDir, klasor, "sorun"), no)
}

// TestCLI_SorunImzasiz: imzalayıcı yokken sorun açılır (not düşülür) ama
// kapatılamaz.
func TestCLI_SorunImzasiz(t *testing.T) {
	dataDir, klasor, p := cliKur(t)
	icerir(t, cliTamam(t, dataDir, klasor, "sorun", "ac", "x"), "imzasız")
	g, _ := grupOku(dataDir, p.GrupID)
	no := konuNo(konulariOku(dataDir, p.ID, g)[0].ID)
	if _, h, kod := cli(t, dataDir, klasor, "sorun", "kapat", no); kod != 1 || !strings.Contains(h, "imza") {
		t.Errorf("imzasız kapatma: kod %d, %q", kod, h)
	}
}
