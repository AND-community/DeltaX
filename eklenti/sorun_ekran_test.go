package eklenti

import (
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/pluginapi"
)

// sorunOrnekIcerigi, örnek sorunun kullanıcı içeriğidir (dil denetiminde özel ad).
var sorunOrnekIcerigi = []string{"Menü bozuk", "Telefonda açılmıyor", "Bende de"}

// ornekSorunEkle, ornekProje'nin projesine ayşe'nin açtığı, yorumlu bir sorun ekler.
func ornekSorunEkle(t *testing.T, m model) {
	t.Helper()
	id := mustOlay(t, m.dataDir, m.aktifProje.ID, Olay{Tur: olaySorun, Baslik: sorunOrnekIcerigi[0], Metin: sorunOrnekIcerigi[1], Yazar: "ayşe", TS: simdi().Add(-time.Hour)})
	mustOlay(t, m.dataDir, m.aktifProje.ID, Olay{Tur: olayYorum, Hedef: id, Metin: sorunOrnekIcerigi[2], Yazar: "kurucu", TS: simdi()})
}

// TestSorunEkrani_AcYorumlaKapat: terminalde sorun açılır, yorumlanır,
// kapatılır; her olay çevrimiçi üyeye bildirim DM'i olmadan gönderilir.
func TestSorunEkrani_AcYorumlaKapat(t *testing.T) {
	peerID := testImzalayicisi(t)
	m, _, _ := ornekProje(t, 100, 30)
	m.identity.PeerID = peerID
	// ornekProje grup panelinden geçerken proje listesi eşitleme DM'i yollar;
	// bu test yalnızca sorun olaylarının bildirim DM'i atmadığını ölçer.
	m.client.(*sahteIstemci).dogrudan = nil
	m = bas(t, m, "s")
	if m.ekran != ekSorunlar || !strings.Contains(ekranMetni(t, m), "Henüz sorun yok") {
		t.Fatalf("sorunlar ekranı: %v\n%s", m.ekran, ekranMetni(t, m))
	}
	m = bas(t, m, "n", "enter")
	if m.ekran != ekSorunOlustur || !m.isErr {
		t.Fatalf("başlıksız sorun açılmamalı: %v %q", m.ekran, m.notice)
	}
	m = bas(t, m, "Menü bozuk", "tab", "Telefonda", "enter")
	if m.ekran != ekSorun || !strings.Contains(m.notice, "açıldı") || !strings.Contains(m.notice, "1 çevrimiçi üyeye gönderildi") {
		t.Fatalf("sorun açılınca: %v %q", m.ekran, m.notice)
	}
	icerik := ekranMetni(t, m)
	for _, parca := range []string{"Menü bozuk", "Telefonda", "açık", "kurucu açtı", "✓"} {
		if !strings.Contains(icerik, parca) {
			t.Errorf("ayrıntıda %q yok:\n%s", parca, icerik)
		}
	}
	m = bas(t, m, "y", "Bende de", "enter")
	if m.ekran != ekSorun || !strings.Contains(ekranMetni(t, m), "kurucu yorum yaptı") {
		t.Fatalf("yorumdan sonra: %v %q\n%s", m.ekran, m.notice, ekranMetni(t, m))
	}
	m = bas(t, m, "x")
	if k, _ := m.acikSorun(); k.Durum != durumKapali {
		t.Fatalf("kapatma: %+v %q", k, m.notice)
	}
	m = bas(t, m, "esc")
	if m.ekran != ekSorunlar || !strings.Contains(ekranMetni(t, m), "kapalı") {
		t.Errorf("liste: %s", ekranMetni(t, m))
	}
	p, _ := projeOku(m.dataDir, m.aktifProje.ID)
	if p.GonderilenOlay[pUye] != 3 {
		t.Errorf("çevrimiçi üyeye giden olay sayacı %d", p.GonderilenOlay[pUye])
	}
	if c := m.client.(*sahteIstemci); len(c.dogrudan) != 0 {
		t.Errorf("olay gönderimi DM atmamalı: %v", c.dogrudan)
	}
}

// TestArayuz_Sorunlar: masaüstünde Sorunlar sekmesi, yeni sorun diyaloğu
// (çok satırlı açıklama korunur), yorum formu ve kapatma düğmesi.
func TestArayuz_Sorunlar(t *testing.T) {
	peerID := testImzalayicisi(t)
	s := arayuztest.Yeni(newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "kurucu", PeerID: peerID}, t.TempDir()))
	s.Gonder(arayuz.Merhaba{Surum: 1, Dil: "tr"})
	projeKur(t, s)
	s.Yurut(s.SekmeSec("projeSekmeleri", "sorunlar"), 4)
	if k := listeOgeleri(t, s.Ekran(), "sorunlar"); len(k) != 0 {
		t.Fatalf("boş proje: %+v", k)
	}
	s.Yurut(s.Tikla("yeniSorun"), 2)
	if d := s.Ekran().Diyalog; d == nil || d.ID != "sorunD" {
		t.Fatalf("yeni sorun diyaloğu açılmadı: %+v", d)
	}
	s.Yurut(s.FormGonder("sorunFormu", map[string]string{"baslik": " "}), 2)
	if modeli(s).ekran != ekSorunOlustur || !ekrandaVar(s.Ekran(), "boş olamaz") {
		t.Fatalf("boş başlık: %v %v", modeli(s).ekran, arayuztest.Metinler(s.Ekran()))
	}
	s.Yurut(s.FormGonder("sorunFormu", map[string]string{"baslik": "Menü bozuk", "metin": "satır bir\nsatır iki"}), 4)
	k := listeOgeleri(t, s.Ekran(), "sorunlar")
	if len(k) != 1 || len(k[0].Rozetler) != 1 || k[0].Rozetler[0].Metin != "açık" {
		t.Fatalf("liste: %+v", k)
	}
	if s.Ekran().Diyalog != nil || !ekrandaVar(s.Ekran(), "satır bir\nsatır iki") {
		t.Fatalf("ayrıntı: %v", arayuztest.Metinler(s.Ekran()))
	}
	s.Yurut(s.FormGonder("yorumFormu", map[string]string{"metin": "bende de\nikinci satır"}), 4)
	if !ekrandaVar(s.Ekran(), "kurucu yorum yaptı") || !ekrandaVar(s.Ekran(), "bende de\nikinci satır") {
		t.Fatalf("yorum: %v", arayuztest.Metinler(s.Ekran()))
	}
	if modeli(s).sorun.yorumTaslak != "" {
		t.Error("gönderilen yorum formda kalmamalı")
	}
	s.Yurut(s.Tikla("sorunDurumu"), 4)
	if k := listeOgeleri(t, s.Ekran(), "sorunlar"); k[0].Rozetler[0].Metin != "kapalı" {
		t.Fatalf("kapatma: %+v %q", k, modeli(s).notice)
	}
	arayuztest.Denetle(t, s.Ekran())
}
