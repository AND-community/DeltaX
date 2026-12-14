package eklenti

import (
	"slices"
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/pluginapi"
)

func TestKonuEtiketleriniAyristir(t *testing.T) {
	if e, err := konuEtiketleriniAyristir(" hata, Hata , öneri,,  arayüz   işi "); err != nil || !slices.Equal(e, []string{"hata", "öneri", "arayüz işi"}) {
		t.Errorf("%v %v", e, err)
	}
	if _, err := konuEtiketleriniAyristir(strings.Repeat("x", 31)); err == nil {
		t.Error("uzun etiket")
	}
	if _, err := konuEtiketleriniAyristir("a,b,c,d,e,f,g,h,i,j,k"); err == nil {
		t.Error("on birinci etiket")
	}
}

func TestKonuEtiketVeAtama(t *testing.T) {
	dataDir, p, kurucu, uye, yabanci := olayGrubu(t)
	g, _ := grupOku(dataDir, p.GrupID)
	ayse := Uye{Ad: "ayşe", PeerID: uye.peerID}
	var id string
	uye.olarak(t, func() {
		id = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "x", Yazar: "ayşe"})
	})
	konu := func() Konu { k, _ := konuBul(konulariOku(dataDir, p.ID, g), id); return k }
	uye.olarak(t, func() {
		if _, err := konuyaEtiketKoy(dataDir, p.ID, g, konu(), []string{"hata", "arayüz"}, ayse); err != nil {
			t.Fatal(err)
		}
		atananlar, err := uyeleriCoz(g, "ben, KURUCU", ayse)
		if err != nil || !slices.Equal(atananlar, []string{uye.peerID, kurucu.peerID}) {
			t.Fatalf("üyeler %v %v", atananlar, err)
		}
		if _, err := konuyuAta(dataDir, p.ID, g, konu(), atananlar, ayse); err != nil {
			t.Fatal(err)
		}
		if _, err := konuyaEtiketKoy(dataDir, p.ID, g, konu(), []string{"hata", "arayüz"}, ayse); err == nil {
			t.Error("aynı etiketler yeniden yazılmamalı")
		}
		if _, err := uyeleriCoz(g, "yabancı", ayse); err == nil {
			t.Error("bilinmeyen üye")
		}
	})
	yabanci.olarak(t, func() {
		if _, err := konuyaEtiketKoy(dataDir, p.ID, g, konu(), []string{"sahte"}, Uye{Ad: "y", PeerID: yabanci.peerID}); err == nil {
			t.Error("grup dışı etiketleyememeli")
		}
	})
	k := konu()
	if !slices.Equal(k.Etiketler, []string{"hata", "arayüz"}) || !slices.Equal(k.Atananlar, []string{uye.peerID, kurucu.peerID}) {
		t.Fatalf("konu %v %v", k.Etiketler, k.Atananlar)
	}
	if len(k.Gecmis) != 2 || girdiAciklamasi(k.Gecmis[0]) != "ayşe etiketleri değiştirdi" || k.Gecmis[1].Metin != "ayşe, kurucu" {
		t.Errorf("geçmiş %+v", k.Gecmis)
	}
	if !(konuSuzgeci{etiket: "hata", bana: true}).gecer(k, kurucu.peerID) || (konuSuzgeci{etiket: "öneri"}).gecer(k, "") || (konuSuzgeci{bana: true}).gecer(k, "baska") {
		t.Error("süzgeç")
	}
	kurucu.olarak(t, func() {
		if _, err := konuyaEtiketKoy(dataDir, p.ID, g, konu(), nil, Uye{Ad: "kurucu", PeerID: kurucu.peerID}); err != nil {
			t.Fatal(err)
		}
	})
	if k := konu(); len(k.Etiketler) != 0 {
		t.Errorf("etiketler kalkmalı: %v", k.Etiketler)
	}
}

func TestCLI_EtiketVeAtama(t *testing.T) {
	dataDir, klasor, p := cliSorunKur(t)
	cliTamam(t, dataDir, klasor, "sorun", "ac", "Menü bozuk")
	cliTamam(t, dataDir, klasor, "sorun", "ac", "Başka")
	g, _ := grupOku(dataDir, p.GrupID)
	var no string
	for _, k := range konulariOku(dataDir, p.ID, g) {
		if k.Baslik == "Menü bozuk" {
			no = konuNo(k.ID)
		}
	}
	icerir(t, cliTamam(t, dataDir, klasor, "issue", "label", no, "hata,", "öneri"), "hata, öneri")
	icerir(t, cliTamam(t, dataDir, klasor, "sorun", "ata", no, "ben, mehmet"), "ayşe, mehmet")
	liste := cliTamam(t, dataDir, klasor, "sorun", "--etiket", "hata")
	if !strings.Contains(liste, "Menü bozuk") || strings.Contains(liste, "Başka") || !strings.Contains(liste, "[hata]") || !strings.Contains(liste, "→ ayşe, mehmet") {
		t.Errorf("etiket süzgeci:\n%s", liste)
	}
	if liste := cliTamam(t, dataDir, klasor, "sorun", "--bana"); !strings.Contains(liste, "Menü bozuk") || strings.Contains(liste, "Başka") {
		t.Errorf("bana süzgeci:\n%s", liste)
	}
	icerir(t, cliTamam(t, dataDir, klasor, "sorun", "goster", no), "Etiketler: hata, öneri", "Atananlar: ayşe, mehmet", "etiketleri değiştirdi")
	icerir(t, cliTamam(t, dataDir, klasor, "sorun", "ata", no), "—")
	if _, h, kod := cli(t, dataDir, klasor, "sorun", "ata", no, "kimse"); kod != 1 || !strings.Contains(h, "bilinmeyen üye") {
		t.Errorf("bilinmeyen üye: %d %q", kod, h)
	}
}

func TestEtiketEkrani(t *testing.T) {
	m, _, _ := ornekProje(t, 110, 30)
	peerID := testImzalayicisi(t)
	m.identity.PeerID = peerID
	g := *m.aktifGrup
	g.uyeEkleGuncelle(Uye{Ad: "ben", PeerID: peerID})
	if err := grupKaydet(m.dataDir, g); err != nil {
		t.Fatal(err)
	}
	m.aktifGrup = &g
	m = bas(t, m, "s", "n", "Birinci", "enter", "e", "hata, arayüz", "enter")
	if k, _ := m.acikSorun(); m.ekran != ekSorun || !slices.Equal(k.Etiketler, []string{"hata", "arayüz"}) {
		t.Fatalf("etiketler: %v %+v %q", m.ekran, k.Etiketler, m.notice)
	}
	m = bas(t, m, "a")
	if k, _ := m.acikSorun(); !slices.Equal(k.Atananlar, []string{peerID}) || !strings.Contains(ekranMetni(t, m), "→ ben") {
		t.Fatalf("atama: %v\n%s", k.Atananlar, ekranMetni(t, m))
	}
	m = bas(t, m, "esc", "n", "İkinci", "enter", "esc")
	if n := len(m.sorunlar()); n != 2 {
		t.Fatalf("iki sorun: %d", n)
	}
	m = bas(t, m, "e")
	if s := m.suzgec(olaySorun); s.etiket != "arayüz" || len(m.sorunlar()) != 1 || !strings.Contains(ekranMetni(t, m), "Süzgeç") {
		t.Fatalf("etiket süzgeci %+v", s)
	}
	m = bas(t, m, "e", "e", "b")
	if s := m.suzgec(olaySorun); s.etiket != "" || !s.bana || len(m.sorunlar()) != 1 {
		t.Fatalf("bana süzgeci %+v %d", s, len(m.sorunlar()))
	}
}

func TestArayuz_EtiketVeAtama(t *testing.T) {
	peerID := testImzalayicisi(t)
	s := arayuztest.Yeni(newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "kurucu", PeerID: peerID}, t.TempDir()))
	s.Gonder(arayuz.Merhaba{Surum: 1, Dil: "tr"})
	projeKur(t, s)
	s.Yurut(s.SekmeSec("projeSekmeleri", "sorunlar"), 4)
	s.Yurut(s.Tikla("yeniSorun"), 2)
	s.Yurut(s.FormGonder("sorunFormu", map[string]string{"baslik": "Menü bozuk"}), 4)
	s.Yurut(s.FormGonder("konuBilgiFormu", map[string]string{"etiketler": "hata, ui", "ata:" + peerID: "1"}), 4)
	k, _ := modeli(s).acikSorun()
	if !slices.Equal(k.Etiketler, []string{"hata", "ui"}) || !slices.Equal(k.Atananlar, []string{peerID}) {
		t.Fatalf("konu %v %v %q", k.Etiketler, k.Atananlar, modeli(s).notice)
	}
	oge := listeOgeleri(t, s.Ekran(), "sorunlar")[0]
	if len(oge.Rozetler) != 3 || oge.Rozetler[1].Metin != "hata" || !strings.Contains(oge.Alt, "→ kurucu") {
		t.Fatalf("liste öğesi %+v", oge)
	}
	s.Yurut(s.Sec("konuEtiketFiltresi:sorun", "yok"), 2)
	if len(listeOgeleri(t, s.Ekran(), "sorunlar")) != 0 {
		t.Error("süzgeç uymayanı gizlemeli")
	}
	s.Yurut(s.Sec("konuEtiketFiltresi:sorun", "hata"), 2)
	s.Yurut(s.Sec("atamaFiltresi:sorun", "bana"), 2)
	if len(listeOgeleri(t, s.Ekran(), "sorunlar")) != 1 {
		t.Error("süzgeç uyanı göstermeli")
	}
	arayuztest.Denetle(t, s.Ekran())
}
