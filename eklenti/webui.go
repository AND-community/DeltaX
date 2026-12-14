package eklenti

// webui.go — DeltaX'in AND masaüstündeki zengin proje sayfası (Web UI; sayfa
// assets/ui'de). Sayfa yalnızca proje görünümünde, bileşenlerle çizilen
// gövdenin yerine gösterilir (arayuz.Ekran.WebGizle, AND arayüz protokolü 4);
// araç çubuğu, diyaloglar ve öbür ekranlar AND bileşenleriyle kalır.
// Kullanıcı araç çubuğundan klasik (bileşenli) proje görünümüne geçebilir.
//
// Sayfa dosyaları exe'ye gömülüdür: AND, manifest'teki web_ui'yi eklenti
// dosyasının yanındaki assets/ui'de aradığından DeltaX açılışta onları oraya
// çıkarır; AND sayfayı DeltaX'in sonraki ekranında bulup bağlar.
//
// Sayfa ile DeltaX arasındaki mesajlar (AND.send ↔ arayuz.WebMesaj /
// arayuz.WebGonder):
//
//	sayfa → DeltaX  {tur:"hazir"}                       sayfa yüklendi
//	                {tur:"istek", no, ne, …}           veri isteği (bkz. webui_veri.go)
//	                {tur:"sekme", sekme, yenile}       sayfada açılan sekme
//	                {tur:"ac", konu | etiket}          sayfada açılan konu ya da sürüm
//	                {tur:"olay", olay, oge, deger, …}  bileşen olayı gibi işlenir; konu,
//	                                                   etiket ve yol bağlamıdır
//	                {tur:"klasik", sekme}              klasik görünüme geç
//	DeltaX → sayfa  {tur:"baslat", metinler, proje, sira, sekme, acik}
//	                {tur:"proje", proje, sira}         proje özeti değişti
//	                {tur:"cevap", no, veri | hata}

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
)

//go:embed assets/ui
var gomuluUI embed.FS

const (
	// gomuluUIKoku, sayfanın gömülü dosya sistemindeki klasörüdür.
	gomuluUIKoku = "assets/ui"
	// webUIDamgaAdi, çıkarılan klasördeki damga dosyasıdır: içinde gömülü
	// sayfanın özeti durur. Damgası olmayan bir assets/ui (ör. geliştirme
	// kopyası) DeltaX'in değildir ve ona dokunulmaz.
	webUIDamgaAdi = ".deltax-ui"
	// webUISurumu, sayfanın gerektirdiği en düşük AND arayüz protokolüdür
	// (WebGizle ve geç bağlanan Web UI sürüm 4'te geldi).
	webUISurumu = 4
	// webArtikSuresi, yarıda kalmış eski çıkarma klasörlerinin silinmeden
	// önce beklediği süredir (o an çıkaran başka bir DeltaX'e dokunulmasın).
	webArtikSuresi = 10 * time.Minute
)

// webDurumu, zengin proje sayfasının modeldeki durumudur.
type webDurumu struct {
	// kok, eklenti dosyasının klasörüdür: sayfa kok/assets/ui'ye çıkarılır.
	// Boşken (testler, terminal) hiçbir şey çıkarılmaz.
	kok string
	// hazir: sayfa dosyaları yerinde; AND sayfayı gösterebilir.
	hazir bool
	// klasik: kullanıcı proje görünümünü AND bileşenleriyle istedi.
	klasik bool
	// sonOzet, sayfaya en son gönderilen proje özetidir (aynısı yinelenmez).
	sonOzet string
	// ozetIstenen, özeti yeniden hesaplatılan "proje@kayıt"tır (aynı uç için
	// bir kez istenir).
	ozetIstenen string
	// sira, sayfaya giden son özetin sıra numarasıdır: komutlar eşzamanlı
	// çalıştığından mesajlar sayfaya sırasız varabilir, sayfa eskisini atar.
	sira int
	// sekme, sayfada açık olan sekmedir (klasik görünüme geçişte o açılır).
	sekme string
}

// gomuluUIDamgasi, gömülü sayfanın dosya yollarından ve içeriklerinden çıkan
// özettir: sayfa değişince damga değişir ve yeniden çıkarılır.
var gomuluUIDamgasi = sync.OnceValues(func() (string, error) {
	var yollar []string
	err := fs.WalkDir(gomuluUI, gomuluUIKoku, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			yollar = append(yollar, p)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	sort.Strings(yollar)
	h := sha256.New()
	for _, p := range yollar {
		veri, err := gomuluUI.ReadFile(p)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", p, len(veri))
		h.Write(veri)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
})

// webUIKur, gömülü sayfayı kok/assets/ui'ye çıkarır. Damga aynıysa bir şey
// yapmaz; damgasız bir klasöre (DeltaX'in çıkarmadığı) dokunmaz. Yeni sayfa
// önce geçici bir klasöre yazılır, sonra eskisinin yerine taşınır: AND hiçbir
// zaman yarım bir sayfa görmez.
func webUIKur(kok string) error {
	damga, err := gomuluUIDamgasi()
	if err != nil {
		return err
	}
	hedef := filepath.Join(kok, "assets", "ui")
	if b, err := os.ReadFile(filepath.Join(hedef, webUIDamgaAdi)); err == nil {
		if strings.TrimSpace(string(b)) == damga {
			return nil
		}
	} else if st, err := os.Stat(hedef); err == nil && st.IsDir() {
		return nil
	}
	ust := filepath.Dir(hedef)
	if err := os.MkdirAll(ust, 0o755); err != nil {
		return err
	}
	webArtiklariniTemizle(ust)
	gecici, err := os.MkdirTemp(ust, "ui-yeni-")
	if err != nil {
		return err
	}
	tasindi := false
	defer func() {
		if !tasindi {
			_ = os.RemoveAll(gecici)
		}
	}()
	err = fs.WalkDir(gomuluUI, gomuluUIKoku, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		goreli := strings.TrimPrefix(strings.TrimPrefix(p, gomuluUIKoku), "/")
		if goreli == "" {
			return nil
		}
		yol := filepath.Join(gecici, filepath.FromSlash(goreli))
		if d.IsDir() {
			return os.MkdirAll(yol, 0o755)
		}
		veri, err := gomuluUI.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(yol, veri, 0o644)
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(gecici, webUIDamgaAdi), []byte(damga+"\n"), 0o644); err != nil {
		return err
	}
	eski := ""
	if _, err := os.Stat(hedef); err == nil {
		eski = filepath.Join(ust, "ui-eski-"+rastgeleID())
		if err := os.Rename(hedef, eski); err != nil {
			return err
		}
	}
	if err := os.Rename(gecici, hedef); err != nil {
		if eski != "" {
			_ = os.Rename(eski, hedef)
		}
		// Aynı anda açılan başka bir DeltaX aynı sayfayı çıkardıysa yeter.
		if b, e := os.ReadFile(filepath.Join(hedef, webUIDamgaAdi)); e == nil && strings.TrimSpace(string(b)) == damga {
			return nil
		}
		return err
	}
	tasindi = true
	if eski != "" {
		_ = os.RemoveAll(eski)
	}
	return nil
}

// webArtiklariniTemizle, yarıda kalmış eski çıkarma klasörlerini siler.
func webArtiklariniTemizle(ust string) {
	girdiler, err := os.ReadDir(ust)
	if err != nil {
		return
	}
	for _, g := range girdiler {
		ad := g.Name()
		if !g.IsDir() || !(strings.HasPrefix(ad, "ui-yeni-") || strings.HasPrefix(ad, "ui-eski-")) {
			continue
		}
		if bilgi, err := g.Info(); err == nil && time.Since(bilgi.ModTime()) > webArtikSuresi {
			_ = os.RemoveAll(filepath.Join(ust, ad))
		}
	}
}

// eklentiKlasoru, çalışan exe'nin klasörüdür (bulunamazsa boş).
func eklentiKlasoru() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// webUIKurulduMsg, sayfa dosyalarının çıkarılmasının sonucudur.
type webUIKurulduMsg struct{ err error }

func webUIKurCmd(kok string) tea.Cmd {
	return func() tea.Msg { return webUIKurulduMsg{err: webUIKur(kok)} }
}

// merhabaGeldi, AND'ın ilk mesajıdır: arayüz kipi açılır; AND zengin sayfayı
// gösterebiliyorsa sayfa dosyaları hazırlanır.
func (m model) merhabaGeldi(msg arayuz.Merhaba) (tea.Model, tea.Cmd) {
	m.arayuzKipi = true
	m.arayuzSurum = msg.Surum
	m.gruplar = gruplariListele(m.dataDir)
	if msg.Surum >= webUISurumu && m.web.kok != "" {
		return m, webUIKurCmd(m.web.kok)
	}
	return m, nil
}

func (m model) webUIKuruldu(msg webUIKurulduMsg) (tea.Model, tea.Cmd) {
	m.web.hazir = msg.err == nil
	if msg.err != nil {
		fmt.Fprintln(os.Stderr, "DeltaX: web UI:", msg.err)
	}
	return m, nil
}

// webGoster, zengin sayfanın şimdi gösterilip gösterilmeyeceğidir: yalnızca
// proje görünümünde (diyalogları dahil) ve kullanıcı klasik görünümü
// seçmediyse.
func (m model) webGoster() bool {
	return m.web.hazir && !m.web.klasik && m.aktifProje != nil && m.aktifGrup != nil &&
		projeEkraniMi(m.arkaPlanEkrani())
}

// gorunumDugmesi, araç çubuğunda zengin ve klasik proje görünümü arasında
// geçiş düğmesidir (sayfa yoksa nil).
func (m model) gorunumDugmesi() []arayuz.Oge {
	if !m.web.hazir {
		return nil
	}
	if m.web.klasik {
		return []arayuz.Oge{arayuz.Dugme("gorunum", dil.T("Zengin görünüm"), arayuz.Hayalet, arayuz.IleIkon("yildiz"))}
	}
	return []arayuz.Oge{arayuz.Dugme("gorunum", dil.T("Klasik görünüm"), arayuz.Hayalet, arayuz.IleIkon("belge"))}
}

// webSekmeEkranlari, sayfanın klasik görünümde açtırabileceği sekmelerdir.
var webSekmeEkranlari = map[string]ekran{
	"degisiklikler": ekDurum,
	"kod":           ekGezgin,
	"gecmis":        ekGunluk,
	"dallar":        ekDallar,
	"uzak":          ekUzakDallar,
	"sorunlar":      ekSorunlar,
	"istekler":      ekIstekler,
	"surumler":      ekSurumler,
	"etkinlik":      ekEtkinlik,
	"dosyalar":      ekDosyaListesi,
}

// webMesaji, sayfanın AND.send ile gönderdiği mesajdır.
type webMesaji struct {
	Tur string `json:"tur"`
	// İstek (bkz. webIstegi).
	No int    `json:"no"`
	Ne string `json:"ne"`
	webIstegi
	// Olay ve klasik görünüm.
	Olay     string            `json:"olay"`
	Oge      string            `json:"oge"`
	Deger    string            `json:"deger"`
	Degerler map[string]string `json:"degerler"`
	Sekme    string            `json:"sekme"`
	// Yenile: sekme zaten açık olsa da verisi yeniden okunsun.
	Yenile bool `json:"yenile"`
}

// webMesajGeldi, sayfanın mesajını işler.
func (m model) webMesajGeldi(veri json.RawMessage) (tea.Model, tea.Cmd) {
	var w webMesaji
	if json.Unmarshal(veri, &w) != nil {
		return m, nil
	}
	switch w.Tur {
	case "hazir":
		ozet := m.webProjeOzeti()
		m.web.sonOzet = ozetDamgasi(ozet)
		m.web.sira++
		sekme := m.webAcilisSekmesi()
		cmd := arayuz.WebGonder(map[string]any{
			"tur": "baslat", "metinler": webMetinleri(), "proje": ozet, "sira": m.web.sira, "sekme": sekme,
			"acik": m.webAcikOge(sekme),
		})
		// Çalışma klasörü dışarıdan değişmiş olabilir: özet tazelenir, sayfaya
		// fark varsa {tur:"proje"} gider.
		if p := m.aktifProje; p != nil {
			cmd = tea.Batch(cmd, projeOzetiCmd(m.dataDir, *p, m.calismaDir()))
		}
		return m, cmd
	case "istek":
		if m.aktifProje == nil || m.aktifGrup == nil {
			return m, arayuz.WebGonder(webCevap{Tur: "cevap", No: w.No, Hata: dil.T("Açık proje yok.")})
		}
		if w.Ne == "degisiklikler" {
			// Değişiklikler modelin durumundan gelir: sayfanın işlemleri
			// (hazırla, geri al…) bu listeye göre çalışır.
			return m, arayuz.WebGonder(webCevapKodla(w.No, m.webDegisiklikleri(), nil))
		}
		return m, webIstekCmd(m.webBaglami(), w.No, w.Ne, w.webIstegi)
	case "sekme":
		return m.webSekmesi(w)
	case "ac":
		if !m.webGoster() {
			return m, nil
		}
		return m.webBaglamiKur(w), nil
	case "olay":
		if !m.webGoster() || w.Oge == "" {
			return m, nil
		}
		m = m.webBaglamiKur(w)
		return m.olayIsle(arayuz.Olay{Olay: w.Olay, ID: w.Oge, Deger: w.Deger, Degerler: w.Degerler})
	case "klasik":
		if !m.webGoster() {
			return m, nil
		}
		m.web.klasik = true
		if e, ok := webSekmeEkranlari[w.Sekme]; ok {
			m.notice = ""
			return m.sekmeyiAc(e)
		}
		return m, nil
	}
	return m, nil
}

// webSayfaSekmesiMi, sekmenin zengin sayfada olup olmadığıdır.
func webSayfaSekmesiMi(s string) bool {
	switch s {
	case "kod", "degisiklikler", "gecmis", "sorunlar", "istekler", "surumler", "etkinlik", "ayarlar":
		return true
	}
	return false
}

// webAcilisSekmesi, sayfanın açılınca göstereceği sekmedir: sayfanın bu
// projede en son açtığı sekme (klasik görünümden dönülüyorsa oradaki sekme,
// bkz. "gorunum" olayı), yoksa Kod. Modelin ekranına bakılmaz: proje
// açılınca model Değişiklikler'dedir, sayfa ise Kod ile açılır.
func (m model) webAcilisSekmesi() string {
	if webSayfaSekmesiMi(m.web.sekme) {
		return m.web.sekme
	}
	return "kod"
}

// webAcikOge, sayfanın açılışta göstereceği konu ya da sürümdür: klasik
// görünümde biri açıksa sayfa da onu açar.
func (m model) webAcikOge(sekme string) map[string]string {
	e := m.arkaPlanEkrani()
	switch sekme {
	case "sorunlar", "istekler":
		if k, ok := m.acikSorun(); ok && e != ekSorunlar && e != ekIstekler && e != ekSorunOlustur && e != ekIstekOlustur {
			return map[string]string{"konu": k.ID}
		}
	case "surumler":
		if s, ok := m.acikSurum(); ok && e == ekSurum {
			return map[string]string{"etiket": s.Etiket}
		}
	}
	return nil
}

// webSekmesi, sayfada açılan sekmeyi modelde de açar: sayfanın işlemleri
// modeldeki listelere (çalışma klasörünün durumu, konular, sürümler) göre
// çalışır ve klasik görünüme geçince aynı sekme görünür. Kod, Geçmiş ve
// Etkinlik yalnızca hatırlanır (veriyi sayfa kendisi okur).
func (m model) webSekmesi(w webMesaji) (tea.Model, tea.Cmd) {
	m.web.sekme = w.Sekme
	e, ok := webSekmeEkranlari[w.Sekme]
	if !ok || !m.webGoster() {
		return m, nil
	}
	ayni := m.sekmesi(m.arkaPlanEkrani()) == w.Sekme
	switch w.Sekme {
	case "degisiklikler":
		if ayni && !w.Yenile && m.durumProje == m.aktifProje.ID {
			return m, nil
		}
	case "sorunlar", "istekler", "surumler":
		if ayni && !w.Yenile {
			return m, nil
		}
	default:
		return m, nil
	}
	return m.sekmeyiAc(e)
}

// webIlet, bir güncellemeden sonra proje özeti değiştiyse onu sayfaya
// gönderir (sayfa açık görünümünü buna göre yeniler).
func (m model) webIlet(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	if !m.webGoster() {
		m.web.sonOzet = ""
		return m, cmd
	}
	// Arayüzde özet yalnızca proje açılırken hesaplanır: etkin dalın ucu
	// değiştiyse (kayıt, dal değişimi, çekme) sayfanın başlığı eskimesin.
	if p, z := m.aktifProje, m.ozet; z != nil && z.projeID == p.ID {
		bas := p.Dallar[p.AktifDal]
		son := ""
		if z.son != nil {
			son = z.son.Hash
		}
		if istek := p.ID + "@" + bas; son != bas && m.web.ozetIstenen != istek {
			m.web.ozetIstenen = istek
			cmd = tea.Batch(cmd, projeOzetiCmd(m.dataDir, *p, m.calismaDir()))
		}
	}
	ozet := m.webProjeOzeti()
	d := ozetDamgasi(ozet)
	if d == m.web.sonOzet {
		return m, cmd
	}
	m.web.sonOzet = d
	m.web.sira++
	return m, tea.Batch(cmd, arayuz.WebGonder(map[string]any{"tur": "proje", "proje": ozet, "sira": m.web.sira}))
}

func ozetDamgasi(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// webProje, sayfanın üst kısmının (başlık, dal seçimi, sekme sayaçları)
// verisidir; yalnızca modelden çıkar (diske dokunmaz).
type webProje struct {
	ID         string         `json:"id"`
	Ad         string         `json:"ad"`
	Grup       string         `json:"grup"`
	Adres      string         `json:"adres"`
	Dal        string         `json:"dal"`
	Dallar     []webRef       `json:"dallar"`
	Etiketler  []webRef       `json:"etiketler"`
	Son        *webKayitOzeti `json:"son,omitempty"`
	Degisiklik int            `json:"degisiklik"`
	UzakYeni   int            `json:"uzakYeni"`
	AcikSorun  int            `json:"acikSorun"`
	AcikIstek  int            `json:"acikIstek"`
	Surum      int            `json:"surum"`
	Uye        int            `json:"uye"`
	Mesgul     bool           `json:"mesgul,omitempty"`
	Bildirim   string         `json:"bildirim,omitempty"`
	Hata       bool           `json:"hata,omitempty"`
	ImzaKurali bool           `json:"imzaKurali,omitempty"`
	// Telefon: DeltaX AND'ın kendi sürecinde (telefonda) çalışıyor; sayfa
	// orada olmayan işlemleri (kaynak kodu arşivi) göstermez (bkz. gomulu.go).
	Telefon bool `json:"telefon,omitempty"`
	// Korumalar, korunan dallardır; KorumaYetkisi, kullanıcının onları
	// değiştirebildiğidir (bkz. dal_koruma.go).
	Korumalar     []webDalKorumasi `json:"korumalar"`
	KorumaYetkisi bool             `json:"korumaYetkisi,omitempty"`
	// Veri, sekmelerdeki verinin damgasıdır (bkz. webVeriDamgasi): değişince
	// sayfa açık sekmesini yeniler.
	Veri string `json:"veri"`
}

// webDalKorumasi, korunan bir dal ve kuralının açıklamasıdır.
type webDalKorumasi struct {
	Dal   string `json:"dal"`
	Metin string `json:"metin"`
}

// webRef, bir dal ya da etiket ve gösterdiği kayıttır.
type webRef struct {
	Ad    string `json:"ad"`
	Kayit string `json:"kayit"`
}

func (m model) webProjeOzeti() webProje {
	p := m.aktifProje
	if p == nil {
		return webProje{}
	}
	o := webProje{ID: p.ID, Ad: safe(p.Ad), Dal: safe(p.AktifDal), Mesgul: m.pending, Telefon: m.gomulu,
		Dallar: []webRef{}, Etiketler: []webRef{}, Korumalar: []webDalKorumasi{}}
	if g := m.aktifGrup; g != nil {
		o.Grup = safe(g.Ad)
		o.Adres = andProjeURL(*g, *p)
		o.Uye = len(g.Uyeler)
		o.ImzaKurali = g.ImzaZorunlu
		o.KorumaYetkisi = g.yetkiliMi(m.identity.PeerID)
		for _, k := range g.projeKurallari(p.ID) {
			o.Korumalar = append(o.Korumalar, webDalKorumasi{Dal: safe(k.Dal), Metin: dalKuraliMetni(k)})
		}
	}
	for _, d := range dalAnahtarlari(p.Dallar) {
		o.Dallar = append(o.Dallar, webRef{Ad: safe(d), Kayit: p.Dallar[d]})
	}
	for _, ad := range etiketAdlari(p.Etiketler) {
		o.Etiketler = append(o.Etiketler, webRef{Ad: safe(ad), Kayit: p.Etiketler[ad].Kayit})
	}
	if z := m.ozet; z != nil && z.projeID == p.ID {
		if z.son != nil {
			o.Son = kayitOzeti(z.son.Hash, z.son.Commit)
		}
		o.Degisiklik = len(degisiklikListesi(z.durum))
		o.UzakYeni = toplamYeni(z.uzakYeni)
	}
	for _, k := range m.sorun.konular {
		if k.Durum != durumAcik {
			continue
		}
		if k.Tur == olayIstek {
			o.AcikIstek++
		} else {
			o.AcikSorun++
		}
	}
	o.Surum = len(m.surum.surumler)
	o.Veri = m.webVeriDamgasi()
	if n := strings.TrimSpace(m.notice); n != "" {
		o.Bildirim, o.Hata = n, m.isErr
	}
	return o
}
