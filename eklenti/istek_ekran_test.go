package eklenti

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/pluginapi"
)

// istekOrnekIcerigi, örnek isteğin kullanıcı içeriğidir (dil denetiminde özel ad).
var istekOrnekIcerigi = []string{"Yeni sayfa", "Lütfen bakın", "Güzel olmuş", "Özellik eklendi", "ozellik"}

// ornekIstekEkle, ornekProje'nin projesine çalışma klasörünün kaydedilmemiş
// hâlini taşıyan bir ozellik dalı ve ayşe'nin ozellik → ana isteğini ekler.
func ornekIstekEkle(t *testing.T, m model) string {
	t.Helper()
	p, err := projeOku(m.dataDir, m.aktifProje.ID)
	if err != nil {
		t.Fatal(err)
	}
	uc := kaydet(t, m.dataDir, p.ID, p.calismaDizini(m.dataDir), p.Dallar["ana"], istekOrnekIcerigi[3])
	p.Dallar["ozellik"] = uc
	if err := projeKaydet(m.dataDir, p); err != nil {
		t.Fatal(err)
	}
	id := mustOlay(t, m.dataDir, p.ID, Olay{Tur: olayIstek, Baslik: istekOrnekIcerigi[0], Metin: istekOrnekIcerigi[1],
		KaynakDal: "ozellik", HedefDal: "ana", Kayit: uc, Yazar: "ayşe", TS: simdi().Add(-time.Hour)})
	mustOlay(t, m.dataDir, p.ID, Olay{Tur: olayYorum, Hedef: id, Metin: istekOrnekIcerigi[2], Yazar: "kurucu", TS: simdi()})
	return id
}

// TestIstekEkrani: terminalde istek listesi, ayrıntısı, birleşik farkı,
// onay ve birleştirme; yeni istek formu ve çevrimiçi üyeye gönderim.
func TestIstekEkrani(t *testing.T) {
	m, _, _ := ornekProje(t, 120, 40)
	// ayşe'nin isteği ayşe'nin imzasıyla: imzasız istek onaylanamaz.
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

	m = bas(t, m, "i")
	if m.ekran != ekIstekler || !strings.Contains(ekranMetni(t, m), "ozellik → ana") {
		t.Fatalf("istekler: %v\n%s", m.ekran, ekranMetni(t, m))
	}
	m = bas(t, m, "enter")
	icerik := ekranMetni(t, m)
	for _, parca := range []string{"Yeni sayfa", "Lütfen bakın", "Kayıtlar (1)", "Özellik eklendi", "Değişen dosyalar (2)", "stil.css", "yeni.js", "Güzel olmuş"} {
		if !strings.Contains(icerik, parca) {
			t.Errorf("ayrıntıda %q yok:\n%s", parca, icerik)
		}
	}
	m = bas(t, m, "f")
	if m.ekran != ekDiff || !strings.Contains(ekranMetni(t, m), "isteğinin değişiklikleri") || !strings.Contains(ekranMetni(t, m), "console.log(1)") {
		t.Fatalf("fark: %v\n%s", m.ekran, ekranMetni(t, m))
	}
	m = bas(t, m, "esc", "o")
	if k, _ := m.acikSorun(); len(k.Onaylayanlar) != 1 || !strings.Contains(m.notice, "onaylandı") {
		t.Fatalf("onay: %+v %q", k.Onaylayanlar, m.notice)
	}
	// Kaydedilmemiş değişiklik varken birleştirme yapılmaz; klasör son kayda döner.
	m = bas(t, m, "b", "enter")
	if !m.isErr || !strings.Contains(m.notice, "stil.css") {
		t.Fatalf("kaydedilmemiş değişiklikle birleştirme: %q", m.notice)
	}
	calisma := m.calismaDir()
	yazDosya(t, calisma, "stil.css", "body{}\n")
	if err := os.Remove(filepath.Join(calisma, "yeni.js")); err != nil {
		t.Fatal(err)
	}
	m = bas(t, m, "b", "enter")
	if k, _ := m.acikSorun(); k.Durum != durumBirlesti || !strings.Contains(m.notice, "birleştirildi") {
		t.Fatalf("birleştirme: %s %q", k.Durum, m.notice)
	}

	// Yeni istek: ana → deneme (ana'da deneme'de olmayan kayıtlar var).
	m = bas(t, m, "esc", "n")
	if m.ekran != ekIstekOlustur || m.sorun.kaynakIn.Value() != "ana" || m.sorun.hedefIn.Value() != "deneme" {
		t.Fatalf("form: %v %q → %q", m.ekran, m.sorun.kaynakIn.Value(), m.sorun.hedefIn.Value())
	}
	m = bas(t, m, "Geri al", "enter")
	if m.ekran != ekIstek || !strings.Contains(m.notice, "açıldı") || !strings.Contains(m.notice, "1 çevrimiçi üyeye gönderildi") {
		t.Fatalf("yeni istek: %v %q", m.ekran, m.notice)
	}
}

// TestArayuz_Istekler: masaüstünde yeni istek diyaloğu, dosya farkı, hedef
// dala geçiş ve birleştirme.
func TestArayuz_Istekler(t *testing.T) {
	peerID := testImzalayicisi(t)
	s := arayuztest.Yeni(newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "kurucu", PeerID: peerID}, t.TempDir()))
	s.Gonder(arayuz.Merhaba{Surum: 1, Dil: "tr"})
	dir := projeKur(t, s)
	dosyaYaz(t, dir, "a.txt", "bir\n")
	arayuzdenKaydet(t, s, "ilk")
	m := modeli(s)
	if err := dalOlusturIslemi(m.dataDir, m.aktifProje.ID, "ozellik", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(m.dataDir, m.aktifProje.ID, "ozellik"); err != nil {
		t.Fatal(err)
	}
	dosyaYaz(t, dir, "b.txt", "yeni\n")
	arayuzdenKaydet(t, s, "özellik")

	s.Yurut(s.SekmeSec("projeSekmeleri", "istekler"), 4)
	if k := listeOgeleri(t, s.Ekran(), "istekler"); len(k) != 0 {
		t.Fatalf("boş: %+v", k)
	}
	s.Yurut(s.Tikla("yeniIstek"), 2)
	if d := s.Ekran().Diyalog; d == nil || d.ID != "istekD" {
		t.Fatalf("diyalog: %+v", d)
	}
	if m := modeli(s); m.sorun.kaynakIn.Value() != "ozellik" || m.sorun.hedefIn.Value() != "ana" {
		t.Fatalf("varsayılan dallar %q → %q", m.sorun.kaynakIn.Value(), m.sorun.hedefIn.Value())
	}
	s.Yurut(s.FormGonder("istekFormu", map[string]string{"baslik": "Özellik", "kaynak": "ozellik", "hedef": "ana", "metin": "satır bir\nsatır iki"}), 4)
	k := listeOgeleri(t, s.Ekran(), "istekler")
	if len(k) != 1 || k[0].Rozetler[0].Metin != "açık" || s.Ekran().Diyalog != nil {
		t.Fatalf("liste: %+v %v", k, arayuztest.Metinler(s.Ekran()))
	}
	if !ekrandaVar(s.Ekran(), "satır bir\nsatır iki") || !ekrandaVar(s.Ekran(), "Kayıtlar (1)") {
		t.Fatalf("ayrıntı: %v", arayuztest.Metinler(s.Ekran()))
	}
	s.Yurut(s.Sec("istekDosyalari", "b.txt"), 2)
	if _, ok := arayuztest.Bul(s.Ekran(), "fark"); !ok {
		t.Fatalf("dosya farkı yok: %v", arayuztest.Metinler(s.Ekran()))
	}
	if d, _ := arayuztest.Bul(s.Ekran(), "istekBirlestir"); !d.DevreDisi {
		t.Error("hedef dalda değilken Birleştir kapalı olmalı")
	}
	s.Yurut(s.Tikla("hedefDalaGec"), 2)
	s.Yurut(s.Tikla("onayEvet"), 6)
	if modeli(s).aktifProje.AktifDal != "ana" {
		t.Fatalf("hedef dala geçilmedi: %q", modeli(s).notice)
	}
	s.Yurut(s.SekmeSec("projeSekmeleri", "istekler"), 4)
	s.Yurut(s.Sec("istekler", k[0].ID), 4)
	s.Yurut(s.Tikla("istekBirlestir"), 2)
	if d := s.Ekran().Diyalog; d == nil || d.ID != "istekYontemD" {
		t.Fatalf("yöntem penceresi açılmadı: %+v", d)
	}
	if y, ok := arayuztest.Bul(s.Ekran(), "yontem"); !ok || len(y.Secenekler) != 3 {
		t.Fatalf("yöntemler (ana ileri sarılabilir, üçü de olmalı): %+v", y)
	}
	arayuztest.Denetle(t, s.Ekran())
	s.Yurut(s.FormGonder("istekYontemFormu", map[string]string{"yontem": "birlestir"}), 6)
	if k := listeOgeleri(t, s.Ekran(), "istekler"); k[0].Rozetler[0].Metin != "birleşti" {
		t.Fatalf("birleştirme: %+v %q", k, modeli(s).notice)
	}
	arayuztest.Denetle(t, s.Ekran())
}
