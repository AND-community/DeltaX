package eklenti

import (
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/pluginapi"
)

func TestIstekSatirYorumu(t *testing.T) {
	dataDir, p, kurucu, uye, _ := istekKur(t)
	g, _ := grupOku(dataDir, p.GrupID)
	yazDosya(t, p.calismaDizini(dataDir), "b.txt", "yeni\nikinci satır\n")
	mustKayit(t, dataDir, p.ID, "b ikinci satır")
	var id string
	uye.olarak(t, func() {
		var err error
		if id, err = istekAc(dataDir, p.ID, g, "Özellik", "", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	konu := func() Konu { k, _ := konuBul(konulariOku(dataDir, p.ID, g), id); return k }
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	kurucu.olarak(t, func() {
		if _, err := istekSatirYorumu(dataDir, p.ID, g, konu(), "b.txt", 2, "burada yazım hatası", ben); err != nil {
			t.Fatal(err)
		}
		for _, d := range []struct {
			yol   string
			satir int
		}{{"a.txt", 1}, {"b.txt", 3}, {"b.txt", 0}, {"yok.txt", 1}} {
			if _, err := istekSatirYorumu(dataDir, p.ID, g, konu(), d.yol, d.satir, "x", ben); err == nil {
				t.Errorf("%s:%d kabul edilmemeli", d.yol, d.satir)
			}
		}
	})
	k := konu()
	yorumlar := dosyaYorumlari(k, "b.txt")
	if len(yorumlar) != 1 || yorumlar[0].Satir != 2 || yorumlar[0].Alinti != "ikinci satır" || yorumlar[0].Kayit != k.Uc {
		t.Fatalf("yorumlar %+v", yorumlar)
	}
	if a := girdiAciklamasi(yorumlar[0]); a != "kurucu, b.txt:2 satırına yorum yaptı" {
		t.Errorf("açıklama %q", a)
	}
	// Olay paketle gider ve alan tarafta da alıntılanır (kayıtları gelince).
	if _, err := olayEkle(dataDir, p.ID, Olay{Tur: olayYorum, Hedef: id, Metin: "x", Yol: "../dışarı", Satir: 1, Yazar: "biri"}); err == nil {
		t.Error("güvensiz yol kabul edilmemeli")
	}
}

func TestCLI_IstekSatirYorumu(t *testing.T) {
	dataDir, klasor, p := cliSorunKur(t)
	yazDosya(t, klasor, "a.txt", "bir\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "ilk")
	cliTamam(t, dataDir, klasor, "gec", "-c", "ozellik")
	yazDosya(t, klasor, "b.txt", "x := 1\ny := 2\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "b")
	cliTamam(t, dataDir, klasor, "pr", "new", "B")
	g, _ := grupOku(dataDir, p.GrupID)
	no := konuNo(konulariOku(dataDir, p.ID, g)[0].ID)
	icerir(t, cliTamam(t, dataDir, klasor, "istek", "yorum", no, "--dosya", "b.txt", "--satir", "2", "-m", "y gereksiz"), "b.txt:2")
	icerir(t, cliTamam(t, dataDir, klasor, "istek", "goster", no), "b.txt:2 satırına yorum yaptı", "› y := 2", "y gereksiz")
	icerir(t, cliTamam(t, dataDir, klasor, "istek", "fark", no), "+y := 2", "# satır 2 ayşe: y gereksiz")
	if _, h, kod := cli(t, dataDir, klasor, "istek", "yorum", no, "--dosya", "b.txt", "--satir", "9", "-m", "x"); kod != 1 || !strings.Contains(h, "satır 1 ile 2") {
		t.Errorf("sınır dışı satır: %d %q", kod, h)
	}
}

func TestArayuz_SatirYorumu(t *testing.T) {
	peerID := testImzalayicisi(t)
	s := arayuztest.Yeni(newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "kurucu", PeerID: peerID}, t.TempDir()))
	s.Gonder(arayuz.Merhaba{Surum: 1, Dil: "tr"})
	dir := projeKur(t, s)
	dosyaYaz(t, dir, "a.txt", "bir\n")
	arayuzdenKaydet(t, s, "ilk")
	m := modeli(s)
	if err := dalOlusturIslemi(m.dataDir, m.aktifProje.ID, "ozellik", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(m.dataDir, m.aktifProje.ID, "ozellik"); err != nil {
		t.Fatal(err)
	}
	dosyaYaz(t, dir, "b.txt", "x\ny\n")
	arayuzdenKaydet(t, s, "b")
	s.Yurut(s.SekmeSec("projeSekmeleri", "istekler"), 4)
	s.Yurut(s.Tikla("yeniIstek"), 2)
	s.Yurut(s.FormGonder("istekFormu", map[string]string{"baslik": "B", "kaynak": "ozellik", "hedef": "ana"}), 4)
	s.Yurut(s.Sec("istekDosyalari", "b.txt"), 2)
	s.Yurut(s.FormGonder("satirYorumFormu", map[string]string{"satir": "x", "metin": "a"}), 2)
	if !modeli(s).isErr {
		t.Error("geçersiz satır numarası hata vermeli")
	}
	s.Yurut(s.FormGonder("satirYorumFormu", map[string]string{"satir": "2", "metin": "y yerine z"}), 4)
	if m := modeli(s); m.isErr || !ekrandaVar(s.Ekran(), "y yerine z") || !ekrandaVar(s.Ekran(), "satır 2") {
		t.Fatalf("satır yorumu: %q %v", m.notice, arayuztest.Metinler(s.Ekran()))
	}
	arayuztest.Denetle(t, s.Ekran())
}

func TestSatirYorumuEkrani(t *testing.T) {
	m, _, _ := ornekProje(t, 100, 30)
	ornekIstekEkle(t, m)
	peerID := testImzalayicisi(t)
	m.identity.PeerID = peerID
	g := *m.aktifGrup
	g.uyeEkleGuncelle(Uye{Ad: "ben", PeerID: peerID})
	if err := grupKaydet(m.dataDir, g); err != nil {
		t.Fatal(err)
	}
	m.aktifGrup = &g
	m = bas(t, m, "i", "enter", "l")
	if m.ekran != ekIstekSatirYorum || m.sorun.satirDosyaIn.Value() != "stil.css" || m.sorun.satirNoIn.Value() != "1" {
		t.Fatalf("form: %v %q %q", m.ekran, m.sorun.satirDosyaIn.Value(), m.sorun.satirNoIn.Value())
	}
	m = bas(t, m, "renk koyu", "enter")
	if m.ekran != ekIstek || !strings.Contains(m.notice, "stil.css:1") {
		t.Fatalf("yorum: %v %q", m.ekran, m.notice)
	}
	if ekran := ekranMetni(t, m); !strings.Contains(ekran, "stil.css:1") || !strings.Contains(ekran, "› body{color:red}") {
		t.Errorf("zaman çizelgesi:\n%s", ekran)
	}
}
