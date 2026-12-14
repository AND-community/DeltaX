package eklenti

import (
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/arayuz/arayuztest"
)

func TestEtkinlikHesapla(t *testing.T) {
	dataDir, p, kurucu, uye, _ := olayGrubu(t)
	g, _ := grupOku(dataDir, p.GrupID)
	dir := p.calismaDizini(dataDir)
	kurucu.olarak(t, func() {
		yazDosya(t, dir, "a.txt", "a\n")
		mustKayit(t, dataDir, p.ID, "bir")
		yazDosya(t, dir, "b.txt", "b\n")
		mustKayit(t, dataDir, p.ID, "iki")
	})
	yazDosya(t, dir, "c.txt", "c\n")
	mustKayit(t, dataDir, p.ID, "üç") // imzasız: yazar adına sayılır
	if err := dalOlusturIslemi(dataDir, p.ID, "yan", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "d.txt", "d\n")
	mustKayit(t, dataDir, p.ID, "dört")
	uye.olarak(t, func() {
		mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "Hata", Yazar: "ayşe"})
	})
	kurucu.olarak(t, func() {
		if _, err := surumYayinla(dataDir, p.ID, g, "v1.0", "ana", "", "", Uye{Ad: "kurucu", PeerID: kurucu.peerID}); err != nil {
			t.Fatal(err)
		}
	})
	q, _ := projeOku(dataDir, p.ID)
	e := etkinlikHesapla(dataDir, q, g, time.Now())
	if e.ToplamKayit != 4 || e.Dal != 2 || e.Etiket != 1 || e.Surum != 1 || e.AcikSorun != 1 || e.AcikIstek != 0 || e.Sinirli {
		t.Fatalf("özet %+v", e)
	}
	if len(e.Katkilar) != 2 || e.Katkilar[0].Ad != "ayşe" || e.Katkilar[0].Peer != "" || e.Katkilar[0].Kayit != 2 || e.Katkilar[0].Dosya != 2 ||
		e.Katkilar[1].Ad != "kurucu" || e.Katkilar[1].Peer != kurucu.peerID || e.Katkilar[1].Kayit != 2 {
		t.Fatalf("katkılar %+v", e.Katkilar)
	}
	if len(e.Haftalar) != etkinlikHaftaSayisi || e.Haftalar[len(e.Haftalar)-1].Kayit != 4 {
		t.Errorf("haftalar %+v", e.Haftalar)
	}
	var akis []string
	for _, a := range e.Akis {
		akis = append(akis, a.Metin)
	}
	metin := strings.Join(akis, "\n")
	for _, parca := range []string{"bir sorun açtı: Hata", "v1.0 sürümünü yayınladı", "kayıt ekledi: dört"} {
		if !strings.Contains(metin, parca) {
			t.Errorf("akışta %q yok:\n%s", parca, metin)
		}
	}
	carsamba := time.Date(2026, 12, 2, 15, 0, 0, 0, time.Local)
	if h := haftaBasi(carsamba); h.Weekday() != time.Monday || h.Day() != 30 {
		t.Errorf("hafta başı %v", h)
	}
	if cubuk(5, 10, 20) != strings.Repeat("█", 10) || cubuk(0, 10, 20) != "" || cubuk(1, 100, 20) != "█" {
		t.Error("çubuk")
	}
}

func TestCLI_Etkinlik(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "a.txt", "a\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "ilk")
	icerir(t, cliTamam(t, dataDir, klasor, "activity"), "Kayıt: 1", "Katkıda bulunanlar", "ayşe", "Son 12 hafta", "Son etkinlik", "ayşe kayıt ekledi: ilk")
}

func TestEtkinlikEkrani(t *testing.T) {
	m, _, _ := ornekProje(t, 100, 30)
	m = bas(t, m, "a")
	ekran := ekranMetni(t, m)
	if m.ekran != ekEtkinlik || m.etkinlik.veri == nil || !strings.Contains(ekran, "Katkıda bulunanlar") || !strings.Contains(ekran, "test") {
		t.Fatalf("etkinlik: %v\n%s", m.ekran, ekran)
	}
	if m = bas(t, m, "esc"); m.ekran != ekProjePaneli {
		t.Errorf("esc: %v", m.ekran)
	}
}

func TestArayuz_Etkinlik(t *testing.T) {
	s := arayuzSurucusu(t)
	dir := projeKur(t, s)
	dosyaYaz(t, dir, "a.txt", "a\n")
	arayuzdenKaydet(t, s, "ilk")
	s.Yurut(s.SekmeSec("projeSekmeleri", "etkinlik"), 4)
	tablo, ok := arayuztest.Bul(s.Ekran(), "katkilar")
	if !ok || len(tablo.Satirlar) != 1 {
		t.Fatalf("katkılar tablosu: %v %v", ok, arayuztest.Metinler(s.Ekran()))
	}
	if !ekrandaVar(s.Ekran(), "kurucu kayıt ekledi: ilk") {
		t.Errorf("akış: %v", arayuztest.Metinler(s.Ekran()))
	}
	s.Yurut(s.Tikla("etkinlikYenile"), 2)
	arayuztest.Denetle(t, s.Ekran())
}
