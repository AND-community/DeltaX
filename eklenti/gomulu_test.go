package eklenti

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/pluginapi"
	"github.com/lucian95511/and/pluginapi/pluginapitest"
)

// imzalayiciyiKoru, testin değiştirdiği süreç geneli imzalayıcıyı geri koyar.
func imzalayiciyiKoru(t *testing.T) {
	t.Helper()
	imzaMu.Lock()
	eski := kayitImzalayicisi
	imzaMu.Unlock()
	t.Cleanup(func() {
		imzaMu.Lock()
		kayitImzalayicisi = eski
		imzaMu.Unlock()
	})
}

// gomuluSurucu, AND'ın kendi sürecinde (telefonda) çalışan DeltaX'i süren
// sürücüdür (ağ sahte istemcidir).
func gomuluSurucu(t *testing.T) *arayuztest.Surucu {
	t.Helper()
	dataDir := t.TempDir()
	m := newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "kurucu", PeerID: pKurucu}, dataDir)
	m.gomulu = true
	m.web.kok = gomuluWebKoku(dataDir)
	s := arayuztest.Yeni(m)
	s.Gonder(arayuz.Merhaba{Surum: 1, Dil: "tr"})
	return s
}

func TestGomulu_NewKimlikle(t *testing.T) {
	imzalayiciyiKoru(t)
	client := pluginapitest.Yeni().Test(t, "sign")
	dataDir := t.TempDir()
	m, ok := New(client, dataDir).(model)
	if !ok {
		t.Fatalf("kimlik alınınca asıl model açılmalıydı: %T", New(client, dataDir))
	}
	if !m.gomulu || m.identity.PeerID != pluginapitest.VarsayilanKimlik.PeerID || m.dataDir != dataDir {
		t.Errorf("model: gomulu=%v kimlik=%q veri=%q", m.gomulu, m.identity.PeerID, m.dataDir)
	}
	if want := filepath.Join(dataDir, "DeltaX", "arayuz"); m.web.kok != want {
		t.Errorf("web kökü %q; %q beklenirdi", m.web.kok, want)
	}
	imzaMu.Lock()
	s := kayitImzalayicisi
	imzaMu.Unlock()
	if s == nil || s.peerID != pluginapitest.VarsayilanKimlik.PeerID {
		t.Errorf("kayıtlar AND kimliğiyle imzalanmalı: %+v", s)
	}
}

// AND'ın API'si yoksa (istemci nil) DeltaX çökmez, nedenini söyler; yeniden
// denenecek bir şey olmadığından düğme yoktur.
func TestGomulu_NewIstemcisiz(t *testing.T) {
	s := arayuztest.Yeni(New(nil, t.TempDir()))
	s.Gonder(arayuz.Merhaba{Surum: arayuz.Surum, Dil: "tr"})
	e := s.Ekran()
	if !ekrandaVar(e, "bağlanılamadı") {
		t.Errorf("neden yazmıyor: %v", arayuztest.Metinler(e))
	}
	if _, ok := arayuztest.Bul(e, "kimlikYeniden"); ok {
		t.Error("istemci yokken yeniden dene düğmesi olmamalı")
	}
	arayuztest.Denetle(t, e)
}

// Kimlik henüz yoksa bekleme ekranı açılır; "Yeniden dene" kimliği alınca
// asıl model açılır ve AND'ın merhabasını da alır.
func TestGomulu_KimlikBeklenir(t *testing.T) {
	imzalayiciyiKoru(t)
	sahte := pluginapitest.Yeni()
	sahte.KimlikAyarla(pluginapitest.Kimlik{Ad: "deneme"})
	client := sahte.Test(t)
	s := arayuztest.Yeni(New(client, t.TempDir()))
	s.Gonder(arayuz.Merhaba{Surum: 1, Dil: "tr"})
	if _, ok := s.Model().(kimlikBekleyen); !ok {
		t.Fatalf("kimliksiz açılış bekleme ekranı olmalıydı: %T", s.Model())
	}
	if !ekrandaVar(s.Ekran(), "henüz hazır değil") {
		t.Errorf("bekleme nedeni yok: %v", arayuztest.Metinler(s.Ekran()))
	}

	// Kimlik hâlâ yokken yeniden denemek ekranda kalır.
	cmd := s.Tikla("kimlikYeniden")
	if cmd == nil {
		t.Fatal("yeniden dene komut döndürmedi")
	}
	if !s.Ekran().Mesgul {
		t.Error("denenirken ekran meşgul görünmeli")
	}
	if s.Tikla("kimlikYeniden") != nil {
		t.Error("deneme sürerken ikinci deneme başlamamalı")
	}
	s.Gonder(cmd())
	if _, ok := s.Model().(kimlikBekleyen); !ok {
		t.Fatalf("kimlik yokken bekleme ekranında kalmalıydı: %T", s.Model())
	}

	sahte.KimlikAyarla(pluginapitest.VarsayilanKimlik)
	s.Gonder(s.Tikla("kimlikYeniden")())
	m, ok := s.Model().(model)
	if !ok {
		t.Fatalf("kimlik gelince asıl model açılmalıydı: %T", s.Model())
	}
	if !m.gomulu || !m.arayuzKipi || m.identity.PeerID != pluginapitest.VarsayilanKimlik.PeerID {
		t.Errorf("açılan model: gomulu=%v arayuzKipi=%v kimlik=%q", m.gomulu, m.arayuzKipi, m.identity.PeerID)
	}
}

// Telefonda klasör işlemleri ve dışa aktarma yoktur: düğmeleri görünmez,
// olayları bir şey yapmaz; yeni proje DeltaX'in kendi klasöründe kurulur.
func TestGomulu_KlasorIslemleriKapali(t *testing.T) {
	s := gomuluSurucu(t)
	projeKur(t, s)
	e := s.Ekran()
	for _, id := range []string{"disaAktar", "klasoruAc", "klasoruDegistir"} {
		if _, ok := arayuztest.Bul(e, id); ok {
			t.Errorf("%q düğmesi telefonda görünmemeli", id)
		}
	}
	if _, ok := arayuztest.Bul(e, "gonder"); !ok {
		t.Error("gönder düğmesi telefonda da olmalı")
	}
	arayuztest.Denetle(t, e)

	yol := modeli(s).aktifProje.CalismaYolu
	for _, olay := range []arayuz.Olay{
		{ID: "klasoruAc"}, {ID: "klasoruDegistir"}, {ID: "disaAktar"},
		{ID: "klasorFormu", Degerler: map[string]string{"yol": t.TempDir()}},
		{ID: "disaAktarFormu", Degerler: map[string]string{"hedef": t.TempDir()}},
	} {
		s.Yurut(s.Olay(olay), 3)
		m := modeli(s)
		if !m.isErr || !strings.Contains(m.notice, "klasör") {
			t.Errorf("%s: uyarı yok: %q", olay.ID, m.notice)
		}
		if m.ekran == ekKlasorDegistir || m.ekran == ekDisaAktar {
			t.Errorf("%s: klasör ekranı açılmamalıydı", olay.ID)
		}
		if m.aktifProje.CalismaYolu != yol {
			t.Errorf("%s: çalışma klasörü değişti: %q", olay.ID, m.aktifProje.CalismaYolu)
		}
	}
}

func TestGomulu_YeniProjeKendiKlasorunde(t *testing.T) {
	s := gomuluSurucu(t)
	s.Yurut(s.Ac("gruplar", grupKur(t, s, "Ekip")), 2)
	s.Tikla("yeniProje")
	if _, ok := arayuztest.Bul(s.Ekran(), "klasor"); ok {
		t.Error("yeni proje formunda klasör alanı telefonda olmamalı")
	}
	s.Yurut(s.FormGonder("projeFormu", map[string]string{"ad": "tel", "klasor": t.TempDir()}), 4)
	p := listeOgeleri(t, s.Ekran(), "projeler")
	if len(p) != 1 {
		t.Fatalf("proje kurulamadı: %+v", p)
	}
	s.Yurut(s.Ac("projeler", p[0].ID), 6)
	if y := modeli(s).aktifProje.CalismaYolu; y != "" {
		t.Errorf("telefonda proje kendi klasöründe olmalı, %q verildi", y)
	}
}

// Kontroller telefonda çalıştırılmaz: hiçbir yoldan başlamaz ve onay da
// kaydedilmez.
func TestGomulu_KontrollerCalismaz(t *testing.T) {
	m := model{gomulu: true}
	for ad, f := range map[string]func() (model, bool){
		"baslat": func() (model, bool) { y, c := m.kontrolleriBaslat(Konu{}); return y.(model), c == nil },
		"onayla": func() (model, bool) { y, c := m.kontrolleriOnaylaVeCalistir(Konu{}, "abc"); return y.(model), c == nil },
		"calistir": func() (model, bool) {
			y, c := m.kontrolleriCalistir(Konu{}, kontrolDosyasi{})
			return y.(model), c == nil
		},
	} {
		y, komutsuz := f()
		if !komutsuz || !y.isErr || y.notice != gomuluKontrolUyarisi() || y.kontrol != nil {
			t.Errorf("%s: komutsuz=%v uyarı=%q kontrol=%v", ad, komutsuz, y.notice, y.kontrol)
		}
	}
	if y := m.surumArsivle(Surum{}); !y.isErr || y.notice != gomuluKlasorUyarisi() {
		t.Errorf("sürüm arşivi telefonda yazılmamalı: %q", y.notice)
	}
}

// Zengin sayfa telefonda DeltaX'in veri klasörüne çıkarılır ve AND onu
// WebUIDizini ile bulur; damgasız ya da eksik sayfa yok sayılır.
func TestGomulu_WebUIDizini(t *testing.T) {
	dataDir := t.TempDir()
	m := newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "kurucu", PeerID: pKurucu}, dataDir)
	m.gomulu = true
	m.web.kok = gomuluWebKoku(dataDir)
	if _, _, ok := m.WebUIDizini(); ok {
		t.Fatal("sayfa çıkarılmadan bulunmamalı")
	}
	_, cmd := m.Update(arayuz.Merhaba{Surum: arayuz.Surum, Dil: "tr"})
	if cmd == nil {
		t.Fatal("merhabadan sonra sayfa çıkarılmalı")
	}
	if msg, ok := cmd().(webUIKurulduMsg); !ok || msg.err != nil {
		t.Fatalf("sayfa çıkarılamadı: %#v", msg)
	}
	dizin, giris, ok := m.WebUIDizini()
	if !ok || giris != "index.html" || dizin != filepath.Join(dataDir, "DeltaX", "arayuz", "assets", "ui") {
		t.Fatalf("WebUIDizini = %q, %q, %v", dizin, giris, ok)
	}
	m.gomulu = false
	if _, _, ok := m.WebUIDizini(); ok {
		t.Error("exe'de sayfayı AND manifest'ten bulur; WebUIDizini boş dönmeli")
	}
}

// Kimlik beklenirken açılan oturumda da AND sayfayı bulabilmeli (yoksa kimlik
// gelince zengin sayfa o oturumda hiç bağlanmaz), ama bekleme ekranının
// üstüne çıkmamalı: önceki açılıştan kalan sayfa eski veriyi gösterirdi.
func TestGomulu_KimlikBeklerkenSayfa(t *testing.T) {
	imzalayiciyiKoru(t)
	dataDir := t.TempDir()
	if err := webUIKur(gomuluWebKoku(dataDir)); err != nil {
		t.Fatal(err)
	}
	sahte := pluginapitest.Yeni()
	sahte.KimlikAyarla(pluginapitest.Kimlik{Ad: "deneme"})
	k, ok := New(sahte.Test(t), dataDir).(kimlikBekleyen)
	if !ok {
		t.Fatalf("kimliksiz açılış bekleme ekranı olmalıydı: %T", New(sahte.Test(t), dataDir))
	}
	dizin, giris, ok := k.WebUIDizini()
	if !ok || giris != "index.html" || dizin != filepath.Join(dataDir, "DeltaX", "arayuz", "assets", "ui") {
		t.Errorf("WebUIDizini = %q, %q, %v", dizin, giris, ok)
	}
	if !k.Arayuz().WebGizle {
		t.Error("bekleme ekranında sayfa gizlenmeli")
	}
	if _, _, ok := (kimlikBekleyen{dataDir: dataDir, hata: "x"}).WebUIDizini(); ok {
		t.Error("istemci yokken sayfa bağlanmamalı")
	}
}

// Telefonda sayfa da yazılamayan kaynak kodu arşivini önermez.
func TestGomulu_SayfaTelefonuBilir(t *testing.T) {
	s := gomuluSurucu(t)
	projeKur(t, s)
	o := modeli(s).webProjeOzeti()
	if !o.Telefon {
		t.Error("telefonda sayfa özeti telefon demeli")
	}
	if b, err := json.Marshal(o); err != nil || !strings.Contains(string(b), `"telefon":true`) {
		t.Errorf("özet JSON'u: %s %v", b, err)
	}
	m := modeli(s)
	m.gomulu = false
	if m.webProjeOzeti().Telefon {
		t.Error("exe'de telefon bayrağı olmamalı")
	}

	b, err := gomuluUI.ReadFile(gomuluUIKoku + "/app.js")
	if err != nil {
		t.Fatal(err)
	}
	kaynak := string(b)
	i := strings.Index(kaynak, `islem("surumArsiv"`)
	if i < 0 || strings.Count(kaynak, `islem("surumArsiv"`) != 1 {
		t.Fatal("app.js'te tek bir kaynak kodu arşivi düğmesi beklenirdi")
	}
	if onu := kaynak[max(0, i-300):i]; !strings.Contains(onu, "D.proje.telefon") {
		t.Error("kaynak kodu arşivi düğmesi telefonda gizlenmiyor")
	}
}
