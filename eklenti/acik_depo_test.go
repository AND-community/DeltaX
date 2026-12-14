package eklenti

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/pluginapi"
)

// acikTestProjesi, kurucusu kurucu olan bir grupta, "ana" dalında bir kaydı
// ve bir etiketi olan bir proje kurar. Grubun yöneticisi yonetici, sıradan
// üyesi uye'dir.
func acikTestProjesi(t *testing.T, kurucu, yonetici, uye testKimligi) (dataDir string, p Proje) {
	t.Helper()
	dataDir = t.TempDir()
	g := Grup{ID: "grup1", Ad: "Ekip", Sir: mustSir(t), KurucuAd: "ayşe", KurucuPeer: kurucu.peerID,
		Yoneticiler: []Uye{{Ad: "yönetici", PeerID: yonetici.peerID}},
		Uyeler:      []Uye{{Ad: "ayşe", PeerID: kurucu.peerID}, {Ad: "yönetici", PeerID: yonetici.peerID}, {Ad: "üye", PeerID: uye.peerID}}}
	if err := grupKaydet(dataDir, g); err != nil {
		t.Fatal(err)
	}
	p, err := projeOlustur(dataDir, g.ID, "Örnek Proje", "")
	if err != nil {
		t.Fatal(err)
	}
	calisma := p.calismaDizini(dataDir)
	yazDosya(t, calisma, "main.go", "package main\n\nfunc main() {}\n")
	yazDosya(t, calisma, "README.md", strings.Repeat("belge ", 500))
	commit, _ := kayitAl(t, dataDir, p.ID, calisma)
	p, err = projeyiDegistir(dataDir, p.ID, func(q *Proje) error {
		q.Dallar["ana"] = commit
		q.Etiketler = map[string]Etiket{"v1.0": {Kayit: commit, TS: time.Now().UTC()}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return dataDir, p
}

func acikKaydiCoz(t *testing.T, h imzaliKayit) KatalogKaydi {
	t.Helper()
	k, err := h.coz(simdi())
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestAcikDepo_YayinlaGuncelleGizle(t *testing.T) {
	ayse, yonetici, uye := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	dataDir, p := acikTestProjesi(t, ayse, yonetici, uye)
	kat := katalogAc(t.TempDir(), uye.peerID)

	var h1, h2, mezar imzaliKayit
	var err error
	ayse.olarak(t, func() {
		h1, err = acikDepoYayinla(dataDir, p.ID, ayse.peerID, AcikDepo{Aciklama: "Deneme deposu", Konular: []string{"go", "p2p"}}, "Ayşe")
	})
	if err != nil {
		t.Fatal(err)
	}
	k := acikKaydiCoz(t, h1)
	if k.Tur != katalogDepo || k.Sahip != ayse.peerID || k.Yazar != ayse.peerID || k.Depo != p.ID || k.Ad != "Örnek Proje" ||
		k.YazarAd != "Ayşe" || k.Varsayilan != "ana" || k.Dallar["ana"] != p.Dallar["ana"] || k.Etiketler["v1.0"] != p.Dallar["ana"] ||
		k.Dil != "Go" || !slices.Equal(k.Konular, []string{"go", "p2p"}) || k.SonKayit.IsZero() {
		t.Fatalf("kayıt %+v", k)
	}
	q, _ := projeOku(dataDir, p.ID)
	if q.Acik == nil || q.Acik.Sahip != ayse.peerID || q.Acik.Sira != k.Sira || q.Acik.Ozet == "" || q.Acik.Aciklama != "Deneme deposu" {
		t.Fatalf("projenin açık bilgisi %+v", q.Acik)
	}
	if _, _, err := kat.ekle(h1, simdi()); err != nil {
		t.Fatal(err)
	}

	// Güncelleme: sıra büyür, yeni kayıt eskisinin yerine geçer.
	ayse.olarak(t, func() {
		h2, err = acikDepoYayinla(dataDir, p.ID, ayse.peerID, AcikDepo{Aciklama: "Yeni açıklama"}, "Ayşe")
	})
	if err != nil {
		t.Fatal(err)
	}
	if k2 := acikKaydiCoz(t, h2); k2.Sira <= k.Sira || k2.Aciklama != "Yeni açıklama" {
		t.Fatalf("güncelleme %+v", k2)
	}
	if _, _, err := kat.ekle(h2, simdi()); err != nil {
		t.Fatal(err)
	}
	if d := kat.depolar("", ""); len(d) != 1 || d[0].K.Aciklama != "Yeni açıklama" {
		t.Fatalf("katalog %+v", d)
	}

	// Gizleme: mezar taşı eskisini siler; proje açık değildir.
	ayse.olarak(t, func() { mezar, err = acikDepoGizle(dataDir, p.ID, ayse.peerID) })
	if err != nil {
		t.Fatal(err)
	}
	if km := acikKaydiCoz(t, mezar); !km.Silindi || km.Depo != p.ID || km.Sahip != ayse.peerID {
		t.Fatalf("mezar %+v", km)
	}
	if _, _, err := kat.ekle(mezar, simdi()); err != nil {
		t.Fatal(err)
	}
	if d := kat.depolar("", ""); len(d) != 0 {
		t.Fatalf("gizlenen depo hâlâ listede: %+v", d)
	}
	if q, _ := projeOku(dataDir, p.ID); q.Acik != nil {
		t.Fatal("gizlenen projenin açık bilgisi silinmeli")
	}
	ayse.olarak(t, func() { _, err = acikDepoGizle(dataDir, p.ID, ayse.peerID) })
	if err == nil {
		t.Fatal("açık olmayan proje gizlenebildi")
	}
}

func TestAcikDepo_Yetki(t *testing.T) {
	ayse, yonetici, uye := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	dataDir, p := acikTestProjesi(t, ayse, yonetici, uye)
	var err error

	// Sıradan üye açamaz.
	uye.olarak(t, func() { _, err = acikDepoYayinla(dataDir, p.ID, uye.peerID, AcikDepo{}, "") })
	if err == nil || !strings.Contains(err.Error(), "yöneticisi") {
		t.Fatalf("üye açabildi: %v", err)
	}
	// Yönetici açabilir; yayın onun kimliğine aittir.
	yonetici.olarak(t, func() { _, err = acikDepoYayinla(dataDir, p.ID, yonetici.peerID, AcikDepo{}, "") })
	if err != nil {
		t.Fatal(err)
	}
	// Bu makinede yayın yöneticininyken kurucu onu güncelleyemez, gizleyemez.
	ayse.olarak(t, func() { _, err = acikDepoYayinla(dataDir, p.ID, ayse.peerID, AcikDepo{}, "") })
	if err == nil || !strings.Contains(err.Error(), "başka bir kimliğe") {
		t.Fatalf("başkasının yayını güncellendi: %v", err)
	}
	ayse.olarak(t, func() { _, err = acikDepoGizle(dataDir, p.ID, ayse.peerID) })
	if err == nil {
		t.Fatal("başkasının yayını gizlendi")
	}
	// Kaydı olmayan proje yayınlanamaz.
	bos, err := projeOlustur(dataDir, "grup1", "Boş", "")
	if err != nil {
		t.Fatal(err)
	}
	ayse.olarak(t, func() { _, err = acikDepoYayinla(dataDir, bos.ID, ayse.peerID, AcikDepo{}, "") })
	if err == nil {
		t.Fatal("kaydı olmayan proje yayınlandı")
	}
}

func TestAcikDepo_BaskasininYayini(t *testing.T) {
	ayse, yonetici, uye := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	dataDir, p := acikTestProjesi(t, ayse, yonetici, uye)
	g, _ := grupOku(dataDir, p.GrupID)
	kat := katalogAc(t.TempDir(), ayse.peerID)
	if _, ok := baskasininYayini(kat, g, p, ayse.peerID); ok {
		t.Fatal("boş katalogda yayın bulundu")
	}
	var h, mezar imzaliKayit
	var err error
	yonetici.olarak(t, func() {
		if h, err = acikDepoYayinla(dataDir, p.ID, yonetici.peerID, AcikDepo{}, ""); err == nil {
			mezar, err = acikDepoGizle(dataDir, p.ID, yonetici.peerID)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := kat.ekle(h, simdi()); err != nil {
		t.Fatal(err)
	}
	if k, ok := baskasininYayini(kat, g, p, ayse.peerID); !ok || k.Sahip != yonetici.peerID {
		t.Fatalf("yöneticinin yayını görülmedi: %v %+v", ok, k)
	}
	if _, ok := baskasininYayini(kat, g, p, yonetici.peerID); ok {
		t.Fatal("kendi yayının başkasınınki sayıldı")
	}
	if _, _, err := kat.ekle(mezar, simdi()); err != nil {
		t.Fatal(err)
	}
	if _, ok := baskasininYayini(kat, g, p, ayse.peerID); ok {
		t.Fatal("gizlenmiş yayın hâlâ görülüyor")
	}
}

// TestAcikDepo_DegisinceYenidenYayinlanir: açık projenin dalı ilerleyince
// sahibinin DeltaX'i kaydı kendiliğinden yeniden imzalayıp kataloğa koyar.
func TestAcikDepo_DegisinceYenidenYayinlanir(t *testing.T) {
	ayse, yonetici, uye := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	dataDir, p := acikTestProjesi(t, ayse, yonetici, uye)
	m := model{client: &sahteIstemci{p2p: true}, identity: pluginapi.IdentityInfo{PeerID: ayse.peerID, Name: "Ayşe"}, dataDir: dataDir,
		kat: katalogAc(dataDir, ayse.peerID), katAg: yeniKatalogAgi(), cevrimici: map[string]bool{}}
	m.katAg.durum = katalogAcik

	var h imzaliKayit
	var err error
	ayse.olarak(t, func() { h, err = acikDepoYayinla(dataDir, p.ID, ayse.peerID, AcikDepo{Aciklama: "x"}, "Ayşe") })
	if err != nil {
		t.Fatal(err)
	}
	if err := m.katalogaYayinla(h); err != nil {
		t.Fatal(err)
	}
	denetle := func() acikDepolarMsg {
		t.Helper()
		cmd := m.acikDepolariDenetleCmd()
		if cmd == nil {
			t.Fatal("denetim başlamadı")
		}
		var msg acikDepolarMsg
		ayse.olarak(t, func() { msg = cmd().(acikDepolarMsg) })
		mm, _ := m.acikDepolarYayinlandi(msg)
		m = mm.(model)
		return msg
	}
	if msg := denetle(); len(msg.kayitlar) != 0 {
		t.Fatalf("değişmeyen proje yeniden yayınlandı: %d", len(msg.kayitlar))
	}

	// Yeni kayıt: dal ucu değişir.
	calisma := p.calismaDizini(dataDir)
	yazDosya(t, calisma, "yeni.go", "package main\n")
	yeni, _ := kayitAl(t, dataDir, p.ID, calisma, p.Dallar["ana"])
	if _, err := projeyiDegistir(dataDir, p.ID, func(q *Proje) error { q.Dallar["ana"] = yeni; return nil }); err != nil {
		t.Fatal(err)
	}
	msg := denetle()
	if len(msg.kayitlar) != 1 {
		t.Fatalf("değişen proje yeniden yayınlanmadı: %d", len(msg.kayitlar))
	}
	if k := acikKaydiCoz(t, msg.kayitlar[0]); k.Dallar["ana"] != yeni || k.Aciklama != "x" {
		t.Fatalf("yeni kayıt %+v", k)
	}
	if o, ok := m.kat.depoOzeti(DepoAdresi{Sahip: ayse.peerID, Depo: p.ID}); !ok || o.K.Dallar["ana"] != yeni {
		t.Fatalf("katalogdaki kayıt güncellenmedi: %+v", o.K)
	}
	if len(m.katAg.kuyruk) == 0 && !m.katAg.gonderiliyor {
		t.Fatal("yeni kayıt yayılmak üzere kuyruğa girmedi")
	}
	// Başkasının (bu makinede) açtığı proje kendiliğinden yeniden imzalanmaz.
	if _, err := projeyiDegistir(dataDir, p.ID, func(q *Proje) error { q.Acik.Sahip = yonetici.peerID; q.Acik.Ozet = ""; return nil }); err != nil {
		t.Fatal(err)
	}
	if msg := denetle(); len(msg.kayitlar) != 0 {
		t.Fatal("başkasının yayını yeniden imzalandı")
	}
}

func TestAcikDepo_DilVeDogrulama(t *testing.T) {
	agac := Agac{Girdiler: []AgacGirdi{{Yol: "a.go", Boyut: 100}, {Yol: "b/c.ts", Boyut: 300}, {Yol: "d.TS", Boyut: 50},
		{Yol: "README.md", Boyut: 10000}, {Yol: "veri.json", Boyut: 5000}}}
	if d := depoDili(agac); d != "TypeScript" {
		t.Fatalf("dil %q", d)
	}
	if d := depoDili(Agac{Girdiler: []AgacGirdi{{Yol: "notlar.txt"}}}); d != "" {
		t.Fatalf("belge deposunun dili %q", d)
	}

	if k, err := acikKonulariAyristir(" Go, p2p  go,surum-kontrol "); err != nil || !slices.Equal(k, []string{"go", "p2p", "surum-kontrol"}) {
		t.Fatalf("konular %v %v", k, err)
	}
	// Konular ASCII'dir (aramada ve URL'de sorunsuz): benzer görünen
	// harflerle aynı konunun kopyaları açılamaz.
	for _, kotu := range []string{"c++", "sürüm", "-go", strings.Repeat("a", 25), "a b c d e f g h i"} {
		if _, err := acikKonulariAyristir(kotu); err == nil {
			t.Fatalf("%q kabul edildi", kotu)
		}
	}

	if s, err := acikAciklamaDenetle("  iki\n satır \t"); err != nil || s != "iki satır" {
		t.Fatalf("açıklama %q %v", s, err)
	}
	for _, kotu := range []string{"gizli \u202e yön", strings.Repeat("ç", 281), "sıfır\u200b", "yön\u200f", "\ufeffbom", "yu\u00admuşak"} {
		if _, err := acikAciklamaDenetle(kotu); err == nil {
			t.Fatalf("%q kabul edildi", kotu)
		}
	}
	// Emoji ve bazı yazı sistemleri birleştiricileri (ZWJ/ZWNJ) gerektirir.
	if s, err := acikAciklamaDenetle("\U0001F469\u200d\U0001F4BB ekip, می\u200cخواهم"); err != nil || s == "" {
		t.Fatalf("birleştiricili metin reddedildi: %v", err)
	}
	if a := katalogAdi("  \u202eters\u2066 "); a != "ters" {
		t.Fatalf("ad %q", a)
	}
	if a := katalogAdi(" \t"); a != "proje" {
		t.Fatalf("boş ad %q", a)
	}
	if a := katalogAdiKisalt(""); a != "" {
		t.Fatalf("boş kişi adı %q", a)
	}
	if a := katalogAdi(strings.Repeat("ğ", 70)); len([]rune(a)) != 64 {
		t.Fatalf("uzun ad %d harf", len([]rune(a)))
	}
}
