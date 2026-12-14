package eklenti

// gezgin_ekran.go — kod gezgininin (bkz. gezgin.go) ekranları. Terminalde:
// klasör listesi (ekGezgin), dosya içeriği (ekGezginDosya) ve dal/etiket/
// kayıt seçimi (ekGezginRef). Masaüstünde: Kod sekmesi (sol: klasör, sağ:
// dosya ya da README).

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// gezginDurumu, kod gezgininin durumudur.
type gezginDurumu struct {
	ref      string // seçilen gösterim ("" = etkin dal)
	kayit    string // çözülmüş kayıt
	commit   Commit
	agac     map[string]AgacGirdi
	klasor   string
	girdiler []gezginGirdisi
	son      map[string]LogGirdisi // ada göre son değiştiren kayıt (arka planda gelir)
	idx      int
	hata     string // ağaç okunamadıysa nedeni

	dosya     string // açık dosyanın yolu
	icerik    string
	dosyaHata string // içerik gösterilemiyorsa nedeni
	// blame: dosya yerine satır geçmişi gösteriliyor (bkz. gecmis_ekran.go).
	blame          bool
	blameSatirlari []satirSahibi

	readme, readmeAd string

	refIn textinput.Model
}

func yeniGezginDurumu() gezginDurumu {
	in := textinput.New()
	in.Placeholder = dil.T("Dal, etiket ya da kayıt (ör. ana, v1.0, a1b2c3d, ana~2)…")
	in.CharLimit = 120
	ui.StyleInput(&in)
	return gezginDurumu{refIn: in}
}

func gezginEkraniMi(e ekran) bool { return e == ekGezgin || e == ekGezginDosya || e == ekGezginRef }

// gezginSonSonucu, girdileri son değiştiren kayıtların arka planda bulunmasının sonucudur.
type gezginSonSonucu struct {
	kayit, klasor string
	son           map[string]LogGirdisi
}

// gezginiAc, kod gezginini ref'te (boş: etkin dal) kökten açar.
func (m model) gezginiAc(ref string) (model, tea.Cmd) {
	m.gezgin.ref, m.gezgin.klasor, m.gezgin.dosya, m.gezgin.idx = ref, "", "", 0
	m, cmd := m.gezginYukle()
	m.ekran = ekGezgin
	return m, cmd
}

// gezginYukle, seçili kaydın ağacını ve açık klasörün içeriğini okur;
// girdilerin son kayıtlarını arka planda bulur.
func (m model) gezginYukle() (model, tea.Cmd) {
	gz := &m.gezgin
	gz.hata, gz.son, gz.readme, gz.readmeAd = "", nil, "", ""
	gz.girdiler = nil
	if m.aktifProje == nil {
		return m, nil
	}
	p := *m.aktifProje
	kayit, c, agac, err := gezginAgaci(m.dataDir, p, gz.ref)
	if err != nil {
		gz.hata, gz.kayit, gz.agac = describeErr(err), "", nil
		return m, nil
	}
	gz.kayit, gz.commit, gz.agac = kayit, c, agac
	girdiler, ok := klasorIcerigi(agac, gz.klasor)
	if !ok {
		gz.klasor = ""
		girdiler, _ = klasorIcerigi(agac, "")
	}
	gz.girdiler = girdiler
	gz.idx = min(gz.idx, max(len(m.gezginListesi())-1, 0))
	if r, ok := readmeBul(girdiler); ok {
		if metin, err := gezginDosyaOku(m.dataDir, p.ID, r.Girdi); err == nil {
			gz.readme, gz.readmeAd = metin, r.Ad
		}
	}
	dataDir, projeID, klasor := m.dataDir, p.ID, gz.klasor
	return m, func() tea.Msg {
		return gezginSonSonucu{kayit: kayit, klasor: klasor, son: sonDegistirenler(dataDir, projeID, kayit, klasor, girdiler)}
	}
}

func (m model) gezginSonGeldi(msg gezginSonSonucu) (tea.Model, tea.Cmd) {
	if msg.kayit == m.gezgin.kayit && msg.klasor == m.gezgin.klasor {
		m.gezgin.son = msg.son
	}
	return m, nil
}

// gezginListesi, açık klasörün satırlarıdır: kökte değilse başta üst klasör
// ("..", Boyut -1).
func (m model) gezginListesi() []gezginGirdisi {
	if m.gezgin.klasor == "" {
		return m.gezgin.girdiler
	}
	return append([]gezginGirdisi{{Ad: "..", Yol: ustKlasor(m.gezgin.klasor), Klasor: true, Boyut: -1}}, m.gezgin.girdiler...)
}

// gezginGirdisiniAc, bir klasöre girer ya da bir dosyayı açar.
func (m model) gezginGirdisiniAc(g gezginGirdisi) (model, tea.Cmd) {
	m.arama.sonuctan = false
	if g.Klasor {
		m.gezgin.klasor, m.gezgin.dosya, m.gezgin.idx = g.Yol, "", 0
		m, cmd := m.gezginYukle()
		m.ekran = ekGezgin
		return m, cmd
	}
	m.gezgin.dosya, m.gezgin.icerik, m.gezgin.dosyaHata = g.Yol, "", ""
	m.gezgin.blame, m.gezgin.blameSatirlari = false, nil
	metin, err := gezginDosyaOku(m.dataDir, m.aktifProje.ID, g.Girdi)
	switch {
	case errors.Is(err, errIkiliGosterilmez):
		m.gezgin.dosyaHata = dil.F("İkili dosya (%s): içeriği gösterilmez.", boyutYaz(g.Boyut))
	case err != nil:
		m.gezgin.dosyaHata = describeErr(err)
	default:
		m.gezgin.icerik = metin
	}
	if m.gezgin.dosyaHata != "" {
		m.diffVP.SetContent(ui.S.Muted.Render(m.gezgin.dosyaHata) + "\n")
	} else {
		m.diffVP.SetContent(numaraliMetin(metin))
	}
	m.diffVP.GotoTop()
	m.notice = ""
	m.ekran = ekGezginDosya
	return m, nil
}

// numaraliMetin, metni satır numaralarıyla yazar (terminal görünümü).
func numaraliMetin(metin string) string {
	satirlar := strings.Split(strings.TrimRight(metin, "\n"), "\n")
	w := len(strconv.Itoa(len(satirlar)))
	var sb strings.Builder
	for i, s := range satirlar {
		sb.WriteString(ui.S.Muted.Render(fmt.Sprintf("%*d ", w, i+1)))
		sb.WriteString(safe(strings.ReplaceAll(s, "\t", "    ")))
		sb.WriteByte('\n')
	}
	return sb.String()
}

// kayitAciklamasi, gezginde gösterilen kaydın tek satırlık özetidir.
func (m model) gezginKonumu() string {
	gz := m.gezgin
	ad := gz.ref
	if ad == "" && m.aktifProje != nil {
		ad = m.aktifProje.AktifDal
	}
	if _, dal := m.aktifProje.Dallar[ad]; dal {
		ad = "⎇ " + ad
	}
	return safe(ad)
}

// ─── Tuşlar ─────────────────────────────────────────────────────────────────

func (m model) keyGezgin(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	liste := m.gezginListesi()
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekProjePaneli
	case "up", "k":
		if m.gezgin.idx > 0 {
			m.gezgin.idx--
		}
	case "down", "j":
		if m.gezgin.idx < len(liste)-1 {
			m.gezgin.idx++
		}
	case "enter", "right", "l":
		if m.gezgin.idx < len(liste) {
			return m.gezginGirdisiniAc(liste[m.gezgin.idx])
		}
	case "backspace", "left", "h":
		if m.gezgin.klasor != "" {
			onceki := m.gezgin.klasor
			m.gezgin.klasor, m.gezgin.idx = ustKlasor(onceki), 0
			m, cmd := m.gezginYukle()
			// Çıkılan klasör seçili kalsın.
			for i, g := range m.gezginListesi() {
				if g.Klasor && g.Yol == onceki {
					m.gezgin.idx = i
				}
			}
			return m, cmd
		}
	case "/":
		m.arama.in.SetValue("")
		m.arama.in.Focus()
		m.notice = ""
		m.ekran = ekGezginAra
	case "t":
		m.gezgin.refIn.SetValue(m.gezgin.ref)
		m.gezgin.refIn.CursorEnd()
		m.gezgin.refIn.Focus()
		m.notice = ""
		m.ekran = ekGezginRef
	case "r":
		return m.gezginYukle()
	}
	return m, nil
}

func (m model) keyGezginDosya(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "b":
		return m.blameDegistir(), nil
	case "esc", "q", "backspace":
		m.ekran = ekGezgin
		if m.arama.sonuctan {
			m.ekran = ekGezginSonuc
		}
		m.arama.sonuctan = false
		return m, nil
	}
	var cmd tea.Cmd
	m.diffVP, cmd = m.diffVP.Update(msg)
	return m, cmd
}

func (m model) keyGezginRef(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.ekran = ekGezgin
		return m, nil
	case "enter":
		return m.gezginRefSec(m.gezgin.refIn.Value())
	}
	var cmd tea.Cmd
	m.gezgin.refIn, cmd = m.gezgin.refIn.Update(msg)
	return m, cmd
}

// gezginRefSec, gezgini başka bir dala, etikete ya da kayda geçirir.
func (m model) gezginRefSec(ref string) (tea.Model, tea.Cmd) {
	ref = strings.TrimSpace(ref)
	if m.aktifProje == nil {
		return m, nil
	}
	if _, err := kayitCoz(m.dataDir, *m.aktifProje, ref); err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	m.notice = ""
	return m.gezginiAc(ref)
}

// ─── Terminal görünümü ──────────────────────────────────────────────────────

func (m model) viewGezgin(w int) (string, []ui.Hint) {
	gz := m.gezgin
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("seç")), ui.H("enter", dil.T("aç")), ui.H("⌫", dil.T("üst klasör")), ui.H("t", dil.T("dal, etiket ya da kayıt")), ui.H("/", dil.T("ara")), ui.H("esc", dil.T("geri"))}
	if gz.hata != "" {
		return ui.S.Muted.Render(gz.hata) + "\n", ipuclari
	}
	var b strings.Builder
	b.WriteString(ui.S.Accent.Render(m.gezginKonumu()) + ui.S.Muted.Render(" · "+kisa7(gz.kayit)+" "+ilkSatirSafe(gz.commit.Mesaj)) + "\n")
	b.WriteString(ui.S.Bold.Render("/"+safe(gz.klasor)) + "\n\n")
	liste := m.gezginListesi()
	var adlar []string
	for _, g := range liste {
		adlar = append(adlar, safe(g.Ad)+"/")
	}
	adW := enGenis(adlar, 32)
	satirlar := make([]string, len(liste))
	for i, g := range liste {
		var segs []ui.Seg
		switch {
		case g.Boyut < 0:
			segs = []ui.Seg{{Text: sutun("..", adW), Color: ui.P.Accent, Bold: true}}
		case g.Klasor:
			segs = []ui.Seg{{Text: sutun(safe(g.Ad)+"/", adW), Color: ui.P.Accent, Bold: true}, ui.M(sutun(dil.F("%d dosya", g.Boyut), 12))}
		default:
			segs = []ui.Seg{ui.T(sutun(safe(g.Ad), adW)), ui.M(sutun(boyutYaz(g.Boyut), 12))}
		}
		if s, ok := gz.son[g.Ad]; ok && g.Boyut >= 0 {
			segs = append(segs, ui.M("  "+ilkSatirSafe(s.Commit.Mesaj)+" · "+goreliZaman(s.Commit.TS, simdi())))
		}
		satirlar[i] = ui.Row(w, i == gz.idx, segs...)
	}
	h := m.govdeYuksekligi() - 3
	b.WriteString(pencereli(satirlar, gz.idx, h) + "\n")
	if kalan := h - len(satirlar) - 2; gz.readme != "" && kalan > 2 {
		b.WriteString("\n" + ui.Section(safe(gz.readmeAd)) + "\n")
		readme := strings.Split(ui.Wrap(safe(gz.readme), ui.Measure(w)), "\n")
		b.WriteString(strings.Join(readme[:min(len(readme), kalan-1)], "\n") + "\n")
	}
	return b.String(), ipuclari
}

func (m model) viewGezginDosya() (string, []ui.Hint) {
	baslik := ui.S.Bold.Render(safe(m.gezgin.dosya)) + ui.S.Muted.Render(" · "+m.gezginKonumu()+" · "+kisa7(m.gezgin.kayit))
	ipucu := ui.H("b", dil.T("satır geçmişi"))
	if m.gezgin.blame {
		baslik += ui.S.Warning.Render("  · " + dil.T("satır geçmişi"))
		ipucu = ui.H("b", dil.T("içerik"))
	}
	return baslik + "\n\n" + m.diffVP.View() + "\n", []ui.Hint{ui.H("↑↓", dil.T("kaydır")), ipucu, ui.H("esc", dil.T("klasöre dön"))}
}

func (m model) viewGezginRef() (string, []ui.Hint) {
	return m.viewGirdi(dil.T("Gezilecek dalı, etiketi ya da kaydı yaz: dal adı, etiket adı, üye/dal, kaydın başı (en az 4 karakter); sonuna ~N (N kayıt önce) eklenebilir. Boş: etkin dal."),
		m.gezgin.refIn.View(), ui.H("enter", dil.T("göster")), ui.H("esc", dil.T("vazgeç")))
}

// ─── Masaüstü ───────────────────────────────────────────────────────────────

// metinKirp, metni masaüstünün düz metin sınırının altında keser.
func metinKirp(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "\n…"
}

// kodSekmesi, masaüstündeki Kod sekmesidir.
func (m model) kodSekmesi(arka ekran) arayuz.Oge {
	gz := m.gezgin
	p := m.aktifProje
	var secenekler []arayuz.Secenek
	secili := gz.ref
	if secili == "" {
		secili = p.AktifDal
	}
	bilinen := false
	for _, d := range dalAnahtarlari(p.Dallar) {
		secenekler = append(secenekler, arayuz.Secenek{Deger: d, Etiket: "⎇ " + safe(d)})
		bilinen = bilinen || d == secili
	}
	for _, ad := range etiketAdlari(p.Etiketler) {
		secenekler = append(secenekler, arayuz.Secenek{Deger: ad, Etiket: "◆ " + safe(ad)})
		bilinen = bilinen || ad == secili
	}
	if !bilinen && gz.kayit != "" {
		secenekler = append(secenekler, arayuz.Secenek{Deger: secili, Etiket: kisa7(gz.kayit)})
	}
	araclar := []arayuz.Oge{arayuz.Secim("gezginRef", "", secili, secenekler, arayuz.Aninda),
		arayuz.Dugme("gezginRefAc", dil.T("Kayıt seç…"), arayuz.Hayalet)}
	if gz.hata != "" {
		return bolum(dil.T("Kod"), araclar, arayuz.Bos("ara", dil.T("Gösterilecek kayıt yok"), gz.hata))
	}
	var ogeler []arayuz.ListeOgesi
	for _, g := range m.gezginListesi() {
		o := arayuz.ListeOgesi{ID: g.Yol, Baslik: safe(g.Ad), Ikon: "belge"}
		switch {
		case g.Boyut < 0:
			o.ID, o.Ikon = "..", "geri"
		case g.Klasor:
			o.Baslik += "/"
			o.Ikon = "ag"
			o.Sag = dil.F("%d dosya", g.Boyut)
		default:
			o.Sag = boyutYaz(g.Boyut)
		}
		if s, ok := gz.son[g.Ad]; ok && g.Boyut >= 0 {
			o.Alt = ilkSatirSafe(s.Commit.Mesaj) + " · " + s.Commit.TS.Local().Format(zamanBicimi)
		}
		ogeler = append(ogeler, o)
	}
	secilenDosya := ""
	if arka == ekGezginDosya {
		secilenDosya = gz.dosya
	}
	sol := bolum(dil.T("Kod"), araclar, m.aramaFormu(),
		arayuz.Zengin(arayuz.Parca{Metin: "/" + safe(gz.klasor), Stil: "kod"},
			arayuz.Parca{Metin: kisa7(gz.kayit) + " " + ilkSatirSafe(gz.commit.Mesaj), Stil: "soluk"}),
		arayuz.Liste("gezgin", ogeler, arayuz.IleSecili(secilenDosya), arayuz.Aranabilir, arayuz.IleBos(dil.T("Bu klasör boş."))))
	var sag arayuz.Oge
	switch {
	case arka == ekGezginSonuc || arka == ekGezginAra:
		sag = m.aramaSonucBolmesi()
	case secilenDosya != "":
		kart := arayuz.Kart(arayuz.Baslik(3, safe(gz.dosya)))
		if g, ok := gz.agac[gz.dosya]; ok {
			kart.Cocuklar = append(kart.Cocuklar, arayuz.Metin(boyutYaz(g.Boyut)+" · "+m.gezginKonumu()+" · "+kisa7(gz.kayit), arayuz.Soluk))
		}
		switch {
		case gz.dosyaHata != "":
			kart.Cocuklar = append(kart.Cocuklar, arayuz.Metin(gz.dosyaHata, arayuz.IleStil("uyari")))
		case gz.blame:
			kart.Cocuklar = append(kart.Cocuklar, arayuz.SatirOge(arayuz.Dugme("gezginBlame", dil.T("İçeriği göster"), arayuz.Hayalet, arayuz.IleIkon("belge"))))
			kart.Cocuklar = append(kart.Cocuklar, m.blameTablosu()...)
		default:
			kart.Cocuklar = append(kart.Cocuklar, arayuz.SatirOge(arayuz.Dugme("gezginBlame", dil.T("Satır geçmişi"), arayuz.Hayalet, arayuz.IleIkon("kod"))))
			kart.Cocuklar = append(kart.Cocuklar, arayuz.Kod(gz.icerik, arayuz.SatirNumarali))
		}
		sag = kart
	case gz.readme != "" && mdDosyasiMi(gz.readmeAd):
		sag = arayuz.Kart(append([]arayuz.Oge{arayuz.Baslik(3, safe(gz.readmeAd))}, mdOgeleri(gz.readme, mdSecenek{enCok: 600, kimlik: "readme"})...)...)
	case gz.readme != "":
		sag = arayuz.Kart(arayuz.Baslik(3, safe(gz.readmeAd)), arayuz.Metin(metinKirp(safe(gz.readme), 60<<10)))
	default:
		sag = arayuz.Bos("ara", dil.T("Bir dosya seç"), dil.T("Seçtiğin dosyanın bu kayıttaki içeriği burada görünür; klasörün README'si varsa burada gösterilir."))
	}
	return arayuz.Bolunmus(sol, arayuz.Yigin(sag))
}

// gezginOlayi, masaüstündeki gezgin olaylarıdır; işlenmediyse false döner.
func (m model) gezginOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch o.ID {
	case "gezgin":
		for i, g := range m.gezginListesi() {
			if (g.Boyut < 0 && o.Deger == "..") || (g.Boyut >= 0 && g.Yol == o.Deger) {
				m.gezgin.idx = i
				m.ekran = ekGezgin
				y, c := m.tus("enter")
				return y, c, true
			}
		}
		return m, nil, true
	case "gezginRef":
		y, c := m.gezginRefSec(o.Deger)
		return y, c, true
	case "gezginRefAc":
		m.ekran = ekGezgin
		y, c := m.tus("t")
		return y, c, true
	case "gezginRefFormu":
		m.ekran = ekGezginRef
		m.gezgin.refIn.SetValue(o.Degerler["ref"])
		y, c := m.gezginRefSec(o.Degerler["ref"])
		return y, c, true
	case "kayittaGozat":
		if m.kayit.hash == "" {
			return m, nil, true
		}
		y, c := m.gezginiAc(m.kayit.hash)
		return y, c, true
	}
	return m, nil, false
}
