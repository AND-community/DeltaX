package eklenti

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCakismaAyristir: üç yönlü birleştirmenin işaretli çıktısı ayrışır;
// seçimsiz yeniden yazım dosyayı olduğu gibi verir, seçimler bölgeleri
// çözer.
func TestCakismaAyristir(t *testing.T) {
	temel := "bir\niki\nüç\ndört\nbeş\n"
	yerel := "bir\nİKİ-yerel\nüç\ndört\nBEŞ-yerel\n"
	uzak := "bir\niki-uzak\nüç\ndört\nbeş-uzak\n"
	isaretli, catisma := ucluBirlestir([]byte(temel), []byte(yerel), []byte(uzak), "ana", "yan")
	if !catisma {
		t.Fatal("çakışma bekleniyordu")
	}
	d, err := cakismaAyristir(isaretli)
	if err != nil || d.Bolge != 2 {
		t.Fatalf("ayrıştırma %v, %d bölge", err, d.Bolge)
	}
	if p := d.Parcalar[1]; !p.Cakisma || p.YerelAd != "YEREL (ana)" || p.UzakAd != "UZAK (yan)" ||
		strings.Join(p.Yerel, "") != "İKİ-yerel\n" || strings.Join(p.Uzak, "") != "iki-uzak\n" {
		t.Fatalf("ilk bölge %+v", p)
	}
	if ayni, kalan := d.coz(nil); string(ayni) != string(isaretli) || kalan != 2 {
		t.Errorf("seçimsiz yeniden yazım değişti (kalan %d):\n%s", kalan, ayni)
	}
	cozum, kalan := d.coz([]cakismaSecimi{secimUzak, secimIkisi})
	if want := "bir\niki-uzak\nüç\ndört\nBEŞ-yerel\nbeş-uzak\n"; string(cozum) != want || kalan != 0 {
		t.Errorf("çözüm %q (kalan %d), beklenen %q", cozum, kalan, want)
	}
	yari, kalan := d.coz([]cakismaSecimi{secimYerel})
	if kalan != 1 || !cakismaIsaretiVarMi(yari) || !strings.HasPrefix(string(yari), "bir\nİKİ-yerel\nüç\n") {
		t.Errorf("yarım çözüm (kalan %d):\n%s", kalan, yari)
	}
	// Yarım çözüm yeniden ayrışır: kalan bölge aynıdır.
	if d2, err := cakismaAyristir(yari); err != nil || d2.Bolge != 1 || strings.Join(d2.Parcalar[len(d2.Parcalar)-1].Uzak, "") != "beş-uzak\n" {
		t.Errorf("yarım çözümün ayrışması %v %+v", err, d2)
	}

	for ad, bozuk := range map[string]string{
		"kapanmamış": "a\n<<<<<<< YEREL (ana)\nx\n=======\ny\n",
		"iç içe":     "<<<<<<< YEREL (ana)\n<<<<<<< YEREL (ana)\n=======\n>>>>>>> UZAK (yan)\n",
		"başsız":     "a\n>>>>>>> UZAK (yan)\n",
	} {
		if _, err := cakismaAyristir([]byte(bozuk)); err == nil {
			t.Errorf("%s işaretler kabul edildi", ad)
		}
	}
	if d, err := cakismaAyristir([]byte("düz\nmetin\n")); err != nil || d.Bolge != 0 {
		t.Errorf("işaretsiz dosya: %v %d", err, d.Bolge)
	}
}

// TestCakismaCozumuYaz: yalnızca bekleyen işlemin çakışan dosyaları
// yazılır; seçimler dosyaya uygulanır, tamamen çözülen dosya kaydedilebilir.
// Dosya bu arada değiştiyse yazılmaz.
func TestCakismaCozumuYaz(t *testing.T) {
	dataDir, p, yan := birlesmeKur(t, map[string]string{"a.txt": "x\ny\n", "b.txt": "b\n"},
		func(dir string) { yazDosya(t, dir, "a.txt", "x-ana\ny\n") },
		func(dir string) { yazDosya(t, dir, "a.txt", "x-yan\ny\n") })
	b, err := birlestirIslemi(dataDir, p.ID, yan, "ayşe", "yan")
	if err != nil || len(b.catismalar) != 1 {
		t.Fatalf("birleştirme %+v %v", b, err)
	}
	if _, err := cakismaOku(dataDir, p.ID, "b.txt"); err == nil {
		t.Error("çakışmayan dosya çözücüde açıldı")
	}
	if _, err := cakismaCozumuYaz(dataDir, p.ID, "../dışarı.txt", 1, nil); err == nil {
		t.Error("geçersiz yol yazıldı")
	}
	d, err := cakismaOku(dataDir, p.ID, "a.txt")
	if err != nil || d.Bolge != 1 {
		t.Fatalf("çakışma okunamadı: %v %+v", err, d)
	}
	if _, err := cakismaCozumuYaz(dataDir, p.ID, "a.txt", 2, []cakismaSecimi{secimYerel}); err == nil || !strings.Contains(err.Error(), "değişti") {
		t.Errorf("bölge sayısı tutmayan çözüm yazıldı: %v", err)
	}
	if kalan, err := cakismaCozumuYaz(dataDir, p.ID, "a.txt", 1, []cakismaSecimi{secimIkisi}); err != nil || kalan != 0 {
		t.Fatalf("çözüm yazılamadı: %d %v", kalan, err)
	}
	dir := p.calismaDizini(dataDir)
	if data, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(data) != "x-ana\nx-yan\ny\n" {
		t.Errorf("çözülen dosya %q", data)
	}
	h, err := kayitOlustur(dataDir, p.ID, "ayşe", "")
	if err != nil {
		t.Fatalf("çözülen birleştirme kaydedilemedi: %v", err)
	}
	if c, _ := commitOku(dataDir, p.ID, h.hash); len(c.Ebeveynler) != 2 {
		t.Errorf("birleştirme kaydı değil: %+v", c)
	}
	if _, err := cakismaOku(dataDir, p.ID, "a.txt"); err == nil {
		t.Error("işlem bittikten sonra çözücü açıldı")
	}
}
