package eklenti

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/dil/diltest"
	"github.com/lucian95511/and/pluginapi"
)

// ── Metinler ────────────────────────────────────────────────────────────────

var (
	// sayfaCevirisi, app.js'teki t("…") ve tf("…") çağrılarıdır.
	sayfaCevirisi = regexp.MustCompile(`\b(tf?)\(\s*"((?:[^"\\]|\\.)*)"`)
	// sayfaDolayliCeviri, metni değişkenden alan çağrılardır: tablo onları
	// göremez (yalnızca tf'nin içindeki t(s) olabilir).
	sayfaDolayliCeviri = regexp.MustCompile(`\btf?\(\s*[^"\s)]`)
)

// sayfaMetinleri, app.js'teki çeviri çağrılarının metinleridir (metin →
// tf ile mi çağrıldığı).
func sayfaMetinleri(t *testing.T) map[string]bool {
	t.Helper()
	b, err := gomuluUI.ReadFile(gomuluUIKoku + "/app.js")
	if err != nil {
		t.Fatal(err)
	}
	kaynak := string(b)
	out := map[string]bool{}
	for _, e := range sayfaCevirisi.FindAllStringSubmatch(kaynak, -1) {
		metin, err := strconv.Unquote(`"` + e[2] + `"`)
		if err != nil {
			t.Fatalf("%q çözülemedi: %v", e[2], err)
		}
		out[metin] = out[metin] || e[1] == "tf"
	}
	for _, e := range sayfaDolayliCeviri.FindAllString(strings.ReplaceAll(kaynak, "function tf(", ""), -1) {
		if e != "t(s" {
			t.Errorf("app.js'te değişkenle çeviri çağrısı: %q (metni doğrudan yaz)", e)
		}
	}
	return out
}

// TestWebUIMetinleri, webMetinleri tablosunun sayfadaki çeviri çağrılarıyla
// birebir örtüştüğünü ve her dilde eksiksiz olduğunu denetler.
func TestWebUIMetinleri(t *testing.T) {
	sayfa := sayfaMetinleri(t)
	if len(sayfa) < 50 {
		t.Fatalf("app.js'te yalnızca %d metin bulundu; desen bozuk mu?", len(sayfa))
	}
	tablo := webMetinleri()
	for m := range sayfa {
		if _, ok := tablo[m]; !ok {
			t.Errorf("app.js'teki %q webMetinleri'nde yok", m)
		}
	}
	for m := range tablo {
		if _, ok := sayfa[m]; !ok {
			t.Errorf("webMetinleri'ndeki %q app.js'te kullanılmıyor", m)
		}
	}
	for m, tf := range sayfa {
		if strings.Contains(m, "%") && !tf {
			t.Errorf("%q biçim içeriyor ama t ile çağrılıyor (tf olmalı)", m)
		}
	}

	denetci := diltest.YeniDenetci(t, nil, diltest.Oku(t, "ceviri.json", ceviriVerisi))
	diltest.HerDilde(t, func(kod string) {
		var hepsi []string
		for kaynak, c := range webMetinleri() {
			if strings.TrimSpace(c) == "" {
				t.Errorf("%s: %q boş", kod, kaynak)
				continue
			}
			if !strings.Contains(kaynak, "%d") {
				if strings.Contains(c, "|") {
					t.Errorf("%s: %q çoğul değil ama %q", kod, kaynak, c)
				}
				hepsi = append(hepsi, c)
				continue
			}
			for b := range strings.SplitSeq(c, "|") {
				if !strings.Contains(b, "%d") {
					t.Errorf("%s: %q biçiminde %%d yok: %q", kod, kaynak, c)
				}
				hepsi = append(hepsi, strings.ReplaceAll(b, "%d", "3"))
			}
		}
		if k := denetci.Kalintilar(kod, strings.Join(hepsi, "\n")); len(k) > 0 {
			t.Errorf("%s: çevrilmemiş sayfa metinleri: %v", kod, k)
		}
	})
	if c := webMetinleri()["%d kayıt"]; c != "%d kayıt|%d kayıt|%d kayıt" {
		t.Errorf("Türkçe çoğul biçimleri = %q", c)
	}
}

// ── Sayfanın çıkarılması ────────────────────────────────────────────────────

func TestWebUIKur(t *testing.T) {
	kok := t.TempDir()
	hedef := filepath.Join(kok, "assets", "ui")
	damga, err := gomuluUIDamgasi()
	if err != nil {
		t.Fatal(err)
	}
	if err := webUIKur(kok); err != nil {
		t.Fatal(err)
	}
	for _, ad := range []string{"index.html", "app.js", "app.css", "vurgu.js", "md.js"} {
		gomulu, err := gomuluUI.ReadFile(gomuluUIKoku + "/" + ad)
		if err != nil {
			t.Fatal(err)
		}
		if disk, err := os.ReadFile(filepath.Join(hedef, ad)); err != nil || string(disk) != string(gomulu) {
			t.Errorf("%s çıkarılmadı ya da farklı (%v)", ad, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(hedef, webUIDamgaAdi)); strings.TrimSpace(string(b)) != damga {
		t.Errorf("damga = %q, beklenen %q", b, damga)
	}

	// Damga aynıysa dokunulmaz.
	isaret := filepath.Join(hedef, "isaret.txt")
	dosyaYaz(t, hedef, "isaret.txt", "x")
	if err := webUIKur(kok); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(isaret); err != nil {
		t.Error("damga aynıyken sayfa yeniden çıkarıldı")
	}

	// Damga eskiyse yeniden çıkarılır; eski dosyalar gider.
	dosyaYaz(t, hedef, webUIDamgaAdi, "eski\n")
	dosyaYaz(t, hedef, "index.html", "bozuk")
	if err := webUIKur(kok); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(isaret); !os.IsNotExist(err) {
		t.Error("eski sayfanın dosyası kaldı")
	}
	if b, _ := os.ReadFile(filepath.Join(hedef, "index.html")); string(b) == "bozuk" {
		t.Error("eski sayfa yenilenmedi")
	}
	if b, _ := os.ReadFile(filepath.Join(hedef, webUIDamgaAdi)); strings.TrimSpace(string(b)) != damga {
		t.Errorf("yeni damga = %q", b)
	}
	girdiler, _ := os.ReadDir(filepath.Join(kok, "assets"))
	if len(girdiler) != 1 {
		t.Errorf("assets'te artık klasör kaldı: %v", girdiler)
	}
}

func TestWebUIKur_DamgasizKlasoreDokunmaz(t *testing.T) {
	kok := t.TempDir()
	hedef := filepath.Join(kok, "assets", "ui")
	if err := os.MkdirAll(hedef, 0o755); err != nil {
		t.Fatal(err)
	}
	dosyaYaz(t, hedef, "index.html", "geliştirme kopyası")
	if err := webUIKur(kok); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(hedef, "index.html")); string(b) != "geliştirme kopyası" {
		t.Errorf("damgasız klasörün dosyası değişti: %q", b)
	}
	if _, err := os.Stat(filepath.Join(hedef, webUIDamgaAdi)); !os.IsNotExist(err) {
		t.Error("damgasız klasöre damga yazıldı")
	}
}

func TestWebUIKur_ArtiklariTemizler(t *testing.T) {
	kok := t.TempDir()
	ust := filepath.Join(kok, "assets")
	eski := filepath.Join(ust, "ui-yeni-eski")
	taze := filepath.Join(ust, "ui-eski-taze")
	for _, d := range []string{eski, taze} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	once := time.Now().Add(-2 * webArtikSuresi)
	if err := os.Chtimes(eski, once, once); err != nil {
		t.Fatal(err)
	}
	if err := webUIKur(kok); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(eski); !os.IsNotExist(err) {
		t.Error("eski çıkarma artığı silinmedi")
	}
	if _, err := os.Stat(taze); err != nil {
		t.Error("yeni çıkarma klasörü (başka bir DeltaX'in olabilir) silindi")
	}
}

// ── Veri istekleri ──────────────────────────────────────────────────────────

// webProjesi, iki kayıtlı bir proje kurar: README.md ve src/a.go ile ilk
// kayıt, src/a.go'yu değiştiren ikinci kayıt.
func webProjesi(t *testing.T) (*arayuztest.Surucu, Proje, Grup) {
	t.Helper()
	s := arayuzSurucusu(t)
	dir := projeKur(t, s)
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	dosyaYaz(t, dir, "README.md", "# Merhaba\n\nDeltaX projesi.\n")
	dosyaYaz(t, dir, "src/a.go", "package a\n\nconst X = 1\n")
	arayuzdenKaydet(t, s, "ilk kayıt")
	dosyaYaz(t, dir, "src/a.go", "package a\n\nconst X = 2\n")
	arayuzdenKaydet(t, s, "ikinci kayıt")
	m := modeli(s)
	p, err := projeOku(m.dataDir, m.aktifProje.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, p, *m.aktifGrup
}

func TestWebIstekleri(t *testing.T) {
	s, p, g := webProjesi(t)
	dataDir := modeli(s).dataDir
	simdi := time.Now()
	b := webBaglam{dataDir: dataDir, p: p, g: g, ben: modeli(s).kendiUye(), simdi: simdi}
	iste := func(ne string, ist webIstegi) any {
		t.Helper()
		v, err := webIstekYanitla(b, ne, ist)
		if err != nil {
			t.Fatalf("%s: %v", ne, err)
		}
		return v
	}
	bas := p.Dallar[p.AktifDal]

	agac := iste("agac", webIstegi{}).(webAgacCevabi)
	if agac.Kayit == nil || agac.Kayit.Hash != bas || agac.Kayit.Mesaj != "ikinci kayıt" {
		t.Errorf("ağacın kaydı = %+v", agac.Kayit)
	}
	var adlar []string
	for _, e := range agac.Girdiler {
		adlar = append(adlar, e.Ad)
		if e.Son == nil {
			t.Errorf("%s girdisinin son kaydı yok", e.Ad)
		}
	}
	if !slices.Contains(adlar, "README.md") || !slices.Contains(adlar, "src") {
		t.Errorf("kök girdileri = %v", adlar)
	}
	if agac.Readme == nil || !strings.HasPrefix(agac.Readme.Metin, "# Merhaba") || agac.Readme.Yol != "README.md" {
		t.Errorf("README = %+v", agac.Readme)
	}
	alt := iste("agac", webIstegi{Klasor: "src"}).(webAgacCevabi)
	if len(alt.Girdiler) != 1 || alt.Girdiler[0].Yol != "src/a.go" || alt.Girdiler[0].Son.Mesaj != "ikinci kayıt" {
		t.Errorf("src girdileri = %+v", alt.Girdiler)
	}
	if _, err := webIstekYanitla(b, "agac", webIstegi{Klasor: "yok"}); err == nil {
		t.Error("olmayan klasör hata vermedi")
	}

	d := iste("dosya", webIstegi{Yol: "src/a.go"}).(webDosyaCevabi)
	if d.Metin != "package a\n\nconst X = 2\n" || d.Kayit != bas || d.Ikili || d.Kirpildi {
		t.Errorf("dosya = %+v", d)
	}
	if _, err := webIstekYanitla(b, "dosya", webIstegi{Yol: "yok.txt"}); err == nil {
		t.Error("olmayan dosya hata vermedi")
	}

	gr := iste("grafik", webIstegi{}).(webGrafikCevabi)
	if len(gr.Kayitlar) != 2 || gr.Sinirli {
		t.Fatalf("grafik = %+v", gr)
	}
	if gr.Kayitlar[0].Hash != bas || gr.Kayitlar[0].Mesaj != "ikinci kayıt" ||
		!slices.Equal(gr.Kayitlar[0].Ebeveynler, []string{gr.Kayitlar[1].Hash}) || len(gr.Kayitlar[1].Ebeveynler) != 0 {
		t.Errorf("grafik sırası/ebeveynleri = %+v", gr.Kayitlar)
	}
	if tek := iste("grafik", webIstegi{Sinir: 1}).(webGrafikCevabi); len(tek.Kayitlar) != 1 || !tek.Sinirli || tek.Kayitlar[0].Hash != bas {
		t.Errorf("sınırlı grafik = %+v", tek)
	}

	k := iste("kayit", webIstegi{Kayit: bas}).(webKayitCevabi)
	if k.Baslik != "ikinci kayıt" || k.Govde != "" || len(k.Ebeveynler) != 1 ||
		len(k.Dosyalar) != 1 || k.Dosyalar[0] != (webDegisiklik{Yol: "src/a.go", Tip: "~"}) || k.ImzaAciklama == "" {
		t.Errorf("kayıt = %+v", k)
	}
	kok := iste("kayit", webIstegi{Kayit: k.Ebeveynler[0]}).(webKayitCevabi)
	if len(kok.Dosyalar) != 2 {
		t.Errorf("ilk kaydın dosyaları = %+v", kok.Dosyalar)
	}

	f := iste("fark", webIstegi{Kayit: bas, Yol: "src/a.go"}).(webFarkCevabi)
	var eklenen, silinen []string
	for _, s := range f.Satirlar {
		switch s.T {
		case "+":
			eklenen = append(eklenen, s.M)
		case "-":
			silinen = append(silinen, s.M)
		}
	}
	if !slices.Equal(eklenen, []string{"const X = 2"}) || !slices.Equal(silinen, []string{"const X = 1"}) || len(f.Satirlar) != 4 {
		t.Errorf("fark = %+v", f.Satirlar)
	}

	e := iste("etkinlik", webIstegi{}).(webEtkinlikCevabi)
	toplam := 0
	for _, n := range e.Gunler {
		toplam += n
	}
	if e.ToplamKayit != 2 || toplam != 2 || e.Gunler[len(e.Gunler)-1] != 2 || e.Dal != 1 || len(e.Katkilar) != 1 {
		t.Errorf("etkinlik = %+v", e)
	}
	if gun, err := time.Parse("2006-01-02", e.Baslangic); err != nil || gun.Weekday() != time.Monday ||
		len(e.Gunler) < 52*7 || len(e.Gunler) > etkinlikGunHaftasi*7 {
		t.Errorf("ısı haritası başlangıcı %q (%v), %d gün", e.Baslangic, err, len(e.Gunler))
	}

	if _, err := webIstekYanitla(b, "bilinmeyen", webIstegi{}); err == nil {
		t.Error("bilinmeyen istek hata vermedi")
	}
	var c webCevap
	if err := json.Unmarshal(webCevapVerisi(b, 9, "bilinmeyen", webIstegi{}), &c); err != nil ||
		c.Tur != "cevap" || c.No != 9 || c.Hata == "" || c.Veri != nil {
		t.Errorf("hatalı isteğin yanıtı = %+v (%v)", c, err)
	}
}

func TestWebIstekleri_IkiliDosya(t *testing.T) {
	s := arayuzSurucusu(t)
	dir := projeKur(t, s)
	dosyaYaz(t, dir, "resim.bin", "\x89PNG\x00\x01\x02\x03")
	arayuzdenKaydet(t, s, "ikili")
	m := modeli(s)
	p, err := projeOku(m.dataDir, m.aktifProje.ID)
	if err != nil {
		t.Fatal(err)
	}
	d, err := webDosya(m.dataDir, p, "", "resim.bin")
	if err != nil || !d.Ikili || d.Metin != "" {
		t.Errorf("ikili dosya = %+v (%v)", d, err)
	}
	f, err := webFark(m.dataDir, p, p.Dallar[p.AktifDal], "resim.bin")
	if err != nil || !f.Ikili || len(f.Satirlar) != 0 {
		t.Errorf("ikili fark = %+v (%v)", f, err)
	}
}

func TestTopolojikSira(t *testing.T) {
	zaman := func(n int) time.Time { return time.Date(2026, 1, 1, n, 0, 0, 0, time.UTC) }
	kayitlar := map[string]Commit{
		// Saati geri bir makineden gelen çocuk (B) ebeveyninden (A) eski.
		"A": {TS: zaman(5)},
		"B": {TS: zaman(1), Ebeveynler: []string{"A"}},
		"C": {TS: zaman(7), Ebeveynler: []string{"A"}},
		"M": {TS: zaman(9), Ebeveynler: []string{"B", "C"}},
		"D": {TS: zaman(8), Ebeveynler: []string{"Y"}}, // ebeveyni sınır dışında
	}
	hashler := []string{"M", "D", "C", "A", "B"}
	icerde := map[string]bool{}
	for _, h := range hashler {
		icerde[h] = true
	}
	if got := topolojikSira(hashler, kayitlar, icerde); !slices.Equal(got, []string{"M", "D", "C", "B", "A"}) {
		t.Errorf("sıra = %v", got)
	}
}

func TestMetinKes(t *testing.T) {
	for _, c := range []struct {
		s     string
		sinir int
		bekle string
		kes   bool
	}{
		{"abc", 5, "abc", false},
		{"abcdef", 3, "abc", true},
		{"aç", 2, "a", true},  // ç iki bayt: yarısı atılır
		{"a😀b", 4, "a", true}, // dört baytlık karakterin yarısı
		{"a😀b", 5, "a😀", true},
	} {
		if got, kes := metinKes(c.s, c.sinir); got != c.bekle || kes != c.kes {
			t.Errorf("metinKes(%q, %d) = %q, %v", c.s, c.sinir, got, kes)
		}
	}
}

func TestWebFarkSatirlari_Kirpilir(t *testing.T) {
	satirlar := make([]DiffSatiri, webFarkSatirSiniri+5)
	for i := range satirlar {
		satirlar[i] = DiffSatiri{Tip: '+', Metin: "x"}
	}
	f := webFarkSatirlari("a.txt", satirlar)
	if !f.Kirpildi || len(f.Satirlar) != webFarkSatirSiniri {
		t.Errorf("satır sınırı: %d satır, kırpıldı=%v", len(f.Satirlar), f.Kirpildi)
	}
	uzun := strings.Repeat("y", webFarkBaytSiniri/2+1)
	f = webFarkSatirlari("a.txt", []DiffSatiri{{Tip: '+', Metin: uzun}, {Tip: '+', Metin: uzun}})
	if !f.Kirpildi || len(f.Satirlar) != 1 {
		t.Errorf("bayt sınırı: %d satır, kırpıldı=%v", len(f.Satirlar), f.Kirpildi)
	}
}

// ── Model ───────────────────────────────────────────────────────────────────

// webSurucusu, AND arayüz protokolü 4 ile açılmış bir DeltaX sürücüsüdür.
// kok verilirse sayfa oraya çıkarılır; verilmezse sayfa hazır sayılır.
func webSurucusu(t *testing.T, kok string) *arayuztest.Surucu {
	t.Helper()
	m := newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "kurucu", PeerID: pKurucu}, t.TempDir())
	m.web.kok = kok
	s := arayuztest.Yeni(m)
	s.Yurut(s.Gonder(arayuz.Merhaba{Surum: arayuz.Surum, Dil: "tr"}), 1)
	if kok == "" {
		s.Gonder(webUIKurulduMsg{})
	}
	return s
}

// webMesajlariniCoz, DeltaX'in sayfaya gönderdiği mesajlardır.
func webMesajlariniCoz(t *testing.T, s *arayuztest.Surucu) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, b := range s.WebMesajlari() {
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("sayfa mesajı çözülemedi: %v: %s", err, b)
		}
		out = append(out, m)
	}
	return out
}

func gorunumEtiketi(t *testing.T, e arayuz.Ekran) string {
	t.Helper()
	o, ok := arayuztest.Bul(e, "gorunum")
	if !ok {
		return ""
	}
	return o.Metin
}

func TestWebUI_MerhabadaCikarilir(t *testing.T) {
	kok := t.TempDir()
	s := webSurucusu(t, kok)
	if !modeli(s).web.hazir {
		t.Fatal("sürüm 4'te sayfa hazırlanmadı")
	}
	if _, err := os.Stat(filepath.Join(kok, "assets", "ui", "index.html")); err != nil {
		t.Errorf("sayfa çıkarılmadı: %v", err)
	}

	// Eski AND (sürüm 3) sayfayı yalnızca gösterebilir, gizleyemez: çıkarılmaz.
	kok3 := t.TempDir()
	m := newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "kurucu", PeerID: pKurucu}, t.TempDir())
	m.web.kok = kok3
	s3 := arayuztest.Yeni(m)
	s3.Yurut(s3.Gonder(arayuz.Merhaba{Surum: 3, Dil: "tr"}), 1)
	if modeli(s3).web.hazir {
		t.Error("sürüm 3'te sayfa hazır sayıldı")
	}
	if _, err := os.Stat(filepath.Join(kok3, "assets")); !os.IsNotExist(err) {
		t.Error("sürüm 3'te sayfa çıkarıldı")
	}
}

func TestWebUI_YalnizcaProjeEkranindaGosterilir(t *testing.T) {
	s := webSurucusu(t, "")
	if !s.Ekran().WebGizle {
		t.Error("ana ekranda sayfa gösteriliyor")
	}
	projeKur(t, s)
	e := s.Ekran()
	if e.WebGizle {
		t.Error("proje ekranında sayfa gizli")
	}
	if et := gorunumEtiketi(t, e); et != "Klasik görünüm" {
		t.Errorf("görünüm düğmesi = %q", et)
	}

	s.Tikla("gorunum")
	if e := s.Ekran(); !e.WebGizle || gorunumEtiketi(t, e) != "Zengin görünüm" {
		t.Errorf("klasik görünümde WebGizle=%v, düğme %q", e.WebGizle, gorunumEtiketi(t, e))
	}
	s.Tikla("gorunum")
	if s.Ekran().WebGizle {
		t.Error("zengin görünüme dönülmedi")
	}

	s.Tikla("yolAna")
	s.Yurut(nil, 1)
	if e := s.Ekran(); !e.WebGizle || gorunumEtiketi(t, e) != "" {
		t.Errorf("projeden çıkınca WebGizle=%v, düğme %q", e.WebGizle, gorunumEtiketi(t, e))
	}
}

func TestWebUI_SayfaYokkenKlasik(t *testing.T) {
	s := arayuzSurucusu(t)
	projeKur(t, s)
	if e := s.Ekran(); !e.WebGizle || gorunumEtiketi(t, e) != "" {
		t.Errorf("sayfa yokken WebGizle=%v, düğme %q", e.WebGizle, gorunumEtiketi(t, e))
	}
}

func TestWebUI_Mesajlar(t *testing.T) {
	s := webSurucusu(t, "")
	dir := projeKur(t, s)
	s.WebMesajlari()

	s.Yurut(s.Web(map[string]any{"tur": "hazir"}), 1)
	ms := webMesajlariniCoz(t, s)
	if len(ms) != 1 || ms[0]["tur"] != "baslat" || ms[0]["sekme"] != "kod" {
		t.Fatalf("hazir'in yanıtı = %v", ms)
	}
	metinler, _ := ms[0]["metinler"].(map[string]any)
	if metinler["Kod"] != "Kod" || len(metinler) != len(webMetinleri()) {
		t.Errorf("metinler = %v", metinler)
	}
	if p, _ := ms[0]["proje"].(map[string]any); p["ad"] != "arayuz" || p["grup"] != "Ekip" ||
		!strings.HasPrefix(fmt.Sprint(p["adres"]), andSemasi) {
		t.Errorf("proje özeti = %v", p)
	}

	// Proje değişince (kayıt) sayfaya yeni özet gider.
	dosyaYaz(t, dir, "a.txt", "merhaba\n")
	arayuzdenKaydet(t, s, "ilk kayıt")
	// Mesajlar sırasız gelebilir: sayfa gibi en büyük sıradakini al.
	var son map[string]any
	enSira := ms[0]["sira"].(float64)
	for _, m := range webMesajlariniCoz(t, s) {
		if m["tur"] == "proje" && m["sira"].(float64) > enSira {
			son, enSira = m["proje"].(map[string]any), m["sira"].(float64)
		}
	}
	if son == nil {
		t.Fatal("kayıttan sonra proje özeti gönderilmedi")
	}
	if k, _ := son["son"].(map[string]any); k["mesaj"] != "ilk kayıt" {
		t.Errorf("son özetin kaydı = %v", son["son"])
	}
	// Değişmeyen özet yinelenmez.
	s.Yurut(s.Gonder(arayuz.Olay{Olay: "bilinmeyen"}), 1)
	if ms := webMesajlariniCoz(t, s); len(ms) != 0 {
		t.Errorf("özet değişmeden mesaj gitti: %v", ms)
	}

	// Veri isteği.
	s.Yurut(s.Web(map[string]any{"tur": "istek", "no": 7, "ne": "agac"}), 1)
	ms = webMesajlariniCoz(t, s)
	if len(ms) != 1 || ms[0]["tur"] != "cevap" || ms[0]["no"] != float64(7) || ms[0]["hata"] != nil {
		t.Fatalf("istek yanıtı = %v", ms)
	}
	if v, _ := ms[0]["veri"].(map[string]any); len(v["girdiler"].([]any)) != 1 {
		t.Errorf("ağaç = %v", v)
	}

	// Olay, bileşen olayı gibi işlenir.
	s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayTikla, "oge": "gorunum"})
	if !modeli(s).web.klasik {
		t.Error("sayfadan gelen olay işlenmedi")
	}
	// Sayfa gizliyken gelen olay yok sayılır.
	s.Web(map[string]any{"tur": "olay", "olay": arayuz.OlayTikla, "oge": "gorunum"})
	if !modeli(s).web.klasik {
		t.Error("sayfa gizliyken gelen olay işlendi")
	}
}

func TestWebUI_KlasikSekme(t *testing.T) {
	s := webSurucusu(t, "")
	projeKur(t, s)
	s.Yurut(s.Web(map[string]any{"tur": "klasik", "sekme": "sorunlar"}), 2)
	m := modeli(s)
	if !m.web.klasik || m.ekran != ekSorunlar || !s.Ekran().WebGizle {
		t.Errorf("klasik sekme: klasik=%v ekran=%v WebGizle=%v", m.web.klasik, m.ekran, s.Ekran().WebGizle)
	}
	// Klasikten zengine dönünce sayfa oradaki sekmeyi açar.
	s.Tikla("gorunum")
	s.WebMesajlari()
	s.Yurut(s.Web(map[string]any{"tur": "hazir"}), 1)
	if ms := webMesajlariniCoz(t, s); len(ms) != 1 || ms[0]["sekme"] != "sorunlar" {
		t.Errorf("açılış sekmesi = %v", ms)
	}
	s.Yurut(s.SekmeSec("projeSekmeleri", "gecmis"), 2)
	s.Yurut(s.Web(map[string]any{"tur": "hazir"}), 1)
	if ms := webMesajlariniCoz(t, s); len(ms) == 0 || ms[len(ms)-1]["sekme"] != "gecmis" {
		t.Errorf("geçmişteyken açılış sekmesi = %v", ms)
	}
	// Sayfada olmayan bir sekmeden (Dallar) dönünce sayfa son sekmesinde kalır.
	s.Yurut(s.Web(map[string]any{"tur": "klasik", "sekme": "dallar"}), 2)
	if m := modeli(s); !m.web.klasik || m.ekran != ekDallar {
		t.Fatalf("klasik Dallar: klasik=%v ekran=%v", m.web.klasik, m.ekran)
	}
	s.Tikla("gorunum")
	s.WebMesajlari()
	s.Yurut(s.Web(map[string]any{"tur": "hazir"}), 1)
	if ms := webMesajlariniCoz(t, s); len(ms) != 1 || ms[0]["sekme"] != "gecmis" {
		t.Errorf("Dallar'dan dönünce açılış sekmesi = %v", ms)
	}
}

// TestWebUI_YeniProjeKodIleAcilir: proje açılınca model Değişiklikler'dedir;
// sayfa ise Kod ile açılır. Başka bir projeye geçince sayfa yine Kod'dadır.
func TestWebUI_YeniProjeKodIleAcilir(t *testing.T) {
	s := webSurucusu(t, "")
	projeKur(t, s)
	if e := modeli(s).sekmesi(modeli(s).arkaPlanEkrani()); e != "degisiklikler" {
		t.Fatalf("model proje açılınca %q sekmesinde", e)
	}
	s.WebMesajlari()
	s.Yurut(s.Web(map[string]any{"tur": "hazir"}), 1)
	if ms := webMesajlariniCoz(t, s); len(ms) != 1 || ms[0]["sekme"] != "kod" {
		t.Fatalf("açılış sekmesi = %v", ms)
	}
	s.Yurut(s.Web(map[string]any{"tur": "sekme", "sekme": "surumler"}), 2)
	s.Yurut(s.Web(map[string]any{"tur": "hazir"}), 1)
	if ms := webMesajlariniCoz(t, s); len(ms) == 0 || ms[len(ms)-1]["sekme"] != "surumler" {
		t.Errorf("sayfa yenilenince açılış sekmesi = %v", ms)
	}
	// Projeden çıkıp yeniden açınca sayfa Kod ile başlar.
	id := modeli(s).aktifProje.ID
	s.Tikla("yolGrup")
	s.Yurut(s.Ac("projeler", id), 6)
	s.Yurut(s.Web(map[string]any{"tur": "hazir"}), 1)
	if ms := webMesajlariniCoz(t, s); len(ms) == 0 || ms[len(ms)-1]["sekme"] != "kod" {
		t.Errorf("proje yeniden açılınca açılış sekmesi = %v", ms)
	}
}

func TestWebUI_ProjesizIstek(t *testing.T) {
	s := webSurucusu(t, "")
	s.Yurut(s.Web(map[string]any{"tur": "istek", "no": 3, "ne": "agac"}), 1)
	ms := webMesajlariniCoz(t, s)
	if len(ms) != 1 || ms[0]["no"] != float64(3) || ms[0]["hata"] != dil.T("Açık proje yok.") {
		t.Errorf("projesiz istek = %v", ms)
	}
}
