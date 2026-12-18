package eklenti

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
)

// cakismaliArayuz, arayüz kipinde a.txt'si iki bölgede çakışan bekleyen bir
// birleştirme kurar (ana ← yan).
func cakismaliArayuz(t *testing.T) (s *arayuztest.Surucu, dir string) {
	t.Helper()
	s = arayuzSurucusu(t)
	dir = projeKur(t, s)
	m := modeli(s)
	dataDir, id := m.dataDir, m.aktifProje.ID
	adim := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dosyaYaz(t, dir, "a.txt", "bir\niki\nüç\ndört\nbeş\n")
	_, err := kayitOlustur(dataDir, id, "kurucu", "temel")
	adim(err)
	adim(dalOlusturIslemi(dataDir, id, "yan", ""))
	_, err = dalaGecIslemi(dataDir, id, "yan")
	adim(err)
	dosyaYaz(t, dir, "a.txt", "BİR-yan\niki\nüç\ndört\nBEŞ-yan\n")
	yan, err := kayitOlustur(dataDir, id, "kurucu", "yan")
	adim(err)
	_, err = dalaGecIslemi(dataDir, id, "ana")
	adim(err)
	dosyaYaz(t, dir, "a.txt", "bir-ana\niki\nüç\ndört\nbeş-ana\n")
	_, err = kayitOlustur(dataDir, id, "kurucu", "ana")
	adim(err)
	if b, err := birlestirIslemi(dataDir, id, yan.hash, "kurucu", "yan"); err != nil || len(b.catismalar) != 1 {
		t.Fatalf("%+v %v", b, err)
	}
	s.Yurut(s.SekmeSec("projeSekmeleri", "degisiklikler"), 6)
	return s, dir
}

// TestArayuz_CakismaCozucu: masaüstünde çakışan dosyanın Çöz düğmesi
// çözücüyü açar; her bölge için bir taraf seçilir, çözüm kaydedilir ve
// birleştirme kaydedilebilir. Seçilmeyen bölge işaretleriyle kalır.
func TestArayuz_CakismaCozucu(t *testing.T) {
	s, dir := cakismaliArayuz(t)
	d := listeOgeleri(t, s.Ekran(), "degisiklikler")
	if len(d) != 1 || !slicesIcerir(d[0].Dugmeler, "cakismaCoz") {
		t.Fatalf("Çöz düğmesi yok: %+v", d)
	}
	s.Yurut(s.TiklaSatir("cakismaCoz", "a.txt"), 2)
	e := s.Ekran()
	if modeli(s).ekran != ekCakisma || !ekrandaVar(e, "YEREL (ana)") || !ekrandaVar(e, "UZAK (yan)") || !ekrandaVar(e, "Çakışma 1/2") {
		t.Fatalf("çözücü açılmadı: %v %v", modeli(s).ekran, arayuztest.Metinler(e))
	}
	if b, _ := arayuztest.Bul(e, "cakismaKaydet"); !b.DevreDisi {
		t.Error("seçim yokken Çözümü kaydet açık")
	}
	arayuztest.Denetle(t, e)

	// Yalnızca ilk bölge: ikisi; ikinci bölge seçilmeden kaydedilir.
	s.Yurut(s.Tikla("cakismaIkisi"), 2)
	if c := modeli(s).cakisma; c.secimler[0] != secimIkisi || c.idx != 1 {
		t.Fatalf("seçim %+v", c)
	}
	s.Yurut(s.Tikla("cakismaKaydet"), 6)
	data, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
	if !strings.HasPrefix(string(data), "bir-ana\nBİR-yan\niki\n") || !cakismaIsaretiVarMi(data) {
		t.Fatalf("yarım çözüm %q", data)
	}
	if m := modeli(s); m.ekran != ekDurum || !strings.Contains(m.notice, "1 çakışma kaldı") {
		t.Fatalf("yarım çözümden sonra: %v %q", m.ekran, m.notice)
	}

	// Yeniden açılınca kalan tek bölge görünür; uzak seçilip kaydedilir.
	s.Yurut(s.TiklaSatir("cakismaCoz", "a.txt"), 2)
	if c := modeli(s).cakisma; c.dosya.Bolge != 1 {
		t.Fatalf("kalan bölge %d", c.dosya.Bolge)
	}
	s.Yurut(s.Tikla("cakismaUzak"), 2)
	s.Yurut(s.Tikla("cakismaKaydet"), 6)
	if data, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(data) != "bir-ana\nBİR-yan\niki\nüç\ndört\nBEŞ-yan\n" {
		t.Fatalf("çözüm %q", data)
	}
	d = listeOgeleri(t, s.Ekran(), "degisiklikler")
	if len(d) != 1 || slicesIcerir(d[0].Dugmeler, "cakismaCoz") {
		t.Errorf("çözülen dosyada Çöz düğmesi kaldı: %+v", d)
	}
	arayuzdenKaydet(t, s, "Birleştirme: yan")
	m := modeli(s)
	if _, bekliyor := bekleyenIslemOku(m.dataDir, m.aktifProje.ID); bekliyor {
		t.Errorf("birleştirme kaydedilmedi: %q", m.notice)
	}
}

// TestCakisma_SayfaVeKomutlari: zengin sayfa çözücünün verisini ister ve
// çözümü bir kerede gönderir; bölge sayısı tutmayan çözüm yazılmaz.
func TestCakisma_SayfaVeKomutlari(t *testing.T) {
	s, dir := cakismaliArayuz(t)
	m := modeli(s)
	c, err := webCakisma(webBaglam{dataDir: m.dataDir, p: *m.aktifProje}, "a.txt")
	if err != nil || c.Bolge != 2 || len(c.Parcalar) != 3 || !c.Parcalar[0].Cakisma || c.Parcalar[0].YerelAd != "YEREL (ana)" ||
		strings.Join(c.Parcalar[2].Uzak, "|") != "BEŞ-yan" || strings.Join(c.Parcalar[1].Metin, "|") != "iki|üç|dört" {
		t.Fatalf("sayfa verisi %+v %v", c, err)
	}
	if _, err := webCakisma(webBaglam{dataDir: m.dataDir, p: *m.aktifProje}, "yok.txt"); err == nil {
		t.Error("çakışmayan dosya sayfaya verildi")
	}
	once, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
	s.Yurut(s.FormGonder("cakismaFormu", map[string]string{"yol": "a.txt", "bolge": "3", "secimler": "uzak,uzak"}), 6)
	if data, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(data) != string(once) || !modeli(s).isErr {
		t.Fatalf("bölge sayısı tutmayan çözüm yazıldı: %q %q", data, modeli(s).notice)
	}
	s.Yurut(s.FormGonder("cakismaFormu", map[string]string{"yol": "a.txt", "bolge": "2", "secimler": "yerel,uzak"}), 6)
	if data, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(data) != "bir-ana\niki\nüç\ndört\nBEŞ-yan\n" {
		t.Fatalf("sayfanın çözümü %q (%s)", data, modeli(s).notice)
	}
}

// TestCakismaEkrani: terminalde Değişiklikler'de z çözücüyü açar; y/u/i
// seçer, ← → bölgeler arasında gezer, enter kaydeder.
func TestCakismaEkrani(t *testing.T) {
	s, dir := cakismaliArayuz(t)
	m := modeli(s)
	m.arayuzKipi = false
	m = bas(t, m, "z")
	if m.ekran != ekCakisma {
		t.Fatalf("çözücü açılmadı: %v %q", m.ekran, m.notice)
	}
	ekran, _ := m.viewCakisma(80)
	for _, parca := range []string{"çakışma 1/2", "YEREL (ana)", "UZAK (yan)", "bir-ana", "BİR-yan"} {
		if !strings.Contains(ekran, parca) {
			t.Errorf("çözücüde %q yok:\n%s", parca, ekran)
		}
	}
	// İlk bölge dosyanın başında: önünde bağlam yok, iki taraf da dolu.
	if strings.Contains(ekran, "(boş)") {
		t.Errorf("boş bağlam \"(boş)\" diye çizildi:\n%s", ekran)
	}
	m = bas(t, m, "u")
	if m.cakisma.idx != 1 || m.cakisma.secimler[0] != secimUzak {
		t.Fatalf("u: %+v", m.cakisma)
	}
	m = bas(t, m, "left", "x", "right", "y", "left", "i")
	if got := m.cakisma.secimler; got[0] != secimIkisi || got[1] != secimYerel {
		t.Fatalf("seçimler %v", got)
	}
	m = bas(t, m, "enter")
	if data, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(data) != "bir-ana\nBİR-yan\niki\nüç\ndört\nbeş-ana\n" || m.ekran != ekDurum {
		t.Fatalf("çözüm %q, ekran %v, %q", data, m.ekran, m.notice)
	}
}

// slicesIcerir, düğmeler arasında id'li bir düğme olup olmadığıdır.
func slicesIcerir(dugmeler []arayuz.Oge, id string) bool {
	for _, d := range dugmeler {
		if d.ID == id {
			return true
		}
	}
	return false
}

// ornekCakisma, ayrı bir ornekProje kurar, index.html'i çakışan bekleyen bir
// birleştirme hazırlar ve Değişiklikler ekranını açar. Ekran testlerindeki
// ortak proje başka durumlarla (dal koruması gibi) değiştiği için çakışma
// kendi projesinde kurulur.
func ornekCakisma(t *testing.T, w, h int, arayuz bool) model {
	t.Helper()
	m, _, _ := ornekProje(t, w, h)
	m.arayuzKipi = arayuz
	calisma := m.calismaDir()
	yazDosya(t, calisma, "stil.css", "body{}\n")
	if err := os.Remove(filepath.Join(calisma, "yeni.js")); err != nil {
		t.Fatal(err)
	}
	p, err := projeOku(m.dataDir, m.aktifProje.ID)
	if err != nil {
		t.Fatal(err)
	}
	yazDosya(t, calisma, "index.html", "<h1>Merhaba dünya</h1>\n<p>yan</p>\n")
	yan := kaydet(t, m.dataDir, p.ID, calisma, p.Dallar["ana"], "İlk sürüm")
	yazDosya(t, calisma, "index.html", "<h1>Merhaba dünya</h1>\n<p>ana</p>\n")
	p.Dallar["ana"] = kaydet(t, m.dataDir, p.ID, calisma, p.Dallar["ana"], "Başlık güncellendi")
	if err := projeKaydet(m.dataDir, p); err != nil {
		t.Fatal(err)
	}
	if b, err := birlestirIslemi(m.dataDir, p.ID, yan, "kurucu", "deneme"); err != nil || len(b.catismalar) != 1 {
		t.Fatalf("%+v %v", b, err)
	}
	m = m.projeyiTazele()
	return bas(t, m, "d")
}

func TestWebCakisma_BosTarafBosDiziOlarakSerilenir(t *testing.T) {
	s := arayuzSurucusu(t)
	dir := projeKur(t, s)
	m := modeli(s)
	dataDir, id := m.dataDir, m.aktifProje.ID
	dosyaYaz(t, dir, "a.txt", "bir\niki\nüç\n")
	temel, err := kayitOlustur(dataDir, id, "kurucu", "temel")
	if err != nil {
		t.Fatal(err)
	}
	if err := dalOlusturIslemi(dataDir, id, "yan", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, id, "yan"); err != nil {
		t.Fatal(err)
	}
	// yan dalda 2. satır tamamen siliniyor (boş taraf oluşur).
	dosyaYaz(t, dir, "a.txt", "bir\nüç\n")
	yan, err := kayitOlustur(dataDir, id, "kurucu", "sil")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, id, "ana"); err != nil {
		t.Fatal(err)
	}
	dosyaYaz(t, dir, "a.txt", "bir\nyeni iki\nüç\n")
	ana, err := kayitOlustur(dataDir, id, "kurucu", "degistir")
	if err != nil {
		t.Fatal(err)
	}
	_ = temel
	_, _ = projeyiDegistir(dataDir, id, func(p *Proje) error {
		p.Dallar["ana"] = ana.hash
		return nil
	})
	if b, err := birlestirIslemi(dataDir, id, yan.hash, "kurucu", "yan"); err != nil || len(b.catismalar) != 1 {
		t.Fatalf("çakışma kurulamadı: %+v err=%v", b, err)
	}
	m = modeli(s).projeyiTazele()
	c, err := webCakisma(webBaglam{dataDir: m.dataDir, p: *m.aktifProje}, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	ham, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	metin := string(ham)
	if !strings.Contains(metin, `"uzak":[]`) || !strings.Contains(metin, `"metin":[]`) {
		t.Fatalf("boş dilimler JSON'da [] olarak korunmalıydı: %s", metin)
	}
}
