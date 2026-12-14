package eklenti

import (
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/lucian95511/and/dil/diltest"
)

// TestGorunum_HerDilde: DeltaX'in ekranları her dilde terminal genişliğini
// aşmaz ve çevrilmemiş metin içermez. Test verisindeki kullanıcı içeriği
// (üye, grup ve kayıt adları) özel addır.
func TestGorunum_HerDilde(t *testing.T) {
	denetci := diltest.YeniDenetci(t,
		append([]string{"ayşe", "kurucu", "İlk sürüm", "Başlık güncellendi", "Merhaba dünya", "Proje Ekibi", "Pixel 8", "ThinkPad"}, append(append(append(sorunOrnekIcerigi, istekOrnekIcerigi...), surumOrnekIcerigi...), append(kesfetOrnekIcerigi, aynaOrnekIcerigi...)...)...),
		diltest.Oku(t, "ceviri.json", ceviriVerisi))
	diltest.HerDilde(t, func(kod string) {
		for _, boyut := range [][2]int{{80, 24}, {140, 40}} {
			m, _, _ := ornekProje(t, boyut[0], boyut[1])
			ornekSorunEkle(t, m)
			ornekIstekEkle(t, m)
			m = ornekSurumEkle(t, m)
			cakisma := ornekCakisma(t, boyut[0], boyut[1], false)
			grup := bas(t, m, "esc")
			ana := bas(t, grup, "esc", "esc")
			bosKesfet := ana
			bosKesfet.kat = katalogAc(t.TempDir(), pKurucu)
			bosKesfet = bas(t, bosKesfet, "down", "down", "down", "enter")
			ornekKatalogEkle(t, m)
			kesfet := bas(t, ana, "down", "down", "down", "enter")
			yayinda, _, _ := ornekProje(t, boyut[0], boyut[1])
			if _, err := projeyiDegistir(yayinda.dataDir, yayinda.aktifProje.ID, func(p *Proje) error {
				p.Acik = &AcikDepo{Sahip: pKurucu, Aciklama: "Kişisel site", Konular: []string{"web"}, Zaman: simdi().Add(-time.Hour)}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			// Klon: kanal açık, sahibi çevrimiçi; ikinci modelde deponun klonu var.
			klonM, haritaA := klonluModel(t, boyut[0], boyut[1])
			klonDepo := kesfetDeposu(t, klonM, haritaA)
			klonEkrani := bas(t, klonDepo, "k")
			klonSuruyor, _ := tusla(klonEkrani, tusBas("enter"))
			kapaliDepo := klonDepo
			kapaliDepo.katAg = yeniKatalogAgi()
			klonlu, haritaB := klonluModel(t, boyut[0], boyut[1])
			ornekKlonEkle(t, klonlu, haritaB, true)
			klonProje := bas(t, kesfetDeposu(t, klonlu, haritaB), "o")
			// Kaynaktan henüz uç gelmemiş, aynalığı kapalı klon.
			ucsuz, haritaC := klonluModel(t, boyut[0], boyut[1])
			pc := ornekKlonEkle(t, ucsuz, haritaC, false)
			if _, err := projeyiDegistir(ucsuz.dataDir, pc.ID, func(p *Proje) error { p.Uzaklar = nil; return nil }); err != nil {
				t.Fatal(err)
			}
			ucsuzKlon := bas(t, kesfetDeposu(t, ucsuz, haritaC), "o")
			yildizli := yildizliKesfet(t, boyut[0], boyut[1], false)
			kontrol := ornekKontrolEkranlari(t, boyut[0], boyut[1])
			ekranlar := map[string]model{
				"proje":                m,
				"degisiklikler":        bas(t, m, "d"),
				"commit":               bas(t, m, "c"),
				"gunluk":               bas(t, m, "l"),
				"kayit":                bas(t, m, "l", "enter"),
				"kayit-fark":           bas(t, m, "l", "enter", "enter"),
				"dallar":               bas(t, m, "b"),
				"yeni-dal":             bas(t, m, "b", "n"),
				"dal-koruma":           bas(t, m, "b", "p"),
				"dal-korumali":         bas(t, m, "b", "p", "+", "s", "enter"),
				"koruma-kaldir":        bas(t, m, "b", "p", "enter", "p", "x"),
				"uzak":                 bas(t, m, "m"),
				"gonder":               bas(t, m, "p"),
				"pull":                 bas(t, m, "u"),
				"dosyalar":             bas(t, m, "f"),
				"disa-aktar":           bas(t, m, "e"),
				"sorunlar":             bas(t, m, "s"),
				"sorun":                bas(t, m, "s", "enter"),
				"sorun-yeni":           bas(t, m, "s", "n"),
				"sorun-yorum":          bas(t, m, "s", "enter", "y"),
				"sorun-yardim":         bas(t, m, "s", "?"),
				"sorun-etiket":         bas(t, m, "s", "enter", "e"),
				"sorun-suzgec":         bas(t, m, "s", "b"),
				"istekler":             bas(t, m, "i"),
				"istek":                bas(t, m, "i", "enter"),
				"istek-fark":           bas(t, m, "i", "enter", "f"),
				"istek-yeni":           bas(t, m, "i", "n"),
				"istek-satir":          bas(t, m, "i", "enter", "l"),
				"istek-yardim":         bas(t, m, "i", "enter", "?"),
				"istek-yontem":         bas(t, m, "i", "enter", "b"),
				"cakisma":              bas(t, cakisma, "z", "u"),
				"cakisma-yardim":       bas(t, cakisma, "z", "?"),
				"kod":                  bas(t, m, "g"),
				"kod-dosya":            bas(t, m, "g", "enter"),
				"kod-ref":              bas(t, m, "g", "t"),
				"kod-yardim":           bas(t, m, "g", "?"),
				"kod-blame":            bas(t, m, "g", "enter", "b"),
				"grafik":               bas(t, m, "l", "v"),
				"gunluk-dal":           bas(t, m, "l", "d"),
				"uygula-onay":          bas(t, m, "l", "d", "enter", "u"),
				"surumler":             bas(t, m, "v"),
				"surum":                bas(t, m, "v", "enter"),
				"surum-yeni":           bas(t, m, "v", "n"),
				"surum-yardim":         bas(t, m, "v", "enter", "?"),
				"etkinlik":             bas(t, m, "a"),
				"kod-ara":              bas(t, m, "g", "/"),
				"kod-sonuc":            bas(t, m, "g", "/", "body", "enter"),
				"kod-sonuc-yok":        bas(t, m, "g", "/", "zzzz", "enter"),
				"grup":                 grup,
				"davet":                bas(t, grup, "i"),
				"yoneticiler":          bas(t, grup, "y"),
				"grubu-kapat":          bas(t, grup, "x"),
				"ana":                  ana,
				"ana-cihazlar":         cihazliModel(ana, true),
				"ana-cihazsiz":         cihazliModel(ana, false),
				"yardim":               bas(t, ana, "?"),
				"gruplar":              bas(t, ana, "enter"),
				"yeni-grup":            bas(t, ana, "down", "enter"),
				"davetler":             bas(t, ana, "down", "down", "enter"),
				"kimlik":               bas(t, ana, "down", "down", "down", "down", "enter"),
				"kesfet":               kesfet,
				"kesfet-bos":           bosKesfet,
				"kesfet-ara":           bas(t, kesfet, "/", "harita"),
				"kesfet-yok":           bas(t, kesfet, "/", "zzzz", "enter"),
				"kesfet-yardim":        bas(t, kesfet, "?"),
				"kesfet-depo":          bas(t, kesfet, "enter"),
				"kesfet-depo2":         bas(t, kesfet, "down", "enter"),
				"kesfet-gizle":         bas(t, kesfet, "down", "enter", "g"),
				"acik":                 bas(t, m, "y"),
				"acik-hata":            bas(t, m, "y", "tab", "c++", "enter"),
				"acik-onay":            bas(t, m, "y", "enter"),
				"acik-yayinda":         bas(t, yayinda, "y"),
				"acik-gizle":           bas(t, yayinda, "y", "ctrl+x"),
				"kesfet-yildizli":      yildizli,
				"kesfet-yildizli-depo": bas(t, yildizli, "enter"),
				"kesfet-yildizsiz":     bas(t, kesfet, "f"),
				"klon":                 klonEkrani,
				"klon-suruyor":         klonSuruyor,
				"klon-istendi":         bas(t, klonSuruyor, "k"),
				"klon-kapali":          bas(t, kapaliDepo, "k"),
				"klonlu-depo":          kesfetDeposu(t, klonlu, haritaB),
				"klon-proje":           klonProje,
				"klon-uzak":            bas(t, klonProje, "m"),
				"klon-uzak-bos":        bas(t, ucsuzKlon, "m"),
				"klon-acik":            bas(t, klonProje, "y"),
				"klon-acik-kapali":     bas(t, ucsuzKlon, "y"),
			}
			maps.Copy(ekranlar, kontrol)
			maps.Copy(ekranlar, ornekAynaEkranlari(t, boyut[0], boyut[1]))
			dokum := os.Getenv("DELTAX_EKRAN_DOKUM")
			for ad, e := range ekranlar {
				metin := ekranMetni(t, e)
				for _, k := range denetci.Kalintilar(kod, metin) {
					t.Errorf("%s %s %dx%d: %s", kod, ad, boyut[0], boyut[1], k)
				}
				if dokum != "" {
					_ = os.WriteFile(filepath.Join(dokum, kod+"_"+ad+"_"+strconv.Itoa(boyut[0])+".txt"), []byte(metin), 0o600)
				}
			}
		}
	})
}
