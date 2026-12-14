package eklenti

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz/arayuztest"
)

// TestGecmisAraclari: terminalde başka dalın günlüğü, oradaki bir kaydı
// etkin dala uygulama, dal grafiği ve satır geçmişi.
func TestGecmisAraclari(t *testing.T) {
	m, k1, k2 := ornekProje(t, 110, 30)
	// deneme dalında, ana'da olmayan bir kayıt.
	p, _ := projeOku(m.dataDir, m.aktifProje.ID)
	calisma := p.calismaDizini(m.dataDir)
	yazDosya(t, calisma, "stil.css", "body{}\n")
	yazDosya(t, calisma, "yeni.js", "console.log(2)\n")
	yazDosya(t, calisma, "index.html", "<h1>Merhaba</h1>\n")
	denemeKaydi := kaydet(t, m.dataDir, p.ID, calisma, k1, "Denemede js")
	p.Dallar["deneme"] = denemeKaydi
	if err := projeKaydet(m.dataDir, p); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, calisma, "index.html", "<h1>Merhaba dünya</h1>\n")
	yazDosya(t, calisma, "stil.css", "body{}\n")
	if err := os.Remove(filepath.Join(calisma, "yeni.js")); err != nil {
		t.Fatal(err)
	}

	m = bas(t, m, "l")
	if m.gunlukDali() != "ana" || len(m.gunluk) != 2 {
		t.Fatalf("ana günlüğü: %s %d", m.gunlukDali(), len(m.gunluk))
	}
	m = bas(t, m, "d")
	if m.gunlukDali() != "deneme" || len(m.gunluk) != 2 || m.gunluk[0].Hash != denemeKaydi || !strings.Contains(ekranMetni(t, m), "etkin dal: ana") {
		t.Fatalf("deneme günlüğü: %s %d\n%s", m.gunlukDali(), len(m.gunluk), ekranMetni(t, m))
	}
	m = bas(t, m, "enter")
	if m.ekran != ekKayit || m.kayit.etkinDalda {
		t.Fatalf("kayıt: %v %v", m.ekran, m.kayit.etkinDalda)
	}
	m = bas(t, m, "u")
	if m.ekran != ekOnay || !strings.Contains(ekranMetni(t, m), "etkin dala uygula") {
		t.Fatalf("onay: %v\n%s", m.ekran, ekranMetni(t, m))
	}
	m = bas(t, m, "y")
	q, _ := projeOku(m.dataDir, p.ID)
	if q.Dallar["ana"] == k2 || m.isErr {
		t.Fatalf("uygulama: %q", m.notice)
	}
	if c, _ := commitOku(m.dataDir, p.ID, q.Dallar["ana"]); len(c.Ebeveynler) != 1 || c.Ebeveynler[0] != k2 {
		t.Errorf("uygulama kaydı ana'nın üstünde olmalı: %+v", c)
	}
	// Etkin daldaki bir kayıt yeniden uygulanmaz.
	if m.ekran != ekProjePaneli {
		t.Fatalf("uygulamadan sonra: %v", m.ekran)
	}
	m = bas(t, m, "l", "d", "enter", "u") // deneme → ana; en üstteki uygulanan kayıt
	if !m.isErr || !strings.Contains(m.notice, "zaten etkin dalda") {
		t.Errorf("etkin daldaki kayıt: %q", m.notice)
	}

	m = bas(t, m, "esc", "v")
	if m.ekran != ekGrafik || !strings.Contains(m.grafik, "Denemede js") || !strings.Contains(m.grafik, "*") {
		t.Fatalf("grafik: %v\n%s", m.ekran, m.grafik)
	}

	m = bas(t, m, "esc", "esc", "g", "enter", "b")
	if !m.gezgin.blame || len(m.gezgin.blameSatirlari) != 1 || !strings.Contains(ekranMetni(t, m), "satır geçmişi") {
		t.Fatalf("satır geçmişi: %v %d", m.gezgin.blame, len(m.gezgin.blameSatirlari))
	}
	if m = bas(t, m, "b"); m.gezgin.blame {
		t.Error("b içeriğe dönmeli")
	}
}

func TestArayuz_GecmisAraclari(t *testing.T) {
	s := arayuzSurucusu(t)
	dir := projeKur(t, s)
	dosyaYaz(t, dir, "a.txt", "bir\niki\n")
	arayuzdenKaydet(t, s, "ilk")
	s.Yurut(s.SekmeSec("projeSekmeleri", "gecmis"), 6)
	if d, ok := arayuztest.Bul(s.Ekran(), "gunlukDal"); !ok || d.Deger != "ana" {
		t.Fatalf("dal seçimi: %+v", d)
	}
	s.Yurut(s.Tikla("grafikAc"), 2)
	if modeli(s).ekran != ekGrafik || !ekrandaVar(s.Ekran(), "Dal grafiği") {
		t.Fatalf("grafik: %v", arayuztest.Metinler(s.Ekran()))
	}
	s.Yurut(s.Tikla("grafikKapat"), 2)
	k := listeOgeleri(t, s.Ekran(), "kayitlar")
	s.Yurut(s.Sec("kayitlar", k[0].ID), 6)
	if d, _ := arayuztest.Bul(s.Ekran(), "uygula"); !d.DevreDisi {
		t.Error("etkin daldaki kayıtta Uygula kapalı olmalı")
	}
	s.Yurut(s.SekmeSec("projeSekmeleri", "kod"), 4)
	s.Yurut(s.Sec("gezgin", "a.txt"), 2)
	s.Yurut(s.Tikla("gezginBlame"), 2)
	tablo, ok := arayuztest.Bul(s.Ekran(), "satirGecmisi")
	if !ok || len(tablo.Satirlar) != 2 {
		t.Fatalf("satır geçmişi tablosu: %v %v", ok, arayuztest.Metinler(s.Ekran()))
	}
	arayuztest.Denetle(t, s.Ekran())
}
