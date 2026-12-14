package eklenti

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// ornekDepoKaydi, kim'in imzaladığı geçerli bir depo kaydıdır; f kaydı
// imzadan önce değiştirebilir.
func ornekDepoKaydi(t *testing.T, kim testKimligi, depo string, sira uint64, f func(*KatalogKaydi)) imzaliKayit {
	t.Helper()
	k := KatalogKaydi{Tur: katalogDepo, YazarAd: "ayşe", Depo: depo, Sira: sira, Zaman: simdi().Add(time.Duration(sira) * time.Second),
		Ad: "Web Sitesi", Aciklama: "Kişisel site", Konular: []string{"web", "go"}, Dil: "Go",
		Dallar: map[string]string{"ana": strings.Repeat("a", 64)}, Varsayilan: "ana"}
	if f != nil {
		f(&k)
	}
	var h imzaliKayit
	var err error
	kim.olarak(t, func() { h, err = katalogKaydiImzala(k) })
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// ornekIsaretKaydi, kim'in bir depoya verdiği yıldız ya da ayna kaydıdır.
func ornekIsaretKaydi(t *testing.T, kim testKimligi, tur string, a DepoAdresi, sira uint64, silindi bool) imzaliKayit {
	t.Helper()
	var h imzaliKayit
	var err error
	kim.olarak(t, func() {
		h, err = katalogKaydiImzala(KatalogKaydi{Tur: tur, Sahip: a.Sahip, Depo: a.Depo, Sira: sira, Zaman: simdi(), Silindi: silindi})
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestKatalog_ImzaliKayit(t *testing.T) {
	ayse, mehmet := yeniTestKimligi(t), yeniTestKimligi(t)
	k := katalogAc(t.TempDir(), mehmet.peerID)
	h := ornekDepoKaydi(t, ayse, "0123456789abcdef", 1, nil)

	kayit, degisti, err := k.ekle(h, simdi())
	if err != nil || !degisti || kayit.Sahip != ayse.peerID || kayit.Yazar != ayse.peerID {
		t.Fatalf("geçerli kayıt: %+v %v %v", kayit, degisti, err)
	}
	if _, _, err := k.ekle(h, simdi()); !errors.Is(err, errKatalogEski) {
		t.Fatalf("aynı kayıt yeniden: %v", err)
	}

	// Aktaran biri metni değiştiremez.
	kurcalanmis := h
	kurcalanmis.Veri = strings.Replace(h.Veri, "Web Sitesi", "Sahte Site", 1)
	if _, _, err := k.ekle(kurcalanmis, simdi()); !errors.Is(err, errKatalogImza) {
		t.Fatalf("kurcalanmış kayıt: %v", err)
	}
	// Başkası ayşe adına depo yayınlayamaz: mehmet'in imzaladığı kayıtta
	// Sahip ayşe olamaz.
	var sahte KatalogKaydi
	_ = json.Unmarshal([]byte(ornekDepoKaydi(t, mehmet, "0123456789abcdef", 9, nil).Veri), &sahte)
	if sahte.Sahip != mehmet.peerID {
		t.Fatalf("imzalayan kendi deposunun sahibi olmalı: %+v", sahte)
	}
	elle := h
	var icerik map[string]any
	_ = json.Unmarshal([]byte(elle.Veri), &icerik)
	icerik["yazar"] = mehmet.peerID
	b, _ := json.Marshal(icerik)
	elle.Veri = string(b)
	if _, _, err := k.ekle(elle, simdi()); err == nil {
		t.Fatal("başkasının yazar olarak yazıldığı kayıt kabul edildi")
	}

	// Yeni sıra eskinin yerine geçer; eskisi geri dönemez.
	yeni := ornekDepoKaydi(t, ayse, "0123456789abcdef", 2, func(x *KatalogKaydi) { x.Aciklama = "güncel" })
	if _, degisti, err := k.ekle(yeni, simdi()); err != nil || !degisti {
		t.Fatalf("yeni sıra: %v", err)
	}
	if _, _, err := k.ekle(h, simdi()); !errors.Is(err, errKatalogEski) {
		t.Fatalf("eski sıra geri döndü: %v", err)
	}
	if d := k.depolar("", siralaEtkinlik); len(d) != 1 || d[0].K.Aciklama != "güncel" {
		t.Fatalf("depolar %+v", d)
	}

	// İleri bir sürüm alan eklese de imza doğrulanır ve kayıt okunur.
	var ileri map[string]any
	_ = json.Unmarshal([]byte(ornekDepoKaydi(t, ayse, "fedcba9876543210", 1, nil).Veri), &ileri)
	ileri["gelecek_alan"] = "x"
	ileriVeri, _ := json.Marshal(ileri)
	var ileriImza imzaliKayit
	ayse.olarak(t, func() {
		_, imza := veriImzala(func(string) []byte { return ileriVeri })
		ileriImza = imzaliKayit{Veri: string(ileriVeri), Imza: imza}
	})
	if _, _, err := k.ekle(ileriImza, simdi()); err != nil {
		t.Fatalf("bilinmeyen alanlı kayıt: %v", err)
	}
}

func TestKatalog_BicimDenetimi(t *testing.T) {
	ayse := yeniTestKimligi(t)
	k := katalogAc(t.TempDir(), "")
	hatali := map[string]func(*KatalogKaydi){
		"bos-ad":            func(x *KatalogKaydi) { x.Ad = "  " },
		"uzun-ad":           func(x *KatalogKaydi) { x.Ad = strings.Repeat("a", 65) },
		"denetim-karakteri": func(x *KatalogKaydi) { x.Ad = "a\x1b[31mb" },
		"yon-karakteri":     func(x *KatalogKaydi) { x.Aciklama = "tamam‮gnp.exe" },
		"satir-sonu":        func(x *KatalogKaydi) { x.Aciklama = "bir\niki" },
		"cok-konu":          func(x *KatalogKaydi) { x.Konular = strings.Fields("a b c d e f g h i") },
		"buyuk-harf-konu":   func(x *KatalogKaydi) { x.Konular = []string{"Web"} },
		"varsayilan-yok":    func(x *KatalogKaydi) { x.Varsayilan = "yok" },
		"bozuk-dal": func(x *KatalogKaydi) {
			x.Dallar = map[string]string{"../x": strings.Repeat("a", 64)}
			x.Varsayilan = "../x"
		},
		"bozuk-uc":       func(x *KatalogKaydi) { x.Dallar = map[string]string{"ana": "xyz"} },
		"dal-yok":        func(x *KatalogKaydi) { x.Dallar = nil },
		"kendi-kaynagi":  func(x *KatalogKaydi) { x.Kaynak = &DepoAdresi{Sahip: ayse.peerID, Depo: "0123456789abcdef"} },
		"bozuk-kaynak":   func(x *KatalogKaydi) { x.Kaynak = &DepoAdresi{Sahip: "sahte", Depo: "0123456789abcdef"} },
		"gelecek":        func(x *KatalogKaydi) { x.Zaman = simdi().Add(time.Hour) },
		"sira-sifir":     func(x *KatalogKaydi) { x.Sira = 0 },
		"bozuk-depo":     func(x *KatalogKaydi) { x.Depo = "../../etc" },
		"bilinmeyen-tur": func(x *KatalogKaydi) { x.Tur = "baska" },
	}
	for ad, f := range hatali {
		h := ornekDepoKaydi(t, ayse, "0123456789abcdef", 1, f)
		if _, _, err := k.ekle(h, simdi()); err == nil {
			t.Errorf("%s: geçersiz kayıt kabul edildi", ad)
		}
	}
	// Yıldız kaydı depo alanları taşıyamaz.
	h := ornekDepoKaydi(t, ayse, "0123456789abcdef", 1, func(x *KatalogKaydi) { x.Tur = katalogYildiz })
	if _, _, err := k.ekle(h, simdi()); err == nil {
		t.Error("depo alanlı yıldız kaydı kabul edildi")
	}
	// Silinmiş depo kaydı yalnızca kimliği taşır.
	mezar := ornekDepoKaydi(t, ayse, "0123456789abcdef", 1, func(x *KatalogKaydi) {
		*x = KatalogKaydi{Tur: katalogDepo, Depo: x.Depo, Sira: 1, Zaman: simdi(), Silindi: true}
	})
	if _, _, err := k.ekle(mezar, simdi()); err != nil {
		t.Errorf("mezar taşı: %v", err)
	}
}

func TestKatalog_Sinirlar(t *testing.T) {
	ayse, ben := yeniTestKimligi(t), yeniTestKimligi(t)
	eskiYazar, eskiToplam := katalogYazarSiniri[katalogDepo], katalogToplamSiniri
	t.Cleanup(func() { katalogYazarSiniri[katalogDepo], katalogToplamSiniri = eskiYazar, eskiToplam })
	katalogYazarSiniri[katalogDepo] = 2

	k := katalogAc(t.TempDir(), ben.peerID)
	for i, depo := range []string{"000000000000000a", "000000000000000b"} {
		if _, _, err := k.ekle(ornekDepoKaydi(t, ayse, depo, uint64(i+1), nil), simdi()); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := k.ekle(ornekDepoKaydi(t, ayse, "000000000000000c", 3, nil), simdi()); !errors.Is(err, errKatalogSinir) {
		t.Fatalf("yazar sınırı: %v", err)
	}
	// Var olan kaydın güncellemesi sınıra takılmaz.
	if _, _, err := k.ekle(ornekDepoKaydi(t, ayse, "000000000000000a", 9, nil), simdi()); err != nil {
		t.Fatalf("güncelleme: %v", err)
	}
	// Kendi kayıtların sınırsızdır.
	for i, depo := range []string{"100000000000000a", "100000000000000b", "100000000000000c"} {
		if _, _, err := k.ekle(ornekDepoKaydi(t, ben, depo, uint64(i+1), nil), simdi()); err != nil {
			t.Fatalf("kendi kaydın: %v", err)
		}
	}
	// Katalog dolunca kendi kayıtların dışındaki en eski düşer.
	katalogToplamSiniri = 5
	mehmet := yeniTestKimligi(t)
	if _, _, err := k.ekle(ornekDepoKaydi(t, mehmet, "200000000000000a", 50, nil), simdi()); err != nil {
		t.Fatal(err)
	}
	if _, ok := k.girdi(katalogDepo, ayse.peerID, DepoAdresi{Sahip: ayse.peerID, Depo: "000000000000000b"}); ok {
		t.Fatal("en eski kayıt düşmedi")
	}
	if len(k.kendiKayitlari()) != 3 {
		t.Fatal("kendi kayıtların düşmemeli")
	}
}

func TestKatalog_KaydetAcGizle(t *testing.T) {
	ayse, mehmet := yeniTestKimligi(t), yeniTestKimligi(t)
	dataDir := t.TempDir()
	k := katalogAc(dataDir, "")
	_, _, _ = k.ekle(ornekDepoKaydi(t, ayse, "000000000000000a", 1, nil), simdi())
	_, _, _ = k.ekle(ornekDepoKaydi(t, mehmet, "000000000000000b", 1, nil), simdi())
	k.gizle(mehmet.peerID)
	if err := k.kaydet(); err != nil {
		t.Fatal(err)
	}
	k2 := katalogAc(dataDir, "")
	if d := k2.depolar("", siralaEtkinlik); len(d) != 1 || d[0].K.Sahip != ayse.peerID {
		t.Fatalf("yeniden açılan katalog: %+v", d)
	}
	if g := k2.gizliler(); len(g) != 1 || g[0] != mehmet.peerID {
		t.Fatalf("gizliler %v", g)
	}
	if _, _, err := k2.ekle(ornekDepoKaydi(t, mehmet, "000000000000000c", 2, nil), simdi()); !errors.Is(err, errKatalogGizli) {
		t.Fatalf("gizlenen yazarın kaydı: %v", err)
	}
	k2.goster(mehmet.peerID)
	if _, _, err := k2.ekle(ornekDepoKaydi(t, mehmet, "000000000000000c", 2, nil), simdi()); err != nil {
		t.Fatalf("gösterilen yazar: %v", err)
	}
}

func TestKatalog_SorguSayilarMezar(t *testing.T) {
	ayse, mehmet, ben := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	k := katalogAc(t.TempDir(), ben.peerID)
	a := DepoAdresi{Sahip: ayse.peerID, Depo: "000000000000000a"}
	ekle := func(h imzaliKayit) {
		t.Helper()
		if _, _, err := k.ekle(h, simdi()); err != nil {
			t.Fatal(err)
		}
	}
	ekle(ornekDepoKaydi(t, ayse, a.Depo, 1, func(x *KatalogKaydi) {
		x.Ad, x.Konular, x.SonKayit = "Zeplin", []string{"oyun"}, simdi().Add(-time.Hour)
	}))
	ekle(ornekDepoKaydi(t, mehmet, "000000000000000b", 1, func(x *KatalogKaydi) {
		x.Ad, x.Dil, x.SonKayit, x.Kaynak = "Araba", "Rust", simdi().Add(-time.Minute), &a
	}))
	ekle(ornekIsaretKaydi(t, mehmet, katalogYildiz, a, 1, false))
	ekle(ornekIsaretKaydi(t, ben, katalogYildiz, a, 1, false))
	ekle(ornekIsaretKaydi(t, mehmet, katalogAyna, a, 1, false))

	ilk := func(sorgu, sirala string) string {
		d := k.depolar(sorgu, sirala)
		var adlar []string
		for _, o := range d {
			adlar = append(adlar, o.K.Ad)
		}
		return strings.Join(adlar, ",")
	}
	if got := ilk("", siralaEtkinlik); got != "Araba,Zeplin" {
		t.Errorf("etkinlik sırası %q", got)
	}
	if got := ilk("", siralaYildiz); got != "Zeplin,Araba" {
		t.Errorf("yıldız sırası %q", got)
	}
	if got := ilk("", siralaAd); got != "Araba,Zeplin" {
		t.Errorf("ad sırası %q", got)
	}
	if got := ilk("rust", ""); got != "Araba" {
		t.Errorf("dil araması %q", got)
	}
	if got := ilk("konu:oyun", ""); got != "Zeplin" {
		t.Errorf("konu süzgeci %q", got)
	}
	if got := ilk("AYŞE zep", ""); got != "Zeplin" {
		t.Errorf("sahip + ad araması %q", got)
	}
	o, _ := k.depoOzeti(a)
	if o.Yildiz != 2 || !o.Yildizladim || o.Ayna != 1 || o.Fork != 1 {
		t.Fatalf("sayılar %+v", o)
	}

	// Yıldızı geri alma ve depoyu gizleme mezar taşıyla olur.
	ekle(ornekIsaretKaydi(t, ben, katalogYildiz, a, 2, true))
	ekle(ornekDepoKaydi(t, ayse, a.Depo, 2, func(x *KatalogKaydi) {
		*x = KatalogKaydi{Tur: katalogDepo, Depo: x.Depo, Sira: 2, Zaman: simdi(), Silindi: true}
	}))
	if got := ilk("", ""); got != "Araba" {
		t.Errorf("gizlenen depo listede: %q", got)
	}
	if _, _, err := k.ekle(ornekDepoKaydi(t, ayse, a.Depo, 1, nil), simdi()); !errors.Is(err, errKatalogEski) {
		t.Errorf("mezar taşından eski kayıt geri döndü: %v", err)
	}
	k.temizle(simdi().Add(katalogMezarOmru + 24*time.Hour))
	if _, ok := k.girdi(katalogDepo, ayse.peerID, a); ok {
		t.Error("ömrü dolan mezar taşı düşmedi")
	}
}

func TestKatalog_Sayfa(t *testing.T) {
	ayse := yeniTestKimligi(t)
	k := katalogAc(t.TempDir(), "")
	t0 := simdi()
	for i, depo := range []string{"000000000000000a", "000000000000000b", "000000000000000c"} {
		if _, _, err := k.ekle(ornekDepoKaydi(t, ayse, depo, 1, nil), t0.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	s1, son, devam := k.sayfa(time.Time{}, 2)
	if len(s1) != 2 || !devam || !son.Equal(t0.Add(time.Second)) {
		t.Fatalf("ilk sayfa %d %v %v", len(s1), son, devam)
	}
	s2, _, devam := k.sayfa(son, 2)
	if len(s2) != 1 || devam {
		t.Fatalf("ikinci sayfa %d %v", len(s2), devam)
	}
}
