package eklenti

import (
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
)

// kesfetOrnekIcerigi, Keşfet testlerindeki kullanıcı içeriğidir (özel ad).
var kesfetOrnekIcerigi = []string{"Harita Aracı", "zeynep", "Not Defteri", "harita", "Kişisel site"}

// ornekKatalogEkle, modelin kataloğuna iki yabancı depo (biri öbürünün
// fork'u) ve bir yıldız koyar; zeynep'in deposunun adresini döner.
func ornekKatalogEkle(t *testing.T, m model) DepoAdresi {
	t.Helper()
	zeynep, ali := yeniTestKimligi(t), yeniTestKimligi(t)
	harita := DepoAdresi{Sahip: zeynep.peerID, Depo: "00000000000000aa"}
	kayitlar := []imzaliKayit{
		ornekDepoKaydi(t, zeynep, harita.Depo, 1, func(k *KatalogKaydi) {
			k.YazarAd, k.Ad, k.Aciklama, k.Konular = "zeynep", "Harita Aracı", "Offline map and route tool", []string{"harita", "go"}
			k.Etiketler = map[string]string{"v1.0": strings.Repeat("b", 64)}
			k.SonKayit = simdi().Add(-48 * time.Hour)
		}),
		ornekDepoKaydi(t, ali, "00000000000000bb", 1, func(k *KatalogKaydi) {
			k.YazarAd, k.Ad, k.Aciklama, k.Konular, k.Dil = "", "Not Defteri", "", nil, "Rust"
			k.Kaynak = &harita
		}),
		ornekIsaretKaydi(t, ali, katalogYildiz, harita, 1, false),
	}
	for _, h := range kayitlar {
		if _, _, err := m.kat.ekle(h, simdi()); err != nil {
			t.Fatal(err)
		}
	}
	return harita
}

// TestKesfet_Terminal: ana menüden Keşfet açılır; arama, sıralama, ayrıntı
// ve yazarı gizleme çalışır.
func TestKesfet_Terminal(t *testing.T) {
	m, _, _ := ornekProje(t, 120, 40)
	harita := ornekKatalogEkle(t, m)
	ana := bas(t, m, "esc", "esc", "esc")
	k := bas(t, ana, "down", "down", "down", "enter")
	if k.ekran != ekKesfet {
		t.Fatalf("Keşfet açılmadı: %v", k.ekran)
	}
	metin := ekranMetni(t, k)
	for _, beklenen := range []string{"Harita Aracı", "Not Defteri", "zeynep", "★ 1", "2 açık depo"} {
		if !strings.Contains(metin, beklenen) {
			t.Errorf("Keşfet %q içermeli:\n%s", beklenen, metin)
		}
	}
	// Ad sırası: Harita Aracı önce.
	if l := bas(t, k, "s", "s").kesfetListesi(); l[0].K.Ad != "Harita Aracı" {
		t.Fatalf("ada göre sıra: %s", l[0].K.Ad)
	}
	for _, sorgu := range []string{"konu:harita", "topic:harita"} {
		if l := bas(t, k, "/", sorgu, "enter").kesfetListesi(); len(l) != 1 || l[0].K.adres() != harita {
			t.Fatalf("%s araması: %+v", sorgu, l)
		}
	}
	// Yalnızca ad beyan etmeyen ali'nin deposu: ayrıntıda kaynak görünür.
	d := bas(t, k, "enter")
	if d.ekran != ekKesfetDepo || d.kesfet.secili.Depo != "00000000000000bb" {
		t.Fatalf("ayrıntı: %v %+v", d.ekran, d.kesfet.secili)
	}
	if dm := ekranMetni(t, d); !strings.Contains(dm, "Harita Aracı · zeynep") || !strings.Contains(dm, "Rust") {
		t.Errorf("ayrıntıda kaynak ya da dil yok:\n%s", dm)
	}
	// Yazarı gizle: onaydan sonra deposu listeden kalkar, gizleme kaldırılabilir.
	g := bas(t, k, "down", "enter", "g")
	if g.ekran != ekOnay || g.onayTip != onayYazarGizle {
		t.Fatalf("gizleme onayı açılmadı: %v", g.ekran)
	}
	g = bas(t, g, "y")
	if l := g.kesfetListesi(); g.ekran != ekKesfet || len(l) != 1 || l[0].K.Ad != "Not Defteri" {
		t.Fatalf("gizlenen yazar listede: %v %d", g.ekran, len(l))
	}
	if !strings.Contains(ekranMetni(t, g), "gizlemeleri kaldır") {
		t.Error("gizleme kaldırma ipucu yok")
	}
	g = bas(t, g, "h", "y")
	if g.ekran != ekKesfet || len(g.kat.gizliler()) != 0 {
		t.Fatalf("gizleme kaldırılamadı: %v %v", g.ekran, g.kat.gizliler())
	}
}

// TestKesfet_Gorunurluk: kurucu projeyi onayla herkese açar; açıklama ve
// konular doğrulanır; kaydedilmeyen konu hata verir.
func TestKesfet_Gorunurluk(t *testing.T) {
	m, _, _ := ornekProje(t, 120, 40)
	a := bas(t, m, "y")
	if a.ekran != ekAcikDepo {
		t.Fatalf("görünürlük açılmadı: %v", a.ekran)
	}
	if e := bas(t, a, "tab", "c++", "enter"); e.ekran != ekAcikDepo || !e.isErr {
		t.Fatalf("geçersiz konu kabul edildi: %v %q", e.ekran, e.notice)
	}
	o := bas(t, a, "Harita", "tab", "go, cli", "enter")
	if o.ekran != ekOnay || o.onayTip != onayAcikYayinla {
		t.Fatalf("ilk yayın onay sormadı: %v %q", o.ekran, o.notice)
	}
	if o.acik.taslak.Aciklama != "Harita" || strings.Join(o.acik.taslak.Konular, ",") != "go,cli" {
		t.Fatalf("taslak %+v", o.acik.taslak)
	}
	if metin := ekranMetni(t, o); !strings.Contains(metin, "klonlanabilir") {
		t.Errorf("onay uyarıları göstermeli:\n%s", metin)
	}
	// Grubun sıradan üyesi açamaz.
	u := bas(t, m, "y")
	u.identity.PeerID = pUye
	if metin := ekranMetni(t, u); !strings.Contains(metin, "yöneticisi") {
		t.Errorf("yetkisiz üyeye neden söylenmeli:\n%s", metin)
	}
	if e := bas(t, u, "enter"); e.ekran == ekOnay {
		t.Fatal("yetkisiz üye onaya geçti")
	}
}

// TestKesfet_Arayuz: masaüstünde girişteki Keşfet düğmesi iki bölmeli
// sayfayı açar; depo seçilince ayrıntı kartı, yazarı gizle düğmesi görünür.
func TestKesfet_Arayuz(t *testing.T) {
	m, _, _ := ornekProje(t, 140, 40)
	harita := ornekKatalogEkle(t, m)
	m.arayuzKipi = true
	ana := bas(t, m, "esc", "esc", "esc")
	if _, ok := arayuztest.Bul(ana.Arayuz(), "kesfet"); !ok {
		t.Fatal("girişte Keşfet düğmesi yok")
	}
	mm, _ := ana.olayIsle(arayuz.Olay{Olay: "tikla", ID: "kesfet"})
	k := mm.(model)
	e := k.Arayuz()
	arayuztest.Denetle(t, e)
	l, ok := arayuztest.Bul(e, "kesfetDepolari")
	if !ok || len(l.Ogeler) != 2 {
		t.Fatalf("depo listesi: %v %+v", ok, l.Ogeler)
	}
	mm, _ = k.olayIsle(arayuz.Olay{Olay: "sec", ID: "kesfetDepolari", Deger: adresAnahtari(harita)})
	d := mm.(model)
	e = d.Arayuz()
	arayuztest.Denetle(t, e)
	if _, ok := arayuztest.Bul(e, "yazariGizle"); !ok || !ekrandaVar(e, "Offline map and route tool") {
		t.Fatalf("ayrıntı kartı yok: %v", arayuztest.Metinler(e))
	}
	mm, _ = d.olayIsle(arayuz.Olay{Olay: "tikla", ID: "yazariGizle"})
	if g := mm.(model); len(g.kesfetListesi()) != 1 {
		t.Fatalf("yazar gizlenmedi: %d", len(g.kesfetListesi()))
	}
	mm, _ = d.olayIsle(arayuz.Olay{Olay: "degisti", ID: "kesfetSirala", Deger: siralaAd})
	if s := mm.(model); s.kesfet.sirala != siralaAd {
		t.Fatalf("sıralama %q", s.kesfet.sirala)
	}
	// Geri: giriş.
	mm, _ = d.olayIsle(arayuz.Olay{Olay: arayuz.OlayGeri})
	if g := mm.(model); g.ekran != ekAnaMenu {
		t.Fatalf("geri %v", g.ekran)
	}
}

// TestKesfet_GorunurlukDiyalogu: araç çubuğundaki Görünürlük düğmesi
// diyaloğu açar; form gönderilince ilk yayın için onay diyaloğu gelir.
func TestKesfet_GorunurlukDiyalogu(t *testing.T) {
	m, _, _ := ornekProje(t, 140, 40)
	m.arayuzKipi = true
	if _, ok := arayuztest.Bul(m.Arayuz(), "gorunurluk"); !ok {
		t.Fatal("araç çubuğunda Görünürlük yok")
	}
	mm, _ := m.olayIsle(arayuz.Olay{Olay: "tikla", ID: "gorunurluk"})
	a := mm.(model)
	e := a.Arayuz()
	arayuztest.Denetle(t, e)
	if e.Diyalog == nil || e.Diyalog.ID != "acikDepoD" {
		t.Fatalf("diyalog açılmadı: %+v", e.Diyalog)
	}
	mm, _ = a.olayIsle(arayuz.Olay{Olay: "gonder", ID: "acikDepoFormu", Degerler: map[string]string{"aciklama": "Site", "konular": "web"}})
	o := mm.(model)
	if o.ekran != ekOnay || o.onayTip != onayAcikYayinla {
		t.Fatalf("onay gelmedi: %v %q", o.ekran, o.notice)
	}
	if e := o.Arayuz(); e.Diyalog == nil || !strings.HasPrefix(e.Diyalog.ID, "onayD") {
		t.Fatalf("onay diyaloğu yok: %+v", e.Diyalog)
	}
}

// TestCLI_Katalog: deltax katalog bu bilgisayardaki katalogda arar, sıralar
// ve yanlış sıralamayı reddeder.
func TestCLI_Katalog(t *testing.T) {
	dataDir := t.TempDir()
	icerir(t, cliTamam(t, dataDir, t.TempDir(), "katalog"), "katalog boş")
	m := model{dataDir: dataDir, kat: katalogAc(dataDir, "")}
	harita := ornekKatalogEkle(t, m)
	if err := m.kat.kaydet(); err != nil {
		t.Fatal(err)
	}
	c := cliTamam(t, dataDir, t.TempDir(), "explore", "--sirala", "ad")
	icerir(t, c, "Harita Aracı", "★ 1", "Offline map and route tool", "#harita #go", harita.Sahip+"/"+harita.Depo, "Not Defteri", "Rust")
	if strings.Index(c, "Harita Aracı") > strings.Index(c, "Not Defteri") {
		t.Errorf("ada göre sıralanmalı:\n%s", c)
	}
	if c := cliTamam(t, dataDir, t.TempDir(), "katalog", "topic:harita"); strings.Contains(c, "Not Defteri") {
		t.Errorf("konu araması süzmeli:\n%s", c)
	}
	if _, _, kod := cli(t, dataDir, t.TempDir(), "katalog", "--sirala", "x"); kod != 2 {
		t.Errorf("yanlış sıralama kodu %d", kod)
	}
}
