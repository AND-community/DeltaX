package eklenti

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// istekKur, ana dalda bir kaydı ve ozellik dalında bir kaydı olan bir proje
// kurar (etkin dal: ozellik).
func istekKur(t *testing.T) (dataDir string, p Proje, kurucu, uye, yabanci testKimligi) {
	t.Helper()
	dataDir, p, kurucu, uye, yabanci = olayGrubu(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "bir\niki\n")
	mustKayit(t, dataDir, p.ID, "ilk")
	if err := dalOlusturIslemi(dataDir, p.ID, "ozellik", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "ozellik"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "b.txt", "yeni\n")
	mustKayit(t, dataDir, p.ID, "özellik")
	return dataDir, p, kurucu, uye, yabanci
}

func tekKonu(t *testing.T, dataDir, projeID string, g Grup) Konu {
	t.Helper()
	k := konulariOku(dataDir, projeID, g)
	if len(k) != 1 {
		t.Fatalf("%d konu", len(k))
	}
	return k[0]
}

// TestIstekYasami: istek açılır, onaylanır, kaynak dal ilerleyince güncellenir
// (onaylar düşer), hedef dala geçince birleştirilir.
func TestIstekYasami(t *testing.T) {
	dataDir, p, kurucu, uye, _ := istekKur(t)
	g, _ := grupOku(dataDir, p.GrupID)
	ayse := Uye{Ad: "ayşe", PeerID: uye.peerID}
	var id string
	uye.olarak(t, func() {
		var err error
		if _, err = istekAc(dataDir, p.ID, g, "x", "", "ana", "ana", "ayşe"); err == nil {
			t.Error("aynı dala istek açılmamalı")
		}
		if _, err = istekAc(dataDir, p.ID, g, "x", "", "yok", "ana", "ayşe"); err == nil {
			t.Error("bilinmeyen dal")
		}
		if id, err = istekAc(dataDir, p.ID, g, "Özellik", "açıklama", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
		if _, err = istekAc(dataDir, p.ID, g, "yine", "", "ozellik", "ana", "ayşe"); err == nil || !strings.Contains(err.Error(), "zaten açık") {
			t.Errorf("ikinci istek: %v", err)
		}
	})
	q, _ := projeOku(dataDir, p.ID)
	k := tekKonu(t, dataDir, p.ID, g)
	if k.ID != id || k.Tur != olayIstek || k.KaynakDal != "ozellik" || k.HedefDal != "ana" || k.Uc != q.Dallar["ozellik"] {
		t.Fatalf("istek %+v", k)
	}
	oz := istekOzetiCikar(dataDir, p.ID, q, k)
	if oz.eksik || len(oz.kayitlar) != 1 || len(oz.dosyalar) != 1 || oz.dosyalar[0] != (DosyaDegisikligi{"b.txt", '+'}) || oz.taban != q.Dallar["ana"] {
		t.Fatalf("özet %+v", oz)
	}
	if satirlar, err := kayitlarArasiDosyaFarki(dataDir, p.ID, oz.taban, k.Uc, "b.txt"); err != nil || len(satirlar) != 1 || satirlar[0].Tip != '+' {
		t.Errorf("fark %+v %v", satirlar, err)
	}

	uye.olarak(t, func() {
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, k, uye.peerID, Olay{Tur: olayOnay, Yazar: "ayşe"}); err == nil || !strings.Contains(err.Error(), "kendi") {
			t.Errorf("kendi isteğini onaylama: %v", err)
		}
	})
	kurucu.olarak(t, func() {
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, k, kurucu.peerID, Olay{Tur: olayOnay, Yazar: "kurucu"}); err != nil {
			t.Fatal(err)
		}
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, tekKonu(t, dataDir, p.ID, g), kurucu.peerID, Olay{Tur: olayOnay, Yazar: "kurucu"}); err == nil {
			t.Error("ikinci onay")
		}
	})
	if k := tekKonu(t, dataDir, p.ID, g); len(k.Onaylayanlar) != 1 || k.Onaylayanlar[0] != kurucu.peerID {
		t.Fatalf("onaylar %v", k.Onaylayanlar)
	}

	// Kaynak dal ilerler: isteği açanın makinesinde istek güncellenir.
	yazDosya(t, p.calismaDizini(dataDir), "c.txt", "üç\n")
	yeniUc := mustKayit(t, dataDir, p.ID, "ek")
	uye.olarak(t, func() {
		if n := istekleriEsle(dataDir, p.ID, g, ayse); n != 1 {
			t.Errorf("eşleme %d", n)
		}
	})
	if k := tekKonu(t, dataDir, p.ID, g); k.Uc != yeniUc || len(k.Onaylayanlar) != 0 || k.Durum != durumAcik {
		t.Fatalf("güncelleme %+v", k)
	}

	kurucu.olarak(t, func() {
		ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
		if _, err := istekBirlestir(dataDir, p.ID, g, tekKonu(t, dataDir, p.ID, g), ben, yontemKayit); err == nil || !strings.Contains(err.Error(), "hedef dal") {
			t.Errorf("hedef dalda değilken: %v", err)
		}
		if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
			t.Fatal(err)
		}
		// ana ileri sarılabilir; istek yine de birleştirme kaydıyla birleşir
		// (GitHub'daki "Merge pull request" gibi): isteğin değişiklikleri
		// birleştikten sonra da her üyede görünür.
		b, err := istekBirlestir(dataDir, p.ID, g, tekKonu(t, dataDir, p.ID, g), ben, yontemKayit)
		if err != nil || b.ileriSarma || len(b.catismalar) != 0 {
			t.Fatalf("birleştirme %+v %v", b, err)
		}
	})
	q, _ = projeOku(dataDir, p.ID)
	k = tekKonu(t, dataDir, p.ID, g)
	if k.Durum != durumBirlesti || k.BirlesenKayit != q.Dallar["ana"] {
		t.Fatalf("birleşti %+v", k)
	}
	if c, err := commitOku(dataDir, p.ID, k.BirlesenKayit); err != nil || len(c.Ebeveynler) != 2 || c.Ebeveynler[1] != yeniUc {
		t.Fatalf("birleştirme kaydı %+v %v", c, err)
	}
	if _, err := os.Stat(filepath.Join(p.calismaDizini(dataDir), "c.txt")); err != nil {
		t.Errorf("birleştirilen dosya çalışma klasöründe yok: %v", err)
	}
	if oz := istekOzetiCikar(dataDir, p.ID, q, k); len(oz.kayitlar) != 2 || len(oz.dosyalar) != 2 {
		t.Errorf("birleşmiş isteğin özeti %+v", oz)
	}
}

// TestBirlesmisIstek_ElleIleriSarma: isteğin dalı istek ekranından değil
// dal birleştirmesiyle ileri sarılarak alınırsa birleştirme kaydı yoktur;
// özet, ileri sarmayı yapan bilgisayarın ileri sarma kaydından çıkar. Kayıt
// yoksa (eski sürüm, başka bir üye) hedef bilinmez: özet boştur ama istek
// "dosya değiştirmiyor" sayılmaz.
func TestBirlesmisIstek_ElleIleriSarma(t *testing.T) {
	dataDir, p, kurucu, uye, _ := istekKur(t)
	g, _ := grupOku(dataDir, p.GrupID)
	uye.olarak(t, func() {
		if _, err := istekAc(dataDir, p.ID, g, "Özellik", "", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	kurucu.olarak(t, func() {
		if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
			t.Fatal(err)
		}
		q, _ := projeOku(dataDir, p.ID)
		if b, err := birlestirIslemi(dataDir, p.ID, q.Dallar["ozellik"], "kurucu", "ozellik"); err != nil || !b.ileriSarma {
			t.Fatalf("ileri sarma bekleniyordu: %+v %v", b, err)
		}
		if n := istekleriEsle(dataDir, p.ID, g, ben); n != 1 {
			t.Fatalf("eşleme %d", n)
		}
	})
	q, _ := projeOku(dataDir, p.ID)
	k := tekKonu(t, dataDir, p.ID, g)
	if k.Durum != durumBirlesti {
		t.Fatalf("birleşti %+v", k)
	}
	oz := istekOzetiCikar(dataDir, p.ID, q, k)
	if oz.tabanBilinmiyor || len(oz.kayitlar) != 1 || len(oz.dosyalar) != 1 || oz.dosyalar[0] != (DosyaDegisikligi{"b.txt", '+'}) {
		t.Fatalf("özet %+v", oz)
	}
	if err := os.Remove(ileriSarmaYolu(dataDir, p.ID)); err != nil {
		t.Fatal(err)
	}
	if oz := istekOzetiCikar(dataDir, p.ID, q, k); !oz.tabanBilinmiyor || len(oz.kayitlar) != 0 || len(oz.dosyalar) != 0 {
		t.Fatalf("kayıtsız özet %+v", oz)
	}
}

// TestBirlesmisIstek_SonrakiKayittan: istek birleştirme kaydından sonra
// fark edilirse (birleşti olayının kaydı birleştirmeden sonraki bir kayıt)
// özet yine birleştirme kaydının ilk ebeveynine göre çıkar.
func TestBirlesmisIstek_SonrakiKayittan(t *testing.T) {
	dataDir, p, kurucu, uye, _ := istekKur(t)
	g, _ := grupOku(dataDir, p.GrupID)
	dir := p.calismaDizini(dataDir)
	uye.olarak(t, func() {
		if _, err := istekAc(dataDir, p.ID, g, "Özellik", "", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	kurucu.olarak(t, func() {
		if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
			t.Fatal(err)
		}
		yazDosya(t, dir, "d.txt", "anada\n")
		mustKayit(t, dataDir, p.ID, "anada d")
		q, _ := projeOku(dataDir, p.ID)
		if b, err := birlestirIslemi(dataDir, p.ID, q.Dallar["ozellik"], "kurucu", "ozellik"); err != nil || b.ileriSarma {
			t.Fatalf("birleştirme %+v %v", b, err)
		}
		yazDosya(t, dir, "e.txt", "sonra\n")
		mustKayit(t, dataDir, p.ID, "sonra")
		if n := istekleriEsle(dataDir, p.ID, g, ben); n != 1 {
			t.Fatalf("eşleme %d", n)
		}
	})
	q, _ := projeOku(dataDir, p.ID)
	k := tekKonu(t, dataDir, p.ID, g)
	if k.Durum != durumBirlesti || k.BirlesenKayit != q.Dallar["ana"] {
		t.Fatalf("birleşti %+v", k)
	}
	oz := istekOzetiCikar(dataDir, p.ID, q, k)
	if len(oz.kayitlar) != 1 || len(oz.dosyalar) != 1 || oz.dosyalar[0] != (DosyaDegisikligi{"b.txt", '+'}) {
		t.Fatalf("özet %+v", oz)
	}
}

// TestIstekCakismaliBirlestirme: çakışmada istek açık kalır; çakışma çözülüp
// kaydedilince eşleme isteği birleşmiş yapar ve özet birleştirme kaydının ilk
// ebeveynine göre çıkar.
func TestIstekCakismaliBirlestirme(t *testing.T) {
	dataDir, p, kurucu, uye, _ := istekKur(t)
	g, _ := grupOku(dataDir, p.GrupID)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "bir\nözellikte\n")
	mustKayit(t, dataDir, p.ID, "özellikte a")
	uye.olarak(t, func() {
		if _, err := istekAc(dataDir, p.ID, g, "Çakışan", "", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "a.txt", "bir\nanada\n")
	mustKayit(t, dataDir, p.ID, "anada a")
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	kurucu.olarak(t, func() {
		b, err := istekBirlestir(dataDir, p.ID, g, tekKonu(t, dataDir, p.ID, g), ben, yontemKayit)
		if err != nil || len(b.catismalar) != 1 {
			t.Fatalf("%+v %v", b, err)
		}
		if k := tekKonu(t, dataDir, p.ID, g); k.Durum != durumAcik {
			t.Fatalf("çakışmada istek açık kalmalı: %s", k.Durum)
		}
		yazDosya(t, dir, "a.txt", "bir\nikisi de\n")
		mustKayit(t, dataDir, p.ID, "")
		if n := istekleriEsle(dataDir, p.ID, g, ben); n != 1 {
			t.Fatalf("eşleme %d", n)
		}
	})
	k := tekKonu(t, dataDir, p.ID, g)
	q, _ := projeOku(dataDir, p.ID)
	if k.Durum != durumBirlesti || k.BirlesenKayit != q.Dallar["ana"] {
		t.Fatalf("birleşti %+v", k)
	}
	if oz := istekOzetiCikar(dataDir, p.ID, q, k); len(oz.kayitlar) != 2 || len(oz.dosyalar) != 2 {
		t.Errorf("birleşmiş isteğin özeti %+v", oz)
	}
}

// TestIstekKayitlariPaketleGider: isteğin kayıtları olayla birlikte gider;
// inceleyen tarafta özet çıkar, aynı uç ikinci kez gönderilmez.
func TestIstekKayitlariPaketleGider(t *testing.T) {
	dataDir, p, kurucu, uye, _ := istekKur(t)
	g, _ := grupOku(dataDir, p.GrupID)
	uye.olarak(t, func() {
		if _, err := istekAc(dataDir, p.ID, g, "Özellik", "", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	c := &dosyaYakalayan{}
	hedef := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	q, _ := projeOku(dataDir, p.ID)
	if _, err := olaylariGonder(c, dataDir, g, q, hedef); err != nil {
		t.Fatal(err)
	}
	acik, err := sirliCoz(g.Sir, c.dosyalar[0])
	if err != nil {
		t.Fatal(err)
	}
	alan := t.TempDir()
	if err := projeKaydet(alan, Proje{ID: p.ID, GrupID: p.GrupID, Dallar: map[string]string{"ana": ""}, AktifDal: "ana"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := paketUygula(alan, p.ID, acik); err != nil {
		t.Fatal(err)
	}
	ap, _ := projeOku(alan, p.ID)
	k := tekKonu(t, alan, p.ID, g)
	if oz := istekOzetiCikar(alan, p.ID, ap, k); oz.eksik || len(oz.kayitlar) != 2 || len(oz.dosyalar) != 2 {
		t.Fatalf("alan tarafta özet %+v", oz)
	}
	if d, _ := depoyuDogrula(alan, p.ID); len(d.sorunlar) != 0 {
		t.Errorf("alan depo: %v", d.sorunlar)
	}
	// Aynı uç ve olay ikinci gönderimde yeniden gitmez.
	q, _ = projeOku(dataDir, p.ID)
	if n, err := pushYap(c, dataDir, g, q, hedef, q.Dallar[q.AktifDal]); err == nil || !strings.Contains(err.Error(), "güncel") {
		t.Errorf("ikinci gönderim %d nesne, %v", n, err)
	}
}

// TestImzasizIstekOnaylanamaz: imzasız isteğin açanı doğrulanamaz; onay
// sayılsaydı açan kendi isteğini onaylayabilirdi.
func TestImzasizIstekOnaylanamaz(t *testing.T) {
	dataDir, p, kurucu, _, _ := istekKur(t)
	g, _ := grupOku(dataDir, p.GrupID)
	if _, err := istekAc(dataDir, p.ID, g, "İmzasız", "", "ozellik", "ana", "kurucu"); err != nil {
		t.Fatal(err)
	}
	k := tekKonu(t, dataDir, p.ID, g)
	if k.Imza == imzaGecerli || k.YazarPeer != "" {
		t.Fatalf("istek imzasız olmalı: %+v", k)
	}
	kurucu.olarak(t, func() {
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, k, kurucu.peerID, Olay{Tur: olayOnay, Yazar: "kurucu"}); err == nil || !strings.Contains(err.Error(), "imzasız") {
			t.Errorf("imzasız istek onaylandı: %v", err)
		}
		// Ön denetimi atlayan (eski sürümden gelen) imzalı onay da sayılmaz.
		if _, err := olayEkle(dataDir, p.ID, Olay{Tur: olayOnay, Hedef: k.ID, Yazar: "kurucu"}); err != nil {
			t.Fatal(err)
		}
	})
	if k := tekKonu(t, dataDir, p.ID, g); len(k.Onaylayanlar) != 0 {
		t.Errorf("onaylar %v", k.Onaylayanlar)
	}
}
