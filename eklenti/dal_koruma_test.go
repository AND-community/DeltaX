package eklenti

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/pluginapi"
)

// korumaKur, istekKur'un projesinde ana dalı kuralla korur ve ana dala geçer.
func korumaKur(t *testing.T, kural DalKurali) (dataDir string, p Proje, g Grup, kurucu, uye, yabanci testKimligi) {
	t.Helper()
	dataDir, p, kurucu, uye, yabanci = istekKur(t)
	g, err := grupOku(dataDir, p.GrupID)
	if err != nil {
		t.Fatal(err)
	}
	kural.Proje, kural.Dal = p.ID, "ana"
	if g, err = dalKuraliKoy(dataDir, g, Uye{Ad: "kurucu", PeerID: kurucu.peerID}, kural); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	return dataDir, p, g, kurucu, uye, yabanci
}

func hataIcerir(t *testing.T, err error, parca, ne string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), parca) {
		t.Errorf("%s: %q içeren hata bekleniyordu, geldi: %v", ne, parca, err)
	}
}

// dalaKaydet, dal'a geçip bir dosya yazar ve kaydeder; kaydın hash'idir.
func dalaKaydet(t *testing.T, dataDir string, p Proje, dal, yol, icerik string) string {
	t.Helper()
	if q, _ := projeOku(dataDir, p.ID); q.AktifDal != dal {
		if _, err := dalaGecIslemi(dataDir, p.ID, dal); err != nil {
			t.Fatal(err)
		}
	}
	yazDosya(t, p.calismaDizini(dataDir), yol, icerik)
	return mustKayit(t, dataDir, p.ID, yol)
}

// TestDalKorumasi_DogrudanDegisiklikEngellenir: korunan dala doğrudan kayıt,
// kayıt uygulama, düzeltme ve istek dışı birleştirme girmez; dal silinmez.
// Engellenen işlemler dala ve çalışma klasörüne dokunmaz.
func TestDalKorumasi_DogrudanDegisiklikEngellenir(t *testing.T) {
	dataDir, p, g, _, uye, _ := korumaKur(t, DalKurali{Istek: true})
	if _, err := dalKuraliKoy(dataDir, g, Uye{Ad: "ayşe", PeerID: uye.peerID}, DalKurali{Proje: p.ID, Dal: "ozellik"}); err == nil {
		t.Error("yönetici olmayan üye dal koruması koydu")
	}
	q, _ := projeOku(dataDir, p.ID)
	anaUc, ozellikUc := q.Dallar["ana"], q.Dallar["ozellik"]
	dir := p.calismaDizini(dataDir)

	yazDosya(t, dir, "c.txt", "doğrudan\n")
	_, err := kayitOlustur(dataDir, p.ID, "ayşe", "doğrudan")
	hataIcerir(t, err, "korumalı", "doğrudan kayıt")
	if err := os.Remove(filepath.Join(dir, "c.txt")); err != nil {
		t.Fatal(err)
	}
	_, err = kayitUygulaIslemi(dataDir, p.ID, ozellikUc, "ayşe", false)
	hataIcerir(t, err, "korumalı", "kayıt uygulama")
	_, err = kayitDuzelt(dataDir, p.ID, "ayşe", "yeni mesaj", true)
	hataIcerir(t, err, "yeniden yazılamaz", "düzeltme")
	_, err = birlestirIslemi(dataDir, p.ID, ozellikUc, "ayşe", "ozellik")
	hataIcerir(t, err, "onaylı bir birleştirme isteği olmadan", "istek dışı birleştirme")
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); err == nil {
		t.Error("reddedilen birleştirme çalışma klasörüne dosya yazdı")
	}
	if uc := projeUcu(t, dataDir, p.ID, "ana"); uc != anaUc {
		t.Fatalf("korunan dal değişti: %s → %s", anaUc, uc)
	}

	if _, err := dalaGecIslemi(dataDir, p.ID, "ozellik"); err != nil {
		t.Fatal(err)
	}
	hataIcerir(t, dalSilIslemi(dataDir, p.ID, "ana"), "silinemez", "dal silme")
	// Korumasız dal serbesttir.
	yazDosya(t, dir, "d.txt", "serbest\n")
	mustKayit(t, dataDir, p.ID, "serbest")
}

// TestDalKorumasi_OnayliIstekBirlesir: onay isteyen dala istek yeterince
// onaylanmadan birleşmez; onaydan sonra birleştirme kaydıyla birleşir.
func TestDalKorumasi_OnayliIstekBirlesir(t *testing.T) {
	dataDir, p, g, kurucu, uye, _ := korumaKur(t, DalKurali{Onay: 1})
	if k, _ := g.dalKurali(p.ID, "ana"); !k.Istek || !k.istekZorunlu() {
		t.Fatalf("onay isteyen kural istek de istemeli: %+v", k)
	}
	uye.olarak(t, func() {
		if _, err := istekAc(dataDir, p.ID, g, "Özellik", "", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	kurucu.olarak(t, func() {
		k := tekKonu(t, dataDir, p.ID, g)
		if metin, yeterli := istekOnayDurumu(g, p.ID, k); yeterli || metin != "Gereken onaylar: 0/1" {
			t.Errorf("onay durumu %q %v", metin, yeterli)
		}
		_, err := istekBirlestir(dataDir, p.ID, g, k, ben, yontemKayit)
		hataIcerir(t, err, "0/1", "onaysız birleştirme")
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, k, kurucu.peerID, Olay{Tur: olayOnay, Yazar: "kurucu"}); err != nil {
			t.Fatal(err)
		}
		k = tekKonu(t, dataDir, p.ID, g)
		if _, yeterli := istekOnayDurumu(g, p.ID, k); !yeterli {
			t.Error("onaydan sonra yeterli olmalı")
		}
		if b, err := istekBirlestir(dataDir, p.ID, g, k, ben, yontemKayit); err != nil || b.ileriSarma {
			t.Fatalf("onaylı birleştirme %+v %v", b, err)
		}
	})
	k := tekKonu(t, dataDir, p.ID, g)
	if c, err := commitOku(dataDir, p.ID, projeUcu(t, dataDir, p.ID, "ana")); err != nil || len(c.Ebeveynler) != 2 || c.Ebeveynler[1] != k.Uc || k.Durum != durumBirlesti {
		t.Fatalf("birleştirme kaydı %+v %v; istek %s", c, err, k.Durum)
	}
	if _, err := os.Stat(filepath.Join(p.calismaDizini(dataDir), "b.txt")); err != nil {
		t.Errorf("birleşen dosya çalışma klasöründe yok: %v", err)
	}
}

// TestDalKorumasi_UyedenGelenUc: bir üyeden gelen uç, korunan dala yalnızca
// onaylı isteklerle gelen kayıtları taşıyorsa alınır: isteğin birleştirme
// kaydı (ileri sarılarak) ve iki üyenin ayrı ayrı birleştirdiği isteklerin
// buluşması (kendiliğinden birleştirme kaydı) alınır; doğrudan kayıt ve elle
// değiştirilmiş birleştirme kaydı alınmaz.
func TestDalKorumasi_UyedenGelenUc(t *testing.T) {
	dataDir, p, g, kurucu, uye, _ := korumaKur(t, DalKurali{Istek: true})
	anaUc := projeUcu(t, dataDir, p.ID, "ana")
	istekAcan := func(kaynak string) Konu {
		t.Helper()
		var id string
		uye.olarak(t, func() {
			var err error
			if id, err = istekAc(dataDir, p.ID, g, kaynak, "", kaynak, "ana", "ayşe"); err != nil {
				t.Fatal(err)
			}
		})
		for _, k := range konulariOku(dataDir, p.ID, g) {
			if k.ID == id {
				return k
			}
		}
		t.Fatal("istek yok")
		return Konu{}
	}
	// uyeninBirlestirmesi, bir üyenin kendi ana dalında isteği
	// birleştirmesinin benzeridir: anaUc'tan açılan bir dalda birleştirme kaydı.
	uyeninBirlestirmesi := func(dal, uc string) string {
		t.Helper()
		if err := dalOlusturIslemi(dataDir, p.ID, dal, anaUc); err != nil {
			t.Fatal(err)
		}
		if _, err := dalaGecIslemi(dataDir, p.ID, dal); err != nil {
			t.Fatal(err)
		}
		var b birlestirmeBilgisi
		kurucu.olarak(t, func() {
			var err error
			if b, err = birlestirIslemiSec(dataDir, p.ID, uc, "kurucu", "istek", kipKayitli); err != nil || b.ileriSarma {
				t.Fatalf("üyenin birleştirmesi %+v %v", b, err)
			}
		})
		if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
			t.Fatal(err)
		}
		return b.yeniKayit
	}

	// yeniDaldaKaydet, anaUc'tan bir dal açıp ona bir kayıt ekler ve ana
	// dala döner.
	yeniDaldaKaydet := func(dal, yol, icerik string) string {
		t.Helper()
		if err := dalOlusturIslemi(dataDir, p.ID, dal, anaUc); err != nil {
			t.Fatal(err)
		}
		h := dalaKaydet(t, dataDir, p, dal, yol, icerik)
		if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
			t.Fatal(err)
		}
		return h
	}

	k1 := istekAcan("ozellik")
	m1 := uyeninBirlestirmesi("kopya1", k1.Uc)

	// Doğrudan kayıt: istekle gelmiyor.
	dogrudan := yeniDaldaKaydet("dogrudan", "d.txt", "doğrudan\n")
	_, err := birlestirIslemi(dataDir, p.ID, dogrudan, "kurucu", "üye/ana")
	hataIcerir(t, err, "onaylı bir birleştirme isteği olmadan", "doğrudan kayıt taşıyan uç")

	// Elle değiştirilmiş birleştirme kaydı: ağaçta isteğin getirmediği bir dosya.
	m1Commit, _ := commitOku(dataDir, p.ID, m1)
	harita, _ := agacHaritala(dataDir, p.ID, m1Commit.Agac)
	kotu, _ := nesneYaz(dataDir, p.ID, 'B', []byte("gizli\n"))
	harita["gizli.txt"] = AgacGirdi{Yol: "gizli.txt", Hash: kotu, Boyut: 6}
	agac, _ := agacYaz(dataDir, p.ID, harita)
	sahte, err := commitOlustur(dataDir, p.ID, agac, m1Commit.Ebeveynler, "kurucu", "Birleştirme")
	if err != nil {
		t.Fatal(err)
	}
	_, err = birlestirIslemi(dataDir, p.ID, sahte, "kurucu", "üye/ana")
	hataIcerir(t, err, "onaylı bir birleştirme isteği olmadan", "elle değiştirilmiş birleştirme")
	if uc := projeUcu(t, dataDir, p.ID, "ana"); uc != anaUc {
		t.Fatalf("reddedilen uç dalı değiştirdi")
	}

	// İsteğin birleştirme kaydı: ileri sarılarak alınır.
	if b, err := birlestirIslemi(dataDir, p.ID, m1, "kurucu", "üye/ana"); err != nil || !b.ileriSarma {
		t.Fatalf("onaylı isteğin birleştirmesi %+v %v", b, err)
	}

	// Başka bir üye aynı anda başka bir isteği birleştirmiş: dallar buluşur.
	yeniDaldaKaydet("ozellik2", "e.txt", "iki\n")
	k2 := istekAcan("ozellik2")
	m2 := uyeninBirlestirmesi("kopya2", k2.Uc)
	kurucu.olarak(t, func() {
		b, err := birlestirIslemi(dataDir, p.ID, m2, "kurucu", "üye/ana")
		if err != nil || b.ileriSarma || len(b.catismalar) != 0 {
			t.Fatalf("buluşma %+v %v", b, err)
		}
		c, _ := commitOku(dataDir, p.ID, b.yeniKayit)
		if len(c.Ebeveynler) != 2 || c.Ebeveynler[0] != m1 || c.Ebeveynler[1] != m2 {
			t.Fatalf("buluşma kaydı %+v", c)
		}
	})
	for _, yol := range []string{"b.txt", "e.txt"} {
		if _, err := os.Stat(filepath.Join(p.calismaDizini(dataDir), yol)); err != nil {
			t.Errorf("%s çalışma klasöründe yok: %v", yol, err)
		}
	}

	// Kapatılan isteğin ucu artık onaylı sayılmaz.
	yeniDaldaKaydet("ozellik3", "f.txt", "üç\n")
	k3 := istekAcan("ozellik3")
	uye.olarak(t, func() {
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, k3, uye.peerID, Olay{Tur: olayKapat, Yazar: "ayşe"}); err != nil {
			t.Fatal(err)
		}
	})
	_, err = birlestirIslemi(dataDir, p.ID, k3.Uc, "kurucu", "ozellik3")
	hataIcerir(t, err, "onaylı bir birleştirme isteği olmadan", "kapatılan istek")
}

// TestDalKorumasi_CatismaKorumaliDaldaCozulmez: çakışan bir istek korunan
// dala birleştirilemez ve çalışma klasörüne çakışma yazılmaz.
func TestDalKorumasi_CatismaKorumaliDaldaCozulmez(t *testing.T) {
	dataDir, p, g, kurucu, uye, _ := korumaKur(t, DalKurali{Istek: true})
	anaUc := projeUcu(t, dataDir, p.ID, "ana")
	// ozellik a.txt'nin ilk satırını değiştirir; ana da (onaylı bir istekle).
	dalaKaydet(t, dataDir, p, "ozellik", "a.txt", "BİR\niki\n")
	if err := dalOlusturIslemi(dataDir, p.ID, "duzelt", anaUc); err != nil {
		t.Fatal(err)
	}
	dalaKaydet(t, dataDir, p, "duzelt", "a.txt", "bir!\niki\n")
	var k1, k2 Konu
	uye.olarak(t, func() {
		id1, err := istekAc(dataDir, p.ID, g, "düzelt", "", "duzelt", "ana", "ayşe")
		if err != nil {
			t.Fatal(err)
		}
		id2, err := istekAc(dataDir, p.ID, g, "özellik", "", "ozellik", "ana", "ayşe")
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range konulariOku(dataDir, p.ID, g) {
			switch k.ID {
			case id1:
				k1 = k
			case id2:
				k2 = k
			}
		}
	})
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	ben := Uye{Ad: "kurucu", PeerID: kurucu.peerID}
	kurucu.olarak(t, func() {
		if _, err := istekBirlestir(dataDir, p.ID, g, k1, ben, yontemKayit); err != nil {
			t.Fatal(err)
		}
		oncesi := projeUcu(t, dataDir, p.ID, "ana")
		_, err := istekBirlestir(dataDir, p.ID, g, k2, ben, yontemKayit)
		hataIcerir(t, err, "çakışıyor", "çakışan istek")
		if uc := projeUcu(t, dataDir, p.ID, "ana"); uc != oncesi {
			t.Error("çakışan istek dalı değiştirdi")
		}
	})
	if _, bekliyor := bekleyenIslemOku(dataDir, p.ID); bekliyor {
		t.Error("korumalı dalda bekleyen birleştirme kaldı")
	}
	if icerik, _ := os.ReadFile(filepath.Join(p.calismaDizini(dataDir), "a.txt")); string(icerik) != "bir!\niki\n" {
		t.Errorf("çalışma klasörü değişti: %q", icerik)
	}
}

// TestDalKorumasi_ImzaZorunlu: imza isteyen dala yalnızca bir üyenin
// imzaladığı kayıtlar girer.
func TestDalKorumasi_ImzaZorunlu(t *testing.T) {
	dataDir, p, _, kurucu, _, yabanci := korumaKur(t, DalKurali{Imza: true})
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "c.txt", "imzasız\n")
	_, err := kayitOlustur(dataDir, p.ID, "ayşe", "imzasız")
	hataIcerir(t, err, "imzalanmamış", "imzasız kayıt")
	yabanci.olarak(t, func() {
		_, err := kayitOlustur(dataDir, p.ID, "yabancı", "yabancı")
		hataIcerir(t, err, "imzalanmamış", "grup dışından imzalı kayıt")
	})
	kurucu.olarak(t, func() {
		if _, err := kayitOlustur(dataDir, p.ID, "kurucu", "imzalı"); err != nil {
			t.Fatalf("üyenin imzalı kaydı: %v", err)
		}
	})
	// ozellik'teki imzasız kayıt da birleştirmeyle giremez.
	q, _ := projeOku(dataDir, p.ID)
	kurucu.olarak(t, func() {
		_, err := birlestirIslemi(dataDir, p.ID, q.Dallar["ozellik"], "kurucu", "ozellik")
		hataIcerir(t, err, "imzalanmamış", "imzasız kayıt getiren birleştirme")
	})
}

// TestDalKurallari_Yayilim: kurallar üye listesi güncellemesiyle gider;
// kural kalmayınca boş liste gider (kaldırma yayılır), alansız eski yük
// bilinen kuralları korur, ağdan gelen kurallar süzülür.
func TestDalKurallari_Yayilim(t *testing.T) {
	dataDir := t.TempDir()
	kurucu := Uye{Ad: "kurucu", PeerID: "peer-kurucu"}
	g := Grup{ID: "grup1", Ad: "Ekip", Sir: mustSir(t), KurucuAd: kurucu.Ad, KurucuPeer: kurucu.PeerID, Uyeler: []Uye{kurucu}}
	if err := grupKaydet(dataDir, g); err != nil {
		t.Fatal(err)
	}
	veri, _ := json.Marshal(davetPayloadOlustur(g, kurucu))
	if !strings.Contains(string(veri), `"dal_kurallari":[]`) {
		t.Fatalf("kuralsız yükte boş liste yok: %s", veri)
	}
	proje := "0123456789abcdef"
	g, err := dalKuraliKoy(dataDir, g, kurucu, DalKurali{Proje: proje, Dal: "ana", Onay: 2, Imza: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dalKuraliKoy(dataDir, g, kurucu, DalKurali{Proje: proje, Dal: "ana", Onay: enCokOnay + 1}); err == nil {
		t.Error("sınırı aşan onay sayısı kabul edildi")
	}
	if _, err := dalKuraliKoy(dataDir, g, kurucu, DalKurali{Proje: proje, Dal: "a b"}); err == nil {
		t.Error("geçersiz dal adı kabul edildi")
	}
	if metin := dalKuraliMetni(g.DalKurallari[0]); metin != "istekle, 2 onay · imzalı kayıtlar · silinemez" {
		t.Errorf("kural metni %q", metin)
	}

	alici := func(payload davetPayload) Grup {
		t.Helper()
		veri, _ := json.Marshal(payload)
		m := model{dataDir: dataDir, identity: pluginapi.IdentityInfo{PeerID: "peer-uye"}}
		m, _ = m.zarfIsle(kontrolZarfi{Tip: mUyeGuncelle, GrupID: g.ID, Payload: veri}, kurucu.PeerID, time.Now())
		_ = m
		sonra, err := grupOku(dataDir, g.ID)
		if err != nil {
			t.Fatal(err)
		}
		return sonra
	}
	if err := grupKaydet(dataDir, Grup{ID: g.ID, Ad: g.Ad, Sir: g.Sir, KurucuAd: kurucu.Ad, KurucuPeer: kurucu.PeerID, Uyeler: g.Uyeler}); err != nil {
		t.Fatal(err)
	}
	if s := alici(davetPayloadOlustur(g, kurucu)); len(s.DalKurallari) != 1 || s.DalKurallari[0].Onay != 2 || !s.DalKurallari[0].Imza {
		t.Fatalf("kural yayılmadı: %+v", s.DalKurallari)
	}
	eski := davetPayloadOlustur(g, kurucu)
	eski.DalKurallari = nil
	if s := alici(eski); len(s.DalKurallari) != 1 {
		t.Fatalf("eski sürümün yükü kuralı sildi: %+v", s.DalKurallari)
	}
	g, err = dalKuraliKaldir(dataDir, g, kurucu, proje, "ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dalKuraliKaldir(dataDir, g, kurucu, proje, "ana"); err == nil {
		t.Error("olmayan kural kaldırıldı")
	}
	if err := grupKaydet(dataDir, Grup{ID: g.ID, Ad: g.Ad, Sir: g.Sir, KurucuAd: kurucu.Ad, KurucuPeer: kurucu.PeerID, Uyeler: g.Uyeler,
		DalKurallari: []DalKurali{{Proje: proje, Dal: "ana", Istek: true}}}); err != nil {
		t.Fatal(err)
	}
	if s := alici(davetPayloadOlustur(g, kurucu)); len(s.DalKurallari) != 0 {
		t.Fatalf("kaldırılan kural yayılmadı: %+v", s.DalKurallari)
	}

	temiz := dalKurallariniTemizle([]DalKurali{
		{Proje: "yok", Dal: "ana"},
		{Proje: proje, Dal: "a b"},
		{Proje: proje, Dal: "ana", Onay: 99},
		{Proje: proje, Dal: "ana", Onay: 1},
		{Proje: proje, Dal: "gelistir", Onay: -3},
	})
	if len(temiz) != 2 || temiz[0].Onay != enCokOnay || temiz[1].Onay != 0 {
		t.Fatalf("süzme %+v", temiz)
	}
}

// TestAgacSafBirlestir_UygulaIleAyni: çalışma klasörüne dokunmayan birleşim
// birlestirmeUygula ile aynı ağacı verir ve aynı durumda çakışır.
func TestAgacSafBirlestir_UygulaIleAyni(t *testing.T) {
	dataDir, projeID, _ := yeniTestProjesi(t)
	agacKur := func(dosyalar map[string]string) string {
		t.Helper()
		h := map[string]AgacGirdi{}
		for yol, icerik := range dosyalar {
			b, err := nesneYaz(dataDir, projeID, 'B', []byte(icerik))
			if err != nil {
				t.Fatal(err)
			}
			h[yol] = AgacGirdi{Yol: yol, Hash: b, Boyut: int64(len(icerik))}
		}
		a, err := agacYaz(dataDir, projeID, h)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	temel := agacKur(map[string]string{"a.txt": "1\n2\n3\n4\n5\n", "b.txt": "b\n", "c.txt": "c\n", "s.txt": "sil\n"})
	durumlar := []struct {
		ad           string
		yerel, uzak  map[string]string
		catismaBekle bool
	}{
		{"temiz", map[string]string{"a.txt": "BİR\n2\n3\n4\n5\n", "b.txt": "b\n", "c.txt": "c\n", "s.txt": "sil\n", "y.txt": "yeni\n"},
			map[string]string{"a.txt": "1\n2\n3\n4\nBEŞ\n", "b.txt": "b!\n", "c.txt": "c\n"}, false},
		{"aynı satır", map[string]string{"a.txt": "x\n2\n3\n4\n5\n", "b.txt": "b\n", "c.txt": "c\n", "s.txt": "sil\n"},
			map[string]string{"a.txt": "y\n2\n3\n4\n5\n", "b.txt": "b\n", "c.txt": "c\n", "s.txt": "sil\n"}, true},
		{"değişti-silindi", map[string]string{"a.txt": "1\n2\n3\n4\n5\n", "b.txt": "b değişti\n", "c.txt": "c\n", "s.txt": "sil\n"},
			map[string]string{"a.txt": "1\n2\n3\n4\n5\n", "c.txt": "c\n", "s.txt": "sil\n"}, true},
	}
	for _, d := range durumlar {
		yerel, uzak := agacKur(d.yerel), agacKur(d.uzak)
		saf, catisma, err := agacSafBirlestir(dataDir, projeID, temel, yerel, uzak)
		if err != nil {
			t.Fatal(err)
		}
		gercek, catismalar, err := birlestirmeUygula(dataDir, projeID, t.TempDir(), temel, yerel, uzak, "yerel", "uzak")
		if err != nil {
			t.Fatal(err)
		}
		if catisma != d.catismaBekle || catisma != (len(catismalar) > 0) {
			t.Errorf("%s: çakışma %v, birlestirmeUygula %v", d.ad, catisma, catismalar)
			continue
		}
		if catisma {
			continue
		}
		if len(saf) != len(gercek) {
			t.Errorf("%s: %d dosya, birlestirmeUygula %d", d.ad, len(saf), len(gercek))
		}
		for yol, g := range gercek {
			if saf[yol].Hash != g.Hash {
				t.Errorf("%s: %s farklı", d.ad, yol)
			}
		}
	}
}

// TestAndKopru_KorumaliDalaPushReddedilir: Git'ten korunan dala doğrudan push
// (zorla da) reddedilir ve dal değişmez; korumasız dala push kabul edilir.
func TestAndKopru_KorumaliDalaPushReddedilir(t *testing.T) {
	gitCalisiyorMu(t)
	dataDir, klasor, p := cliKur(t)
	yazDosya(t, klasor, "ana.txt", "baslangic\n")
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "ilk"); err != nil {
		t.Fatal(err)
	}
	g, _ := grupOku(dataDir, p.GrupID)
	if _, err := dalKuraliKoy(dataDir, g, Uye{Ad: "kurucu", PeerID: pKurucu}, DalKurali{Proje: p.ID, Dal: "ana", Istek: true}); err != nil {
		t.Fatal(err)
	}
	anaUc := projeUcu(t, dataDir, p.ID, "ana")
	ortam := gitRemoteAndOrtami(t, dataDir)
	klonDir := gitAndKlonla(t, dataDir, p, ortam)

	yazDosya(t, klonDir, "git.txt", "git\n")
	gitKomutu(t, klonDir, ortam, "add", ".")
	gitKomutu(t, klonDir, ortam, "commit", "-m", "doğrudan")
	for _, zorla := range []bool{false, true} {
		args := []string{"push", "origin", "HEAD:ana"}
		if zorla {
			args = []string{"push", "--force", "origin", "HEAD:ana"}
		}
		out, err := gitDene(klonDir, ortam, args...)
		if err == nil || !strings.Contains(out, "protected branch") {
			t.Fatalf("korunan dala push (zorla=%v) reddedilmedi:\n%s", zorla, out)
		}
		if uc := projeUcu(t, dataDir, p.ID, "ana"); uc != anaUc {
			t.Fatalf("reddedilen push dalı değiştirdi")
		}
	}
	gitKomutu(t, klonDir, ortam, "push", "origin", "HEAD:ozellik")
	if uc := projeUcu(t, dataDir, p.ID, "ozellik"); uc == "" || uc == anaUc {
		t.Fatalf("korumasız dala push alınmadı: %q", uc)
	}
}

// TestDalKorumaEkrani: terminalde Dallar'da p ile koruma konur (üyelere
// yayılır), korunan dalda kayıt ekranı açılmaz, x ile koruma kalkar.
func TestDalKorumaEkrani(t *testing.T) {
	m, _, _ := ornekProje(t, 100, 30)
	istemci := m.client.(*sahteIstemci)
	m = bas(t, m, "b", "p", "+", "+", "s", "enter")
	g, _ := grupOku(m.dataDir, m.aktifProje.GrupID)
	if k, ok := g.dalKurali(m.aktifProje.ID, "ana"); !ok || !k.Istek || k.Onay != 2 || !k.Imza {
		t.Fatalf("kural kaydedilmedi: %+v %v", k, ok)
	}
	if m.ekran != ekDallar || !strings.Contains(ekranMetni(t, m), "korumalı") {
		t.Fatalf("dallar ekranı korumayı göstermiyor:\n%s", ekranMetni(t, m))
	}
	istemci.mu.Lock()
	yayildi := false
	for _, s := range istemci.sirali {
		if peer, metin, _ := strings.Cut(s, "|"); peer == pUye {
			if z, ok := zarfCoz(metin); ok && z.Tip == mUyeGuncelle && strings.Contains(string(z.Payload), `"dal_kurallari":[{`) {
				yayildi = true
			}
		}
	}
	istemci.mu.Unlock()
	if !yayildi {
		t.Error("kural üyelere yayılmadı")
	}

	d := bas(t, m, "esc", "c")
	if d.ekran == ekCommitMesaj || !d.isErr || !strings.Contains(d.notice, "korumalı") {
		t.Errorf("korunan dalda kayıt ekranı açıldı: ekran %v, ileti %q", d.ekran, d.notice)
	}

	m = bas(t, m, "p", "x", "y")
	g, _ = grupOku(m.dataDir, m.aktifProje.GrupID)
	if _, ok := g.dalKurali(m.aktifProje.ID, "ana"); ok {
		t.Fatal("koruma kaldırılmadı")
	}
}

// TestDalKorumaDiyalogu: masaüstünde Koruma düğmesi diyaloğu açar, form
// kaydeder; yönetici olmayan üye diyalogda yalnızca kuralı görür.
func TestDalKorumaDiyalogu(t *testing.T) {
	m, _, _ := ornekProje(t, 100, 30)
	mm, _ := m.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "dalKoruma", Deger: "deneme"})
	m = mm.(model)
	d := m.diyalogu()
	if m.ekran != ekDalKoruma || d == nil || d.ID != "dalKorumaD" || len(d.Dugmeler) != 2 {
		t.Fatalf("diyalog açılmadı: ekran %v, %+v", m.ekran, d)
	}
	mm, _ = m.olayIsle(arayuz.Olay{Olay: arayuz.OlayGonder, ID: "dalKorumaFormu", Degerler: map[string]string{"onay": "1", "imza": "1"}})
	m = mm.(model)
	g, _ := grupOku(m.dataDir, m.aktifProje.GrupID)
	if k, ok := g.dalKurali(m.aktifProje.ID, "deneme"); !ok || !k.Istek || k.Onay != 1 || !k.Imza {
		t.Fatalf("form kaydedilmedi: %+v %v", k, ok)
	}
	// Yeniden açılınca "Korumayı kaldır" da görünür.
	mm, _ = m.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "dalKoruma", Deger: "deneme"})
	m = mm.(model)
	if d := m.diyalogu(); d == nil || len(d.Dugmeler) != 3 {
		t.Fatalf("korunan dalın diyaloğu %+v", d)
	}
	// Yönetici olmayan üye.
	m.identity.PeerID = pUye
	if d := m.diyalogu(); d == nil || len(d.Dugmeler) != 1 {
		t.Fatalf("üyenin diyaloğu %+v", d)
	}
	mm, _ = m.olayIsle(arayuz.Olay{Olay: arayuz.OlayGonder, ID: "dalKorumaFormu", Degerler: map[string]string{"onay": "0"}})
	if !mm.(model).isErr {
		t.Error("yönetici olmayan üye kuralı değiştirdi")
	}
}

// TestCLI_DalKorumasi: komut satırı korumayı dal listesinde gösterir ve
// korunan dala doğrudan kayıt eklemez.
func TestCLI_DalKorumasi(t *testing.T) {
	dataDir, klasor, p := cliKur(t)
	yazDosya(t, klasor, "a.txt", "a\n")
	cliTamam(t, dataDir, klasor, "kaydet", "-m", "ilk")
	g, _ := grupOku(dataDir, p.GrupID)
	if _, err := dalKuraliKoy(dataDir, g, Uye{Ad: "kurucu", PeerID: pKurucu}, DalKurali{Proje: p.ID, Dal: "ana", Onay: 1}); err != nil {
		t.Fatal(err)
	}
	if out := cliTamam(t, dataDir, klasor, "dal"); !strings.Contains(out, "[korumalı: istekle, 1 onay · silinemez]") {
		t.Errorf("dal listesi korumayı göstermiyor:\n%s", out)
	}
	yazDosya(t, klasor, "a.txt", "b\n")
	if _, hata, kod := cli(t, dataDir, klasor, "kaydet", "-m", "doğrudan"); kod == 0 || !strings.Contains(hata, "korumalı") {
		t.Errorf("korunan dala kayıt: kod %d, %q", kod, hata)
	}
}

// TestWebUI_DalKorumasi: sayfanın proje özeti korunan dalları ve yetkiyi
// taşır; onayı eksik isteğin birleştir düğmesi kapalıdır.
func TestWebUI_DalKorumasi(t *testing.T) {
	m, _, _ := ornekProje(t, 100, 30)
	id := ornekIstekEkle(t, m)
	g, err := dalKuraliKoy(m.dataDir, m.grup(), m.kendiUye(), DalKurali{Proje: m.aktifProje.ID, Dal: "ana", Onay: 1})
	if err != nil {
		t.Fatal(err)
	}
	*m.aktifGrup = g
	o := m.webProjeOzeti()
	if !o.KorumaYetkisi || len(o.Korumalar) != 1 || o.Korumalar[0].Dal != "ana" || o.Korumalar[0].Metin != "istekle, 1 onay · silinemez" {
		t.Fatalf("proje özeti %+v %v", o.Korumalar, o.KorumaYetkisi)
	}
	k, err := webKonu(m.webBaglami(), id)
	if err != nil {
		t.Fatal(err)
	}
	if k.Istek == nil || k.Istek.OnayDurumu != "Gereken onaylar: 0/1" || !k.Istek.OnayEksik || k.Yetki.Birlestir {
		t.Fatalf("istek ayrıntısı %+v, yetki %+v", k.Istek, k.Yetki)
	}
	m.identity.PeerID = pUye
	if o := m.webProjeOzeti(); o.KorumaYetkisi {
		t.Error("yönetici olmayan üyeye koruma yetkisi")
	}
}

// TestDalKorumasi_ImzaKuraliCatismaCozulur: yalnızca imza isteyen dal
// doğrudan çalışmaya açıktır: çakışan birleştirme klasörde çözülüp imzalı
// kaydedilir; imzasız kayıt getiren birleştirme ise çakışma yazmadan
// reddedilir.
func TestDalKorumasi_ImzaKuraliCatismaCozulur(t *testing.T) {
	dataDir, p, _, kurucu, _, _ := korumaKur(t, DalKurali{Imza: true})
	anaUc := projeUcu(t, dataDir, p.ID, "ana")
	dir := p.calismaDizini(dataDir)
	imzasiz := dalaKaydet(t, dataDir, p, "ozellik", "a.txt", "ÖZELLİK\niki\n")
	var yan string
	kurucu.olarak(t, func() {
		if err := dalOlusturIslemi(dataDir, p.ID, "yan", anaUc); err != nil {
			t.Fatal(err)
		}
		yan = dalaKaydet(t, dataDir, p, "yan", "a.txt", "YAN\niki\n")
		dalaKaydet(t, dataDir, p, "ana", "a.txt", "ANA\niki\n")
	})
	_, err := birlestirIslemi(dataDir, p.ID, imzasiz, "kurucu", "ozellik")
	hataIcerir(t, err, "imzalanmamış", "imzasız kayıt getiren çakışmalı birleştirme")
	if _, bekliyor := bekleyenIslemOku(dataDir, p.ID); bekliyor {
		t.Fatal("reddedilen birleştirme çakışma bıraktı")
	}
	kurucu.olarak(t, func() {
		b, err := birlestirIslemi(dataDir, p.ID, yan, "kurucu", "yan")
		if err != nil || len(b.catismalar) != 1 {
			t.Fatalf("çakışmalı birleştirme %+v %v", b, err)
		}
		yazDosya(t, dir, "a.txt", "ÇÖZÜM\niki\n")
		if _, err := kayitOlustur(dataDir, p.ID, "kurucu", "çözüldü"); err != nil {
			t.Fatalf("imzalı çözüm kaydı: %v", err)
		}
	})
	if c, err := commitOku(dataDir, p.ID, projeUcu(t, dataDir, p.ID, "ana")); err != nil || len(c.Ebeveynler) != 2 {
		t.Fatalf("birleştirme kaydı %+v %v", c, err)
	}
}
