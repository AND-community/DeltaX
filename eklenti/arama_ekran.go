package eklenti

// arama_ekran.go — kod gezgininde arama (bkz. arama.go). Terminalde Kod
// gezgininde / ile sorgu (ekGezginAra) ve sonuç listesi (ekGezginSonuc);
// masaüstünde Kod sekmesindeki arama kutusu ve sonuçlar. Bir sonuç, dosyayı
// eşleşen satırda açar.

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// aramaDurumu, gezgin aramasının durumudur.
type aramaDurumu struct {
	in       textinput.Model
	sorgu    string
	sonuc    *aramaSonuclari
	hata     string
	idx      int
	sonuctan bool // açık dosya bir arama sonucundan açıldı (esc sonuçlara döner)
}

func yeniAramaDurumu() aramaDurumu {
	in := textinput.New()
	in.Placeholder = dil.T("Aranacak metin…")
	in.CharLimit = 200
	ui.StyleInput(&in)
	return aramaDurumu{in: in}
}

type aramaSonucuMsg struct {
	sorgu string
	sonuc aramaSonuclari
	err   error
}

// aramaBaslat, gezginin kaydında sorguyu arka planda arar.
func (m model) aramaBaslat(sorgu string) (tea.Model, tea.Cmd) {
	sorgu = strings.TrimSpace(sorgu)
	if sorgu == "" {
		m.notice, m.isErr = dil.T("Aranacak metin boş olamaz."), true
		return m, nil
	}
	if m.aktifProje == nil || m.pending {
		return m, nil
	}
	m.arama.sorgu, m.arama.sonuc, m.arama.hata, m.arama.idx = sorgu, nil, "", 0
	m.pending = true
	m.notice = ""
	m.ekran = ekGezginSonuc
	dataDir, p, ref := m.dataDir, *m.aktifProje, m.gezgin.kayit
	if ref == "" {
		ref = m.gezgin.ref
	}
	return m, pendingCmd(m, func() tea.Msg {
		r, err := kodAra(dataDir, p, ref, sorgu, aramaSecenekleri{})
		return aramaSonucuMsg{sorgu: sorgu, sonuc: r, err: err}
	})
}

func (m model) aramaGeldi(msg aramaSonucuMsg) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.sorgu != m.arama.sorgu {
		return m, nil
	}
	if msg.err != nil {
		m.arama.hata = describeErr(msg.err)
		return m, nil
	}
	r := msg.sonuc
	m.arama.sonuc = &r
	return m, nil
}

// aramaSonucunuAc, bir sonucun dosyasını (eşleşen satırda) açar.
func (m model) aramaSonucunuAc(s AramaSonucu) (tea.Model, tea.Cmd) {
	g, ok := m.gezgin.agac[s.Yol]
	if !ok {
		return m, nil
	}
	m.gezgin.klasor = ustKlasorYolu(s.Yol)
	mm, cmd := m.gezginYukle()
	mm, _ = mm.gezginGirdisiniAc(gezginGirdisi{Ad: s.Yol[strings.LastIndex(s.Yol, "/")+1:], Yol: s.Yol, Boyut: g.Boyut, Girdi: g})
	if s.Satir > 0 {
		mm.diffVP.SetYOffset(max(s.Satir-4, 0))
	}
	mm.arama.sonuctan = true
	return mm, cmd
}

// ustKlasorYolu, bir dosya yolunun klasörüdür.
func ustKlasorYolu(yol string) string {
	if i := strings.LastIndex(yol, "/"); i >= 0 {
		return yol[:i]
	}
	return ""
}

// ─── Tuşlar ─────────────────────────────────────────────────────────────────

func (m model) keyGezginAra(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.ekran = ekGezgin
		return m, nil
	case "enter":
		return m.aramaBaslat(m.arama.in.Value())
	}
	var cmd tea.Cmd
	m.arama.in, cmd = m.arama.in.Update(msg)
	return m, cmd
}

func (m model) keyGezginSonuc(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var sonuclar []AramaSonucu
	if m.arama.sonuc != nil {
		sonuclar = m.arama.sonuc.Sonuclar
	}
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekGezgin
	case "up", "k":
		if m.arama.idx > 0 {
			m.arama.idx--
		}
	case "down", "j":
		if m.arama.idx < len(sonuclar)-1 {
			m.arama.idx++
		}
	case "enter":
		if m.arama.idx < len(sonuclar) {
			return m.aramaSonucunuAc(sonuclar[m.arama.idx])
		}
	case "/":
		m.arama.in.SetValue(m.arama.sorgu)
		m.arama.in.CursorEnd()
		m.arama.in.Focus()
		m.ekran = ekGezginAra
	}
	return m, nil
}

// ─── Terminal görünümü ──────────────────────────────────────────────────────

func (m model) viewGezginAra() (string, []ui.Hint) {
	return m.viewGirdi(dil.F("%s kaydının dosyalarında ara (büyük/küçük harf fark etmez; dosya adları da aranır).", kisa7(m.gezgin.kayit)),
		m.arama.in.View(), ui.H("enter", dil.T("ara")), ui.H("esc", dil.T("vazgeç")))
}

func (m model) viewGezginSonuc(w int) (string, []ui.Hint) {
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("seç")), ui.H("enter", dil.T("dosyayı aç")), ui.H("/", dil.T("yeni arama")), ui.H("esc", dil.T("geri"))}
	if m.arama.hata != "" {
		return ui.S.Error.Render(m.arama.hata) + "\n", ipuclari
	}
	r := m.arama.sonuc
	if r == nil {
		return ui.S.Muted.Render(dil.T("Aranıyor…")) + "\n", ipuclari
	}
	ozet := dil.F("Eşleşme: %d · Dosya: %d", len(r.Sonuclar), r.Dosya)
	if r.Sinirli {
		ozet += " " + dil.F("(ilk %d gösteriliyor)", aramaSiniri)
	}
	var b strings.Builder
	b.WriteString(ui.S.Bold.Render(safe("“"+m.arama.sorgu+"”")) + ui.S.Muted.Render(" · "+ozet+" · "+kisa7(r.Kayit)) + "\n\n")
	if len(r.Sonuclar) == 0 {
		b.WriteString(ui.S.Muted.Render(dil.T("Eşleşme yok.")) + "\n")
		return b.String(), ipuclari
	}
	satirlar := make([]string, len(r.Sonuclar))
	for i, s := range r.Sonuclar {
		yer := safe(s.Yol)
		if s.Satir > 0 {
			yer += fmt.Sprintf(":%d", s.Satir)
		}
		satirlar[i] = ui.Row(w, i == m.arama.idx, ui.Seg{Text: yer, Color: ui.P.Accent, Fixed: true},
			ui.T("  "+safe(strings.TrimSpace(strings.ReplaceAll(s.Metin, "\t", " ")))))
	}
	b.WriteString(pencereli(satirlar, m.arama.idx, m.govdeYuksekligi()-2) + "\n")
	return b.String(), ipuclari
}

// ─── Masaüstü ───────────────────────────────────────────────────────────────

// aramaFormu, Kod sekmesindeki arama kutusudur.
func (m model) aramaFormu() arayuz.Oge {
	return arayuz.Form("aramaFormu", arayuz.SatirOge(
		arayuz.Girdi("sorgu", "", m.arama.sorgu, arayuz.IleEnUzun(200), arayuz.IleYerTutucu(dil.T("Kodda ara…"))),
		arayuz.Dugme("ara", dil.T("Ara"), arayuz.Gonderir, arayuz.IleIkon("ara"), arayuz.DevreDisiIse(m.pending))))
}

// aramaSonucBolmesi, Kod sekmesinin sağında arama sonuçlarıdır.
func (m model) aramaSonucBolmesi() arayuz.Oge {
	baslik := dil.F("“%s” araması", safe(m.arama.sorgu))
	kapat := []arayuz.Oge{arayuz.Dugme("aramaKapat", dil.T("Kapat"), arayuz.Hayalet, arayuz.IleIkon("kapat"))}
	switch {
	case m.arama.hata != "":
		return bolum(baslik, kapat, arayuz.Metin(m.arama.hata, arayuz.IleStil("hata")))
	case m.arama.sonuc == nil:
		return bolum(baslik, kapat, arayuz.Metin(dil.T("Aranıyor…"), arayuz.Soluk))
	}
	r := m.arama.sonuc
	ozet := dil.F("Eşleşme: %d · Dosya: %d", len(r.Sonuclar), r.Dosya)
	if r.Sinirli {
		ozet += " " + dil.F("(ilk %d gösteriliyor)", aramaSiniri)
	}
	var ogeler []arayuz.ListeOgesi
	for i, s := range r.Sonuclar {
		o := arayuz.ListeOgesi{ID: fmt.Sprint(i), Baslik: safe(s.Yol), Ikon: "belge"}
		if s.Satir > 0 {
			o.Sag = fmt.Sprint(s.Satir)
			o.Alt = safe(strings.TrimSpace(strings.ReplaceAll(s.Metin, "\t", " ")))
		} else {
			o.Alt = dil.T("dosya adı eşleşti")
		}
		ogeler = append(ogeler, o)
	}
	return bolum(baslik, kapat, arayuz.Metin(ozet, arayuz.Soluk),
		arayuz.Liste("aramaSonuclari", ogeler, arayuz.IleBos(dil.T("Eşleşme yok."))))
}

// aramaOlayi, masaüstündeki arama olaylarıdır; işlenmediyse false döner.
func (m model) aramaOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch o.ID {
	case "aramaFormu":
		m.arama.in.SetValue(o.Degerler["sorgu"])
		y, c := m.aramaBaslat(o.Degerler["sorgu"])
		return y, c, true
	case "aramaKapat":
		m.arama.sorgu, m.arama.sonuc, m.arama.hata = "", nil, ""
		m.ekran = ekGezgin
		return m, nil, true
	case "aramaSonuclari":
		var i int
		if _, err := fmt.Sscan(o.Deger, &i); err != nil || m.arama.sonuc == nil || i < 0 || i >= len(m.arama.sonuc.Sonuclar) {
			return m, nil, true
		}
		m.arama.idx = i
		y, c := m.aramaSonucunuAc(m.arama.sonuc.Sonuclar[i])
		return y, c, true
	}
	return m, nil, false
}
