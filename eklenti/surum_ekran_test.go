package eklenti

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/pluginapi"
)

// surumOrnekIcerigi, örnek sürümün kullanıcı içeriğidir (dil denetiminde özel ad).
var surumOrnekIcerigi = []string{"Bahar"}

// ornekSurumEkle, ornekProje'nin grubuna imzalı bir üye ekler ve onun
// adıyla v1.0 sürümünü yayınlar; güncel grubu taşıyan modeli döndürür.
func ornekSurumEkle(t *testing.T, m model) model {
	t.Helper()
	k := yeniTestKimligi(t)
	g := *m.aktifGrup
	g.uyeEkleGuncelle(Uye{Ad: "ayşe", PeerID: k.peerID})
	if err := grupKaydet(m.dataDir, g); err != nil {
		t.Fatal(err)
	}
	m.aktifGrup = &g
	k.olarak(t, func() {
		if _, err := surumYayinla(m.dataDir, m.aktifProje.ID, g, "v1.0", "", surumOrnekIcerigi[0], "", Uye{Ad: "ayşe", PeerID: k.peerID}); err != nil {
			t.Fatal(err)
		}
	})
	return m
}

// TestSurumEkrani: terminalde sürüm yayınlama, arşiv, gözatma, düzenleme ve
// iki adımlı silme.
func TestSurumEkrani(t *testing.T) {
	m, _, k2 := ornekProje(t, 100, 30)
	peerID := testImzalayicisi(t)
	m.identity.PeerID = peerID
	g := *m.aktifGrup
	g.uyeEkleGuncelle(Uye{Ad: "ben", PeerID: peerID})
	if err := grupKaydet(m.dataDir, g); err != nil {
		t.Fatal(err)
	}
	m.aktifGrup = &g
	hedef := t.TempDir()
	m.disaAktarIn.SetValue(hedef)

	m = bas(t, m, "v")
	if m.ekran != ekSurumler || !strings.Contains(ekranMetni(t, m), "Henüz sürüm yok") {
		t.Fatalf("sürümler: %v\n%s", m.ekran, ekranMetni(t, m))
	}
	m = bas(t, m, "n", "enter")
	if m.ekran != ekSurumOlustur || !m.isErr {
		t.Fatalf("etiketsiz sürüm: %v %q", m.ekran, m.notice)
	}
	m = bas(t, m, "v1.0", "enter")
	if m.ekran != ekSurum || !strings.Contains(m.notice, "yayınlandı") || !strings.Contains(m.notice, "1 çevrimiçi üyeye gönderildi") {
		t.Fatalf("yayın: %v %q", m.ekran, m.notice)
	}
	icerik := ekranMetni(t, m)
	for _, parca := range []string{"v1.0", "Başlık güncellendi", "İlk sürüm", "Kayıtlar (2)"} {
		if !strings.Contains(icerik, parca) {
			t.Errorf("ayrıntıda %q yok:\n%s", parca, icerik)
		}
	}
	m = bas(t, m, "a")
	if _, err := os.Stat(filepath.Join(hedef, "Web Sitesi-v1.0.zip")); err != nil || m.isErr {
		t.Fatalf("arşiv: %v %q", err, m.notice)
	}
	m = bas(t, m, "g")
	if m.ekran != ekGezgin || m.gezgin.ref != "v1.0" || m.gezgin.kayit != k2 {
		t.Fatalf("gözat: %v %q", m.ekran, m.gezgin.ref)
	}
	m = bas(t, m, "esc", "v", "enter", "e")
	if m.ekran != ekSurumOlustur || m.surum.etiketIn.Value() != "v1.0" {
		t.Fatalf("düzenle: %v %q", m.ekran, m.surum.etiketIn.Value())
	}
	m.surum.baslikIn.SetValue("Yeni ad")
	m = bas(t, m, "enter")
	if s, _ := m.acikSurum(); s.Baslik != "Yeni ad" || m.ekran != ekSurum {
		t.Fatalf("düzenleme: %+v %q", s, m.notice)
	}
	m = bas(t, m, "x")
	if m.ekran != ekSurum || !strings.Contains(m.notice, "yeniden bas") {
		t.Fatalf("ilk x: %v %q", m.ekran, m.notice)
	}
	m = bas(t, m, "x")
	if m.ekran != ekSurumler || len(m.surum.surumler) != 0 {
		t.Fatalf("silme: %v %d", m.ekran, len(m.surum.surumler))
	}
}

// TestArayuz_Surumler: masaüstünde yayınlama diyaloğu, çok satırlı notlar,
// gözatma ve silme.
func TestArayuz_Surumler(t *testing.T) {
	peerID := testImzalayicisi(t)
	s := arayuztest.Yeni(newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "kurucu", PeerID: peerID}, t.TempDir()))
	s.Gonder(arayuz.Merhaba{Surum: 1, Dil: "tr"})
	dir := projeKur(t, s)
	dosyaYaz(t, dir, "a.txt", "bir\n")
	arayuzdenKaydet(t, s, "ilk")
	s.Yurut(s.SekmeSec("projeSekmeleri", "surumler"), 4)
	if k := listeOgeleri(t, s.Ekran(), "surumler"); len(k) != 0 {
		t.Fatalf("boş: %+v", k)
	}
	s.Yurut(s.Tikla("yeniSurum"), 2)
	if d := s.Ekran().Diyalog; d == nil || d.ID != "surumD" {
		t.Fatalf("diyalog: %+v", d)
	}
	s.Yurut(s.FormGonder("surumFormu", map[string]string{"etiket": "v1.0", "baslik": "İlk", "notlar": "satır bir\nsatır iki"}), 4)
	k := listeOgeleri(t, s.Ekran(), "surumler")
	if len(k) != 1 || k[0].Baslik != "İlk" || len(k[0].Rozetler) != 1 || s.Ekran().Diyalog != nil {
		t.Fatalf("liste: %+v %q", k, modeli(s).notice)
	}
	if !ekrandaVar(s.Ekran(), "satır bir\nsatır iki") {
		t.Errorf("notlar: %v", arayuztest.Metinler(s.Ekran()))
	}
	s.Yurut(s.Tikla("surumGozat"), 4)
	if m := modeli(s); m.ekran != ekGezgin || m.gezgin.ref != "v1.0" {
		t.Fatalf("gözat: %v %q", m.ekran, m.gezgin.ref)
	}
	s.Yurut(s.SekmeSec("projeSekmeleri", "surumler"), 4)
	s.Yurut(s.Sec("surumler", "v1.0"), 2)
	s.Yurut(s.Tikla("surumSil"), 4)
	if k := listeOgeleri(t, s.Ekran(), "surumler"); len(k) != 0 {
		t.Fatalf("silme: %+v", k)
	}
	arayuztest.Denetle(t, s.Ekran())
}
