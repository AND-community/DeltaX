package eklenti

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/pluginapi"
)

// webImzaliSurucu, imzalı kimlikle (kurucu) AND arayüz protokolü 4'te
// açılmış, sayfası hazır bir DeltaX'tir. Projesinde a.txt'li ilk kayıt ve
// b.txt'yi ekleyen ozellik dalı vardır; etkin dal ozellik'tir.
func webImzaliSurucu(t *testing.T) (*arayuztest.Surucu, string) {
	t.Helper()
	peerID := testImzalayicisi(t)
	s := arayuztest.Yeni(newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "kurucu", PeerID: peerID}, t.TempDir()))
	s.Yurut(s.Gonder(arayuz.Merhaba{Surum: arayuz.Surum, Dil: "tr"}), 1)
	s.Gonder(webUIKurulduMsg{})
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
	dosyaYaz(t, dir, "b.txt", "x\ny\n")
	arayuzdenKaydet(t, s, "b")
	return s, peerID
}

// webIste, sayfanın bir veri isteğini gönderir ve yanıtının verisini v'ye
// çözer (yanıt hatalıysa hatayı döndürür).
func webIste(t *testing.T, s *arayuztest.Surucu, ne string, ek map[string]any, v any) string {
	t.Helper()
	s.WebMesajlari()
	istek := map[string]any{"tur": "istek", "no": 41, "ne": ne}
	for k, d := range ek {
		istek[k] = d
	}
	s.Yurut(s.Web(istek), 2)
	for _, m := range webMesajlariniCoz(t, s) {
		if m["tur"] != "cevap" || m["no"] != float64(41) {
			continue
		}
		if h, _ := m["hata"].(string); h != "" {
			return h
		}
		b, err := json.Marshal(m["veri"])
		if err != nil {
			t.Fatal(err)
		}
		// Önceki yanıtın, bu yanıtta olmayan (omitempty) alanları kalmasın.
		reflect.ValueOf(v).Elem().SetZero()
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatalf("%s yanıtı çözülemedi: %v: %s", ne, err, b)
		}
		return ""
	}
	t.Fatalf("%s isteği yanıtlanmadı", ne)
	return ""
}

// sonVeriDamgasi, sayfaya giden son proje özetinin veri damgasıdır.
func sonVeriDamgasi(t *testing.T, s *arayuztest.Surucu) string {
	t.Helper()
	var sira float64 = -1
	damga := ""
	for _, m := range webMesajlariniCoz(t, s) {
		if m["tur"] != "proje" || m["sira"].(float64) < sira {
			continue
		}
		sira = m["sira"].(float64)
		p, _ := m["proje"].(map[string]any)
		damga, _ = p["veri"].(string)
	}
	return damga
}

// TestWebUI_Istekler: sayfadan istek açılır (diyalog sayfanın üstünde),
// incelenir, satıra ve konuya yorum yazılır, etiketlenir, atanır; hedef dala
// geçilip birleştirilir. Her adımda sayfaya yeni veri damgası gider.
func TestWebUI_Istekler(t *testing.T) {
	s, peerID := webImzaliSurucu(t)
	s.Yurut(s.Web(map[string]any{"tur": "sekme", "sekme": "istekler"}), 4)
	if m := modeli(s); m.ekran != ekIstekler || m.web.sekme != "istekler" {
		t.Fatalf("istekler sekmesi: ekran=%v sekme=%q", m.ekran, m.web.sekme)
	}
	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayTikla, "oge": "yeniIstek"}), 2)
	if e := s.Ekran(); e.WebGizle || e.Diyalog == nil || e.Diyalog.ID != "istekD" {
		t.Fatalf("yeni istek diyaloğu sayfanın üstünde açılmadı: WebGizle=%v diyalog=%+v", e.WebGizle, e.Diyalog)
	}
	s.WebMesajlari()
	s.Yurut(s.FormGonder("istekFormu", map[string]string{"baslik": "B dosyası", "metin": "Lütfen bakın", "kaynak": "ozellik", "hedef": "ana"}), 4)
	if m := modeli(s); m.isErr {
		t.Fatalf("istek açılamadı: %s", m.notice)
	}
	damga := sonVeriDamgasi(t, s)
	if damga == "" {
		t.Fatal("istek açılınca sayfaya proje özeti gitmedi")
	}

	var liste webKonularCevabi
	if h := webIste(t, s, "konular", map[string]any{"konuTuru": "istek"}, &liste); h != "" || len(liste.Konular) != 1 {
		t.Fatalf("konular = %+v (%s)", liste, h)
	}
	k := liste.Konular[0]
	if k.Baslik != "B dosyası" || k.Durum != durumAcik || k.Kaynak != "ozellik" || k.Hedef != "ana" || !k.Benim || k.Tur != olayIstek {
		t.Errorf("istek özeti = %+v", k)
	}
	var sorunlar webKonularCevabi
	if h := webIste(t, s, "konular", map[string]any{"konuTuru": "sorun"}, &sorunlar); h != "" || len(sorunlar.Konular) != 0 {
		t.Errorf("sorunlar = %+v (%s)", sorunlar, h)
	}
	if h := webIste(t, s, "konular", map[string]any{"konuTuru": "x"}, &sorunlar); h == "" {
		t.Error("bilinmeyen konu türü hata vermedi")
	}

	// Sayfada açılan istek modelde de açılır.
	s.Yurut(s.Web(map[string]any{"tur": "ac", "konu": k.ID}), 2)
	if m := modeli(s); m.sorun.acik != k.ID || m.ekran != ekIstek {
		t.Fatalf("ac: acik=%q ekran=%v", m.sorun.acik, m.ekran)
	}

	// Satır yorumu: bağlam (konu, yol) olayla gelir.
	s.WebMesajlari()
	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayGonder, "oge": "satirYorumFormu", "konu": k.ID, "yol": "b.txt",
		"degerler": map[string]string{"satir": "2", "metin": "y yerine z"}}), 4)
	if m := modeli(s); m.isErr {
		t.Fatalf("satır yorumu: %s", m.notice)
	}
	if d := sonVeriDamgasi(t, s); d == "" || d == damga {
		t.Errorf("satır yorumundan sonra veri damgası değişmedi (%q)", d)
	} else {
		damga = d
	}
	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayGonder, "oge": "yorumFormu", "konu": k.ID,
		"degerler": map[string]string{"metin": "Güzel olmuş"}}), 4)
	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayGonder, "oge": "konuBilgiFormu", "konu": k.ID,
		"degerler": map[string]string{"etiketler": "ui, hata", "ata:" + peerID: "1"}}), 4)
	if m := modeli(s); m.isErr {
		t.Fatalf("yorum/etiket: %s", m.notice)
	}

	var ay webKonuCevabi
	if h := webIste(t, s, "konu", map[string]any{"konu": k.ID}, &ay); h != "" {
		t.Fatal(h)
	}
	if ay.Metin != "Lütfen bakın" || ay.Yorum != 2 || !slices.Equal(ay.Etiketler, []string{"ui", "hata"}) ||
		!slices.Equal(ay.Atananlar, []string{"kurucu"}) || !slices.Equal(ay.AtananPeer, []string{peerID}) || !ay.Bana {
		t.Errorf("istek ayrıntısı = %+v", ay.webKonuOzeti)
	}
	var satirYorumu, yorum bool
	for _, e := range ay.Gecmis {
		switch {
		case e.Tur == olayYorum && e.Yol == "b.txt" && e.Satir == 2 && e.Metin == "y yerine z" && e.Alinti == "y":
			satirYorumu = true
		case e.Tur == olayYorum && e.Yol == "" && e.Metin == "Güzel olmuş":
			yorum = true
		}
	}
	if !satirYorumu || !yorum {
		t.Errorf("zaman çizelgesi = %+v", ay.Gecmis)
	}
	ia := ay.Istek
	if ia == nil {
		t.Fatal("isteğin ayrıntısı yok")
	}
	if ia.Eksik || ia.Hedefte || ia.AktifDal != "ozellik" || len(ia.Kayitlar) != 1 || ia.Kayitlar[0].Mesaj != "b" ||
		len(ia.Dosyalar) != 1 || ia.Dosyalar[0] != (webIstekDosyasi{Yol: "b.txt", Tip: "+", Yorum: 1}) {
		t.Errorf("istek ayrıntısı = %+v", ia)
	}
	if !ay.Yetki.Kapat || ay.Yetki.YenidenAc || ay.Yetki.Birlestir || !ay.Yetki.Bilgi || len(ay.Uyeler) != 1 {
		t.Errorf("yetkiler = %+v, üyeler = %+v", ay.Yetki, ay.Uyeler)
	}
	if h := webIste(t, s, "konu", map[string]any{"konu": "yok"}, &ay); !strings.Contains(h, "konu bulunamadı") {
		t.Errorf("olmayan konu: %q", h)
	}

	// Satır yorumlarıyla fark.
	var f webIstekFarkCevabi
	if h := webIste(t, s, "istekFark", map[string]any{"konu": k.ID, "yol": "b.txt"}, &f); h != "" {
		t.Fatal(h)
	}
	if f.Tip != "+" || !f.Yorumlanabilir || f.Ikili || len(f.Satirlar) != 2 || len(f.Yorumlar) != 1 ||
		f.Yorumlar[0].Satir != 2 || !f.Yorumlar[0].Guncel || f.Yorumlar[0].Alinti != "y" {
		t.Errorf("istek farkı = %+v", f)
	}
	if h := webIste(t, s, "istekFark", map[string]any{"konu": k.ID, "yol": "a.txt"}, &f); h == "" {
		t.Error("isteğin değiştirmediği dosyanın farkı verildi")
	}

	// Hedef dala geç (onay diyaloğu sayfanın üstünde), birleştir.
	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayTikla, "oge": "hedefDalaGec", "konu": k.ID}), 2)
	if e := s.Ekran(); e.WebGizle || e.Diyalog == nil {
		t.Fatalf("dal değiştirme onayı: WebGizle=%v diyalog=%+v", e.WebGizle, e.Diyalog)
	}
	s.Yurut(s.Tikla("onayEvet"), 6)
	if m := modeli(s); m.aktifProje.AktifDal != "ana" {
		t.Fatalf("hedef dala geçilmedi: %q (%s)", m.aktifProje.AktifDal, m.notice)
	}
	if h := webIste(t, s, "konu", map[string]any{"konu": k.ID}, &ay); h != "" || !ay.Istek.Hedefte || !ay.Yetki.Birlestir {
		t.Fatalf("hedefteyken: %+v %+v (%s)", ay.Istek, ay.Yetki, h)
	}
	// ana ileri sarılabilir; istek yine birleştirme kaydıyla birleşir, bu
	// yüzden birleşmiş isteğin kayıtları ve dosyaları görünmeye devam eder.
	if len(ay.Istek.Yontemler) != 3 || ay.Istek.Yontemler[2].Deger != string(yontemIleri) {
		t.Fatalf("yöntemler: %+v", ay.Istek.Yontemler)
	}
	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayTikla, "oge": "istekBirlestir", "konu": k.ID, "deger": "birlestir"}), 6)
	if s.Ekran().Diyalog != nil {
		s.Yurut(s.Tikla("onayEvet"), 6)
	}
	if h := webIste(t, s, "konu", map[string]any{"konu": k.ID}, &ay); h != "" || ay.Durum != durumBirlesti || ay.Istek.BirlesenKayit == "" {
		t.Fatalf("birleştirme: durum=%q kayıt=%q (%s, %s)", ay.Durum, ay.Istek.BirlesenKayit, h, modeli(s).notice)
	}
	if ay.Istek.TabanBilinmiyor || len(ay.Istek.Kayitlar) != 1 || len(ay.Istek.Dosyalar) != 1 || ay.Istek.Dosyalar[0].Yol != "b.txt" {
		t.Fatalf("birleşmiş isteğin özeti: %+v", ay.Istek)
	}
	if h := webIste(t, s, "istekFark", map[string]any{"konu": k.ID, "yol": "b.txt"}, &f); h != "" || f.Yorumlanabilir {
		t.Errorf("birleşmiş isteğin farkı yorumlanabilir: %+v (%s)", f, h)
	}
}

// TestWebUI_Surumler: sayfadan sürüm yayınlanır, açılır, ayrıntısı okunur
// ve silinir.
func TestWebUI_Surumler(t *testing.T) {
	s, _ := webImzaliSurucu(t)
	s.Yurut(s.Web(map[string]any{"tur": "sekme", "sekme": "surumler"}), 4)
	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayTikla, "oge": "yeniSurum"}), 2)
	if e := s.Ekran(); e.WebGizle || e.Diyalog == nil || e.Diyalog.ID != "surumD" {
		t.Fatalf("yeni sürüm diyaloğu: WebGizle=%v diyalog=%+v", e.WebGizle, e.Diyalog)
	}
	s.Yurut(s.FormGonder("surumFormu", map[string]string{"etiket": "v1.0", "baslik": "İlk", "notlar": "satır bir"}), 4)
	if m := modeli(s); m.isErr {
		t.Fatalf("sürüm yayınlanamadı: %s", m.notice)
	}
	var liste webSurumlerCevabi
	if h := webIste(t, s, "surumler", nil, &liste); h != "" || len(liste.Surumler) != 1 {
		t.Fatalf("sürümler = %+v (%s)", liste, h)
	}
	o := liste.Surumler[0]
	if o.Etiket != "v1.0" || o.Baslik != "İlk" || o.Notlar != "satır bir" || !o.EnSon || !o.Duzenleyebilir || o.Kirpildi || o.Kayit == "" {
		t.Errorf("sürüm özeti = %+v", o)
	}

	s.Yurut(s.Web(map[string]any{"tur": "ac", "etiket": "v1.0"}), 2)
	if m := modeli(s); m.ekran != ekSurum || m.surum.acik != "v1.0" {
		t.Fatalf("ac: ekran=%v açık=%q", m.ekran, m.surum.acik)
	}
	var ay webSurumCevabi
	if h := webIste(t, s, "surum", map[string]any{"etiket": "v1.0"}, &ay); h != "" {
		t.Fatal(h)
	}
	if ay.Onceki != "" || len(ay.Kayitlar) != 2 || ay.Kayitlar[0].Mesaj != "b" || ay.Arsiv != "arayuz-v1.0" || ay.ImzaAciklama == "" {
		t.Errorf("sürüm ayrıntısı = %+v", ay)
	}
	if h := webIste(t, s, "surum", map[string]any{"etiket": "yok"}, &ay); h == "" {
		t.Error("olmayan sürüm hata vermedi")
	}

	// Sil: sayfa onayı kendisi sorar; olay sürümü doğrudan siler.
	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayTikla, "oge": "surumSil", "etiket": "v1.0"}), 4)
	if h := webIste(t, s, "surumler", nil, &liste); h != "" || len(liste.Surumler) != 0 {
		t.Errorf("silinen sürüm duruyor: %+v (%s)", liste, h)
	}
}

// TestWebUI_Degisiklikler: Değişiklikler modelin durumundan gelir; sayfadan
// dosya hazırlanır, farkı okunur ve yalnız hazırlanan kaydedilir.
func TestWebUI_Degisiklikler(t *testing.T) {
	s := webSurucusu(t, "")
	dir := projeKur(t, s)
	dosyaYaz(t, dir, "a.txt", "bir\niki\n")
	arayuzdenKaydet(t, s, "ilk")
	dosyaYaz(t, dir, "a.txt", "bir\nüç\n")
	dosyaYaz(t, dir, "c.txt", "yeni\n")

	// Durum bu proje için hesaplanmadıysa sayfa bekler.
	m := modeli(s)
	m.durumProje = ""
	if v := m.webDegisiklikleri(); v.Yuklendi || len(v.Dosyalar) != 0 {
		t.Errorf("hesaplanmamış durum = %+v", v)
	}

	s.Yurut(s.Web(map[string]any{"tur": "sekme", "sekme": "degisiklikler", "yenile": true}), 4)
	var v webDegisikliklerCevabi
	if h := webIste(t, s, "degisiklikler", nil, &v); h != "" || !v.Yuklendi {
		t.Fatalf("değişiklikler = %+v (%s)", v, h)
	}
	tipler := map[string]string{}
	for _, d := range v.Dosyalar {
		tipler[d.Yol] = d.Tip
	}
	if v.Dal != "ana" || len(v.Dosyalar) != 2 || tipler["c.txt"] != "+" || tipler["a.txt"] == "" || tipler["a.txt"] == "+" || v.Hazir != 0 {
		t.Fatalf("değişiklikler = %+v", v)
	}

	var f webFarkCevabi
	if h := webIste(t, s, "calismaFarki", map[string]any{"yol": "a.txt"}, &f); h != "" {
		t.Fatal(h)
	}
	var ekle, sil int
	for _, st := range f.Satirlar {
		switch st.T {
		case "+":
			ekle++
		case "-":
			sil++
		}
	}
	if ekle != 1 || sil != 1 || f.Ikili {
		t.Errorf("çalışma farkı = %+v", f)
	}
	for _, yol := range []string{"", "../dışarı.txt"} {
		if h := webIste(t, s, "calismaFarki", map[string]any{"yol": yol}, &f); h == "" {
			t.Errorf("%q yolunun farkı verildi", yol)
		}
	}

	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayTikla, "oge": "hazirla", "deger": "a.txt"}), 2)
	if h := webIste(t, s, "degisiklikler", nil, &v); h != "" || v.Hazir != 1 {
		t.Fatalf("hazırlama: %+v (%s)", v, h)
	}
	for _, d := range v.Dosyalar {
		if d.Hazir != (d.Yol == "a.txt") {
			t.Errorf("%s hazır=%v", d.Yol, d.Hazir)
		}
	}
	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayGonder, "oge": "commitFormu", "degerler": map[string]string{"mesaj": "web kaydı"}}), 8)
	if m := modeli(s); m.isErr {
		t.Fatalf("kayıt: %s", m.notice)
	}
	if h := webIste(t, s, "degisiklikler", nil, &v); h != "" || len(v.Dosyalar) != 1 || v.Dosyalar[0].Yol != "c.txt" || v.Hazir != 0 {
		t.Errorf("kayıttan sonra = %+v (%s)", v, h)
	}
	var agac webAgacCevabi
	if h := webIste(t, s, "agac", nil, &agac); h != "" || agac.Kayit == nil || agac.Kayit.Mesaj != "web kaydı" {
		t.Errorf("son kayıt = %+v (%s)", agac.Kayit, h)
	}
}

func TestWebUI_IstekKontrolMetadati(t *testing.T) {
	s, _ := webImzaliSurucu(t)
	m := modeli(s)
	if err := os.MkdirAll(filepath.Join(m.calismaDir(), ".deltax"), 0o755); err != nil {
		t.Fatal(err)
	}
	dosyaYaz(t, m.calismaDir(), ".deltax/checks.json", `{"version":1,"checks":[{"name":"birim","run":"echo ok"}]}`)
	arayuzdenKaydet(t, s, "checks")

	s.Yurut(s.Web(map[string]any{"tur": "sekme", "sekme": "istekler"}), 4)
	s.Yurut(s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayTikla, "oge": "yeniIstek"}), 2)
	s.Yurut(s.FormGonder("istekFormu", map[string]string{"baslik": "CI", "metin": "Kontrollü istek", "kaynak": "ozellik", "hedef": "ana"}), 4)

	var liste webKonularCevabi
	if h := webIste(t, s, "konular", map[string]any{"konuTuru": "istek"}, &liste); h != "" || len(liste.Konular) != 1 {
		t.Fatalf("konular = %+v (%s)", liste, h)
	}
	var ay webKonuCevabi
	if h := webIste(t, s, "konu", map[string]any{"konu": liste.Konular[0].ID}, &ay); h != "" || ay.Istek == nil || ay.Istek.Kontrol == nil {
		t.Fatalf("istek kontrolü nil geldi: %+v (%s)", ay.Istek, h)
	}
	ctl := ay.Istek.Kontrol
	if !ctl.VarMi || ctl.Ozet == "" || ctl.Guvenli || !ctl.Degisiyor || ctl.OnayBaslik == "" {
		t.Fatalf("istek kontrol metadati eksik: %+v", ctl)
	}
}
