package eklenti

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/pluginapi"
)

// kontrolMesaji, çalışan kontrollerin kanalından sıradaki mesajı bekler.
func kontrolMesaji(t *testing.T, kanal chan tea.Msg) tea.Msg {
	t.Helper()
	select {
	case msg := <-kanal:
		return msg
	case <-time.After(time.Minute):
		t.Fatal("kontroller bir dakikada bitmedi")
		return nil
	}
}

// kontrolSur, kontroller bitene dek kanalın mesajlarını modele verir;
// bitince dönen yayın komutunu bir kez işler. Kanalı dinleyen komutlar
// (kontrolDinle) çalıştırılmaz: kanalı yalnızca bu döngü okur.
func kontrolSur(t *testing.T, m model) model {
	t.Helper()
	if m.kontrol == nil || m.kontrol.kanal == nil {
		t.Fatal("kontroller çalışmıyor")
	}
	kanal := m.kontrol.kanal
	for {
		msg := kontrolMesaji(t, kanal)
		mm, cmd := m.Update(msg)
		m = mm.(model)
		if _, ok := msg.(kontrolBitti); ok {
			return isle(t, m, cmd)
		}
	}
}

// arayuzdeKontrolSur, kontrolSur'un masaüstü sürücüsüyle olanıdır.
func arayuzdeKontrolSur(t *testing.T, s *arayuztest.Surucu) {
	t.Helper()
	m := modeli(s)
	if m.kontrol == nil || m.kontrol.kanal == nil {
		t.Fatalf("kontroller çalışmıyor: %q", m.notice)
	}
	kanal := m.kontrol.kanal
	for {
		msg := kontrolMesaji(t, kanal)
		cmd := s.Gonder(msg)
		if _, ok := msg.(kontrolBitti); ok {
			s.Yurut(cmd, 2)
			return
		}
	}
}

// TestKontrol_Terminal: istek ekranında c, bu bilgisayarda onaylanmamış
// checks.json'un komutlarını ve isteği başkasının açtığını gösterir; y ile
// kontroller çalışır, imzalı sonuç isteğe eklenir, rozet ve kalanın çıktısı
// görünür; onay hatırlanır. İstek güncellenip checks.json değişince onay
// yeniden sorulur; çalışan kontrol c ile durdurulur ve sonuç yayınlanmaz.
func TestKontrol_Terminal(t *testing.T) {
	m, _, _ := ornekProje(t, 80, 40)
	ayse := yeniTestKimligi(t)
	ben := testImzalayicisi(t)
	m.identity = pluginapi.IdentityInfo{Name: "ben", PeerID: ben}
	g := *m.aktifGrup
	g.uyeEkleGuncelle(Uye{Ad: "ben", PeerID: ben})
	if err := grupKaydet(m.dataDir, g); err != nil {
		t.Fatal(err)
	}
	m.aktifGrup = &g

	p, err := projeOku(m.dataDir, m.aktifProje.ID)
	if err != nil {
		t.Fatal(err)
	}
	calisma := m.calismaDir()
	ilkVeri := kontrolJSON(t,
		map[string]any{"name": "birim", "run": "echo merhaba"},
		map[string]any{"name": "denetim", "run": "echo deneme-ciktisi && exit 3"})
	yazDosya(t, calisma, kontrolDosyasiYolu, string(ilkVeri))
	uc := kaydet(t, m.dataDir, p.ID, calisma, p.Dallar["ana"], "Kontroller eklendi")
	p.Dallar["ozellik"] = uc
	if err := projeKaydet(m.dataDir, p); err != nil {
		t.Fatal(err)
	}
	var id string
	ayse.olarak(t, func() {
		id = mustOlay(t, m.dataDir, p.ID, Olay{Tur: olayIstek, Baslik: "Kontrollü istek", KaynakDal: "ozellik", HedefDal: "ana",
			Kayit: uc, Yazar: "ayşe", TS: simdi()})
	})

	m = bas(t, m, "i", "enter")
	if metin := ekranMetni(t, m); m.ekran != ekIstek || !strings.Contains(metin, "Kontroller isteğin son kaydında henüz çalışmadı.") ||
		!strings.Contains(metin, "c kontroller") {
		t.Fatalf("istek: %v\n%s", m.ekran, metin)
	}
	m = bas(t, m, "c")
	metin := ekranMetni(t, m)
	if m.ekran != ekOnay {
		t.Fatalf("onaylanmamış checks.json onay sormadı: %v %q", m.ekran, m.notice)
	}
	for _, parca := range []string{"Kontroller bu bilgisayarda çalıştırılsın mı?", "İsteği ayşe açtı", "• birim: echo merhaba (10 dk)",
		"• denetim: echo deneme-ciktisi && exit 3"} {
		if !strings.Contains(metin, parca) {
			t.Errorf("onayda %q yok:\n%s", parca, metin)
		}
	}
	// Vazgeçilirse hiçbir şey çalışmaz ve onay hatırlanmaz.
	m = bas(t, m, "n")
	if m.ekran != ekIstek || m.kontrolSuruyor(id) || kontrolGuveniliMi(m.dataDir, p.ID, mustKontrolDosyasi(t, ilkVeri).Ozet) {
		t.Fatalf("vazgeç: %v", m.ekran)
	}

	m = bas(t, m, "c")
	m, _ = tusla(m, tusBas("y"))
	if m.ekran != ekIstek || !m.kontrolSuruyor(id) {
		t.Fatalf("onaydan sonra kontroller başlamadı: %v %q", m.ekran, m.notice)
	}
	if metin := ekranMetni(t, m); !strings.Contains(metin, "⟳ Kontroller çalışıyor: birim (1/2)") || !strings.Contains(metin, "c kontrolleri durdur") {
		t.Errorf("çalışırken:\n%s", metin)
	}
	m = kontrolSur(t, m)
	if !m.isErr || m.notice != "Kontroller kaldı: denetim; imzalı sonuç isteğe eklendi." {
		t.Fatalf("sonuç: %q", m.notice)
	}
	k, _ := m.acikSorun()
	if len(k.Kontroller) != 1 || k.Kontroller[0].Peer != ben || k.Kontroller[0].Kayit != uc || k.Kontroller[0].gecti() {
		t.Fatalf("isteğe eklenen sonuç: %+v", k.Kontroller)
	}
	metin = ekranMetni(t, m)
	for _, parca := range []string{"✗ Kontroller kaldı: denetim · ben · ", "Bu bilgisayardaki son çalıştırma (" + kisa7(uc) + ")",
		"✓ birim · geçti", "✗ denetim · kaldı (çıkış 3)", "│ deneme-ciktisi"} {
		if !strings.Contains(metin, parca) {
			t.Errorf("sonuçta %q yok:\n%s", parca, metin)
		}
	}

	// Onay bu checks.json için hatırlanır: yeniden çalıştırma onay sormaz.
	m, _ = tusla(m, tusBas("c"))
	if m.ekran != ekIstek || !m.kontrolSuruyor(id) {
		t.Fatalf("güvenilen checks.json yeniden onay sordu: %v %q", m.ekran, m.notice)
	}
	m = kontrolSur(t, m)
	if k, _ := m.acikSorun(); len(k.Kontroller) != 2 {
		t.Fatalf("ikinci çalıştırma: %d sonuç", len(k.Kontroller))
	}

	// ayşe isteği günceller ve checks.json'u değiştirir: yeni komutlar yeniden
	// onaylanmalı. Uzun süren kontrol c ile durdurulur, sonuç yayınlanmaz.
	yazDosya(t, calisma, kontrolDosyasiYolu, string(kontrolJSON(t,
		map[string]any{"name": "uzun", "run": kabuk("ping -n 30 127.0.0.1 >nul", "sleep 30")})))
	uc2 := kaydet(t, m.dataDir, p.ID, calisma, uc, "Uzun kontrol")
	ayse.olarak(t, func() {
		mustOlay(t, m.dataDir, p.ID, Olay{Tur: olayGuncelle, Hedef: id, Kayit: uc2, Yazar: "ayşe", TS: simdi().Add(time.Minute)})
	})
	// Ağdan gelen olay konuları yeniden yükletir; burada elle yüklenir.
	m = bas(t, m.konulariYukle(), "esc", "enter")
	if k, _ := m.acikSorun(); k.Uc != uc2 {
		t.Fatalf("güncelleme uygulanmadı: %s", kisa7(k.Uc))
	}
	if metin := ekranMetni(t, m); !strings.Contains(metin, "Kontroller isteğin son kaydında henüz çalışmadı.") {
		t.Errorf("eski kaydın sonucu yeni uca sayıldı:\n%s", metin)
	}
	m = bas(t, m, "c")
	if m.ekran != ekOnay || !strings.Contains(ekranMetni(t, m), "• uzun: ") {
		t.Fatalf("değişen checks.json yeniden onay sormadı: %v\n%s", m.ekran, ekranMetni(t, m))
	}
	m, _ = tusla(m, tusBas("y"))
	m, _ = tusla(m, tusBas("c"))
	if m.notice != "Kontroller durduruluyor…" {
		t.Fatalf("durdur: %q", m.notice)
	}
	baslangic := time.Now()
	m = kontrolSur(t, m)
	if gecen := time.Since(baslangic); gecen > 20*time.Second {
		t.Errorf("durdurma süreci sonlandırmadı: %v", gecen)
	}
	if m.isErr || m.notice != "Kontroller durduruldu; sonuç yayınlanmadı." {
		t.Fatalf("durdurulan kontroller: %q", m.notice)
	}
	if k, _ := m.acikSorun(); len(k.Kontroller) != 2 {
		t.Fatalf("durdurulan kontrolün sonucu yayınlandı: %+v", k.Kontroller)
	}
	if metin := ekranMetni(t, m); !strings.Contains(metin, "✗ uzun · durduruldu") {
		t.Errorf("durdurulan çalıştırma:\n%s", metin)
	}
}

// TestArayuz_Kontroller: masaüstünde isteğin kartındaki Kontrolleri çalıştır
// düğmesi onaylanmamış checks.json'un komutlarını onay kutusunda gösterir;
// tıklanınca kontroller çalışır, rozet ve son çalıştırma kartta görünür ve
// onay hatırlanır. Web UI'nin istek listesi de rozeti taşır.
func TestArayuz_Kontroller(t *testing.T) {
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
	veri := kontrolJSON(t, map[string]any{"name": "birim", "run": "echo merhaba"})
	yazDosya(t, dir, kontrolDosyasiYolu, string(veri))
	arayuzdenKaydet(t, s, "kontroller")
	s.Yurut(s.SekmeSec("projeSekmeleri", "istekler"), 4)
	s.Yurut(s.Tikla("yeniIstek"), 2)
	s.Yurut(s.FormGonder("istekFormu", map[string]string{"baslik": "Kontrollü", "kaynak": "ozellik", "hedef": "ana", "metin": ""}), 4)

	dugme := "kontrolCalistir/" + mustKontrolDosyasi(t, veri).Ozet[:16]
	o, ok := arayuztest.Bul(s.Ekran(), dugme)
	if !ok || o.Onay == nil || !strings.Contains(o.Onay.Metin, "• birim: echo merhaba") || o.Onay.Dugme != "Onayla ve çalıştır" {
		t.Fatalf("düğme: %+v\n%v", o, arayuztest.Metinler(s.Ekran()))
	}
	if strings.Contains(o.Onay.Metin, "İsteği") {
		t.Errorf("kendi isteğinde başkasının kodu uyarısı: %q", o.Onay.Metin)
	}
	if !ekrandaVar(s.Ekran(), "Kontroller isteğin son kaydında henüz çalışmadı.") {
		t.Errorf("henüz çalışmadı yazmıyor: %v", arayuztest.Metinler(s.Ekran()))
	}

	s.Gonder(arayuz.Olay{Olay: arayuz.OlayTikla, ID: dugme})
	if m := modeli(s); m.kontrol == nil || !m.kontrol.calisiyor {
		t.Fatalf("kontroller başlamadı: %q", m.notice)
	}
	if !ekrandaVar(s.Ekran(), "⟳ Kontroller çalışıyor: birim (1/1)") {
		t.Errorf("çalışırken: %v", arayuztest.Metinler(s.Ekran()))
	}
	if _, ok := arayuztest.Bul(s.Ekran(), "kontrolDurdur"); !ok {
		t.Error("çalışırken durdur düğmesi yok")
	}
	arayuzdeKontrolSur(t, s)
	m = modeli(s)
	if m.isErr || m.notice != "Kontroller geçti; imzalı sonuç isteğe eklendi." {
		t.Fatalf("sonuç: %q", m.notice)
	}
	for _, parca := range []string{"✓ Kontroller geçti (1) · kurucu · ", "Bu bilgisayardaki son çalıştırma", "echo merhaba"} {
		if !ekrandaVar(s.Ekran(), parca) {
			t.Errorf("kartta %q yok: %v", parca, arayuztest.Metinler(s.Ekran()))
		}
	}
	if o, ok := arayuztest.Bul(s.Ekran(), dugme); !ok || o.Onay != nil {
		t.Errorf("onay hatırlanmadı: %+v", o)
	}

	k, _ := m.acikSorun()
	if w := webKonuOzetiCikar(m.webBaglami(), k); w.Kontrol != kontrolGecti {
		t.Errorf("Web UI rozeti: %q", w.Kontrol)
	}
}

// ornekKontrolEkranlari, checks.json'lu bir isteğin kontrol ekranlarıdır:
// henüz çalışmamış, onay, çalışırken ve kalan bir kontrolün sonucu. Her
// ekran kontrol durumunun kendi kopyasını taşır (model kopyaları aynı
// göstericiyi paylaşır).
func ornekKontrolEkranlari(t *testing.T, w, h int) map[string]model {
	t.Helper()
	ayir := func(m model) model {
		k := *m.kontrol
		m.kontrol = &k
		return m
	}
	m, _, _ := ornekProje(t, w, h)
	ben := yeniTestKimligi(t)
	m.identity.PeerID = ben.peerID
	g := *m.aktifGrup
	g.uyeEkleGuncelle(Uye{Ad: "kurucu", PeerID: ben.peerID})
	if err := grupKaydet(m.dataDir, g); err != nil {
		t.Fatal(err)
	}
	m.aktifGrup = &g
	yazDosya(t, m.calismaDir(), kontrolDosyasiYolu, string(kontrolJSON(t,
		map[string]any{"name": "unit", "run": "echo ok"},
		map[string]any{"name": "lint", "run": "echo lint-output && exit 3", "timeout": "90s"})))
	ornekIstekEkle(t, m)
	istek := bas(t, m, "i", "enter")
	onay := bas(t, ayir(istek), "c")
	suruyor, _ := tusla(ayir(onay), tusBas("y"))
	ekranlar := map[string]model{"istek-kontrol": istek, "kontrol-onay": onay, "kontrol-suruyor": suruyor}
	ben.olarak(t, func() { ekranlar["kontrol-sonuc"] = kontrolSur(t, ayir(suruyor)) })
	if k, _ := ekranlar["kontrol-sonuc"].acikSorun(); len(k.Kontroller) != 1 {
		t.Fatalf("kontrol sonucu isteğe eklenmedi: %q", ekranlar["kontrol-sonuc"].notice)
	}
	return ekranlar
}
