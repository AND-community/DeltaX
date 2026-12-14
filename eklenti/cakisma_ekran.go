package eklenti

// cakisma_ekran.go — görsel çakışma çözücü (bkz. cakisma.go): terminalde
// Değişiklikler'de çakışan dosyada `z`, masaüstünde dosya satırındaki Çöz
// düğmesi. Her çakışma bölgesi için yerel ve uzak hâl yan yana (terminalde
// alt alta) görünür; yereli, uzaktakini ya da ikisini birden seç, sonra
// çözümü kaydet. Seçilmeyen bölgeler işaretleriyle kalır.

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"

	tea "github.com/charmbracelet/bubbletea"
)

// cakismaTaslagi, çözücüde açık dosyadır.
type cakismaTaslagi struct {
	yol      string
	dosya    cakismaDosyasi
	secimler []cakismaSecimi // bölge sırasıyla
	idx      int             // seçili bölge
}

// cakismaSonucu, çözümün arka planda yazılmasının sonucudur.
type cakismaSonucu struct {
	projeID, yol string
	kalan        int
	err          error
}

// cakismaBaglami, bir bölgenin önünde ve arkasında gösterilen düz satır
// sayısıdır.
const cakismaBaglami = 3

// cakismayiAc, bekleyen işlemin çakışan dosyasını çözücüde açar.
func (m model) cakismayiAc(yol string) model {
	if m.aktifProje == nil || m.pending {
		return m
	}
	d, err := cakismaOku(m.dataDir, m.aktifProje.ID, yol)
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m
	}
	if d.Bolge == 0 {
		m.notice, m.isErr = dil.F("%s dosyasında çözülecek çakışma kalmadı.", safe(yol)), false
		return m
	}
	m.cakisma = cakismaTaslagi{yol: yol, dosya: d, secimler: make([]cakismaSecimi, d.Bolge)}
	m.notice = ""
	m.ekran = ekCakisma
	return m
}

// bolgesi, i. çakışma bölgesidir ve önündeki ve arkasındaki düz satırlar.
func (c cakismaTaslagi) bolgesi(i int) (p cakismaParcasi, once, sonra []string) {
	n := -1
	for j, x := range c.dosya.Parcalar {
		if !x.Cakisma {
			continue
		}
		if n++; n != i {
			continue
		}
		if j > 0 && !c.dosya.Parcalar[j-1].Cakisma {
			m := c.dosya.Parcalar[j-1].Metin
			once = m[max(len(m)-cakismaBaglami, 0):]
		}
		if j+1 < len(c.dosya.Parcalar) && !c.dosya.Parcalar[j+1].Cakisma {
			m := c.dosya.Parcalar[j+1].Metin
			sonra = m[:min(len(m), cakismaBaglami)]
		}
		return x, once, sonra
	}
	return p, nil, nil
}

// cozulen, seçimi yapılmış bölge sayısıdır.
func (c cakismaTaslagi) cozulen() int {
	n := 0
	for _, s := range c.secimler {
		if s != secimYok {
			n++
		}
	}
	return n
}

// cakismaSec, seçili bölgenin çözümünü koyar ve sıradaki çözülmemiş bölgeye
// geçer.
func (m model) cakismaSec(s cakismaSecimi) model {
	c := &m.cakisma
	if c.idx < 0 || c.idx >= len(c.secimler) {
		return m
	}
	c.secimler[c.idx] = s
	if s == secimYok {
		return m
	}
	for k := 1; k < len(c.secimler); k++ {
		if j := (c.idx + k) % len(c.secimler); c.secimler[j] == secimYok {
			c.idx = j
			break
		}
	}
	return m
}

// cakismayiKaydet, seçimleri dosyaya yazar (arka planda).
func (m model) cakismayiKaydet() (tea.Model, tea.Cmd) {
	if m.pending || m.aktifProje == nil {
		return m, nil
	}
	c := m.cakisma
	if c.cozulen() == 0 {
		m.notice, m.isErr = dil.T("Önce en az bir çakışma için bir taraf seç."), true
		return m, nil
	}
	m.pending = true
	dataDir, projeID := m.dataDir, m.aktifProje.ID
	secimler := append([]cakismaSecimi(nil), c.secimler...)
	return m, pendingCmd(m, func() tea.Msg {
		kalan, err := cakismaCozumuYaz(dataDir, projeID, c.yol, c.dosya.Bolge, secimler)
		return cakismaSonucu{projeID: projeID, yol: c.yol, kalan: kalan, err: err}
	})
}

func (m model) cakismaYazildi(msg cakismaSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	if msg.err != nil {
		m.notice, m.isErr = describeErr(msg.err), true
		return m, nil
	}
	if msg.kalan > 0 {
		m.notice, m.isErr = dil.N(msg.kalan, "%s: %d çakışma kaldı.", safe(msg.yol), msg.kalan), false
	} else {
		m.notice, m.isErr = dil.F("%s çözüldü — bütün çakışmalar bitince kaydet.", safe(msg.yol)), false
	}
	if m.ekran == ekCakisma {
		m.ekran = ekDurum
	}
	p := m.aktifProje
	return m, durumCmd(m.dataDir, p.ID, m.calismaDir(), p.Dallar[p.AktifDal])
}

// secimAdi, bir bölgenin seçiminin kısa adıdır.
func secimAdi(s cakismaSecimi) string {
	switch s {
	case secimYerel:
		return dil.T("yerel")
	case secimUzak:
		return dil.T("uzak")
	case secimIkisi:
		return dil.T("ikisi")
	}
	return dil.T("seçilmedi")
}

func (m model) keyCakisma(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	c := &m.cakisma
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekDurum
		return m, nil
	case "left", "h", "p", "shift+tab":
		if c.idx > 0 {
			c.idx--
		}
	case "right", "l", "n", "tab":
		if c.idx < len(c.secimler)-1 {
			c.idx++
		}
	case "y":
		return m.cakismaSec(secimYerel), nil
	case "u":
		return m.cakismaSec(secimUzak), nil
	case "i":
		return m.cakismaSec(secimIkisi), nil
	case "x", "backspace":
		return m.cakismaSec(secimYok), nil
	case "enter", "ctrl+s", "s":
		return m.cakismayiKaydet()
	}
	return m, nil
}

// cakismaSatirlari, bir tarafın satırlarını terminal için hazırlar: en çok
// sinir satır, her biri genişliğe kırpılır. Boş bir taraf "(boş)" olarak
// görünür; bağlam satırları için baglamSatirlari kullanılır.
func cakismaSatirlari(satirlar []string, w, sinir int, onek string) []string {
	var out []string
	for i, s := range satirlar {
		if i == sinir {
			out = append(out, ui.S.Muted.Render(onek+dil.N(len(satirlar)-sinir, "… %d satır daha")))
			break
		}
		s = strings.ReplaceAll(strings.TrimRight(s, "\r\n"), "\t", "    ")
		out = append(out, onek+ui.Truncate(safe(s), max(ui.Measure(w)-utf8.RuneCountInString(onek), 8)))
	}
	if len(satirlar) == 0 {
		out = append(out, ui.S.Muted.Render(onek+dil.T("(boş)")))
	}
	return out
}

// baglamSatirlari, bölgenin önündeki ya da arkasındaki düz satırlardır; yoksa
// hiçbir şey çizilmez.
func baglamSatirlari(satirlar []string, w int) []string {
	if len(satirlar) == 0 {
		return nil
	}
	return cakismaSatirlari(satirlar, w, cakismaBaglami, "   ")
}

func (m model) viewCakisma(w int) (string, []ui.Hint) {
	c := m.cakisma
	p, once, sonra := c.bolgesi(c.idx)
	var b strings.Builder
	b.WriteString(ui.Notice(ui.KindWarning, dil.F("%s — çakışma %d/%d · %d çözüldü", safe(c.yol), c.idx+1, len(c.secimler), c.cozulen())) + "\n\n")
	// Gövdenin yarısı iki tarafa bölünür.
	sinir := max((m.govdeYuksekligi()-8-2*cakismaBaglami)/2, 3)
	for _, s := range baglamSatirlari(once, w) {
		b.WriteString(ui.S.Muted.Render(s) + "\n")
	}
	secim := c.secimler[c.idx]
	baslik := func(ad, tus string, secili bool) string {
		segs := []ui.Seg{ui.M("[" + tus + "] "), {Text: safe(ad), Bold: true, Color: ui.P.Accent}}
		if secili {
			segs = append(segs, ui.Seg{Text: "  ✓ " + dil.T("seçildi"), Color: ui.P.Success, Fixed: true})
		}
		return ui.Row(w, secili, segs...)
	}
	b.WriteString(baslik(p.YerelAd, "y", secim == secimYerel || secim == secimIkisi) + "\n")
	for _, s := range cakismaSatirlari(p.Yerel, w, sinir, " │ ") {
		b.WriteString(ui.S.Success.Render(s) + "\n")
	}
	b.WriteString(baslik(p.UzakAd, "u", secim == secimUzak || secim == secimIkisi) + "\n")
	for _, s := range cakismaSatirlari(p.Uzak, w, sinir, " │ ") {
		b.WriteString(ui.S.Error.Render(s) + "\n")
	}
	for _, s := range baglamSatirlari(sonra, w) {
		b.WriteString(ui.S.Muted.Render(s) + "\n")
	}
	b.WriteString("\n" + dil.F("Seçim: %s", secimAdi(secim)) + "\n")
	return b.String(), []ui.Hint{ui.H("y", dil.T("yerel")), ui.H("u", dil.T("uzak")), ui.H("i", dil.T("ikisi")),
		ui.H("← →", dil.T("çakışma")), ui.H("enter", dil.T("kaydet")), ui.H("esc", dil.T("geri"))}
}

// cakismaGorunumu, masaüstünde Değişiklikler sekmesindeki çözücüdür.
func (m model) cakismaGorunumu() arayuz.Oge {
	c := m.cakisma
	p, _, _ := c.bolgesi(c.idx)
	taraf := func(ad string, satirlar []string, secili bool) arayuz.Oge {
		metin := strings.Join(satirlar, "")
		if metin == "" {
			metin = dil.T("(boş)")
		}
		baslik := arayuz.Metin(safe(ad), arayuz.Kalin)
		if secili {
			baslik = arayuz.Zengin(arayuz.Parca{Metin: safe(ad), Stil: "kalin"}, arayuz.Parca{Metin: "  ✓ " + dil.T("seçildi"), Stil: "iyi"})
		}
		return arayuz.Yigin(baslik, arayuz.Kod(safe(strings.TrimRight(metin, "\n"))))
	}
	secim := c.secimler[c.idx]
	bolgeler := make([]arayuz.ListeOgesi, len(c.secimler))
	for i, s := range c.secimler {
		renk := "uyari"
		if s != secimYok {
			renk = "iyi"
		}
		x, _, _ := c.bolgesi(i)
		ilk := ""
		if len(x.Yerel) > 0 {
			ilk = strings.TrimSpace(x.Yerel[0])
		} else if len(x.Uzak) > 0 {
			ilk = strings.TrimSpace(x.Uzak[0])
		}
		bolgeler[i] = arayuz.ListeOgesi{ID: strconv.Itoa(i), Baslik: dil.F("Çakışma %d", i+1), Alt: safe(ilk), Ikon: "uyari",
			Rozetler: []arayuz.Rozet{{Metin: secimAdi(s), Renk: renk}}}
	}
	return arayuz.Yigin(
		arayuz.Kart(
			arayuz.Baslik(3, dil.F("%s dosyasındaki çakışmalar", safe(c.yol))),
			arayuz.Metin(dil.F("Çakışma %d/%d · %d çözüldü. Her çakışma için bir taraf seç; seçmediklerin işaretleriyle kalır.", c.idx+1, len(c.secimler), c.cozulen()), arayuz.Soluk),
			arayuz.Bolunmus(taraf(p.YerelAd, p.Yerel, secim == secimYerel || secim == secimIkisi), taraf(p.UzakAd, p.Uzak, secim == secimUzak || secim == secimIkisi)),
			arayuz.SatirOge(
				arayuz.Dugme("cakismaYerel", dil.T("Yereli al"), arayuz.IleIkon("tamam")),
				arayuz.Dugme("cakismaUzak", dil.T("Uzaktakini al")),
				arayuz.Dugme("cakismaIkisi", dil.T("İkisini de al")),
				arayuz.Dugme("cakismaTemizle", dil.T("Seçimi kaldır"), arayuz.Hayalet, arayuz.DevreDisiIse(secim == secimYok)))),
		arayuz.Liste("cakismaBolgeleri", bolgeler, arayuz.IleSecili(strconv.Itoa(c.idx))),
		arayuz.SatirOge(
			arayuz.Dugme("cakismaKaydet", dil.T("Çözümü kaydet"), arayuz.Birincil, arayuz.IleIkon("tamam"), arayuz.DevreDisiIse(c.cozulen() == 0 || m.pending)),
			arayuz.Dugme("cakismaVazgec", dil.T("Vazgeç"), arayuz.Hayalet)))
}

// cakismaOlayi, masaüstündeki ve zengin sayfadaki çözücü olaylarıdır.
func (m model) cakismaOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch o.ID {
	case "cakismaCoz":
		if o.Deger == "" {
			return m, nil, true
		}
		return m.cakismayiAc(o.Deger), nil, true
	case "cakismaBolgeleri":
		if i, err := strconv.Atoi(o.Deger); err == nil && m.ekran == ekCakisma && i >= 0 && i < len(m.cakisma.secimler) {
			m.cakisma.idx = i
		}
		return m, nil, true
	case "cakismaYerel", "cakismaUzak", "cakismaIkisi", "cakismaTemizle":
		if m.ekran != ekCakisma {
			return m, nil, true
		}
		s := map[string]cakismaSecimi{"cakismaYerel": secimYerel, "cakismaUzak": secimUzak, "cakismaIkisi": secimIkisi}[o.ID]
		return m.cakismaSec(s), nil, true
	case "cakismaKaydet":
		if m.ekran != ekCakisma {
			return m, nil, true
		}
		y, c := m.cakismayiKaydet()
		return y, c, true
	case "cakismaVazgec":
		if m.ekran == ekCakisma {
			m.ekran = ekDurum
		}
		return m, nil, true
	case "cakismaFormu":
		// Zengin sayfa çözümü bir kerede gönderir: yol, bolge (sayfanın
		// gördüğü bölge sayısı) ve virgülle ayrılmış seçimler.
		y, c := m.sayfadanCakismaCoz(o.Degerler)
		return y, c, true
	}
	return m, nil, false
}

// sayfadanCakismaCoz, zengin sayfanın gönderdiği çözümü yazar (arka planda).
// bolge, sayfanın gördüğü bölge sayısıdır: dosya bu arada değiştiyse
// (bkz. cakismaCozumuYaz) hiçbir şey yazılmaz.
func (m model) sayfadanCakismaCoz(d map[string]string) (tea.Model, tea.Cmd) {
	if m.pending || m.aktifProje == nil {
		return m, nil
	}
	yol := d["yol"]
	bolge, err := strconv.Atoi(d["bolge"])
	if err != nil || bolge <= 0 {
		return m, nil
	}
	var secimler []cakismaSecimi
	for _, s := range strings.Split(d["secimler"], ",") {
		sec, ok := cakismaSecimiAyristir(s)
		if !ok {
			m.notice, m.isErr = dil.T("geçersiz çakışma seçimi"), true
			return m, nil
		}
		secimler = append(secimler, sec)
	}
	m.pending = true
	dataDir, projeID := m.dataDir, m.aktifProje.ID
	return m, pendingCmd(m, func() tea.Msg {
		kalan, err := cakismaCozumuYaz(dataDir, projeID, yol, bolge, secimler)
		return cakismaSonucu{projeID: projeID, yol: yol, kalan: kalan, err: err}
	})
}

// webCakismaParcasi, sayfanın çözücüsündeki bir parçadır: düz metin ya da
// yerel ve uzak hâlleriyle bir çakışma bölgesi.
type webCakismaParcasi struct {
	Cakisma bool     `json:"cakisma,omitempty"`
	Metin   []string `json:"metin,omitempty"`
	Yerel   []string `json:"yerel,omitempty"`
	Uzak    []string `json:"uzak,omitempty"`
	YerelAd string   `json:"yerelAd,omitempty"`
	UzakAd  string   `json:"uzakAd,omitempty"`
}

// webCakismaCevabi, zengin sayfanın çözücüsünün verisidir.
type webCakismaCevabi struct {
	Yol      string              `json:"yol"`
	Bolge    int                 `json:"bolge"`
	Parcalar []webCakismaParcasi `json:"parcalar"`
}

// webCakisma, bekleyen işlemin çakışan dosyasını sayfa için ayrıştırır.
// Satırlar sonlarından arındırılır; sayfa onları yalnızca gösterir, çözümü
// sunucu dosyanın kendisinden yazar.
func webCakisma(b webBaglam, yol string) (webCakismaCevabi, error) {
	d, err := cakismaOku(b.dataDir, b.p.ID, yol)
	if err != nil {
		return webCakismaCevabi{}, err
	}
	temiz := func(satirlar []string) []string {
		out := make([]string, len(satirlar))
		for i, s := range satirlar {
			out[i] = safe(strings.TrimRight(s, "\r\n"))
		}
		return out
	}
	c := webCakismaCevabi{Yol: yol, Bolge: d.Bolge, Parcalar: []webCakismaParcasi{}}
	for _, p := range d.Parcalar {
		c.Parcalar = append(c.Parcalar, webCakismaParcasi{Cakisma: p.Cakisma, Metin: temiz(p.Metin), Yerel: temiz(p.Yerel), Uzak: temiz(p.Uzak),
			YerelAd: safe(p.YerelAd), UzakAd: safe(p.UzakAd)})
	}
	return c, nil
}
