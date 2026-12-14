package eklenti

// sorun_ekran.go — sorunların (issue, bkz. olay.go) ekranları. Terminalde:
// liste (ekSorunlar), ayrıntı (ekSorun), yeni sorun (ekSorunOlustur) ve yorum
// (ekSorunYorum). Masaüstünde: Sorunlar sekmesi (liste + ayrıntı ve yorum
// formu) ve yeni sorun diyaloğu. Yazılan olay hemen çevrimiçi üyelere de
// gönderilir; çevrimdışı olanlar bir sonraki gönderimde alır.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// sorunDurumu, sorun ekranlarının durumudur.
type sorunDurumu struct {
	konular []Konu
	idx     int
	acik    string // ayrıntısı açık konunun kimliği
	kaydir  int    // ayrıntı ekranında kaydırma
	odak    int    // yeni sorun ekranında odaklı alan (0 başlık, 1 açıklama)

	baslikIn, metinIn, yorumIn textinput.Model
	kaynakIn, hedefIn          textinput.Model // yeni istek formunun dalları
	satirDosyaIn, satirNoIn    textinput.Model // satır yorumu formunun dosyası ve satırı
	etiketlerIn                textinput.Model // etiket formu (virgülle ayrılmış)
	sorunSuzgec, istekSuzgec   konuSuzgeci     // listelerin süzgeçleri
	satirTaslak                string          // masaüstündeki satır yorumu metni

	// Birleştirme istekleri (bkz. istek_ekran.go):
	istekIdx  int
	ozet      istekOzeti   // açık isteğin kayıtları ve dosyaları
	dosya     string       // masaüstünde farkı açık dosya
	yontem    istekYontemi // son seçilen birleştirme yöntemi
	yontemIdx int          // yöntem seçim ekranında imleç

	// Masaüstündeki çok satırlı alanların ham değerleri (textinput satır
	// sonlarını boşluğa çevirir).
	metinTaslak, yorumTaslak string
}

func yeniSorunDurumu() sorunDurumu {
	b := textinput.New()
	b.Placeholder = dil.T("Sorunun başlığı…")
	b.CharLimit = maxBaslik
	t := textinput.New()
	t.Placeholder = dil.T("Açıklama (isteğe bağlı)…")
	t.CharLimit = 2000
	y := textinput.New()
	y.Placeholder = dil.T("Yorumun…")
	y.CharLimit = 2000
	for _, in := range []*textinput.Model{&b, &t, &y} {
		ui.StyleInput(in)
	}
	kaynak, hedef := istekGirdileri()
	sd, sn := textinput.New(), textinput.New()
	sd.Placeholder, sd.CharLimit = dil.T("Dosya yolu…"), 400
	sn.Placeholder, sn.CharLimit = dil.T("Satır…"), 7
	ui.StyleInput(&sd)
	ui.StyleInput(&sn)
	et := textinput.New()
	et.Placeholder, et.CharLimit = dil.T("hata, öneri…"), 400
	ui.StyleInput(&et)
	return sorunDurumu{baslikIn: b, metinIn: t, yorumIn: y, kaynakIn: kaynak, hedefIn: hedef, satirDosyaIn: sd, satirNoIn: sn, etiketlerIn: et}
}

func sorunEkraniMi(e ekran) bool {
	return e == ekSorunlar || e == ekSorun || e == ekSorunOlustur || e == ekSorunYorum
}

// grup, etkin grubun (yoksa boş) kopyasıdır.
func (m model) grup() Grup {
	if m.aktifGrup != nil {
		return *m.aktifGrup
	}
	return Grup{}
}

// konulariYukle, etkin projenin konularını yeniden okur.
func (m model) konulariYukle() model {
	if m.aktifProje != nil {
		m.sorun.konular = konulariOku(m.dataDir, m.aktifProje.ID, m.grup())
	}
	return m.gorulenleriYukle().istekOzetiniYenile()
}

// sorunlar, etkin projenin sorunlarıdır (önce açık olanlar).
func (m model) sorunlar() []Konu {
	var out []Konu
	s := m.suzgec(olaySorun)
	for _, k := range m.sorun.konular {
		if k.Tur == olaySorun && s.gecer(k, m.identity.PeerID) {
			out = append(out, k)
		}
	}
	return out
}

// acikSorun, ayrıntısı açık olan sorundur.
func (m model) acikSorun() (Konu, bool) {
	for _, k := range m.sorun.konular {
		if k.ID == m.sorun.acik {
			return k, true
		}
	}
	return Konu{}, false
}

// sorunlariAc, Sorunlar ekranını açar (proje panelindeki s).
func (m model) sorunlariAc() model {
	m = m.konulariYukle()
	m.sorun.idx = min(m.sorun.idx, max(len(m.sorunlar())-1, 0))
	m.ekran = ekSorunlar
	return m
}

func (m model) sorunOdakla(alan int) model {
	m.sorun.odak = alan
	if alan == 1 {
		m.sorun.baslikIn.Blur()
		m.sorun.metinIn.Focus()
	} else {
		m.sorun.metinIn.Blur()
		m.sorun.baslikIn.Focus()
	}
	return m
}

// ─── Tuşlar ─────────────────────────────────────────────────────────────────

func (m model) keySorunlar(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if mm, ok := m.suzgecTusu(olaySorun, msg.String()); ok {
		return mm, nil
	}
	liste := m.sorunlar()
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekProjePaneli
	case "up", "k":
		if m.sorun.idx > 0 {
			m.sorun.idx--
		}
	case "down", "j":
		if m.sorun.idx < len(liste)-1 {
			m.sorun.idx++
		}
	case "enter":
		if m.sorun.idx < len(liste) {
			m.sorun.acik, m.sorun.kaydir = liste[m.sorun.idx].ID, 0
			m.notice = ""
			m.ekran = ekSorun
			m = m.acikOgeyiGorulduSay()
		}
	case "n":
		m.sorun.baslikIn.SetValue("")
		m.sorun.metinIn.SetValue("")
		m.sorun.metinTaslak = ""
		m.notice = ""
		m = m.sorunOdakla(0)
		m.ekran = ekSorunOlustur
	case "r":
		m = m.konulariYukle()
	}
	return m, nil
}

func (m model) keySorun(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k, ok := m.acikSorun()
	if !ok {
		m.ekran = ekSorunlar
		return m, nil
	}
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.notice = ""
		m.ekran = ekSorunlar
	case "up", "k":
		if m.sorun.kaydir > 0 {
			m.sorun.kaydir--
		}
	case "down", "j":
		if m.sorun.kaydir < len(m.sorunSatirlari(k, m.icW()))-m.govdeYuksekligi() {
			m.sorun.kaydir++
		}
	case "y":
		m.sorun.yorumIn.SetValue("")
		m.sorun.yorumIn.Focus()
		m.notice = ""
		m.ekran = ekSorunYorum
	case "x":
		tur := olayKapat
		if k.Durum != durumAcik {
			tur = olayYenidenAc
		}
		return m.konuyaOlayYaz(k, Olay{Tur: tur})
	case "e":
		return m.konuEtiketFormunuAc(k), nil
	case "a":
		return m.beniAta(k)
	}
	return m, nil
}

func (m model) keySorunOlustur(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.ekran = ekSorunlar
		return m, nil
	case "tab", "shift+tab", "up", "down":
		return m.sorunOdakla(1 - m.sorun.odak), nil
	case "enter", "ctrl+s":
		return m.yeniSorunAc(m.sorun.baslikIn.Value(), m.sorun.metinIn.Value())
	}
	var cmd tea.Cmd
	if m.sorun.odak == 1 {
		m.sorun.metinIn, cmd = m.sorun.metinIn.Update(msg)
	} else {
		m.sorun.baslikIn, cmd = m.sorun.baslikIn.Update(msg)
	}
	return m, cmd
}

func (m model) keySorunYorum(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.ekran = ekSorun
		if k, ok := m.acikSorun(); ok {
			m.ekran = konuEkrani(k)
		}
		return m, nil
	case "enter", "ctrl+s":
		return m.yorumYap(m.sorun.yorumIn.Value())
	}
	var cmd tea.Cmd
	m.sorun.yorumIn, cmd = m.sorun.yorumIn.Update(msg)
	return m, cmd
}

// ─── İşlemler (iki arayüzde ortak) ──────────────────────────────────────────

// yeniSorunAc, sorunu açar ve ayrıntısına geçer.
func (m model) yeniSorunAc(baslik, metin string) (tea.Model, tea.Cmd) {
	if strings.TrimSpace(baslik) == "" {
		m.notice, m.isErr = dil.T("Sorunun başlığı boş olamaz."), true
		return m.sorunOdakla(0), nil
	}
	if m.aktifProje == nil {
		return m, nil
	}
	id, err := olayEkle(m.dataDir, m.aktifProje.ID, Olay{Tur: olaySorun, Baslik: baslik, Metin: metin, Yazar: m.identity.Name})
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	m = m.konulariYukle()
	m.sorun.acik, m.sorun.kaydir = id, 0
	m.sorun.idx = max(slices.IndexFunc(m.sorunlar(), func(k Konu) bool { return k.ID == id }), 0)
	m.sorun.metinTaslak = ""
	m.ekran = ekSorun
	m.notice, m.isErr = dil.F("%s sorunu açıldı.", konuNo(id)), false
	return m, m.olaylariYayCmd()
}

// yorumYap, açık soruna yorum ekler.
func (m model) yorumYap(metin string) (tea.Model, tea.Cmd) {
	k, ok := m.acikSorun()
	if !ok {
		m.ekran = ekSorunlar
		return m, nil
	}
	if strings.TrimSpace(metin) == "" {
		m.notice, m.isErr = dil.T("Yorum boş olamaz."), true
		return m, nil
	}
	return m.konuyaOlayYaz(k, Olay{Tur: olayYorum, Metin: metin})
}

// konuyaOlayYaz, konuya kullanıcının kimliğiyle bir olay ekler.
func (m model) konuyaOlayYaz(k Konu, o Olay) (tea.Model, tea.Cmd) {
	if m.aktifProje == nil {
		return m, nil
	}
	o.Yazar = m.identity.Name
	if _, err := konuyaOlayEkle(m.dataDir, m.aktifProje.ID, m.grup(), k, m.identity.PeerID, o); err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	m = m.konulariYukle()
	m.ekran = konuEkrani(k)
	switch o.Tur {
	case olayKapat:
		m.notice = dil.F("%s kapatıldı.", konuNo(k.ID))
	case olayYenidenAc:
		m.notice = dil.F("%s yeniden açıldı.", konuNo(k.ID))
	case olayOnay:
		m.notice = dil.F("%s onaylandı.", konuNo(k.ID))
	default:
		m.notice = dil.T("Yorumun eklendi.")
		m.sorun.yorumIn.SetValue("")
		m.sorun.yorumTaslak = ""
	}
	m.isErr = false
	return m, m.olaylariYayCmd()
}

// olayYayimSonucu, yeni olayların çevrimiçi üyelere gönderiminin sonucudur.
type olayYayimSonucu struct{ gonderilen int }

// olaylariYayCmd, etkin projenin henüz gitmemiş olaylarını çevrimiçi üyelere
// arka planda gönderir. Gönderilemeyen üye (sayaç ilerlemediği için) onları
// bir sonraki gönderimde alır.
func (m model) olaylariYayCmd() tea.Cmd {
	if m.client == nil || m.aktifProje == nil || m.aktifGrup == nil {
		return nil
	}
	var hedefler []Uye
	for _, u := range digerUyeler(m.aktifGrup.Uyeler, m.identity.PeerID) {
		if m.cevrimici[u.PeerID] {
			hedefler = append(hedefler, u)
		}
	}
	// Olaylar grubun şifreli aynalarına da bırakılır.
	aynaCmds := m.olaylariAynalaraBirak()
	if len(hedefler) == 0 {
		return tea.Batch(aynaCmds...)
	}
	c, dataDir, g, projeID := m.client, m.dataDir, *m.aktifGrup, m.aktifProje.ID
	return tea.Batch(append(aynaCmds, func() tea.Msg {
		var r olayYayimSonucu
		for _, u := range hedefler {
			p, err := projeOku(dataDir, projeID)
			if err != nil {
				break
			}
			if _, err := olaylariGonder(c, dataDir, g, p, u); err == nil {
				r.gonderilen++
			}
		}
		return r
	})...)
}

func (m model) olaylarYayildi(msg olayYayimSonucu) (tea.Model, tea.Cmd) {
	if msg.gonderilen > 0 && !m.isErr && m.notice != "" {
		m.notice += " " + dil.F("(%d çevrimiçi üyeye gönderildi)", msg.gonderilen)
	}
	return m, nil
}

// ─── Terminal görünümü ──────────────────────────────────────────────────────

func durumStili(d string) lipgloss.Style {
	switch d {
	case durumKapali:
		return ui.S.Error
	case durumBirlesti:
		return ui.S.Accent
	}
	return ui.S.Success
}

func (m model) viewSorunlar(w int) (string, []ui.Hint) {
	liste := m.sorunlar()
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("seç")), ui.H("enter", dil.T("aç")), ui.H("n", dil.T("yeni sorun")), ui.H("e b", dil.T("süz")), ui.H("esc", dil.T("geri"))}
	suzgec := m.suzgecSatiri(olaySorun)
	if len(liste) == 0 && suzgec != "" {
		return suzgec + ui.S.Muted.Render(dil.T("Süzgece uyan yok.")) + "\n", ipuclari
	}
	if len(liste) == 0 {
		return ui.S.Muted.Render(dil.T("Henüz sorun yok. n ile bir hata ya da istek kaydı aç; grup üyeleri görür, yorumlar ve kapatabilir.")) + "\n", ipuclari
	}
	var durumlar []string
	for _, k := range liste {
		durumlar = append(durumlar, durumAdi(k.Durum))
	}
	durumW := enGenis(durumlar, 12)
	satirlar := make([]string, len(liste))
	for i, k := range liste {
		ek := "  " + safe(k.Yazar) + " · " + goreliZaman(k.Son, simdi())
		if y := k.yorumSayisi(); y > 0 {
			ek += " · " + dil.F("%d yorum", y)
		}
		segs := []ui.Seg{{Text: konuNo(k.ID) + "  ", Color: ui.P.Accent, Fixed: true},
			{Text: sutun(durumAdi(k.Durum), durumW) + "  ", Color: durumRengiP(k.Durum), Fixed: true},
			{Text: safe(k.Baslik), Bold: true}}
		if konuYeniMi(k, m.gorulen, m.kendiUye()) {
			segs = append(segs, ui.Seg{Text: "  ● " + dil.T("yeni"), Color: ui.P.Warning, Fixed: true})
		}
		segs = append(segs, m.konuEtiketSegleri(k)...)
		satirlar[i] = ui.Row(w, i == m.sorun.idx, append(segs, ui.M(ek))...)
	}
	return suzgec + pencereli(satirlar, m.sorun.idx, m.govdeYuksekligi()-strings.Count(suzgec, "\n")) + "\n", ipuclari
}

func durumRengiP(d string) lipgloss.TerminalColor {
	switch d {
	case durumKapali:
		return ui.P.Error
	case durumBirlesti:
		return ui.P.Accent
	}
	return ui.P.Success
}

// imzaIsaretiTUI, imza durumunun kısa işaretidir.
func imzaIsaretiTUI(d imzaDurumu) string {
	switch d {
	case imzaGecerli:
		return ui.S.Success.Render("✓")
	case imzaGecersiz:
		return ui.S.Error.Render("✗ " + dil.T("geçersiz imza"))
	}
	return ui.S.Muted.Render(dil.T("imzasız"))
}

// sorunSatirlari, bir sorunun ayrıntı ekranındaki satırlarıdır.
func (m model) sorunSatirlari(k Konu, w int) []string {
	olcu := ui.Measure(w)
	var b strings.Builder
	b.WriteString(ui.S.Bold.Render(safe(k.Baslik)) + "  " + ui.S.Muted.Render(konuNo(k.ID)) + "\n")
	b.WriteString(durumStili(k.Durum).Render("● "+durumAdi(k.Durum)) + ui.S.Muted.Render(" · "+dil.F("%s açtı", safe(k.Yazar))+" · "+goreliZaman(k.Acilis, simdi())+" · ") +
		imzaIsaretiTUI(k.Imza) + "\n")
	if s := m.konuEtiketSatiri(k); s != "" {
		b.WriteString(s + "\n")
	}
	if metin := strings.TrimSpace(k.Metin); metin != "" {
		b.WriteString("\n" + ui.Wrap(safe(metin), olcu-2) + "\n")
	}
	for _, e := range k.Gecmis {
		b.WriteString("\n" + ui.S.Accent.Render("── ") + ui.S.Name.Render(safe(girdiAciklamasi(e))) +
			ui.S.Muted.Render(" · "+goreliZaman(e.TS, simdi())+" · ") + imzaIsaretiTUI(e.Imza) + "\n")
		if e.Alinti != "" {
			b.WriteString("    " + ui.S.Muted.Render(ui.Truncate("› "+safe(strings.TrimSpace(e.Alinti)), olcu-6)) + "\n")
		}
		if metin := strings.TrimSpace(e.Metin); metin != "" {
			for satir := range strings.SplitSeq(ui.Wrap(safe(metin), olcu-6), "\n") {
				b.WriteString("    " + satir + "\n")
			}
		}
	}
	return strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
}

func (m model) viewSorun(w int) (string, []ui.Hint) {
	k, ok := m.acikSorun()
	if !ok {
		return "", []ui.Hint{ui.H("esc", dil.T("geri"))}
	}
	satirlar := m.sorunSatirlari(k, w)
	h := m.govdeYuksekligi()
	bas := min(m.sorun.kaydir, max(len(satirlar)-h, 0))
	son := min(bas+h, len(satirlar))
	durum := dil.T("kapat")
	if k.Durum != durumAcik {
		durum = dil.T("yeniden aç")
	}
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("kaydır")), ui.H("y", dil.T("yorum yaz")), ui.H("e", dil.T("etiketler")), ui.H("a", dil.T("bana ata"))}
	if k.Durum != durumBirlesti {
		ipuclari = append(ipuclari, ui.H("x", durum))
	}
	return strings.Join(satirlar[bas:son], "\n") + "\n", append(ipuclari, ui.H("esc", dil.T("liste")))
}

func (m model) viewSorunOlustur() (string, []ui.Hint) {
	aciklama := dil.T("Bir hata ya da istek kaydı aç. Sorun AND kimliğinle imzalanır ve grup üyelerine gider; onlar yorum yazabilir, sen ya da grubun yöneticileri kapatabilir.")
	girdi := ui.S.Muted.Render(dil.T("Başlık")) + "\n" + m.sorun.baslikIn.View() + "\n\n" +
		ui.S.Muted.Render(dil.T("Açıklama (isteğe bağlı)")) + "\n" + m.sorun.metinIn.View()
	return m.viewGirdi(aciklama, girdi, ui.H("tab", dil.T("alan değiştir")), ui.H("enter", dil.T("aç")), ui.H("esc", dil.T("vazgeç")))
}

func (m model) viewSorunYorum() (string, []ui.Hint) {
	k, _ := m.acikSorun()
	return m.viewGirdi(dil.F("%s konusuna yorumun:", konuNo(k.ID)+" "+safe(k.Baslik)),
		m.sorun.yorumIn.View(), ui.H("enter", dil.T("gönder")), ui.H("esc", dil.T("vazgeç")))
}

// ─── Masaüstü ───────────────────────────────────────────────────────────────

func durumRozeti(d string) arayuz.Rozet {
	renk := "iyi"
	switch d {
	case durumKapali:
		renk = "hata"
	case durumBirlesti:
		renk = "vurgu"
	}
	return arayuz.Rozet{Metin: durumAdi(d), Renk: renk}
}

func imzaParcasi(g Grup, peer string, d imzaDurumu) arayuz.Parca {
	stil := map[imzaDurumu]string{imzaGecerli: "iyi", imzaGecersiz: "hata", imzaYok: "soluk"}[d]
	return arayuz.Parca{Metin: safe(imzaDurumAciklamasi(g, peer, d)), Stil: stil}
}

// sorunlarSekmesi, masaüstündeki Sorunlar sekmesidir.
func (m model) sorunlarSekmesi(arka ekran) arayuz.Oge {
	acik := arka == ekSorun || arka == ekSorunYorum || arka == ekKonuEtiket
	secili := ""
	if acik {
		secili = m.sorun.acik
	}
	var ogeler []arayuz.ListeOgesi
	for _, k := range m.sorunlar() {
		alt := konuNo(k.ID) + " · " + safe(k.Yazar)
		if y := k.yorumSayisi(); y > 0 {
			alt += " · " + dil.F("%d yorum", y)
		}
		o := arayuz.ListeOgesi{ID: k.ID, Baslik: safe(k.Baslik), Ikon: "uyari", Alt: alt,
			Sag: k.Son.Local().Format(zamanBicimi), Rozetler: []arayuz.Rozet{durumRozeti(k.Durum)}}
		if konuYeniMi(k, m.gorulen, m.kendiUye()) {
			o.Rozetler = append(o.Rozetler, arayuz.Rozet{Metin: dil.T("yeni"), Renk: "uyari"})
		}
		m.konuListeEtiketleri(&o, k)
		ogeler = append(ogeler, o)
	}
	sol := bolum(dil.T("Sorunlar"), []arayuz.Oge{arayuz.Dugme("yeniSorun", dil.T("Yeni sorun"), arayuz.Hayalet, arayuz.IleIkon("arti"))},
		arayuz.SatirOge(m.suzgecAraclari(olaySorun)...),
		arayuz.Liste("sorunlar", ogeler, arayuz.IleSecili(secili), arayuz.Aranabilir,
			arayuz.IleBos(dil.T("Henüz sorun yok. Bir hata ya da istek kaydı aç; grup üyeleri görür ve yorumlar."))))
	k, ok := m.acikSorun()
	if !acik || !ok {
		return arayuz.Bolunmus(sol, arayuz.Bos("uyari", dil.T("Bir sorun seç"), dil.T("Seçtiğin sorunun ayrıntısı ve yorumları burada görünür.")))
	}
	sag := arayuz.Yigin(m.konuKarti(k), m.konuBilgiFormu(k))
	sag.Cocuklar = append(sag.Cocuklar, m.konuZamanCizelgesi(k, m.grup())...)
	var ek []arayuz.Oge
	switch k.Durum {
	case durumAcik:
		ek = append(ek, arayuz.Dugme("sorunDurumu", dil.T("Sorunu kapat"), arayuz.Hayalet, arayuz.IleIkon("tamam")))
	case durumKapali:
		ek = append(ek, arayuz.Dugme("sorunDurumu", dil.T("Yeniden aç"), arayuz.Hayalet, arayuz.IleIkon("yenile")))
	}
	sag.Cocuklar = append(sag.Cocuklar, m.yorumFormu(ek...))
	return arayuz.Bolunmus(sol, sag)
}

// konuKarti, bir konunun başlık kartıdır: başlık, durum, numara, açan, imza
// ve açıklama.
func (m model) konuKarti(k Konu) arayuz.Oge {
	kart := arayuz.Kart(arayuz.Baslik(3, safe(k.Baslik)),
		arayuz.Zengin(arayuz.Parca{Metin: durumAdi(k.Durum), Stil: map[string]string{durumAcik: "iyi", durumKapali: "hata", durumBirlesti: "vurgu"}[k.Durum]},
			arayuz.Parca{Metin: konuNo(k.ID), Stil: "kod"},
			arayuz.Parca{Metin: dil.F("%s açtı", safe(k.Yazar)) + " · " + k.Acilis.Local().Format(zamanBicimi), Stil: "soluk"},
			imzaParcasi(m.grup(), k.YazarPeer, k.Imza)))
	if len(k.Etiketler) > 0 || len(k.Atananlar) > 0 {
		var parcalar []arayuz.Parca
		for _, e := range k.Etiketler {
			parcalar = append(parcalar, arayuz.Parca{Metin: safe(e), Stil: "vurgu"})
		}
		if len(k.Atananlar) > 0 {
			parcalar = append(parcalar, arayuz.Parca{Metin: "→ " + safe(atananAdlari(m.grup(), k.Atananlar)), Stil: "soluk"})
		}
		kart.Cocuklar = append(kart.Cocuklar, arayuz.Zengin(parcalar...))
	}
	if metin := strings.TrimSpace(k.Metin); metin != "" {
		kart.Cocuklar = append(kart.Cocuklar, mdOgeleri(metin, mdSecenek{satirSonu: true, enCok: 150, kimlik: "konuMetni"})...)
	}
	return kart
}

// konuZamanCizelgesi, konunun yorumları ve durum değişiklikleridir.
func (m model) konuZamanCizelgesi(k Konu, g Grup) []arayuz.Oge {
	var out []arayuz.Oge
	// Ekranın öğe sınırı için yorumlar blok payını paylaşır.
	pay := min(max(1500/max(len(k.Gecmis), 1), 3), 40)
	for i, e := range k.Gecmis {
		c := arayuz.Kart(arayuz.Zengin(arayuz.Parca{Metin: safe(girdiAciklamasi(e)), Stil: "kalin"},
			arayuz.Parca{Metin: e.TS.Local().Format(zamanBicimi), Stil: "soluk"}, imzaParcasi(g, e.YazarPeer, e.Imza)))
		if e.Alinti != "" {
			c.Cocuklar = append(c.Cocuklar, arayuz.Kod(safe(e.Alinti)))
		}
		if metin := strings.TrimSpace(e.Metin); metin != "" {
			c.Cocuklar = append(c.Cocuklar, mdOgeleri(metin, mdSecenek{satirSonu: true, enCok: pay, kimlik: "yorum" + strconv.Itoa(i)})...)
		}
		out = append(out, c)
	}
	return out
}

// yorumFormu, açık konuya yorum formudur; ek, "Yorum yap"ın yanındaki düğmelerdir.
func (m model) yorumFormu(ek ...arayuz.Oge) arayuz.Oge {
	dugmeler := append([]arayuz.Oge{arayuz.Dugme("yorumYap", dil.T("Yorum yap"), arayuz.Birincil, arayuz.Gonderir, arayuz.IleIkon("sohbet"),
		arayuz.IleKisayol("ctrl+enter"), arayuz.DevreDisiIse(m.pending))}, ek...)
	return arayuz.Form("yorumFormu",
		arayuz.MetinAlani("metin", dil.T("Yorum"), m.sorun.yorumTaslak, arayuz.IleSatirSayisi(3), arayuz.IleEnUzun(maxMetin),
			arayuz.IleYerTutucu(dil.T("Yorumun…"))),
		arayuz.SatirOge(dugmeler...))
}

// sorunDiyalogu, masaüstündeki yeni sorun diyaloğudur.
func (m model) sorunDiyalogu() *arayuz.Diyalog {
	return formDiyalogu("sorunD", dil.T("Yeni sorun"),
		dil.T("Sorun AND kimliğinle imzalanır ve grup üyelerine gider; onlar yorum yazabilir, sen ya da grubun yöneticileri kapatabilir."),
		arayuz.Form("sorunFormu",
			arayuz.Girdi("baslik", dil.T("Başlık"), m.sorun.baslikIn.Value(), arayuz.Odakli, arayuz.Zorunlu, arayuz.IleEnUzun(maxBaslik)),
			arayuz.MetinAlani("metin", dil.T("Açıklama (isteğe bağlı)"), m.sorun.metinTaslak, arayuz.IleSatirSayisi(6), arayuz.IleEnUzun(maxMetin))),
		dil.T("Sorunu aç"))
}

// sorunOlayi, masaüstündeki sorun olaylarıdır; işlenmediyse false döner.
func (m model) sorunOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch o.ID {
	case "sorunlar":
		i := slices.IndexFunc(m.sorunlar(), func(k Konu) bool { return k.ID == o.Deger })
		if i < 0 {
			return m, nil, true
		}
		m.ekran, m.sorun.idx = ekSorunlar, i
		y, c := m.tus("enter")
		return y, c, true
	case "yeniSorun":
		m.ekran = ekSorunlar
		y, c := m.tus("n")
		return y, c, true
	case "sorunFormu":
		m.ekran = ekSorunOlustur
		m.sorun.baslikIn.SetValue(o.Degerler["baslik"])
		m.sorun.metinTaslak = o.Degerler["metin"]
		y, c := m.yeniSorunAc(o.Degerler["baslik"], o.Degerler["metin"])
		return y, c, true
	case "yorumFormu":
		m.ekran = ekSorun
		if k, ok := m.acikSorun(); ok {
			m.ekran = konuEkrani(k)
		}
		m.sorun.yorumTaslak = o.Degerler["metin"]
		y, c := m.yorumYap(o.Degerler["metin"])
		return y, c, true
	case "sorunDurumu":
		m.ekran = ekSorun
		y, c := m.tus("x")
		return y, c, true
	}
	return m, nil, false
}
