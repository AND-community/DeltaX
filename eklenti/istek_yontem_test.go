package eklenti

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// yontemKur, istekKur'un projesinde ozellik → ana isteğini açar (ozellik'e
// ikinci bir kayıt ekleyerek) ve ana dala geçer; ileri, ana'ya ayrıca bir
// kayıt eklenip eklenmeyeceğidir (false: ana ileri sarılabilir).
func yontemKur(t *testing.T, ileri bool) (dataDir string, p Proje, g Grup, ben Uye, kurucu testKimligi) {
	t.Helper()
	dataDir, p, kurucu, _, _ = istekKur(t)
	g, _ = grupOku(dataDir, p.GrupID)
	dalaKaydet(t, dataDir, p, "ozellik", "c.txt", "üç\n")
	kurucu.olarak(t, func() {
		if _, err := istekAc(dataDir, p.ID, g, "Yeni özellik", "", "ozellik", "ana", "kurucu"); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	if ileri {
		dalaKaydet(t, dataDir, p, "ana", "d.txt", "ana ilerledi\n")
	}
	return dataDir, p, g, Uye{Ad: "kurucu", PeerID: kurucu.peerID}, kurucu
}

// TestIstekYontemi_Sikistir: sıkıştırma, hedefe isteğin değişikliklerini
// taşıyan tek ebeveynli bir kayıt ekler; isteğin kayıtları hedefin geçmişine
// girmez, istek birleşir ve özeti isteğin kayıtlarını göstermeye devam eder.
func TestIstekYontemi_Sikistir(t *testing.T) {
	dataDir, p, g, ben, kurucu := yontemKur(t, true)
	anaUc := projeUcu(t, dataDir, p.ID, "ana")
	k := tekKonu(t, dataDir, p.ID, g)
	var b birlestirmeBilgisi
	kurucu.olarak(t, func() {
		var err error
		if b, err = istekBirlestir(dataDir, p.ID, g, k, ben, yontemSikistir); err != nil {
			t.Fatal(err)
		}
	})
	c, err := commitOku(dataDir, p.ID, b.yeniKayit)
	if err != nil || len(c.Ebeveynler) != 1 || c.Ebeveynler[0] != anaUc || c.Imza == "" {
		t.Fatalf("sıkıştırma kaydı %+v %v", c, err)
	}
	if projeUcu(t, dataDir, p.ID, "ana") != b.yeniKayit || atalariTopla(dataDir, p.ID, b.yeniKayit)[k.Uc] {
		t.Fatal("isteğin ucu hedefin geçmişine girdi ya da dal ilerlemedi")
	}
	beklenen := "Yeni özellik (" + konuNo(k.ID) + ")\n\n* özellik\n* c.txt"
	if c.Mesaj != beklenen {
		t.Errorf("mesaj %q, beklenen %q", c.Mesaj, beklenen)
	}
	dir := p.calismaDizini(dataDir)
	for _, yol := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		if _, err := os.Stat(filepath.Join(dir, yol)); err != nil {
			t.Errorf("%s çalışma klasöründe yok: %v", yol, err)
		}
	}
	k = tekKonu(t, dataDir, p.ID, g)
	if k.Durum != durumBirlesti || k.BirlesenKayit != b.yeniKayit {
		t.Fatalf("istek %s %s", k.Durum, k.BirlesenKayit)
	}
	q, _ := projeOku(dataDir, p.ID)
	if oz := istekOzetiCikar(dataDir, p.ID, q, k); oz.tabanBilinmiyor || len(oz.kayitlar) != 2 || len(oz.dosyalar) != 2 {
		t.Errorf("sıkıştırılmış isteğin özeti: %d kayıt %d dosya %v", len(oz.kayitlar), len(oz.dosyalar), oz.tabanBilinmiyor)
	}
}

// TestIstekYontemi_SikistirmaSorunKapatir: isteğin bir kaydının gövdesindeki
// "düzeltir #no" sıkıştırma mesajına taşınır; sorun, kayıtların kendisi
// hedefe girmese de kapanır.
func TestIstekYontemi_SikistirmaSorunKapatir(t *testing.T) {
	dataDir, p, kurucu, _, _ := istekKur(t)
	g, _ := grupOku(dataDir, p.GrupID)
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	kurucu.olarak(t, func() {
		sorun := mustOlay(t, dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "Hata", Yazar: "kurucu"})
		yazDosya(t, p.calismaDizini(dataDir), "c.txt", "üç\n")
		mesaj := "c ekle\n\nBu kayıt " + konuNo(sorun) + " sorununu düzeltir " + konuNo(sorun)
		if _, err := kayitOlustur(dataDir, p.ID, "kurucu", mesaj); err != nil {
			t.Fatal(err)
		}
		id, err := istekAc(dataDir, p.ID, g, "Düzelt", "", "ozellik", "ana", "kurucu")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
			t.Fatal(err)
		}
		var k Konu
		for _, x := range konulariOku(dataDir, p.ID, g) {
			if x.ID == id {
				k = x
			}
		}
		b, err := istekBirlestir(dataDir, p.ID, g, k, ben, yontemSikistir)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := commitOku(dataDir, p.ID, b.yeniKayit)
		if beklenen := "Düzelt (" + konuNo(id) + ")\n\n* özellik\n* c ekle\n\n  Bu kayıt " + konuNo(sorun) + " sorununu düzeltir " + konuNo(sorun); c.Mesaj != beklenen {
			t.Errorf("mesaj %q, beklenen %q", c.Mesaj, beklenen)
		}
		for _, x := range konulariOku(dataDir, p.ID, g) {
			if x.ID == sorun && x.Durum != durumKapali {
				t.Errorf("sorun kapanmadı: %s", x.Durum)
			}
		}
	})
}

// TestIstekYontemi_SikistirmaCakismasi: çakışan istek sıkıştırılamaz; dal ve
// çalışma klasörü değişmez.
func TestIstekYontemi_SikistirmaCakismasi(t *testing.T) {
	dataDir, p, g, ben, kurucu := yontemKur(t, false)
	dalaKaydet(t, dataDir, p, "ana", "c.txt", "anada başka\n")
	anaUc := projeUcu(t, dataDir, p.ID, "ana")
	kurucu.olarak(t, func() {
		_, err := istekBirlestir(dataDir, p.ID, g, tekKonu(t, dataDir, p.ID, g), ben, yontemSikistir)
		hataIcerir(t, err, "çakışıyor", "çakışan sıkıştırma")
	})
	if projeUcu(t, dataDir, p.ID, "ana") != anaUc {
		t.Error("reddedilen sıkıştırma dalı değiştirdi")
	}
	if data, _ := os.ReadFile(filepath.Join(p.calismaDizini(dataDir), "c.txt")); string(data) != "anada başka\n" {
		t.Errorf("çalışma klasörü değişti: %q", data)
	}
	if _, ok := bekleyenIslemOku(dataDir, p.ID); ok {
		t.Error("bekleyen işlem kaldı")
	}
}

// TestIstekYontemi_IleriSar: hedef ileri sarılabiliyorsa dal isteğin ucuna
// taşınır; sarılamıyorsa hiçbir şey değişmez.
func TestIstekYontemi_IleriSar(t *testing.T) {
	t.Run("sarılamaz", func(t *testing.T) {
		dataDir, p, g, ben, kurucu := yontemKur(t, true)
		anaUc := projeUcu(t, dataDir, p.ID, "ana")
		k := tekKonu(t, dataDir, p.ID, g)
		q, _ := projeOku(dataDir, p.ID)
		if istekIleriSarilirMi(dataDir, q, k) {
			t.Error("ilerlemiş hedef ileri sarılabilir sayıldı")
		}
		kurucu.olarak(t, func() {
			_, err := istekBirlestir(dataDir, p.ID, g, k, ben, yontemIleri)
			hataIcerir(t, err, "ileri sarılamaz", "ileri sarma")
		})
		if projeUcu(t, dataDir, p.ID, "ana") != anaUc || tekKonu(t, dataDir, p.ID, g).Durum != durumAcik {
			t.Error("reddedilen ileri sarma bir şey değiştirdi")
		}
	})
	t.Run("sarılır", func(t *testing.T) {
		dataDir, p, g, ben, kurucu := yontemKur(t, false)
		k := tekKonu(t, dataDir, p.ID, g)
		kurucu.olarak(t, func() {
			b, err := istekBirlestir(dataDir, p.ID, g, k, ben, yontemIleri)
			if err != nil || !b.ileriSarma || b.yeniKayit != k.Uc {
				t.Fatalf("ileri sarma %+v %v", b, err)
			}
		})
		if projeUcu(t, dataDir, p.ID, "ana") != k.Uc || tekKonu(t, dataDir, p.ID, g).Durum != durumBirlesti {
			t.Fatal("dal isteğin ucuna sarılmadı ya da istek birleşmedi")
		}
		// Bu bilgisayar ileri sarmayı hatırlar: özet çıkar.
		q, _ := projeOku(dataDir, p.ID)
		if oz := istekOzetiCikar(dataDir, p.ID, q, tekKonu(t, dataDir, p.ID, g)); oz.tabanBilinmiyor || len(oz.kayitlar) != 2 {
			t.Errorf("ileri sarılan isteğin özeti: %+v", oz)
		}
	})
}

// TestIstekYontemi_SikistirmaSonradanTaninir: birleşti olayı yazılmadan
// (ör. imza yokken ya da kaydı başka bir üye çektiğinde) hedefe giren
// sıkıştırma kaydı, istekleriEsle'de mesajındaki numaradan ve ağacından
// tanınır; mesajı aynı ama ağacı değiştirilmiş kayıt tanınmaz.
func TestIstekYontemi_SikistirmaSonradanTaninir(t *testing.T) {
	dataDir, p, g, ben, kurucu := yontemKur(t, true)
	k := tekKonu(t, dataDir, p.ID, g)
	anaUc := projeUcu(t, dataDir, p.ID, "ana")

	if err := dalOlusturIslemi(dataDir, p.ID, "sahte", anaUc); err != nil {
		t.Fatal(err)
	}
	dalaKaydet(t, dataDir, p, "sahte", "b.txt", "yeni\n")
	yazDosya(t, p.calismaDizini(dataDir), "c.txt", "üç\n")
	yazDosya(t, p.calismaDizini(dataDir), "x.txt", "gizli\n")
	sahte, err := kayitOlustur(dataDir, p.ID, "kurucu", "Yeni özellik ("+konuNo(k.ID)+")")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sikistirmaKaydiBul(dataDir, p.ID, sahte.hash, k); ok {
		t.Error("ağacı değiştirilmiş kayıt sıkıştırma sayıldı")
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}

	var b birlestirmeBilgisi
	kurucu.olarak(t, func() {
		var err error
		if b, err = istekSikistir(dataDir, p.ID, k, "kurucu"); err != nil {
			t.Fatal(err)
		}
		if tekKonu(t, dataDir, p.ID, g).Durum != durumAcik {
			t.Fatal("olay yazılmadan istek birleşti")
		}
		if n := istekleriEsle(dataDir, p.ID, g, ben); n != 1 {
			t.Errorf("istekleriEsle %d", n)
		}
	})
	if k := tekKonu(t, dataDir, p.ID, g); k.Durum != durumBirlesti || k.BirlesenKayit != b.yeniKayit {
		t.Fatalf("sıkıştırma tanınmadı: %s %s", k.Durum, k.BirlesenKayit)
	}
}

// TestDalKorumasi_Sikistirma: onaylı istek korunan dala sıkıştırılarak ve
// ileri sarılarak girebilir; o kaydı taşıyan uç başka üyelerde de kabul
// edilir. Onaysız isteğin sıkıştırması girmez.
func TestDalKorumasi_Sikistirma(t *testing.T) {
	dataDir, p, g, kurucu, uye, _ := korumaKur(t, DalKurali{Onay: 1})
	dalaKaydet(t, dataDir, p, "ozellik", "c.txt", "üç\n")
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	uye.olarak(t, func() {
		if _, err := istekAc(dataDir, p.ID, g, "Özellik", "", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	anaUc := projeUcu(t, dataDir, p.ID, "ana")
	kurucu.olarak(t, func() {
		k := tekKonu(t, dataDir, p.ID, g)
		_, err := istekBirlestir(dataDir, p.ID, g, k, ben, yontemSikistir)
		hataIcerir(t, err, "0/1", "onaysız sıkıştırma")
		// Onay engeli aşılsa da (ör. eski bir sürüm) kayıt korumaya takılır.
		_, err = istekSikistir(dataDir, p.ID, k, "kurucu")
		hataIcerir(t, err, "onaylı bir birleştirme isteği olmadan", "onaysız isteğin sıkıştırması")
		if projeUcu(t, dataDir, p.ID, "ana") != anaUc {
			t.Fatal("reddedilen sıkıştırma dalı değiştirdi")
		}
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, k, kurucu.peerID, Olay{Tur: olayOnay, Yazar: "kurucu"}); err != nil {
			t.Fatal(err)
		}
		if _, err := istekBirlestir(dataDir, p.ID, g, tekKonu(t, dataDir, p.ID, g), ben, yontemSikistir); err != nil {
			t.Fatalf("onaylı sıkıştırma: %v", err)
		}
	})
	sikistirma := projeUcu(t, dataDir, p.ID, "ana")
	q, _ := projeOku(dataDir, p.ID)
	if err := dalKorumaDenetle(dataDir, q, g, "ana", anaUc, sikistirma); err != nil {
		t.Errorf("başka üyede sıkıştırma kaydını taşıyan uç: %v", err)
	}
	// Onaylı isteğin ucuna ileri sarma da kabul edilir.
	if err := dalKorumaDenetle(dataDir, q, g, "ana", anaUc, tekKonu(t, dataDir, p.ID, g).Uc); err != nil {
		t.Errorf("onaylı isteğe ileri sarma: %v", err)
	}
}

// TestCLI_IstekYontemi: deltax istek birlestir --sikistir / --ileri /
// --yontem.
func TestCLI_IstekYontemi(t *testing.T) {
	dataDir, klasor, p := cliSorunKur(t)
	yazDosya(t, klasor, "a.txt", "bir\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "ilk")
	cliTamam(t, dataDir, klasor, "gec", "-c", "ozellik")
	yazDosya(t, klasor, "b.txt", "yeni\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "özellik")
	cliTamam(t, dataDir, klasor, "istek", "ac", "Yeni")
	g, _ := grupOku(dataDir, p.GrupID)
	no := konuNo(konulariOku(dataDir, p.ID, g)[0].ID)
	cliTamam(t, dataDir, klasor, "gec", "ana")
	yazDosya(t, klasor, "c.txt", "ana\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "ana ilerledi")

	if _, h, kod := cli(t, dataDir, klasor, "istek", "birlestir", no, "--ileri", "--sikistir"); kod == 0 || !strings.Contains(h, "tek bir birleştirme yöntemi") {
		t.Errorf("iki yöntem birden: %d %q", kod, h)
	}
	if _, h, kod := cli(t, dataDir, klasor, "istek", "birlestir", no, "--yontem", "rebase"); kod == 0 || !strings.Contains(h, "bilinmeyen birleştirme yöntemi") {
		t.Errorf("bilinmeyen yöntem: %d %q", kod, h)
	}
	if _, h, kod := cli(t, dataDir, klasor, "istek", "birlestir", no, "--ff-only"); kod == 0 || !strings.Contains(h, "ileri sarılamaz") {
		t.Errorf("ileri sarılamayan hedef: %d %q", kod, h)
	}
	icerir(t, cliTamam(t, dataDir, klasor, "pr", "merge", no, "--squash"), "sıkıştırılarak birleştirildi")
	if k := konulariOku(dataDir, p.ID, g)[0]; k.Durum != durumBirlesti {
		t.Errorf("sıkıştırılan istek birleşmedi: %s", k.Durum)
	}
	icerir(t, cliTamam(t, dataDir, klasor, "log"), "Yeni ("+no+")")
}

// TestIstekYontemEkrani: terminalde b yöntem seçimini açar; ileri sarılamayan
// hedefte ileri sarma seçilemez; seçilen yöntemle birleşir ve hatırlanır.
func TestIstekYontemEkrani(t *testing.T) {
	m, _, _ := ornekProje(t, 120, 40)
	testImzalayicisi(t)
	ornekIstekEkle(t, m)
	peerID := testImzalayicisi(t)
	m.identity.PeerID = peerID
	g := *m.aktifGrup
	g.uyeEkleGuncelle(Uye{Ad: "ben", PeerID: peerID})
	if err := grupKaydet(m.dataDir, g); err != nil {
		t.Fatal(err)
	}
	m.aktifGrup = &g
	// Çalışma klasörü ana'nın son kaydına döner, ana bir kayıt ilerler.
	calisma := m.calismaDir()
	yazDosya(t, calisma, "stil.css", "body{}\n")
	if err := os.Remove(filepath.Join(calisma, "yeni.js")); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, calisma, "z.txt", "ana ilerledi\n")
	if _, err := kayitOlustur(m.dataDir, m.aktifProje.ID, "ben", "ana ilerledi"); err != nil {
		t.Fatal(err)
	}

	m = bas(t, m, "i", "enter", "b")
	if m.ekran != ekIstekYontem {
		t.Fatalf("yöntem ekranı açılmadı: %v (%s)", m.ekran, m.notice)
	}
	if ekran := ekranMetni(t, m); !strings.Contains(ekran, "Sıkıştırarak birleştir") || !strings.Contains(ekran, "isteğin kaynağında olmayan kayıtlar var") {
		t.Errorf("yöntem ekranı:\n%s", ekran)
	}
	m = bas(t, m, "down", "down", "enter")
	if m.ekran != ekIstekYontem || !m.isErr {
		t.Errorf("ileri sarma seçilebildi: %v %q", m.ekran, m.notice)
	}
	m = bas(t, m, "up", "enter")
	if k, _ := m.acikSorun(); m.ekran != ekIstek || k.Durum != durumBirlesti || !strings.Contains(m.notice, "sıkıştırılarak birleştirildi") {
		t.Fatalf("sıkıştırma: ekran %v, durum %s, %q", m.ekran, k.Durum, m.notice)
	}
	if m.sorun.yontem != yontemSikistir {
		t.Errorf("seçilen yöntem hatırlanmadı: %q", m.sorun.yontem)
	}
}
