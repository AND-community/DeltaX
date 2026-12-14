package eklenti

import (
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
)

// TestDalKorumasi_KontrollerGecmeli: "kontroller geçmeli" kuralı isteği
// zorunlu kılar; istek, ucundaki rozet "geçti" olana dek (bir üyenin son
// sonucu kaldıysa da) birleşmez. Gelen uçların denetimi tek yönlüdür: uçta
// bir geçen sonuç yeter, sonradan gelen "kaldı" onu geri almaz.
func TestDalKorumasi_KontrollerGecmeli(t *testing.T) {
	dataDir, p, g, kurucu, uye, _ := korumaKur(t, DalKurali{Kontrol: true})
	kural, _ := g.dalKurali(p.ID, "ana")
	if !kural.Istek || !kural.istekZorunlu() || dalKuraliMetni(kural) != "yalnızca istekle · kontroller geçmeli · silinemez" {
		t.Fatalf("kural: %+v %q", kural, dalKuraliMetni(kural))
	}
	uye.olarak(t, func() {
		if _, err := istekAc(dataDir, p.ID, g, "Özellik", "", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	baslangic := time.Now()
	sonucEkle := func(kim testKimligi, ad, sonuc string, sira int) {
		t.Helper()
		k := tekKonu(t, dataDir, p.ID, g)
		kim.olarak(t, func() {
			if _, err := konuyaOlayEkle(dataDir, p.ID, g, k, kim.peerID, Olay{Tur: olayKontrol, Kayit: k.Uc,
				Kontroller: []kontrolSonucu{{Ad: "test", Sonuc: sonuc, SureMs: 5}}, Yazar: ad, TS: baslangic.Add(time.Duration(sira) * time.Second)}); err != nil {
				t.Fatal(err)
			}
		})
	}
	durum := func(ne string, birlesir, gelenUcKabul bool, metin string) {
		t.Helper()
		k := tekKonu(t, dataDir, p.ID, g)
		err := istekOnayEngeli(g, p.ID, k)
		if birlesir != (err == nil) {
			t.Errorf("%s: birleştirme engeli %v", ne, err)
		}
		if !birlesir {
			hataIcerir(t, err, "kontroller geçmeli", ne)
		}
		if m, yeterli := istekOnayDurumu(g, p.ID, k); m != metin || yeterli != birlesir {
			t.Errorf("%s: durum %q %v", ne, m, yeterli)
		}
		if onayliIstekUclari(dataDir, p.ID, g, kural)[k.Uc] != gelenUcKabul {
			t.Errorf("%s: gelen uçta istek kabulü %v olmalıydı", ne, gelenUcKabul)
		}
	}

	durum("sonuç yok", false, false, "Birleştirmek için kontrollerin geçmesi gerekiyor")
	// Onay da isteyen kuralda ikisi tek satırda.
	g2 := g
	g2.DalKurallari = []DalKurali{{Proje: p.ID, Dal: "ana", Istek: true, Onay: 1, Kontrol: true}}
	if m, yeterli := istekOnayDurumu(g2, p.ID, tekKonu(t, dataDir, p.ID, g)); yeterli || m != "Gereken onaylar: 0/1 · kontrollerin geçmesi gerekiyor" {
		t.Errorf("onay ve kontrol: %q %v", m, yeterli)
	}

	sonucEkle(kurucu, "kurucu", kontrolGecti, 1)
	durum("kurucunun geçen sonucu", true, true, "")
	sonucEkle(uye, "ayşe", kontrolKaldi, 2)
	durum("ayşe'nin kalan sonucu", false, true, "Birleştirmek için kontrollerin geçmesi gerekiyor")
	sonucEkle(uye, "ayşe", kontrolGecti, 3)
	durum("ayşe yeniden geçti", true, true, "")

	kurucu.olarak(t, func() {
		if _, err := istekBirlestir(dataDir, p.ID, g, tekKonu(t, dataDir, p.ID, g), Uye{Ad: "kurucu", PeerID: kurucu.peerID}, yontemKayit); err != nil {
			t.Fatalf("kontrolleri geçmiş istek birleşmedi: %v", err)
		}
	})
	if k := tekKonu(t, dataDir, p.ID, g); k.Durum != durumBirlesti {
		t.Fatalf("istek %s", k.Durum)
	}
}

// TestKontrolKorumaEkrani: terminalde koruma ekranında c, masaüstü
// diyaloğunda "kontrol" kutusu kuralı açar ve isteği de zorunlu kılar.
func TestKontrolKorumaEkrani(t *testing.T) {
	m, _, _ := ornekProje(t, 80, 30)
	e := bas(t, m, "b", "p", "i", "c")
	if !strings.Contains(ekranMetni(t, e), "[x] Birleşmeden önce kontroller geçmeli") || !e.koruma.kural.Kontrol || !e.koruma.kural.istekZorunlu() {
		t.Fatalf("c kontrolleri açmadı: %+v\n%s", e.koruma.kural, ekranMetni(t, e))
	}
	if e = bas(t, e, "i"); e.koruma.kural.Kontrol || e.koruma.kural.istekZorunlu() {
		t.Fatalf("istek kapanınca kontrol kuralı kalmamalı: %+v", e.koruma.kural)
	}
	e = bas(t, e, "c", "enter")
	g, _ := grupOku(e.dataDir, e.aktifProje.GrupID)
	if k, ok := g.dalKurali(e.aktifProje.ID, "ana"); !ok || !k.Kontrol || !k.Istek {
		t.Fatalf("kural kaydedilmedi: %+v %v", k, ok)
	}

	mm, _ := m.olayIsle(arayuz.Olay{Olay: arayuz.OlayTikla, ID: "dalKoruma", Deger: "deneme"})
	m = mm.(model)
	if d := m.diyalogu(); d == nil || !strings.Contains(strings.Join(arayuztest.Metinler(arayuz.Ekran{Diyalog: d}), "\n"), "Birleşmeden önce kontroller geçmeli") {
		t.Fatalf("diyalogda kontrol kutusu yok: %+v", d)
	}
	mm, _ = m.olayIsle(arayuz.Olay{Olay: arayuz.OlayGonder, ID: "dalKorumaFormu", Degerler: map[string]string{"onay": "0", "kontrol": "1"}})
	m = mm.(model)
	g, _ = grupOku(m.dataDir, m.aktifProje.GrupID)
	if k, ok := g.dalKurali(m.aktifProje.ID, "deneme"); !ok || !k.Kontrol || !k.Istek {
		t.Fatalf("diyalog kuralı kaydetmedi: %+v %v", k, ok)
	}
}

// TestKontrol_ListeRozetiVeUyari: istek listesinde kontrol rozeti görünür
// (terminalde ✓/✗, masaüstünde rozet); checks.json'u değiştiren istekte
// inceleyene uyarı çıkar.
func TestKontrol_ListeRozetiVeUyari(t *testing.T) {
	m, _, _ := ornekProje(t, 80, 30)
	ben := testImzalayicisi(t)
	m.identity.PeerID = ben
	g := *m.aktifGrup
	g.uyeEkleGuncelle(Uye{Ad: "kurucu", PeerID: ben})
	if err := grupKaydet(m.dataDir, g); err != nil {
		t.Fatal(err)
	}
	m.aktifGrup = &g
	yazDosya(t, m.calismaDir(), kontrolDosyasiYolu, string(kontrolJSON(t, map[string]any{"name": "test", "run": "exit 3"})))
	id := ornekIstekEkle(t, m)

	m = bas(t, m, "i", "enter")
	if metin := ekranMetni(t, m); !strings.Contains(metin, "⚠ Bu istek .deltax/checks.json'u değiştiriyor") {
		t.Errorf("checks.json'u değiştiren istekte uyarı yok:\n%s", metin)
	}
	if !ekrandaVar(m.Arayuz(), "⚠ Bu istek .deltax/checks.json'u değiştiriyor") {
		t.Errorf("masaüstünde uyarı yok: %v", arayuztest.Metinler(m.Arayuz()))
	}
	m, _ = tusla(m, tusBas("c"))
	m, _ = tusla(m, tusBas("y"))
	m = kontrolSur(t, m)
	if k, _ := m.acikSorun(); k.ID != id || len(k.Kontroller) != 1 {
		t.Fatalf("sonuç eklenmedi: %q", m.notice)
	}
	m = bas(t, m.konulariYukle(), "esc")
	if satir := satirIceren(ekranMetni(t, m), "Yeni sayfa"); !strings.Contains(satir, "✗") {
		t.Errorf("terminal listesinde ✗ yok: %q", satir)
	}
	o := listeOgeleri(t, m.Arayuz(), "istekler")
	if len(o) != 1 || len(o[0].Rozetler) < 2 || o[0].Rozetler[1].Metin != "✗ kontroller kaldı" || o[0].Rozetler[1].Renk != "hata" {
		t.Errorf("masaüstü listesinde rozet: %+v", o)
	}
}

// satirIceren, metnin parca'yı içeren ilk satırıdır.
func satirIceren(metin, parca string) string {
	for _, s := range strings.Split(metin, "\n") {
		if strings.Contains(s, parca) {
			return s
		}
	}
	return ""
}
