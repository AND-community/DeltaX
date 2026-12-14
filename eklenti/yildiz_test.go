package eklenti

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
)

// TestYildiz_Kaydi: yıldız kullanıcının imzalı kaydıdır; kaldırmak daha
// büyük sıralı bir silme kaydıdır ve eski yıldız onun yerine geçemez.
func TestYildiz_Kaydi(t *testing.T) {
	ben, zeynep := yeniTestKimligi(t), yeniTestKimligi(t)
	kat := katalogAc(t.TempDir(), ben.peerID)
	a := DepoAdresi{Sahip: zeynep.peerID, Depo: "00000000000000aa"}
	if _, _, err := kat.ekle(ornekDepoKaydi(t, zeynep, a.Depo, 1, nil), simdi()); err != nil {
		t.Fatal(err)
	}
	imzala := func(acik bool) imzaliKayit {
		t.Helper()
		var h imzaliKayit
		var err error
		ben.olarak(t, func() { h, err = yildizKaydi(kat, ben.peerID, a, acik) })
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := kat.ekle(h, simdi()); err != nil {
			t.Fatal(err)
		}
		return h
	}
	ilk := imzala(true)
	if o, _ := kat.depoOzeti(a); o.Yildiz != 1 || !o.Yildizladim {
		t.Fatalf("yıldız sayılmadı: %+v", o)
	}
	if k := acikKaydiCoz(t, ilk); k.Tur != katalogYildiz || k.Yazar != ben.peerID || k.adres() != a || k.Silindi {
		t.Fatalf("yıldız kaydı %+v", k)
	}
	imzala(false)
	if o, _ := kat.depoOzeti(a); o.Yildiz != 0 || o.Yildizladim {
		t.Fatalf("yıldız kalkmadı: %+v", o)
	}
	if _, _, err := kat.ekle(ilk, simdi()); !errors.Is(err, errKatalogEski) {
		t.Fatalf("eski yıldız yeniden geçerli oldu: %v", err)
	}
	if o, _ := kat.depoOzeti(a); o.Yildiz != 0 {
		t.Fatal("eski yıldız sayıldı")
	}
}

// yildizModeli, Keşfet kataloğu dolu ve kimliği imzalayabilen örnek modeldir.
func yildizModeli(t *testing.T, w, h int) (model, testKimligi, DepoAdresi) {
	t.Helper()
	m, _, _ := ornekProje(t, w, h)
	ben := yeniTestKimligi(t)
	m.identity.PeerID = ben.peerID
	m.kat = katalogAc(t.TempDir(), ben.peerID)
	return m, ben, ornekKatalogEkle(t, m)
}

// yildizliKesfet, harita deposunu yıldızlamış kullanıcının Keşfet
// listesidir (yalnızca yıldızlananlar süzgeciyle).
func yildizliKesfet(t *testing.T, w, h int, masaustu bool) model {
	t.Helper()
	m, ben, harita := yildizModeli(t, w, h)
	m.arayuzKipi = masaustu
	ben.olarak(t, func() {
		k, err := yildizKaydi(m.kat, ben.peerID, harita, true)
		if err == nil {
			_, _, err = m.kat.ekle(k, simdi())
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	return bas(t, m, "esc", "esc", "esc", "down", "down", "down", "enter", "f")
}

// TestYildiz_Terminal: Keşfet'te y yıldızlar ve kaldırır; f yalnızca
// yıldızlananları gösterir; fork'ta kaynak satırı ve u ile kaynağa geçiş,
// kaynakta fork'lar satırı görünür.
func TestYildiz_Terminal(t *testing.T) {
	m, ben, harita := yildizModeli(t, 120, 40)
	kesfet := bas(t, m, "esc", "esc", "esc", "down", "down", "down", "enter")
	if l := kesfet.kesfetListesi(); len(l) != 2 || l[1].K.adres() != harita {
		t.Fatalf("liste %+v", l)
	}
	if metin := ekranMetni(t, kesfet); !strings.Contains(metin, "fork ·") {
		t.Errorf("fork listede işaretlenmeli:\n%s", metin)
	}
	if bos := bas(t, kesfet, "f"); len(bos.kesfetListesi()) != 0 || !strings.Contains(ekranMetni(t, bos), "y'ye bas") {
		t.Fatalf("yıldızsız süzgeç: %d", len(bos.kesfetListesi()))
	}

	var s model
	ben.olarak(t, func() { s = bas(t, kesfet, "down", "y") })
	if o, _ := s.kat.depoOzeti(harita); s.isErr || !strings.Contains(s.notice, "yıldızlandı") || !o.Yildizladim || o.Yildiz != 2 {
		t.Fatalf("yıldızlanmadı: %q %+v", s.notice, o)
	}
	f := bas(t, s, "f")
	if l := f.kesfetListesi(); len(l) != 1 || l[0].K.adres() != harita || !strings.Contains(ekranMetni(t, f), "yalnızca yıldızladıkların") {
		t.Fatalf("süzgeç %+v", l)
	}
	d := bas(t, f, "enter")
	metin := ekranMetni(t, d)
	for _, beklenen := range []string{"yıldızladın", "yıldızı kaldır", "Fork'lar", "Not Defteri"} {
		if !strings.Contains(metin, beklenen) {
			t.Errorf("ayrıntı %q içermeli:\n%s", beklenen, metin)
		}
	}
	ben.olarak(t, func() { d = bas(t, d, "y") })
	if o, _ := d.kat.depoOzeti(harita); !strings.Contains(d.notice, "kaldırıldı") || o.Yildizladim || o.Yildiz != 1 {
		t.Fatalf("yıldız kalkmadı: %q %+v", d.notice, o)
	}
	if l := bas(t, d, "esc"); len(l.kesfetListesi()) != 0 {
		t.Fatal("yıldızı kalkan depo süzgeçte kaldı")
	}

	// Fork'tan kaynağa.
	fork := bas(t, kesfet, "enter")
	if fm := ekranMetni(t, fork); !strings.Contains(fm, "kaynağa git") || !strings.Contains(fm, "Harita Aracı · zeynep") {
		t.Errorf("fork ayrıntısı kaynağı göstermeli:\n%s", fm)
	}
	if u := bas(t, fork, "u"); u.ekran != ekKesfetDepo || u.kesfet.secili != harita {
		t.Fatalf("kaynağa geçilmedi: %v %+v", u.ekran, u.kesfet.secili)
	}
	veli := yeniTestKimligi(t)
	yetim := DepoAdresi{Sahip: veli.peerID, Depo: "00000000000000cc"}
	if _, _, err := m.kat.ekle(ornekDepoKaydi(t, veli, yetim.Depo, 1, func(k *KatalogKaydi) {
		k.Ad, k.Kaynak = "Yetim", &DepoAdresi{Sahip: veli.peerID, Depo: "00000000000000dd"}
	}), simdi()); err != nil {
		t.Fatal(err)
	}
	y := kesfet
	y.kesfet.secili, y.ekran = yetim, ekKesfetDepo
	if u := bas(t, y, "u"); u.kesfet.secili != yetim || !u.isErr || !strings.Contains(u.notice, "katalogda yok") {
		t.Fatalf("kaynağı olmayan fork: %+v %q", u.kesfet.secili, u.notice)
	}
}

// TestYildiz_Arayuz: masaüstünde ayrıntı kartındaki Yıldızla düğmesi
// yıldızlar ve adı değişir; süzgeç seçimi listeyi daraltır; fork'ta Kaynağı
// aç kaynağın ayrıntısına geçer.
func TestYildiz_Arayuz(t *testing.T) {
	m, ben, harita := yildizModeli(t, 120, 40)
	m.arayuzKipi = true
	ana := bas(t, m, "esc", "esc", "esc")
	mm, _ := ana.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "kesfet"})
	mm, _ = mm.(model).olayIsle(arayuz.Olay{Olay: arayuz.OlaySec, ID: "kesfetDepolari", Deger: adresAnahtari(harita)})
	d := mm.(model)
	e := d.Arayuz()
	arayuztest.Denetle(t, e)
	if y, ok := arayuztest.Bul(e, "yildizla"); !ok || y.Metin != "Yıldızla" {
		t.Fatalf("Yıldızla düğmesi: %v %q", ok, y.Metin)
	}
	if _, ok := arayuztest.Bul(e, "kaynagaGit"); ok {
		t.Error("fork olmayan depoda Kaynağı aç var")
	}
	mm, cmd := d.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "yildizla"})
	ben.olarak(t, func() { d = isle(t, mm.(model), cmd) })
	e = d.Arayuz()
	arayuztest.Denetle(t, e)
	if y, _ := arayuztest.Bul(e, "yildizla"); y.Metin != "Yıldızı kaldır" || !ekrandaVar(e, "yıldızladın") {
		t.Fatalf("yıldızlanmadı: %q %q", y.Metin, d.notice)
	}
	mm, _ = d.olayIsle(arayuz.Olay{Olay: "degisti", ID: "kesfetSuzgec", Deger: suzgecYildizli})
	s := mm.(model)
	if l := listeOgeleri(t, s.Arayuz(), "kesfetDepolari"); !s.kesfet.yildizli || len(l) != 1 || l[0].ID != adresAnahtari(harita) {
		t.Fatalf("süzgeç %+v", l)
	}
	mm, _ = s.olayIsle(arayuz.Olay{Olay: "degisti", ID: "kesfetSuzgec", Deger: suzgecTumu})
	tum := mm.(model)
	l := listeOgeleri(t, tum.Arayuz(), "kesfetDepolari")
	if len(l) != 2 || l[0].ID == adresAnahtari(harita) || !slices.Contains(rozetMetinleri(l[0]), "fork") || slices.Contains(rozetMetinleri(l[1]), "fork") {
		t.Fatalf("fork rozeti: %+v", l)
	}
	mm, _ = tum.olayIsle(arayuz.Olay{Olay: arayuz.OlaySec, ID: "kesfetDepolari", Deger: l[0].ID})
	fork := mm.(model)
	if _, ok := arayuztest.Bul(fork.Arayuz(), "kaynagaGit"); !ok {
		t.Fatal("fork'ta Kaynağı aç yok")
	}
	mm, _ = fork.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "kaynagaGit"})
	if k := mm.(model); k.ekran != ekKesfetDepo || k.kesfet.secili != harita {
		t.Fatalf("kaynağa geçilmedi: %v %+v", k.ekran, k.kesfet.secili)
	}
}

func rozetMetinleri(o arayuz.ListeOgesi) []string {
	var out []string
	for _, r := range o.Rozetler {
		out = append(out, r.Metin)
	}
	return out
}

// TestCLI_KatalogYildizli: deltax katalog --yildizli yalnızca kimliğin
// yıldızladıklarını listeler; fork'ların kaynağı yazılır.
func TestCLI_KatalogYildizli(t *testing.T) {
	dataDir := t.TempDir()
	ben := yeniTestKimligi(t)
	if err := kimligiKaydet(dataDir, Uye{Ad: "ben", PeerID: ben.peerID}); err != nil {
		t.Fatal(err)
	}
	m := model{dataDir: dataDir, kat: katalogAc(dataDir, ben.peerID)}
	harita := ornekKatalogEkle(t, m)
	if err := m.kat.kaydet(); err != nil {
		t.Fatal(err)
	}
	icerir(t, cliTamam(t, dataDir, t.TempDir(), "katalog", "--yildizli"), "Henüz bir depo yıldızlamadın")
	icerir(t, cliTamam(t, dataDir, t.TempDir(), "katalog"), "fork: Harita Aracı")
	var h imzaliKayit
	var err error
	ben.olarak(t, func() { h, err = yildizKaydi(m.kat, ben.peerID, harita, true) })
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.kat.ekle(h, simdi()); err != nil {
		t.Fatal(err)
	}
	if err := m.kat.kaydet(); err != nil {
		t.Fatal(err)
	}
	c := cliTamam(t, dataDir, t.TempDir(), "explore", "--starred")
	icerir(t, c, "Harita Aracı", "★ 2")
	if strings.Contains(c, "Not Defteri") {
		t.Errorf("yıldızlanmayan depo listelendi:\n%s", c)
	}
}
