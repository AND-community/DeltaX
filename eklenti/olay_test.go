package eklenti

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	lp2pcrypto "github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/lucian95511/and/pluginapi"
)

// kimlikliImzalayici, verilen anahtarla imzalayan bir imzalayıcıdır (birden
// çok üyeyi taklit eden testler için).
type testKimligi struct {
	peerID string
	imz    *imzalayici
}

func yeniTestKimligi(t *testing.T) testKimligi {
	t.Helper()
	priv, pub, err := lp2pcrypto.GenerateEd25519Key(nil)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := peer.IDFromPublicKey(pub)
	return testKimligi{peerID: pid.String(), imz: &imzalayici{peerID: pid.String(), imzala: func(veri []byte) ([]byte, string, error) {
		imza, err := priv.Sign(pluginapi.EklentiImzaVerisi(eklentiAdi, veri))
		return imza, pid.String(), err
	}}}
}

// olarak, fn'i k kimliği imzalayıcıyken çalıştırır.
func (k testKimligi) olarak(t *testing.T, fn func()) {
	t.Helper()
	eski := kayitImzalayicisi
	kayitImzalayicisi = k.imz
	defer func() { kayitImzalayicisi = eski }()
	fn()
}

// olayGrubu, kurucu, bir üye ve bir yabancıdan oluşan bir grup ve proje kurar.
func olayGrubu(t *testing.T) (dataDir string, p Proje, kurucu, uye, yabanci testKimligi) {
	t.Helper()
	dataDir = t.TempDir()
	kurucu, uye, yabanci = yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	g := Grup{ID: "0123456789abcdef", Ad: "Ekip", Sir: mustSir(t), KurucuAd: "kurucu", KurucuPeer: kurucu.peerID,
		Uyeler: []Uye{{Ad: "kurucu", PeerID: kurucu.peerID}, {Ad: "ayşe", PeerID: uye.peerID}}}
	if err := grupKaydet(dataDir, g); err != nil {
		t.Fatal(err)
	}
	p, err := projeOlustur(dataDir, g.ID, "Kod", "")
	if err != nil {
		t.Fatal(err)
	}
	return dataDir, p, kurucu, uye, yabanci
}

func mustOlay(t *testing.T, dataDir, projeID string, o Olay) string {
	t.Helper()
	h, err := olayEkle(dataDir, projeID, o)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// TestSorunYasami: sorun açılır, yorumlanır, kapatılır, yeniden açılır;
// durum olayların zaman sırasıyla katlanmasından çıkar.
func TestSorunYasami(t *testing.T) {
	dataDir, p, kurucu, uye, _ := olayGrubu(t)
	var id string
	uye.olarak(t, func() {
		id = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "Çökme", Metin: "açılışta çöküyor", Yazar: "ayşe"})
		mustOlay(t, dataDir, p.ID, Olay{Tur: olayYorum, Hedef: id, Metin: "Windows'ta", Yazar: "ayşe"})
	})
	kurucu.olarak(t, func() {
		mustOlay(t, dataDir, p.ID, Olay{Tur: olayKapat, Hedef: id, Metin: "düzeltildi", Yazar: "kurucu"})
	})
	g, _ := grupOku(dataDir, p.GrupID)
	konular := konulariOku(dataDir, p.ID, g)
	if len(konular) != 1 {
		t.Fatalf("%d konu", len(konular))
	}
	k := konular[0]
	if k.ID != id || k.Tur != olaySorun || k.Baslik != "Çökme" || k.Durum != durumKapali || k.Imza != imzaGecerli || k.YazarPeer != uye.peerID {
		t.Fatalf("konu %+v", k)
	}
	if len(k.Gecmis) != 2 || k.Gecmis[0].Metin != "Windows'ta" || k.Gecmis[1].Tur != olayKapat {
		t.Fatalf("geçmiş %+v", k.Gecmis)
	}
	uye.olarak(t, func() {
		mustOlay(t, dataDir, p.ID, Olay{Tur: olayYenidenAc, Hedef: id, Yazar: "ayşe"})
	})
	if k := konulariOku(dataDir, p.ID, g)[0]; k.Durum != durumAcik {
		t.Errorf("yazar yeniden açabilmeli: %s", k.Durum)
	}
}

// TestSorunYetkisi: imzasız ya da yetkisiz kişinin durum değişikliği yok
// sayılır; yorumlar herkesten (imza durumuyla) görünür.
func TestSorunYetkisi(t *testing.T) {
	dataDir, p, _, uye, yabanci := olayGrubu(t)
	var id string
	uye.olarak(t, func() {
		id = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "x", Yazar: "ayşe"})
	})
	yabanci.olarak(t, func() {
		mustOlay(t, dataDir, p.ID, Olay{Tur: olayKapat, Hedef: id, Yazar: "yabancı"})
	})
	// İmzasız kapatma: kendimiz yazamayız, ama bir üyeden gelebilir.
	if _, err := olayEkle(dataDir, p.ID, Olay{Tur: olayKapat, Hedef: id, Yazar: "sahte"}); err == nil {
		t.Fatal("imzasız kapatma yazılmamalı")
	}
	hamOlayYaz(t, dataDir, p.ID, Olay{Tur: olayKapat, Hedef: id, Yazar: "sahte", TS: time.Now().UTC()})
	mustOlay(t, dataDir, p.ID, Olay{Tur: olayYorum, Hedef: id, Metin: "imzasız yorum", Yazar: "biri"})
	g, _ := grupOku(dataDir, p.GrupID)
	k := konulariOku(dataDir, p.ID, g)[0]
	if k.Durum != durumAcik {
		t.Errorf("yetkisiz kapatma uygulanmamalı: %s", k.Durum)
	}
	if len(k.Gecmis) != 1 || k.Gecmis[0].Imza != imzaYok {
		t.Errorf("imzasız yorum imzasız olarak görünmeli: %+v", k.Gecmis)
	}
}

// TestOlaylarPaketleGider: olaylar paketle gider, alan tarafta dizine girer.
func TestOlaylarPaketleGider(t *testing.T) {
	dataDir, p, _, uye, _ := olayGrubu(t)
	var id string
	uye.olarak(t, func() {
		id = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "paketle", Yazar: "ayşe"})
	})
	olaylar := olayDizini(dataDir, p.ID)
	paket, n, err := paketOlustur(dataDir, p.ID, paketManifest{Dal: "ana"}, nil, olaylar...)
	if err != nil || n != 1 {
		t.Fatalf("paket: %d nesne, %v", n, err)
	}
	alan := t.TempDir()
	if err := projeKaydet(alan, Proje{ID: p.ID, GrupID: p.GrupID, Dallar: map[string]string{"ana": ""}, AktifDal: "ana"}); err != nil {
		t.Fatal(err)
	}
	_, _, err = paketUygula(alan, p.ID, paket)
	if err != nil {
		t.Fatal(err)
	}
	g, _ := grupOku(dataDir, p.GrupID)
	if k := konulariOku(alan, p.ID, g); len(k) != 1 || k[0].ID != id {
		t.Fatalf("alan tarafta konu %+v", k)
	}
	if d := olayDizini(alan, p.ID); len(d) != 1 {
		t.Errorf("dizin %v", d)
	}
}

// TestOlayZamanSirasi: aynı konudaki olaylar geliş sırasına değil zamanlarına
// göre katlanır.
func TestOlayZamanSirasi(t *testing.T) {
	dataDir, p, kurucu, _, _ := olayGrubu(t)
	var id string
	t0 := time.Now().UTC()
	kurucu.olarak(t, func() {
		id = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "x", Yazar: "kurucu", TS: t0})
		mustOlay(t, dataDir, p.ID, Olay{Tur: olayYenidenAc, Hedef: id, Yazar: "kurucu", TS: t0.Add(2 * time.Minute)})
		mustOlay(t, dataDir, p.ID, Olay{Tur: olayKapat, Hedef: id, Yazar: "kurucu", TS: t0.Add(time.Minute)})
	})
	g, _ := grupOku(dataDir, p.GrupID)
	if k := konulariOku(dataDir, p.ID, g)[0]; k.Durum != durumAcik {
		t.Errorf("en son olay (yeniden aç) geçerli olmalı: %s", k.Durum)
	}
}

// dosyaYakalayan, gönderilen dosyaların içeriğini saklayan sahte istemcidir.
type dosyaYakalayan struct {
	sahteIstemci
	dosyalar [][]byte
}

func (d *dosyaYakalayan) SendFile(_ string, yol string) error {
	data, err := os.ReadFile(yol)
	d.dosyalar = append(d.dosyalar, data)
	return err
}

// TestOlaylarPushIleGider: kaydı olmayan projede de olaylar gönderilir; ikinci
// gönderimde yalnızca o üyeye henüz gitmemiş olaylar gider, tam senkron
// (bilinen uç yok) ise hepsini yeniden gönderir.
func TestOlaylarPushIleGider(t *testing.T) {
	dataDir, p, _, uye, _ := olayGrubu(t)
	g, _ := grupOku(dataDir, p.GrupID)
	hedef := Uye{Ad: "ayşe", PeerID: uye.peerID}
	c := &dosyaYakalayan{}
	var id string
	uye.olarak(t, func() {
		id = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "gönder", Yazar: "ayşe"})
	})
	gonder := func(bilinen string) int {
		t.Helper()
		q, _ := projeOku(dataDir, p.ID)
		n, err := pushYap(c, dataDir, g, q, hedef, bilinen)
		if err != nil {
			t.Fatalf("push: %v", err)
		}
		return n
	}
	if n := gonder(""); n != 1 {
		t.Fatalf("ilk gönderim %d nesne", n)
	}
	acik, err := sirliCoz(g.Sir, c.dosyalar[0])
	if err != nil {
		t.Fatal(err)
	}
	alan := t.TempDir()
	if err := projeKaydet(alan, Proje{ID: p.ID, GrupID: p.GrupID, Dallar: map[string]string{"ana": ""}, AktifDal: "ana"}); err != nil {
		t.Fatal(err)
	}
	if man, _, err := paketUygula(alan, p.ID, acik); err != nil || man.AlinanOlay != 1 || man.HeadHash != "" {
		t.Fatalf("uygula: %+v %v", man, err)
	}
	if k := konulariOku(alan, p.ID, g); len(k) != 1 || k[0].ID != id {
		t.Fatalf("alan tarafta konu %+v", k)
	}

	bilinen := strings.Repeat("0", 64) // daha önce senkron olmuş bir üye
	q, _ := projeOku(dataDir, p.ID)
	if _, err := pushYap(c, dataDir, g, q, hedef, bilinen); err == nil || !strings.Contains(err.Error(), "güncel") {
		t.Fatalf("yeni olay yokken: %v", err)
	}
	mustOlay(t, dataDir, p.ID, Olay{Tur: olayYorum, Hedef: id, Metin: "ek", Yazar: "biri"})
	if n := gonder(bilinen); n != 1 {
		t.Errorf("artımlı gönderim yalnızca yeni olayı taşımalı: %d", n)
	}
	if n := gonder(""); n != 2 {
		t.Errorf("tam senkron bütün olayları taşımalı: %d", n)
	}
	if len(c.dogrudan) != 0 {
		t.Errorf("yalnız olay taşıyan pakete bildirim DM'i gitmemeli: %v", c.dogrudan)
	}
	q, _ = projeOku(dataDir, p.ID)
	if _, err := olaylariGonder(c, dataDir, g, q, hedef); err == nil {
		t.Error("gönderilecek yeni olay yokken hata dönmeli")
	}
	mustOlay(t, dataDir, p.ID, Olay{Tur: olayYorum, Hedef: id, Metin: "bir daha", Yazar: "biri"})
	q, _ = projeOku(dataDir, p.ID)
	if n, err := olaylariGonder(c, dataDir, g, q, hedef); err != nil || n != 1 {
		t.Errorf("olaylariGonder: %d, %v", n, err)
	}
}

// hamOlayYaz, bir olayı denetimsiz (bir üyeden gelmiş gibi) depoya yazar.
func hamOlayYaz(t *testing.T, dataDir, projeID string, o Olay) string {
	t.Helper()
	data, _ := json.Marshal(o)
	h, err := nesneYaz(dataDir, projeID, olayNesnesi, data)
	if err != nil {
		t.Fatal(err)
	}
	if err := olaylariDizineEkle(dataDir, projeID, h); err != nil {
		t.Fatal(err)
	}
	return h
}

// TestKonuOlayiDenetle: etkisiz ya da yetkisiz olaylar yazılmadan reddedilir.
func TestKonuOlayiDenetle(t *testing.T) {
	dataDir, p, kurucu, uye, yabanci := olayGrubu(t)
	g, _ := grupOku(dataDir, p.GrupID)
	var id string
	uye.olarak(t, func() {
		id = mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "x", Yazar: "ayşe"})
	})
	konu := func() Konu { return konulariOku(dataDir, p.ID, g)[0] }
	yabanci.olarak(t, func() {
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, konu(), yabanci.peerID, Olay{Tur: olayKapat, Yazar: "y"}); err == nil {
			t.Error("yabancı kapatamamalı")
		}
	})
	uye.olarak(t, func() {
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, konu(), uye.peerID, Olay{Tur: olayYenidenAc, Yazar: "ayşe"}); err == nil || !strings.Contains(err.Error(), "zaten açık") {
			t.Errorf("açık konuyu yeniden açma: %v", err)
		}
	})
	kurucu.olarak(t, func() {
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, konu(), kurucu.peerID, Olay{Tur: olayKapat, Yazar: "kurucu"}); err != nil {
			t.Fatalf("kurucu kapatabilmeli: %v", err)
		}
	})
	if n := len(olayDizini(dataDir, p.ID)); n != 2 {
		t.Errorf("yalnız açılış ve kapatma yazılmalı, %d olay var", n)
	}
	if k := konu(); k.Durum != durumKapali || k.ID != id {
		t.Errorf("konu %+v", k)
	}
}
