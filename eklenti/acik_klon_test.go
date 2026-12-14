package eklenti

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/pluginapi"
)

// klonOrtami: ayşe'nin herkese açık bir projesi ve onu klonlayacak
// mehmet'in kendi grubu.
type klonOrtami struct {
	ayse, mehmet testKimligi
	dataA, dataM string
	p            Proje
	katA, katM   *katalog
	grupM        Grup
	kayit        imzaliKayit
	sira         uint64
}

func yeniKlonOrtami(t *testing.T) klonOrtami {
	t.Helper()
	o := klonOrtami{ayse: yeniTestKimligi(t), mehmet: yeniTestKimligi(t)}
	o.dataA, o.p = acikTestProjesi(t, o.ayse, yeniTestKimligi(t), yeniTestKimligi(t))
	// Grupta bir sorun da var: klonla gitmemeli.
	o.ayse.olarak(t, func() {
		mustOlay(t, o.dataA, o.p.ID, Olay{Tur: olaySorun, Baslik: "grupta kalır", Yazar: "ayşe"})
	})
	var err error
	o.ayse.olarak(t, func() {
		o.kayit, err = acikDepoYayinla(o.dataA, o.p.ID, o.ayse.peerID, AcikDepo{Aciklama: "Deneme deposu"}, "Ayşe")
	})
	if err != nil {
		t.Fatal(err)
	}
	o.p, _ = projeOku(o.dataA, o.p.ID)
	o.sira = acikKaydiCoz(t, o.kayit).Sira
	o.katA = katalogAc(o.dataA, o.ayse.peerID)
	o.dataM = t.TempDir()
	o.katM = katalogAc(o.dataM, o.mehmet.peerID)
	for _, k := range []*katalog{o.katA, o.katM} {
		if _, _, err := k.ekle(o.kayit, simdi()); err != nil {
			t.Fatal(err)
		}
	}
	o.grupM = Grup{ID: "grupm", Ad: "Mehmet'in Ekibi", Sir: mustSir(t), KurucuAd: "mehmet", KurucuPeer: o.mehmet.peerID,
		Uyeler: []Uye{{Ad: "mehmet", PeerID: o.mehmet.peerID}}}
	if err := grupKaydet(o.dataM, o.grupM); err != nil {
		t.Fatal(err)
	}
	return o
}

func (o klonOrtami) adres() DepoAdresi { return DepoAdresi{Sahip: o.ayse.peerID, Depo: o.p.ID} }

func (o klonOrtami) istek() klonIstegi {
	return klonIstegi{ID: klonIstekKimligi(), Sahip: o.ayse.peerID, Depo: o.p.ID, EnAzSira: o.sira}
}

// paket, ayşe'nin isteğe hazırladığı paketin test klasöründeki kopyasıdır.
func (o klonOrtami) paket(t *testing.T, ist klonIstegi) string {
	t.Helper()
	var yol, durum string
	var err error
	o.ayse.olarak(t, func() { yol, _, durum, err = acikPaketiHazirla(o.dataA, o.ayse.peerID, "Ayşe", o.katA, ist) })
	if err != nil || durum != "" {
		t.Fatalf("paket hazırlanamadı: %q %v", durum, err)
	}
	return testeTasi(t, yol)
}

// testeTasi, sunanın geçici klasörüne yazılan paketi testin klasörüne taşır.
func testeTasi(t *testing.T, yol string) string {
	t.Helper()
	veri, err := os.ReadFile(yol)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(yol)
	hedef := filepath.Join(t.TempDir(), filepath.Base(yol))
	if err := os.WriteFile(hedef, veri, 0o600); err != nil {
		t.Fatal(err)
	}
	return hedef
}

// klonla, paketi mehmet'in grubuna yeni bir proje olarak alır.
func (o klonOrtami) klonla(t *testing.T) (klonIstegi, klonSonucu) {
	t.Helper()
	ist := o.istek()
	s, err := acikPaketiAl(o.dataM, o.paket(t, ist), o.mehmet.peerID, klonHedefi{istek: ist, grupID: o.grupM.ID, enAzSira: ist.EnAzSira})
	if err != nil {
		t.Fatal(err)
	}
	return ist, s
}

// paketiDegistir, paketin girdilerini f'ten geçirip yeniden yazar (f false
// dönerse girdi atlanır).
func paketiDegistir(t *testing.T, yol string, f func(ad string, veri []byte) (string, []byte, bool)) string {
	t.Helper()
	ham, err := os.ReadFile(yol)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(ham))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var b bytes.Buffer
	gw := gzip.NewWriter(&b)
	tw := tar.NewWriter(gw)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		veri, _ := io.ReadAll(tr)
		ad, veri, ok := f(hdr.Name, veri)
		if !ok {
			continue
		}
		if err := tw.WriteHeader(&tar.Header{Name: ad, Size: int64(len(veri)), Mode: 0o600}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(veri)
	}
	_ = tw.Close()
	_ = gw.Close()
	yeni := filepath.Join(t.TempDir(), filepath.Base(yol))
	if err := os.WriteFile(yeni, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return yeni
}

func TestAcikKlon_AdlarVeIstek(t *testing.T) {
	id := klonIstekKimligi()
	if !reKlonIstek.MatchString(id) || id == klonIstekKimligi() {
		t.Fatalf("istek kimliği %q", id)
	}
	ad := acikPaketAdi("00000000000000aa", id)
	if d, i, ok := acikPaketAyristir(ad); !ok || d != "00000000000000aa" || i != id {
		t.Fatalf("ayrıştırma %q %q %v", d, i, ok)
	}
	for _, kotu := range []string{"projeag-a-b-1.pack", "projeacik-00000000000000aa.pack", "projeacik-../x-" + id + ".pack",
		"projeacik-00000000000000aa-" + id + ".zip", "projeacik-00000000000000AA-" + id + ".pack"} {
		if _, _, ok := acikPaketAyristir(kotu); ok {
			t.Errorf("%q kabul edildi", kotu)
		}
	}
	sahip := yeniTestKimligi(t).peerID
	iyi := klonIstegi{ID: id, Sahip: sahip, Depo: "00000000000000aa", Bilinen: []string{strings.Repeat("a", 64)}}
	if !iyi.gecerli() {
		t.Fatal("geçerli istek reddedildi")
	}
	for ad, bozuk := range map[string]func(*klonIstegi){
		"kimlik":  func(i *klonIstegi) { i.ID = "kisa" },
		"sahip":   func(i *klonIstegi) { i.Sahip = "biri" },
		"depo":    func(i *klonIstegi) { i.Depo = "../../etc" },
		"bilinen": func(i *klonIstegi) { i.Bilinen = []string{"x"} },
		"çok":     func(i *klonIstegi) { i.Bilinen = slices.Repeat([]string{strings.Repeat("a", 64)}, klonBilinenSiniri+1) },
	} {
		i := iyi
		bozuk(&i)
		if i.gecerli() {
			t.Errorf("%s: bozuk istek geçerli sayıldı", ad)
		}
	}
}

func TestAcikKlon_YolGuvenligi(t *testing.T) {
	for _, yol := range []string{"main.go", "a/b/c.txt", ".gitignore", "docs/.github/x.yml", "çalışma/not.md", "a.git/x"} {
		if !acikYolGuvenli(yol) {
			t.Errorf("%q reddedildi", yol)
		}
	}
	for _, yol := range []string{"", ".git/config", "a/.GIT/hooks/post-checkout", ".git. /config", ".git ./x", "../x", "a/../../x",
		"/etc/passwd", `a\b`, "C:x", "a/b:akış", "a//b", "a/./b", "a/\x01b", "x/.."} {
		if acikYolGuvenli(yol) {
			t.Errorf("%q kabul edildi", yol)
		}
	}
}

// TestAcikKlon_SahiptenKlon: paket imzalı kaydı ve bütün dalları/etiketleri
// taşır; klon seçilen grubun yeni projesi olur, kaynağı ve uzak uçları
// kaydedilir, dosyaları çıkarılır; sorunlar gelmez.
func TestAcikKlon_SahiptenKlon(t *testing.T) {
	o := yeniKlonOrtami(t)
	_, s := o.klonla(t)
	p := s.proje
	if !s.yeni || p.GrupID != o.grupM.ID || p.Ad != "Örnek Proje" || p.AktifDal != "ana" || p.Dallar["ana"] != o.p.Dallar["ana"] {
		t.Fatalf("klon %+v", p)
	}
	if p.Uzaklar[uzakKaynak+"/ana"] != o.p.Dallar["ana"] || p.Etiketler["v1.0"].Kayit != o.p.Dallar["ana"] || p.Etiketler["v1.0"].TS.IsZero() {
		t.Fatalf("uzaklar %v etiketler %v", p.Uzaklar, p.Etiketler)
	}
	if p.Kaynak == nil || p.Kaynak.Adres != o.adres() || p.Kaynak.Sira != o.sira || p.Kaynak.Ad != "Örnek Proje" || p.Kaynak.SahipAd != "Ayşe" || p.Kaynak.Ayna {
		t.Fatalf("kaynak %+v", p.Kaynak)
	}
	if q, err := projeOku(o.dataM, p.ID); err != nil || q.Kaynak == nil {
		t.Fatalf("proje kaydedilmedi: %v", err)
	}
	if veri, err := os.ReadFile(filepath.Join(p.calismaDizini(o.dataM), "main.go")); err != nil || string(veri) != "package main\n\nfunc main() {}\n" {
		t.Fatalf("çalışma klasörü: %q %v", veri, err)
	}
	if n := len(olayDizini(o.dataM, p.ID)); n != 0 {
		t.Fatalf("%d olay klonla geldi", n)
	}
	if r, err := depoyuDogrula(o.dataM, p.ID); err != nil || len(r.sorunlar) > 0 {
		t.Fatalf("klon tutarsız: %v %v", err, r.sorunlar)
	}
	if k, ok := klonu(o.dataM, o.adres()); !ok || k.ID != p.ID {
		t.Fatal("klon bulunamadı")
	}
	// Aynı gruba ikinci klon ayrı adla.
	if _, s2 := o.klonla(t); s2.proje.Ad != "Örnek Proje (2)" {
		t.Fatalf("ikinci klonun adı %q", s2.proje.Ad)
	}
}

// TestAcikKlon_KaynaktanGuncelle: sahip yeni bir kayıt yapınca yayın paket
// hazırlanırken yenilenir; güncelleme yalnızca yeni nesneleri taşır, uçlar
// Uzaklar'a girer, yerel dallar değişmez; eski paket artık reddedilir.
func TestAcikKlon_KaynaktanGuncelle(t *testing.T) {
	o := yeniKlonOrtami(t)
	ilkIstek, s := o.klonla(t)
	ilkPaket := o.paket(t, ilkIstek)

	calisma := o.p.calismaDizini(o.dataA)
	yazDosya(t, calisma, "yeni.txt", "merhaba\n")
	commit, _ := kayitAl(t, o.dataA, o.p.ID, calisma, o.p.Dallar["ana"])
	if _, err := projeyiDegistir(o.dataA, o.p.ID, func(q *Proje) error { q.Dallar["ana"] = commit; return nil }); err != nil {
		t.Fatal(err)
	}
	ist := klonIstegi{ID: klonIstekKimligi(), Sahip: o.ayse.peerID, Depo: o.p.ID, EnAzSira: s.proje.Kaynak.Sira, Bilinen: kaynakUclari(s.proje)}
	var yol, durum string
	var yeni *imzaliKayit
	var err error
	o.ayse.olarak(t, func() { yol, yeni, durum, err = acikPaketiHazirla(o.dataA, o.ayse.peerID, "Ayşe", o.katA, ist) })
	if err != nil || durum != "" || yeni == nil {
		t.Fatalf("güncel paket: %q %v yeni=%v", durum, err, yeni != nil)
	}
	if k := acikKaydiCoz(t, *yeni); k.Sira <= o.sira || k.Dallar["ana"] != commit {
		t.Fatalf("yeniden imzalanan kayıt %+v", k)
	}
	yol = testeTasi(t, yol)
	veri, _ := os.ReadFile(yol)
	if adlar := paketGirdileri(t, veri); len(adlar) != 4 {
		t.Fatalf("güncelleme yalnızca kayıt, ağaç ve yeni dosyayı taşımalı: %v", adlar)
	}
	s2, err := acikPaketiAl(o.dataM, yol, o.mehmet.peerID, klonHedefi{istek: ist, projeID: s.proje.ID, enAzSira: ist.EnAzSira})
	if err != nil {
		t.Fatal(err)
	}
	if s2.yeni || s2.nesne != 3 || s2.proje.Uzaklar[uzakKaynak+"/ana"] != commit || s2.proje.Dallar["ana"] != o.p.Dallar["ana"] ||
		s2.proje.Kaynak.Sira <= o.sira || s2.proje.Kaynak.Kayit != *yeni {
		t.Fatalf("güncelleme %+v %+v", s2, s2.proje.Kaynak)
	}
	// Eski yayının paketi (geri alma) reddedilir: sunan başka bir eş olabilir.
	_, err = acikPaketiAl(o.dataM, ilkPaket, o.mehmet.peerID, klonHedefi{istek: ilkIstek, projeID: s.proje.ID})
	var ph klonPaketHatasi
	if !errors.As(err, &ph) {
		t.Fatalf("eski paket kabul edildi: %v", err)
	}
}

// TestAcikKlon_SahtePaketler: başka isteğin, başkasının imzaladığı, eski,
// bozuk, eksik ya da güvensiz yollu paket reddedilir ve yarım proje kalmaz.
func TestAcikKlon_SahtePaketler(t *testing.T) {
	o := yeniKlonOrtami(t)
	ist := o.istek()
	yol := o.paket(t, ist)
	hedef := klonHedefi{istek: ist, grupID: o.grupM.ID, enAzSira: ist.EnAzSira}
	mallory := yeniTestKimligi(t)
	// Aynı depo kimliğiyle ama mallory'nin imzasıyla (geçerli bir kayıt).
	sahte := ornekDepoKaydi(t, mallory, o.p.ID, 1, nil)

	durumlar := map[string]struct {
		yol   string
		hedef klonHedefi
	}{
		"başka istek": {yol, func() klonHedefi { h := hedef; h.istek.ID = klonIstekKimligi(); return h }()},
		"eski":        {yol, func() klonHedefi { h := hedef; h.enAzSira = o.sira + 1; return h }()},
		"bozuk nesne": {paketiDegistir(t, yol, func(ad string, v []byte) (string, []byte, bool) {
			if len(v) > 0 && v[0] == 'B' {
				v = append(slices.Clone(v), '!')
			}
			return ad, v, true
		}), hedef},
		"eksik nesne": {paketiDegistir(t, yol, func(ad string, v []byte) (string, []byte, bool) {
			return ad, v, len(v) == 0 || v[0] != 'B' || ad == manifestGirdiAdi
		}), hedef},
		"başkasının kaydı": {paketiDegistir(t, yol, func(ad string, v []byte) (string, []byte, bool) {
			if ad == manifestGirdiAdi {
				v, _ = json.Marshal(acikPaketManifesti{Kayit: sahte, Istek: ist.ID})
			}
			return ad, v, true
		}), hedef},
		"değiştirilmiş kayıt": {paketiDegistir(t, yol, func(ad string, v []byte) (string, []byte, bool) {
			if ad == manifestGirdiAdi {
				v = bytes.Replace(v, []byte("Deneme deposu"), []byte("Sahte deposu!"), 1)
			}
			return ad, v, true
		}), hedef},
		"manifest yok": {paketiDegistir(t, yol, func(ad string, v []byte) (string, []byte, bool) {
			return ad, v, ad != manifestGirdiAdi
		}), hedef},
	}
	for ad, d := range durumlar {
		_, err := acikPaketiAl(o.dataM, d.yol, o.mehmet.peerID, d.hedef)
		var ph klonPaketHatasi
		if !errors.As(err, &ph) {
			t.Errorf("%s: paket hatası bekleniyordu: %v", ad, err)
		}
	}
	// Sahibi gizlediyse ya da grubun üyesi değilsen: paket değil, istek hatası.
	for ad, h := range map[string]klonHedefi{
		"gizlendi": func() klonHedefi { h := hedef; h.gizlendi = true; return h }(),
		"üye değil": func() klonHedefi {
			g := Grup{ID: "baskagrup", Ad: "Başka", Sir: mustSir(t), KurucuPeer: mallory.peerID, Uyeler: []Uye{{PeerID: mallory.peerID}}}
			if err := grupKaydet(o.dataM, g); err != nil {
				t.Fatal(err)
			}
			h := hedef
			h.grupID = g.ID
			return h
		}(),
	} {
		_, err := acikPaketiAl(o.dataM, yol, o.mehmet.peerID, h)
		var ph klonPaketHatasi
		if err == nil || errors.As(err, &ph) {
			t.Errorf("%s: istek hatası bekleniyordu: %v", ad, err)
		}
	}
	if girdiler, _ := os.ReadDir(projelerDizini(o.dataM)); len(girdiler) != 0 {
		t.Fatalf("reddedilen paketlerden %d proje klasörü kaldı", len(girdiler))
	}
}

// TestAcikKlon_GuvensizYol: ağacında .git yolu olan bir depo klonlanmaz.
func TestAcikKlon_GuvensizYol(t *testing.T) {
	o := yeniKlonOrtami(t)
	blob, _ := nesneYaz(o.dataA, o.p.ID, 'B', []byte("[core]\n\tfsmonitor = kotu\n"))
	agac, _ := json.Marshal(Agac{Girdiler: []AgacGirdi{{Yol: ".git/config", Hash: blob, Boyut: 26}}})
	agacHash, _ := nesneYaz(o.dataA, o.p.ID, 'T', agac)
	c, _ := json.Marshal(Commit{Agac: agacHash, Ebeveynler: []string{o.p.Dallar["ana"]}, Yazar: "ayşe", Mesaj: "kanca", TS: time.Now().UTC()})
	commit, _ := nesneYaz(o.dataA, o.p.ID, 'C', c)
	if _, err := projeyiDegistir(o.dataA, o.p.ID, func(q *Proje) error { q.Dallar["ana"] = commit; return nil }); err != nil {
		t.Fatal(err)
	}
	ist := o.istek()
	_, err := acikPaketiAl(o.dataM, o.paket(t, ist), o.mehmet.peerID, klonHedefi{istek: ist, grupID: o.grupM.ID})
	var ph klonPaketHatasi
	if !errors.As(err, &ph) || !strings.Contains(err.Error(), ".git/config") {
		t.Fatalf("güvensiz yol kabul edildi: %v", err)
	}
	if _, ok := klonu(o.dataM, o.adres()); ok {
		t.Fatal("güvensiz depo klonlandı")
	}
}

// TestAcikKlon_Ayna: klonlayan ayna olunca sahibin imzalı kaydını sunar; üçüncü
// biri aynadan klonlayabilir. Sahip gizleyince ya da aynalık kapanınca, ya da
// istenen kayıt daha yeniyse sunmaz.
func TestAcikKlon_Ayna(t *testing.T) {
	o := yeniKlonOrtami(t)
	_, s := o.klonla(t)
	var h imzaliKayit
	var err error
	o.mehmet.olarak(t, func() { h, err = aynaAyarla(o.dataM, s.proje.ID, true) })
	if err != nil {
		t.Fatal(err)
	}
	if k := acikKaydiCoz(t, h); k.Tur != katalogAyna || k.Yazar != o.mehmet.peerID || k.adres() != o.adres() || k.Silindi {
		t.Fatalf("ayna kaydı %+v", k)
	}
	if _, _, err := o.katM.ekle(h, simdi()); err != nil {
		t.Fatal(err)
	}
	if a := o.katM.aynalar(o.adres()); !slices.Equal(a, []string{o.mehmet.peerID}) {
		t.Fatalf("aynalar %v", a)
	}

	// zeynep mehmet'ten klonlar: kayıt yine ayşe'nin imzasıyla doğrulanır.
	ist := o.istek()
	yol, _, durum, err := acikPaketiHazirla(o.dataM, o.mehmet.peerID, "Mehmet", o.katM, ist)
	if err != nil || durum != "" {
		t.Fatalf("ayna sunmadı: %q %v", durum, err)
	}
	yol = testeTasi(t, yol)
	zeynep, dataZ := yeniTestKimligi(t), t.TempDir()
	gz := Grup{ID: "grupz", Ad: "Z", Sir: mustSir(t), KurucuPeer: zeynep.peerID, Uyeler: []Uye{{PeerID: zeynep.peerID}}}
	if err := grupKaydet(dataZ, gz); err != nil {
		t.Fatal(err)
	}
	if sz, err := acikPaketiAl(dataZ, yol, zeynep.peerID, klonHedefi{istek: ist, grupID: gz.ID, enAzSira: o.sira}); err != nil || sz.proje.Dallar["ana"] != o.p.Dallar["ana"] {
		t.Fatalf("aynadan klon: %v", err)
	}

	if _, _, _, d := klonKaynagi(o.dataM, o.mehmet.peerID, "", o.katM, klonIstegi{Sahip: o.ayse.peerID, Depo: o.p.ID, EnAzSira: o.sira + 1}); d != klonEski {
		t.Errorf("daha yeni kayıt istenince %q", d)
	}
	var mezar imzaliKayit
	o.ayse.olarak(t, func() { mezar, err = acikDepoGizle(o.dataA, o.p.ID, o.ayse.peerID) })
	if err != nil {
		t.Fatal(err)
	}
	katGizli := katalogAc(t.TempDir(), o.mehmet.peerID)
	for _, k := range []imzaliKayit{o.kayit, mezar} {
		_, _, _ = katGizli.ekle(k, simdi())
	}
	if _, _, _, d := klonKaynagi(o.dataM, o.mehmet.peerID, "", katGizli, ist); d != klonYok {
		t.Errorf("sahibi gizleyince %q", d)
	}
	mm, _, _, _ := klonModelleri(t, o)
	mm.kat = katGizli
	if g, _ := mm.kaynaktanGuncelle(s.proje); len(g.katAg.klonlar) != 0 || !g.isErr || !strings.Contains(g.notice, "gizlemiş") {
		t.Errorf("gizlenen depo kaynaktan güncellendi: %q", g.notice)
	}
	o.mehmet.olarak(t, func() { _, err = aynaAyarla(o.dataM, s.proje.ID, false) })
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, d := klonKaynagi(o.dataM, o.mehmet.peerID, "", o.katM, ist); d != klonYok {
		t.Errorf("aynalık kapalıyken %q", d)
	}
}

// klonModelleri: mehmet'in (isteyen) ve ayşe'nin (sunan) katalog modelleri.
func klonModelleri(t *testing.T, o klonOrtami) (mm model, cm *sahteIstemci, ma model, ca *sahteIstemci) {
	t.Helper()
	mm, cm = katalogModeli(t, o.mehmet)
	mm.dataDir, mm.kat = o.dataM, o.katM
	ma, ca = katalogModeli(t, o.ayse)
	ma.dataDir, ma.kat = o.dataA, o.katA
	return mm, cm, ma, ca
}

// tekKlon, modeldeki tek bekleyen klondur.
func tekKlon(t *testing.T, m model) *bekleyenKlon {
	t.Helper()
	if len(m.katAg.klonlar) != 1 {
		t.Fatalf("%d bekleyen klon", len(m.katAg.klonlar))
	}
	for _, b := range m.katAg.klonlar {
		return b
	}
	return nil
}

// TestAcikKlon_IkiDeltaXArasinda: istek katalog kanalında gider, sunan paketi
// dosya olarak gönderir, isteyen yalnızca bekleneni kabul eder, doğrular ve
// projeyi açar; ayna kaydı yayınlanır.
func TestAcikKlon_IkiDeltaXArasinda(t *testing.T) {
	o := yeniKlonOrtami(t)
	mm, cm, ma, ca := klonModelleri(t, o)
	mm.cevrimici[o.ayse.peerID] = true
	mm.ekran = ekKesfetDepo
	mm.katAg.gonderiliyor = true // iletiler kuyrukta kalsın, incelenebilsin

	mm, _ = mm.klonuBaslat(o.adres(), o.grupM.ID, "", true)
	b := tekKlon(t, mm)
	hedefler, iletiler := kuyruktakiler(t, mm.katAg)
	if b.hedef() != o.ayse.peerID || len(iletiler) != 1 || hedefler[0] != o.ayse.peerID || iletiler[0].T != katalogMsgKlon ||
		iletiler[0].Klon == nil || iletiler[0].Klon.EnAzSira != o.sira || !strings.Contains(mm.notice, "sahibinden") {
		t.Fatalf("istek %v %+v %q", hedefler, iletiler, mm.notice)
	}
	if again, _ := mm.klonuBaslat(o.adres(), o.grupM.ID, "", true); len(again.katAg.klonlar) != 1 {
		t.Fatal("aynı depo iki kez istendi")
	}

	// Ayşe: doğrudan istek sıraya girer; aynı eşin hemen gelen ikinci isteği
	// ve doğrudan olmayan istek sayılmaz.
	ma.katalogIletisiIsle(p2pIletisi(t, o.mehmet, 1, true, iletiler[0]), simdi())
	ma.katalogIletisiIsle(p2pIletisi(t, o.mehmet, 2, true, iletiler[0]), simdi())
	ma.katalogIletisiIsle(p2pIletisi(t, yeniTestKimligi(t), 3, false, iletiler[0]), simdi())
	if len(ma.katAg.sunumKuyrugu) != 1 {
		t.Fatalf("sunum kuyruğu %d", len(ma.katAg.sunumKuyrugu))
	}
	cmds := ma.klonSunumlariCmd()
	if len(cmds) != 1 || ma.katAg.sunuluyor != 1 {
		t.Fatalf("sunum başlamadı: %d %d", len(cmds), ma.katAg.sunuluyor)
	}
	var msg tea.Msg
	o.ayse.olarak(t, func() { msg = cmds[0]() })
	sm := msg.(klonSunulduMsg)
	if sm.err != nil || sm.durum != "" {
		t.Fatalf("sunum %q %v", sm.durum, sm.err)
	}
	if mm2, _ := ma.klonSunuldu(sm); mm2.(model).katAg.sunuluyor != 0 {
		t.Fatal("sunum sayacı düşmedi")
	}
	if len(ca.dosyalar) != 1 || ca.dosyalar[0].peer != o.mehmet.peerID || ca.dosyalar[0].ad != acikPaketAdi(o.p.ID, b.istek.ID) {
		t.Fatalf("gönderilen dosya %+v", ca.dosyalar)
	}
	ad := ca.dosyalar[0].ad

	// Mehmet: başkasından gelen paket sorulmadan reddedilir, ayşe'ninki kabul.
	ilk := func(cmd tea.Cmd) {
		if bm, ok := cmd().(tea.BatchMsg); ok {
			bm[0]()
		}
	}
	mm, cmd := mm.acikPaketOnayi(pluginapi.FileConsentReq{TransferID: "t0", SenderID: yeniTestKimligi(t).peerID, Filename: ad})
	cmd()
	mm, cmd = mm.acikPaketOnayi(pluginapi.FileConsentReq{TransferID: "t1", SenderID: o.ayse.peerID, Filename: ad, Size: int64(len(ca.dosyalar[0].veri))})
	ilk(cmd)
	if !slices.Equal(cm.onaylar, []string{"t0|false", "t1|true"}) || !b.aktarim {
		t.Fatalf("onaylar %v aktarım %v", cm.onaylar, b.aktarim)
	}

	yol := filepath.Join(t.TempDir(), ad)
	if err := os.WriteFile(yol, ca.dosyalar[0].veri, 0o600); err != nil {
		t.Fatal(err)
	}
	mm, cmd = mm.acikPaketiGeldi(pluginapi.FileMsg{From: o.ayse.peerID, Filename: ad, SavePath: yol})
	if cmd == nil || !b.isleniyor {
		t.Fatal("paket işlenmedi")
	}
	o.mehmet.olarak(t, func() { msg = cmd() })
	sonuc, _ := mm.klonAlindi(msg.(klonAlindiMsg))
	mm = sonuc.(model)
	if len(mm.katAg.klonlar) != 0 || mm.isErr || !strings.Contains(mm.notice, "klonlandı") {
		t.Fatalf("klon bitmedi: %q", mm.notice)
	}
	if mm.ekran != ekProjePaneli || mm.aktifProje == nil || mm.aktifProje.Kaynak == nil || !mm.aktifProje.Kaynak.Ayna || mm.aktifGrup.ID != o.grupM.ID {
		t.Fatalf("klon açılmadı: %v %+v", mm.ekran, mm.aktifProje)
	}
	if a := mm.kat.aynalar(o.adres()); !slices.Equal(a, []string{o.mehmet.peerID}) {
		t.Fatalf("ayna kaydı yayınlanmadı: %v", a)
	}
	if _, err := os.Stat(yol); !os.IsNotExist(err) {
		t.Fatal("alınan paket silinmedi")
	}
}

// TestAcikKlon_SiradakiEs: reddeden ya da yanıt vermeyen eşten sonra sıradaki
// denenir; aday kalmayınca klon bırakılır ve nedeni söylenir.
func TestAcikKlon_SiradakiEs(t *testing.T) {
	o := yeniKlonOrtami(t)
	mm, _, _, _ := klonModelleri(t, o)
	zeynep := yeniTestKimligi(t)
	if _, _, err := mm.kat.ekle(ornekIsaretKaydi(t, zeynep, katalogAyna, o.adres(), 1, false), simdi()); err != nil {
		t.Fatal(err)
	}
	mm.cevrimici[zeynep.peerID] = true // sahibi çevrimdışı: önce ayna

	mm, _ = mm.klonuBaslat(o.adres(), o.grupM.ID, "", false)
	b := tekKlon(t, mm)
	if !slices.Equal(b.adaylar, []string{zeynep.peerID, o.ayse.peerID}) || !strings.Contains(mm.notice, "aynadan") {
		t.Fatalf("adaylar %v %q", b.adaylar, mm.notice)
	}
	yanit := katalogMesaji{T: katalogMsgKlonYanit, Yanit: &klonYaniti{ID: b.istek.ID, Durum: klonMesgul}}
	mm.katalogIletisiIsle(p2pIletisi(t, o.ayse, 1, true, yanit), simdi()) // istenen eş değil
	if b.sonrakine {
		t.Fatal("başka eşin reddi sayıldı")
	}
	mm.katalogIletisiIsle(p2pIletisi(t, zeynep, 1, true, yanit), simdi())
	mm, _ = mm.klonlariIlerlet()
	if b.hedef() != o.ayse.peerID || !strings.Contains(mm.notice, "sahibinden") {
		t.Fatalf("sıradakine geçilmedi: %v %q", b.adaylar, mm.notice)
	}
	// Eski adımın zaman aşımı sayılmaz; şimdikinin sayılır ve aday kalmadı.
	sonuc, _ := mm.klonZamanAsimi(klonZamanAsimiMsg{id: b.istek.ID, deneme: b.deneme - 1})
	if mm = sonuc.(model); len(mm.katAg.klonlar) != 1 {
		t.Fatal("eski zaman aşımı klonu bitirdi")
	}
	sonuc, _ = mm.klonZamanAsimi(klonZamanAsimiMsg{id: b.istek.ID, deneme: b.deneme})
	if mm = sonuc.(model); len(mm.katAg.klonlar) != 0 || !mm.isErr || !strings.Contains(mm.notice, "alınamadı") || !strings.Contains(mm.notice, "yanıt gelmedi") {
		t.Fatalf("klon bırakılmadı: %q", mm.notice)
	}
}
