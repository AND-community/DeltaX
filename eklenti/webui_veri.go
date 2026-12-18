package eklenti

// webui_veri.go — zengin proje sayfasının (bkz. webui.go) veri istekleri.
// Hepsi salt okunurdur ve projenin diskteki hâlinden hesaplanır; komut
// (tea.Cmd) içinde çalışır, sonuç sayfaya {tur:"cevap", no, veri | hata}
// olarak gider. Metinler AND'da da temizlenir ama burada da safe'ten geçer.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
)

const (
	// webMetinSiniri, sayfaya gönderilen bir dosya içeriğinin en çok
	// baytıdır (mesaj sınırı 1 MiB; JSON kaçışlarına yer kalsın).
	webMetinSiniri = 512 << 10
	// webFarkSatirSiniri ve webFarkBaytSiniri, bir farkın sayfaya giden en
	// çok satırı ve toplam metnidir.
	webFarkSatirSiniri = 20000
	webFarkBaytSiniri  = 600 << 10
	// webGrafikVarsayilan ve webGrafikEnCok, grafiğin kayıt sayısıdır.
	webGrafikVarsayilan = 300
	webGrafikEnCok      = 1000
)

// webIstegi, sayfanın veri isteğinin parametreleridir. Konu, Etiket ve Yol
// sayfanın olaylarında da bağlamdır (bkz. webBaglamiKur).
type webIstegi struct {
	Ref    string `json:"ref"`
	Klasor string `json:"klasor"`
	Yol    string `json:"yol"`
	Kayit  string `json:"kayit"`
	Sinir  int    `json:"sinir"`
	// Konu, sorunun ya da isteğin kimliğidir; KonuTuru "sorun" ya da "istek".
	Konu     string `json:"konu"`
	KonuTuru string `json:"konuTuru"`
	// Etiket, sürümün etiketidir.
	Etiket string `json:"etiket"`
}

// webCevap, bir isteğin yanıtıdır.
type webCevap struct {
	Tur  string `json:"tur"`
	No   int    `json:"no"`
	Veri any    `json:"veri,omitempty"`
	Hata string `json:"hata,omitempty"`
}

// webBaglam, bir veri isteğinin bağlamıdır. Model alanlarının kopyasıdır:
// komut arka planda çalışırken model değişse de bağlam değişmez (gorulen
// hiçbir zaman yerinde değiştirilmez, bkz. gorulduIsaretle).
type webBaglam struct {
	dataDir           string
	p                 Proje
	g                 Grup
	ben               Uye
	gorulen           gorulenKayit
	simdi             time.Time
	gomulu            bool
	kontrolCalisiyor  bool
	kontrolIstek      string
	kontrolAd         string
	kontrolSimdiki    int
	kontrolToplam     int
	kontrolRaporIstek string
	kontrolRapor      *kontrolRaporu
}

// webBaglami, etkin projenin veri isteği bağlamıdır.
func (m model) webBaglami() webBaglam {
	b := webBaglam{
		dataDir: m.dataDir,
		p:       *m.aktifProje,
		g:       *m.aktifGrup,
		ben:     m.kendiUye(),
		gorulen: m.gorulen,
		gomulu:  m.gomulu,
	}
	if k := m.kontrol; k != nil {
		b.kontrolCalisiyor = k.calisiyor
		b.kontrolIstek = k.istek
		b.kontrolAd = k.ad
		b.kontrolSimdiki = k.simdiki
		b.kontrolToplam = k.toplam
		b.kontrolRaporIstek = k.raporIstek
		if k.rapor != nil {
			r := *k.rapor
			r.calismalar = append([]kontrolCalismasi(nil), k.rapor.calismalar...)
			b.kontrolRapor = &r
		}
	}
	return b
}

// webIstekCmd, isteği arka planda yanıtlar ve yanıtı sayfaya yazar.
func webIstekCmd(b webBaglam, no int, ne string, ist webIstegi) tea.Cmd {
	return func() tea.Msg {
		if b.simdi.IsZero() {
			b.simdi = time.Now()
		}
		return arayuz.WebMesajIstegi{Veri: webCevapVerisi(b, no, ne, ist)}
	}
}

// webCevapVerisi, isteğin JSON yanıtıdır (mesaj sınırını hiç aşmaz).
func webCevapVerisi(b webBaglam, no int, ne string, ist webIstegi) json.RawMessage {
	veri, err := webIstekYanitla(b, ne, ist)
	return webCevapKodla(no, veri, err)
}

// webCevapKodla, bir yanıtı ya da hatasını JSON'a çevirir (mesaj sınırını
// aşan yanıt yerine hata gider).
func webCevapKodla(no int, veri any, hata error) json.RawMessage {
	c := webCevap{Tur: "cevap", No: no}
	if hata != nil {
		c.Hata = describeErr(hata)
	} else {
		c.Veri = veri
	}
	b, err := json.Marshal(c)
	if err != nil || len(b) > arayuz.WebMesajSiniri {
		b, _ = json.Marshal(webCevap{Tur: "cevap", No: no, Hata: dil.T("Yanıt gösterilemeyecek kadar büyük.")})
	}
	return b
}

func webIstekYanitla(b webBaglam, ne string, ist webIstegi) (any, error) {
	dataDir, p, g := b.dataDir, b.p, b.g
	switch ne {
	case "agac":
		return webAgac(dataDir, p, ist.Ref, ist.Klasor)
	case "dosya":
		return webDosya(dataDir, p, ist.Ref, ist.Yol)
	case "grafik":
		return webGrafik(dataDir, p, g, ist.Sinir), nil
	case "kayit":
		return webKayit(dataDir, p, g, ist.Kayit)
	case "fark":
		return webFark(dataDir, p, ist.Kayit, ist.Yol)
	case "etkinlik":
		return webEtkinlik(dataDir, p, g, b.simdi), nil
	case "konular":
		return webKonular(b, ist.KonuTuru)
	case "konu":
		return webKonu(b, ist.Konu)
	case "istekFark":
		return webIstekFarki(b, ist.Konu, ist.Yol)
	case "surumler":
		return webSurumler(b), nil
	case "surum":
		return webSurum(b, ist.Etiket)
	case "calismaFarki":
		return webCalismaFarki(b, ist.Yol)
	case "cakisma":
		return webCakisma(b, ist.Yol)
	}
	return nil, errors.New(dil.T("bilinmeyen istek"))
}

// webKayitOzeti, bir kaydın listelerde görünen özetidir.
type webKayitOzeti struct {
	Hash  string    `json:"hash"`
	Mesaj string    `json:"mesaj"`
	Yazar string    `json:"yazar"`
	TS    time.Time `json:"ts"`
}

func kayitOzeti(hash string, c Commit) *webKayitOzeti {
	return &webKayitOzeti{Hash: hash, Mesaj: ilkSatirSafe(c.Mesaj), Yazar: safe(c.Yazar), TS: c.TS}
}

// imzaKodu, imza durumunun sayfadaki adıdır.
func imzaKodu(d imzaDurumu) string {
	switch d {
	case imzaGecerli:
		return "gecerli"
	case imzaGecersiz:
		return "gecersiz"
	}
	return ""
}

// ── Kod ─────────────────────────────────────────────────────────────────────

type webAgacGirdisi struct {
	Ad     string         `json:"ad"`
	Yol    string         `json:"yol"`
	Klasor bool           `json:"klasor,omitempty"`
	Boyut  int64          `json:"boyut"`
	Son    *webKayitOzeti `json:"son,omitempty"`
}

type webAgacCevabi struct {
	Ref      string           `json:"ref"`
	Kayit    *webKayitOzeti   `json:"kayit"`
	Klasor   string           `json:"klasor"`
	Girdiler []webAgacGirdisi `json:"girdiler"`
	Readme   *webDosyaCevabi  `json:"readme,omitempty"`
}

// webAgac, bir kayıttaki (ref boş: etkin dal) klasörün içeriğidir: her
// girdiyi son değiştiren kayıt ve klasörün README'si ile.
func webAgac(dataDir string, p Proje, ref, klasor string) (webAgacCevabi, error) {
	kayit, c, agac, err := gezginAgaci(dataDir, p, ref)
	if err != nil {
		return webAgacCevabi{}, err
	}
	klasor = gezginKlasoru(klasor)
	girdiler, ok := klasorIcerigi(agac, klasor)
	if !ok {
		return webAgacCevabi{}, fmt.Errorf(dil.T("klasör bulunamadı: %s"), safe(klasor))
	}
	son := sonDegistirenler(dataDir, p.ID, kayit, klasor, girdiler)
	out := webAgacCevabi{Ref: safe(ref), Kayit: kayitOzeti(kayit, c), Klasor: safe(klasor), Girdiler: []webAgacGirdisi{}}
	for _, g := range girdiler {
		w := webAgacGirdisi{Ad: safe(g.Ad), Yol: safe(g.Yol), Klasor: g.Klasor, Boyut: g.Boyut}
		if s, ok := son[g.Ad]; ok {
			w.Son = kayitOzeti(s.Hash, s.Commit)
		}
		out.Girdiler = append(out.Girdiler, w)
	}
	if r, ok := readmeBul(girdiler); ok {
		d := webDosyaIcerigi(dataDir, p.ID, r.Girdi)
		d.Yol = safe(r.Yol)
		out.Readme = &d
	}
	return out, nil
}

type webDosyaCevabi struct {
	Yol      string `json:"yol"`
	Kayit    string `json:"kayit,omitempty"`
	Boyut    int64  `json:"boyut"`
	Metin    string `json:"metin,omitempty"`
	Ikili    bool   `json:"ikili,omitempty"`
	Kirpildi bool   `json:"kirpildi,omitempty"`
	// Neden, içerik gösterilemiyorsa (çok büyük, okunamadı) açıklamasıdır.
	Neden string `json:"neden,omitempty"`
}

// webDosya, bir kayıttaki dosyanın içeriğidir.
func webDosya(dataDir string, p Proje, ref, yol string) (webDosyaCevabi, error) {
	kayit, _, agac, err := gezginAgaci(dataDir, p, ref)
	if err != nil {
		return webDosyaCevabi{}, err
	}
	yol = gezginKlasoru(yol)
	g, ok := agac[yol]
	if !ok {
		return webDosyaCevabi{}, fmt.Errorf(dil.T("dosya bulunamadı: %s"), safe(yol))
	}
	d := webDosyaIcerigi(dataDir, p.ID, g)
	d.Yol, d.Kayit = safe(yol), kayit
	return d, nil
}

// webDosyaIcerigi, ağaçtaki bir dosyanın sayfada gösterilecek içeriğidir.
// Metin AND'ın kod bileşeni gibi düz metindir: sayfa onu yalnızca metin
// düğümü olarak çizer.
func webDosyaIcerigi(dataDir, projeID string, g AgacGirdi) webDosyaCevabi {
	d := webDosyaCevabi{Boyut: g.Boyut}
	metin, err := gezginDosyaOku(dataDir, projeID, g)
	switch {
	case errors.Is(err, errIkiliGosterilmez):
		d.Ikili = true
	case err != nil:
		d.Neden = describeErr(err)
	default:
		d.Metin, d.Kirpildi = metinKes(strings.ToValidUTF8(metin, "�"), webMetinSiniri)
	}
	return d
}

// metinKes, metni en çok sinir bayta (UTF-8 karakter sınırında) kısaltır.
func metinKes(s string, sinir int) (string, bool) {
	if len(s) <= sinir {
		return s, false
	}
	s = s[:sinir]
	for len(s) > 0 && !utf8.ValidString(s[len(s)-1:]) {
		_, n := utf8.DecodeLastRuneInString(s)
		if n > 1 {
			break
		}
		s = s[:len(s)-1]
	}
	return strings.ToValidUTF8(s, ""), true
}

// ── Geçmiş ──────────────────────────────────────────────────────────────────

type webGrafikKaydi struct {
	Hash       string    `json:"hash"`
	Ebeveynler []string  `json:"ebeveynler,omitempty"`
	Mesaj      string    `json:"mesaj"`
	Yazar      string    `json:"yazar"`
	TS         time.Time `json:"ts"`
	Imza       string    `json:"imza,omitempty"`
}

type webGrafikCevabi struct {
	Kayitlar []webGrafikKaydi `json:"kayitlar"`
	Sinirli  bool             `json:"sinirli,omitempty"`
}

// webGrafik, bütün dallardan ulaşılan en yeni kayıtlardır; her kayıt bütün
// çocuklarından sonra gelir (sayfa dal grafiğini bu sırayla çizer), eşit
// durumda yenisi önce.
func webGrafik(dataDir string, p Proje, g Grup, sinir int) webGrafikCevabi {
	if sinir <= 0 {
		sinir = webGrafikVarsayilan
	}
	sinir = min(sinir, webGrafikEnCok)
	kayitlar := map[string]Commit{}
	gorulen := map[string]bool{}
	var aday []string // dolaşılacak (okunmuş) kayıtlar
	ekle := func(h string) {
		if h == "" || gorulen[h] {
			return
		}
		gorulen[h] = true
		c, err := commitOku(dataDir, p.ID, h)
		if err != nil {
			return
		}
		kayitlar[h] = c
		aday = append(aday, h)
	}
	for _, d := range dalAnahtarlari(p.Dallar) {
		ekle(p.Dallar[d])
	}
	for _, ad := range etiketAdlari(p.Etiketler) {
		ekle(p.Etiketler[ad].Kayit)
	}
	out := webGrafikCevabi{Kayitlar: []webGrafikKaydi{}}
	// Zamanca en yeni adaydan geriye dolaş: sınır en yeni kayıtları tutar.
	var sira []string
	for len(aday) > 0 {
		if len(sira) >= sinir {
			out.Sinirli = true
			break
		}
		en := 0
		for i := 1; i < len(aday); i++ {
			if kayitlar[aday[i]].TS.After(kayitlar[aday[en]].TS) {
				en = i
			}
		}
		h := aday[en]
		aday = append(aday[:en], aday[en+1:]...)
		sira = append(sira, h)
		for _, e := range kayitlar[h].Ebeveynler {
			ekle(e)
		}
	}
	icerde := map[string]bool{}
	for _, h := range sira {
		icerde[h] = true
	}
	for _, h := range topolojikSira(sira, kayitlar, icerde) {
		c := kayitlar[h]
		k := webGrafikKaydi{Hash: h, Mesaj: ilkSatirSafe(c.Mesaj), Yazar: safe(c.Yazar), TS: c.TS, Imza: imzaKodu(kayitImzaDurumu(c))}
		if k.Imza == "gecerli" {
			if ad := uyeAdiBul(g, c.YazarPeer); ad != kisaPeer(c.YazarPeer) {
				k.Yazar = safe(ad)
			}
		}
		for _, e := range c.Ebeveynler {
			if icerde[e] {
				k.Ebeveynler = append(k.Ebeveynler, e)
			}
		}
		out.Kayitlar = append(out.Kayitlar, k)
	}
	return out
}

// topolojikSira, kayıtları her kayıt bütün çocuklarından sonra gelecek
// biçimde sıralar; hazır olanlardan en yenisi önce seçilir.
func topolojikSira(hashler []string, kayitlar map[string]Commit, icerde map[string]bool) []string {
	cocuk := map[string]int{}
	for _, h := range hashler {
		for _, e := range kayitlar[h].Ebeveynler {
			if icerde[e] {
				cocuk[e]++
			}
		}
	}
	var hazir []string
	for _, h := range hashler {
		if cocuk[h] == 0 {
			hazir = append(hazir, h)
		}
	}
	out := make([]string, 0, len(hashler))
	for len(hazir) > 0 {
		en := 0
		for i := 1; i < len(hazir); i++ {
			if kayitlar[hazir[i]].TS.After(kayitlar[hazir[en]].TS) {
				en = i
			}
		}
		h := hazir[en]
		hazir = append(hazir[:en], hazir[en+1:]...)
		out = append(out, h)
		for _, e := range kayitlar[h].Ebeveynler {
			if !icerde[e] {
				continue
			}
			if cocuk[e]--; cocuk[e] == 0 {
				hazir = append(hazir, e)
			}
		}
	}
	return out
}

type webDegisiklik struct {
	Yol string `json:"yol"`
	Tip string `json:"tip"` // "+", "~", "-"
}

type webKayitCevabi struct {
	Hash         string          `json:"hash"`
	Baslik       string          `json:"baslik"`
	Govde        string          `json:"govde,omitempty"`
	Yazar        string          `json:"yazar"`
	TS           time.Time       `json:"ts"`
	Ebeveynler   []string        `json:"ebeveynler,omitempty"`
	Imza         string          `json:"imza,omitempty"`
	ImzaAciklama string          `json:"imzaAciklama"`
	Dosyalar     []webDegisiklik `json:"dosyalar"`
}

// webKayit, bir kaydın ayrıntısıdır: mesajı, imzası ve ilk ebeveynine göre
// değiştirdiği dosyalar.
func webKayit(dataDir string, p Proje, g Grup, ref string) (webKayitCevabi, error) {
	hash, err := kayitCoz(dataDir, p, ref)
	if err != nil {
		return webKayitCevabi{}, err
	}
	c, degisiklikler, err := kayitDegisiklikleri(dataDir, p.ID, hash)
	if err != nil {
		return webKayitCevabi{}, err
	}
	baslik, govde, _ := strings.Cut(safe(strings.TrimSpace(c.Mesaj)), "\n")
	aciklama, durum := imzaAciklamasi(g, c)
	out := webKayitCevabi{Hash: hash, Baslik: baslik, Govde: strings.TrimSpace(govde), Yazar: safe(c.Yazar), TS: c.TS,
		Ebeveynler: c.Ebeveynler, Imza: imzaKodu(durum), ImzaAciklama: safe(aciklama), Dosyalar: []webDegisiklik{}}
	for _, d := range degisiklikler {
		out.Dosyalar = append(out.Dosyalar, webDegisiklik{Yol: safe(d.Yol), Tip: string(d.Tip)})
	}
	return out, nil
}

type webFarkSatiri struct {
	T string `json:"t"` // " ", "+", "-"
	M string `json:"m"`
}

type webFarkCevabi struct {
	Yol      string          `json:"yol"`
	Satirlar []webFarkSatiri `json:"satirlar"`
	Kirpildi bool            `json:"kirpildi,omitempty"`
	Ikili    bool            `json:"ikili,omitempty"`
}

// webFark, bir kayıtta bir dosyanın ilk ebeveynine göre bütün satırlarıyla
// farkıdır (sayfa değişmeyen bölümleri kendisi katlar).
func webFark(dataDir string, p Proje, ref, yol string) (webFarkCevabi, error) {
	hash, err := kayitCoz(dataDir, p, ref)
	if err != nil {
		return webFarkCevabi{}, err
	}
	yol = gezginKlasoru(yol)
	satirlar, err := kayitDosyaFarki(dataDir, p.ID, hash, yol)
	if errors.Is(err, errIkiliDosya) {
		return webFarkCevabi{Yol: safe(yol), Satirlar: []webFarkSatiri{}, Ikili: true}, nil
	}
	if err != nil {
		return webFarkCevabi{}, err
	}
	return webFarkSatirlari(yol, satirlar), nil
}

func webFarkSatirlari(yol string, satirlar []DiffSatiri) webFarkCevabi {
	out := webFarkCevabi{Yol: safe(yol), Satirlar: []webFarkSatiri{}}
	toplam := 0
	for i, s := range satirlar {
		if i >= webFarkSatirSiniri || toplam+len(s.Metin) > webFarkBaytSiniri {
			out.Kirpildi = true
			break
		}
		toplam += len(s.Metin)
		out.Satirlar = append(out.Satirlar, webFarkSatiri{T: string(s.Tip), M: strings.ToValidUTF8(s.Metin, "�")})
	}
	return out
}

// ── Etkinlik ────────────────────────────────────────────────────────────────

type webKatki struct {
	Ad    string    `json:"ad"`
	Peer  string    `json:"peer,omitempty"`
	Kayit int       `json:"kayit"`
	Dosya int       `json:"dosya"`
	Ilk   time.Time `json:"ilk"`
	Son   time.Time `json:"son"`
}

type webAkisGirdisi struct {
	TS     time.Time `json:"ts"`
	Tur    string    `json:"tur"`
	Kimlik string    `json:"kimlik"`
	Metin  string    `json:"metin"`
}

type webEtkinlikCevabi struct {
	Baslangic   string           `json:"baslangic"` // ilk günün tarihi (pazartesi, YYYY-MM-DD)
	Gunler      []int            `json:"gunler"`    // ilk günden bugüne günlük kayıt sayısı
	ToplamKayit int              `json:"toplamKayit"`
	Sinirli     bool             `json:"sinirli,omitempty"`
	Katkilar    []webKatki       `json:"katkilar"`
	Akis        []webAkisGirdisi `json:"akis"`
	Dal         int              `json:"dal"`
	Etiket      int              `json:"etiket"`
	AcikSorun   int              `json:"acikSorun"`
	AcikIstek   int              `json:"acikIstek"`
	Surum       int              `json:"surum"`
}

// webEtkinlik, projenin etkinliğidir: 53 haftalık günlük kayıt sayıları
// (ısı haritası), katkıda bulunanlar ve son etkinlik akışı.
func webEtkinlik(dataDir string, p Proje, g Grup, simdi time.Time) webEtkinlikCevabi {
	e := etkinlikHesapla(dataDir, p, g, simdi)
	out := webEtkinlikCevabi{Baslangic: e.GunBaslangic.Format("2006-01-02"), Gunler: e.Gunler, ToplamKayit: e.ToplamKayit,
		Sinirli: e.Sinirli, Katkilar: []webKatki{}, Akis: []webAkisGirdisi{}, Dal: e.Dal, Etiket: e.Etiket,
		AcikSorun: e.AcikSorun, AcikIstek: e.AcikIstek, Surum: e.Surum}
	for _, k := range e.Katkilar {
		out.Katkilar = append(out.Katkilar, webKatki{Ad: safe(k.Ad), Peer: k.Peer, Kayit: k.Kayit, Dosya: k.Dosya, Ilk: k.Ilk, Son: k.Son})
	}
	for _, a := range e.Akis {
		out.Akis = append(out.Akis, webAkisGirdisi{TS: a.TS, Tur: a.Tur, Kimlik: safe(a.Kimlik), Metin: safe(a.Metin)})
	}
	return out
}
