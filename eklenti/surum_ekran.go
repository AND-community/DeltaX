package eklenti

// surum_ekran.go — sürümlerin (bkz. surum.go) ekranları. Terminalde: liste
// (ekSurumler), ayrıntı (ekSurum: notlar ve önceki sürümden bu yana
// kayıtlar; a arşiv, g gözat, e düzenle, x sil) ve yayınlama formu
// (ekSurumOlustur). Masaüstünde: Sürümler sekmesi ve yayınlama diyaloğu.

import (
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// surumDurumu, sürüm ekranlarının durumudur.
type surumDurumu struct {
	surumler  []Surum
	idx       int
	acik      string // ayrıntısı açık sürümün etiketi
	kaydir    int
	onceki    Surum
	oncekiVar bool
	kayitlar  []LogGirdisi // önceki sürümden bu yana
	silOnayi  string       // terminalde x'e ikinci kez basılınca silinecek sürüm
	odak      int          // formda odaklı alan: 0 etiket, 1 kayıt, 2 başlık, 3 notlar

	etiketIn, kayitIn, baslikIn, notlarIn textinput.Model
	notlarTaslak                          string // masaüstündeki çok satırlı notlar
}

func yeniSurumDurumu() surumDurumu {
	yeni := func(yer string, sinir int) textinput.Model {
		in := textinput.New()
		in.Placeholder, in.CharLimit = yer, sinir
		ui.StyleInput(&in)
		return in
	}
	return surumDurumu{
		etiketIn: yeni(dil.T("Etiket (ör. v1.0)…"), 60),
		kayitIn:  yeni(dil.T("Kayıt (boş: etkin dalın son kaydı)…"), 120),
		baslikIn: yeni(dil.T("Başlık (boş: etiket adı)…"), maxBaslik),
		notlarIn: yeni(dil.T("Notlar (boş: önceki sürümden bu yana kayıtlar)…"), 2000),
	}
}

func surumEkraniMi(e ekran) bool { return e == ekSurumler || e == ekSurum || e == ekSurumOlustur }

// surumleriYukle, etkin projenin sürümlerini ve açık sürümün kayıtlarını okur.
func (m model) surumleriYukle() model {
	if m.aktifProje == nil {
		return m
	}
	m.surum.surumler = surumleriOku(m.dataDir, m.aktifProje.ID, m.grup())
	m = m.gorulenleriYukle()
	m.surum.idx = min(m.surum.idx, max(len(m.surum.surumler)-1, 0))
	if s, ok := m.acikSurum(); ok {
		m.surum.onceki, m.surum.oncekiVar, m.surum.kayitlar = surumDegisiklikleri(m.dataDir, m.aktifProje.ID, m.surum.surumler, s)
	}
	return m
}

func (m model) acikSurum() (Surum, bool) {
	s, err := surumBul(m.surum.surumler, m.surum.acik)
	return s, err == nil
}

// surumDuzenleyebilirMi, sürümü düzenleyip silebilir miyim?
func (m model) surumDuzenleyebilirMi(s Surum) bool {
	return s.YazarPeer == m.identity.PeerID || (m.aktifGrup != nil && m.aktifGrup.yetkiliMi(m.identity.PeerID))
}

func (m model) surumleriAc() model {
	m = m.surumleriYukle()
	m.ekran = ekSurumler
	return m
}

func (m model) surumuAc(etiket string) model {
	m.surum.acik, m.surum.kaydir, m.surum.silOnayi = etiket, 0, ""
	m = m.surumleriYukle()
	m.notice = ""
	m.ekran = ekSurum
	return m.acikOgeyiGorulduSay()
}

func (m model) surumOdakla(alan int) model {
	m.surum.odak = (alan + 4) % 4
	for i, g := range []*textinput.Model{&m.surum.etiketIn, &m.surum.kayitIn, &m.surum.baslikIn, &m.surum.notlarIn} {
		if i == m.surum.odak {
			g.Focus()
		} else {
			g.Blur()
		}
	}
	return m
}

// surumFormunuAc, yayınlama formunu açar; s doluysa düzenleme için doldurur.
func (m model) surumFormunuAc(s *Surum) model {
	m.surum.etiketIn.SetValue("")
	m.surum.kayitIn.SetValue("")
	m.surum.baslikIn.SetValue("")
	m.surum.notlarIn.SetValue("")
	m.surum.notlarTaslak = ""
	if s != nil {
		m.surum.etiketIn.SetValue(s.Etiket)
		m.surum.baslikIn.SetValue(s.Baslik)
		m.surum.notlarIn.SetValue(s.Notlar)
		m.surum.notlarTaslak = s.Notlar
	}
	m.notice = ""
	m = m.surumOdakla(0)
	m.ekran = ekSurumOlustur
	return m
}

// ─── Tuşlar ─────────────────────────────────────────────────────────────────

func (m model) keySurumler(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	liste := m.surum.surumler
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekProjePaneli
	case "up", "k":
		if m.surum.idx > 0 {
			m.surum.idx--
		}
	case "down", "j":
		if m.surum.idx < len(liste)-1 {
			m.surum.idx++
		}
	case "enter":
		if m.surum.idx < len(liste) {
			return m.surumuAc(liste[m.surum.idx].Etiket), nil
		}
	case "n":
		return m.surumFormunuAc(nil), nil
	case "r":
		m = m.surumleriYukle()
	}
	return m, nil
}

func (m model) keySurum(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s, ok := m.acikSurum()
	if !ok {
		m.ekran = ekSurumler
		return m, nil
	}
	tus := msg.String()
	if tus != "x" {
		m.surum.silOnayi = ""
	}
	switch tus {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.notice = ""
		m.ekran = ekSurumler
	case "up", "k":
		if m.surum.kaydir > 0 {
			m.surum.kaydir--
		}
	case "down", "j":
		if m.surum.kaydir < len(m.surumSatirlari(s, m.icW()))-m.govdeYuksekligi() {
			m.surum.kaydir++
		}
	case "a":
		return m.surumArsivle(s), nil
	case "g":
		ref := s.Kayit
		if e, ok := m.aktifProje.Etiketler[s.Etiket]; ok && e.Kayit == s.Kayit {
			ref = s.Etiket
		}
		mm, cmd := m.gezginiAc(ref)
		return mm, cmd
	case "e":
		if m.surumDuzenleyebilirMi(s) {
			return m.surumFormunuAc(&s), nil
		}
	case "x":
		if !m.surumDuzenleyebilirMi(s) {
			return m, nil
		}
		if m.surum.silOnayi != s.Etiket {
			m.surum.silOnayi = s.Etiket
			m.notice, m.isErr = dil.F("%s sürümünü silmek için x'e yeniden bas (etiket kalır).", safe(s.Etiket)), true
			return m, nil
		}
		return m.surumuSil(s)
	}
	return m, nil
}

func (m model) keySurumOlustur(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.ekran = ekSurumler
		if _, ok := m.acikSurum(); ok {
			m.ekran = ekSurum
		}
		return m, nil
	case "tab", "down":
		return m.surumOdakla(m.surum.odak + 1), nil
	case "shift+tab", "up":
		return m.surumOdakla(m.surum.odak - 1), nil
	case "enter", "ctrl+s":
		return m.surumYayinlaUI(m.surum.etiketIn.Value(), m.surum.kayitIn.Value(), m.surum.baslikIn.Value(), m.surum.notlarIn.Value())
	}
	return m.surumGirdisineIlet(msg)
}

func (m model) surumGirdisineIlet(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.surum.odak {
	case 1:
		m.surum.kayitIn, cmd = m.surum.kayitIn.Update(msg)
	case 2:
		m.surum.baslikIn, cmd = m.surum.baslikIn.Update(msg)
	case 3:
		m.surum.notlarIn, cmd = m.surum.notlarIn.Update(msg)
	default:
		m.surum.etiketIn, cmd = m.surum.etiketIn.Update(msg)
	}
	return m, cmd
}

// ─── İşlemler ───────────────────────────────────────────────────────────────

func (m model) surumYayinlaUI(etiket, kayit, baslik, notlar string) (tea.Model, tea.Cmd) {
	if strings.TrimSpace(etiket) == "" {
		m.notice, m.isErr = dil.T("Sürümün etiketi boş olamaz."), true
		return m.surumOdakla(0), nil
	}
	if m.aktifProje == nil {
		return m, nil
	}
	s, err := surumYayinla(m.dataDir, m.aktifProje.ID, m.grup(), etiket, kayit, baslik, notlar, m.kendiUye())
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	m = m.projeyiTazele()
	m.surum.notlarTaslak = ""
	m = m.surumuAc(s.Etiket)
	m.surum.idx = max(slices.IndexFunc(m.surum.surumler, func(x Surum) bool { return x.Etiket == s.Etiket }), 0)
	m.notice, m.isErr = dil.F("%s sürümü yayınlandı.", safe(s.Etiket)), false
	return m, m.olaylariYayCmd()
}

func (m model) surumuSil(s Surum) (tea.Model, tea.Cmd) {
	if err := surumSil(m.dataDir, m.aktifProje.ID, m.grup(), s.Etiket, m.kendiUye()); err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	m.surum.acik, m.surum.silOnayi = "", ""
	m = m.surumleriYukle()
	m.ekran = ekSurumler
	m.notice, m.isErr = dil.F("%s sürümü silindi (etiket duruyor).", safe(s.Etiket)), false
	return m, m.olaylariYayCmd()
}

// surumArsivle, sürümün kaynak kodunu dışa aktarma klasörüne (bkz. Dışa
// aktar; varsayılan: masaüstü) .zip olarak yazar.
func (m model) surumArsivle(s Surum) model {
	if m.gomulu {
		m.notice, m.isErr = gomuluKlasorUyarisi(), true
		return m
	}
	klasor := strings.TrimSpace(m.disaAktarIn.Value())
	if klasor == "" {
		klasor = varsayilanDisaAktarKlasoru()
	}
	yol, err := kaynakArsivi(m.dataDir, m.aktifProje.ID, s.Kayit, surumArsivAdi(m.aktifProje.Ad, s.Etiket), klasor)
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m
	}
	m.notice, m.isErr = dil.T("Kaynak kodu yazıldı: ")+yol, false
	return m
}

// ─── Terminal görünümü ──────────────────────────────────────────────────────

func (m model) viewSurumler(w int) (string, []ui.Hint) {
	liste := m.surum.surumler
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("seç")), ui.H("enter", dil.T("aç")), ui.H("n", dil.T("yeni sürüm")), ui.H("r", dil.T("yenile")), ui.H("esc", dil.T("geri"))}
	if len(liste) == 0 {
		return ui.S.Muted.Render(dil.T("Henüz sürüm yok. n ile bir etikete sürüm yayınla: başlık, notlar ve kaynak kodu arşivi grup üyelerine gider.")) + "\n", ipuclari
	}
	var etiketler []string
	for _, s := range liste {
		etiketler = append(etiketler, "◆ "+safe(s.Etiket))
	}
	etW := enGenis(etiketler, 20)
	satirlar := make([]string, len(liste))
	for i, s := range liste {
		segs := []ui.Seg{{Text: sutun("◆ "+safe(s.Etiket), etW) + "  ", Color: ui.P.Accent, Fixed: true}, {Text: safe(s.Baslik), Bold: true},
			ui.M("  " + kisa7(s.Kayit) + " · " + safe(s.Yazar) + " · " + goreliZaman(s.KayitTS, simdi()))}
		if i == 0 {
			segs = append(segs, ui.Seg{Text: "  " + dil.T("en son"), Color: ui.P.Success, Fixed: true})
		}
		if surumYeniMi(s, m.gorulen, m.kendiUye()) {
			segs = append(segs, ui.Seg{Text: "  ● " + dil.T("yeni"), Color: ui.P.Warning, Fixed: true})
		}
		satirlar[i] = ui.Row(w, i == m.surum.idx, segs...)
	}
	return pencereli(satirlar, m.surum.idx, m.govdeYuksekligi()) + "\n", ipuclari
}

func (m model) surumSatirlari(s Surum, w int) []string {
	g := m.grup()
	satirlar := []string{
		ui.S.Bold.Render(safe(s.Baslik)) + "  " + ui.S.Accent.Render("◆ "+safe(s.Etiket)),
		ui.S.Muted.Render(dil.F("%s yayınladı", safe(s.Yazar))+" · "+goreliZaman(s.TS, simdi())+" · "+kisa7(s.Kayit)+" · ") +
			ui.S.Success.Render(safe(imzaDurumAciklamasi(g, s.YazarPeer, s.Imza))),
	}
	if notlar := strings.TrimSpace(s.Notlar); notlar != "" {
		satirlar = append(satirlar, "")
		satirlar = append(satirlar, strings.Split(ui.Wrap(safe(notlar), ui.Measure(w)-2), "\n")...)
	}
	satirlar = append(satirlar, "")
	if m.surum.oncekiVar {
		satirlar = append(satirlar, ui.Section(dil.F("%d kayıt (%s sürümünden bu yana)", len(m.surum.kayitlar), safe(m.surum.onceki.Etiket))))
	} else {
		satirlar = append(satirlar, ui.Section(dil.F("Kayıtlar (%d)", len(m.surum.kayitlar))))
	}
	for _, k := range m.surum.kayitlar {
		satirlar = append(satirlar, ui.Truncate("  "+ui.S.Accent.Render(kisa7(k.Hash))+" "+ilkSatirSafe(k.Commit.Mesaj)+ui.S.Muted.Render(" · "+safe(k.Commit.Yazar)), w))
	}
	return satirlar
}

func (m model) viewSurum(w int) (string, []ui.Hint) {
	s, ok := m.acikSurum()
	if !ok {
		return "", []ui.Hint{ui.H("esc", dil.T("geri"))}
	}
	satirlar := m.surumSatirlari(s, w)
	h := m.govdeYuksekligi()
	bas := min(m.surum.kaydir, max(len(satirlar)-h, 0))
	son := min(bas+h, len(satirlar))
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("kaydır")), ui.H("a", dil.T("kaynak kodu (.zip)")), ui.H("g", dil.T("gözat"))}
	if m.surumDuzenleyebilirMi(s) {
		ipuclari = append(ipuclari, ui.H("e", dil.T("düzenle")), ui.H("x", dil.T("sil")))
	}
	return strings.Join(satirlar[bas:son], "\n") + "\n", append(ipuclari, ui.H("esc", dil.T("liste")))
}

func (m model) viewSurumOlustur() (string, []ui.Hint) {
	aciklama := dil.T("Bir etikete sürüm yayınla. Etiket yoksa kayda (boş: etkin dalın son kaydı) konur. Notları boş bırakırsan önceki sürümden bu yana kayıtlardan oluşturulur. Sürüm grup üyelerine gider.")
	alan := func(etiket, girdi string) string { return ui.S.Muted.Render(etiket) + "\n" + girdi }
	girdi := strings.Join([]string{
		alan(dil.T("Etiket"), m.surum.etiketIn.View()),
		alan(dil.T("Kayıt"), m.surum.kayitIn.View()),
		alan(dil.T("Başlık"), m.surum.baslikIn.View()),
		alan(dil.T("Notlar"), m.surum.notlarIn.View()),
	}, "\n\n")
	return m.viewGirdi(aciklama, girdi, ui.H("tab", dil.T("alan değiştir")), ui.H("enter", dil.T("yayınla")), ui.H("esc", dil.T("vazgeç")))
}

// ─── Masaüstü ───────────────────────────────────────────────────────────────

func (m model) surumlerSekmesi(arka ekran) arayuz.Oge {
	s, ok := m.acikSurum()
	acik := (arka == ekSurum || arka == ekSurumOlustur) && ok
	secili := ""
	if acik {
		secili = s.Etiket
	}
	var ogeler []arayuz.ListeOgesi
	for i, x := range m.surum.surumler {
		o := arayuz.ListeOgesi{ID: x.Etiket, Baslik: safe(x.Baslik), Ikon: "yildiz",
			Alt: "◆ " + safe(x.Etiket) + " · " + kisa7(x.Kayit) + " · " + safe(x.Yazar), Sag: x.KayitTS.Local().Format(zamanBicimi)}
		if i == 0 {
			o.Rozetler = []arayuz.Rozet{{Metin: dil.T("en son"), Renk: "iyi"}}
		}
		if surumYeniMi(x, m.gorulen, m.kendiUye()) {
			o.Rozetler = append(o.Rozetler, arayuz.Rozet{Metin: dil.T("yeni"), Renk: "uyari"})
		}
		ogeler = append(ogeler, o)
	}
	sol := bolum(dil.T("Sürümler"), []arayuz.Oge{arayuz.Dugme("yeniSurum", dil.T("Yeni sürüm"), arayuz.Hayalet, arayuz.IleIkon("arti"))},
		arayuz.Liste("surumler", ogeler, arayuz.IleSecili(secili), arayuz.Aranabilir,
			arayuz.IleBos(dil.T("Henüz sürüm yok. Bir etikete sürüm yayınla: başlık, notlar ve kaynak kodu arşivi grup üyelerine gider."))))
	if !acik {
		return arayuz.Bolunmus(sol, arayuz.Bos("yildiz", dil.T("Bir sürüm seç"), dil.T("Seçtiğin sürümün notları, kayıtları ve kaynak kodu arşivi burada.")))
	}
	kart := arayuz.Kart(arayuz.Baslik(3, safe(s.Baslik)),
		arayuz.Zengin(arayuz.Parca{Metin: "◆ " + safe(s.Etiket), Stil: "kod"}, arayuz.Parca{Metin: kisa7(s.Kayit), Stil: "kod"},
			arayuz.Parca{Metin: dil.F("%s yayınladı", safe(s.Yazar)) + " · " + s.TS.Local().Format(zamanBicimi), Stil: "soluk"},
			imzaParcasi(m.grup(), s.YazarPeer, s.Imza)))
	if notlar := strings.TrimSpace(s.Notlar); notlar != "" {
		kart.Cocuklar = append(kart.Cocuklar, mdOgeleri(notlar, mdSecenek{satirSonu: true, enCok: 300, kimlik: "surumNotlari"})...)
	}
	var dugmeler []arayuz.Oge
	if !m.gomulu { // telefonda yazılacak bir dışa aktarma klasörü yok
		dugmeler = append(dugmeler, arayuz.Dugme("surumArsiv", dil.T("Kaynak kodu (.zip)"), arayuz.Birincil, arayuz.IleIkon("asagi")))
	}
	dugmeler = append(dugmeler, arayuz.Dugme("surumGozat", dil.T("Bu sürümde gözat"), arayuz.Hayalet, arayuz.IleIkon("ara")))
	if m.surumDuzenleyebilirMi(s) {
		dugmeler = append(dugmeler, arayuz.Dugme("surumDuzenle", dil.T("Düzenle"), arayuz.Hayalet, arayuz.IleIkon("ayarlar")),
			arayuz.Dugme("surumSil", dil.T("Sürümü sil"), arayuz.Tehlikeli,
				arayuz.IleOnay(dil.T("Bu sürüm herkes için silinsin mi?"), dil.F("%s sürümü kalkar; etiket ve kayıtlar kalır.", safe(s.Etiket)), dil.T("Sil"))))
	}
	kart.Cocuklar = append(kart.Cocuklar, arayuz.SatirOge(dugmeler...))
	baslik := dil.F("Kayıtlar (%d)", len(m.surum.kayitlar))
	if m.surum.oncekiVar {
		baslik = dil.F("%d kayıt (%s sürümünden bu yana)", len(m.surum.kayitlar), safe(m.surum.onceki.Etiket))
	}
	var kayitlar []arayuz.Oge
	for _, k := range m.surum.kayitlar {
		kayitlar = append(kayitlar, arayuz.Zengin(arayuz.Parca{Metin: kisa7(k.Hash), Stil: "kod"}, arayuz.Parca{Metin: ilkSatirSafe(k.Commit.Mesaj)},
			arayuz.Parca{Metin: safe(k.Commit.Yazar) + " · " + k.Commit.TS.Local().Format(zamanBicimi), Stil: "soluk"}))
	}
	return arayuz.Bolunmus(sol, arayuz.Yigin(kart, bolum(baslik, nil, kayitlar...)))
}

func (m model) surumDiyalogu() *arayuz.Diyalog {
	baslik, tamam := dil.T("Yeni sürüm"), dil.T("Yayınla")
	if _, err := surumBul(m.surum.surumler, strings.TrimSpace(m.surum.etiketIn.Value())); err == nil {
		baslik, tamam = dil.T("Sürümü düzenle"), dil.T("Değişiklikleri kaydet")
	}
	return formDiyalogu("surumD", baslik,
		dil.T("Etiket yoksa kayda (boş: etkin dalın son kaydı) konur. Sürüm grup üyelerine gider."),
		arayuz.Form("surumFormu",
			arayuz.Girdi("etiket", dil.T("Etiket"), m.surum.etiketIn.Value(), arayuz.Odakli, arayuz.Zorunlu, arayuz.IleEnUzun(60), arayuz.IleYerTutucu("v1.0")),
			arayuz.Girdi("kayit", dil.T("Kayıt"), m.surum.kayitIn.Value(), arayuz.IleEnUzun(120), arayuz.IleYerTutucu("HEAD"),
				arayuz.IleAciklama(dil.T("Dal, etiket ya da kaydın başı; boş: etkin dalın son kaydı."))),
			arayuz.Girdi("baslik", dil.T("Başlık"), m.surum.baslikIn.Value(), arayuz.IleEnUzun(maxBaslik)),
			arayuz.MetinAlani("notlar", dil.T("Notlar"), m.surum.notlarTaslak, arayuz.IleSatirSayisi(8), arayuz.IleEnUzun(maxMetin),
				arayuz.IleAciklama(dil.T("Boş bırakırsan önceki sürümden bu yana kayıtlardan oluşturulur.")))),
		tamam)
}

// surumOlayi, masaüstündeki sürüm olaylarıdır; işlenmediyse false döner.
func (m model) surumOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	tusla := func(e ekran, tus string) (tea.Model, tea.Cmd, bool) {
		m.ekran = e
		y, c := m.tus(tus)
		return y, c, true
	}
	switch o.ID {
	case "surumler":
		i := slices.IndexFunc(m.surum.surumler, func(s Surum) bool { return s.Etiket == o.Deger })
		if i < 0 {
			return m, nil, true
		}
		m.surum.idx = i
		return tusla(ekSurumler, "enter")
	case "yeniSurum":
		return tusla(ekSurumler, "n")
	case "surumFormu":
		m.ekran = ekSurumOlustur
		m.surum.etiketIn.SetValue(o.Degerler["etiket"])
		m.surum.kayitIn.SetValue(o.Degerler["kayit"])
		m.surum.baslikIn.SetValue(o.Degerler["baslik"])
		m.surum.notlarTaslak = o.Degerler["notlar"]
		y, c := m.surumYayinlaUI(o.Degerler["etiket"], o.Degerler["kayit"], o.Degerler["baslik"], o.Degerler["notlar"])
		return y, c, true
	case "surumArsiv":
		return tusla(ekSurum, "a")
	case "surumGozat":
		return tusla(ekSurum, "g")
	case "surumDuzenle":
		return tusla(ekSurum, "e")
	case "surumSil":
		if s, ok := m.acikSurum(); ok && m.surumDuzenleyebilirMi(s) {
			y, c := m.surumuSil(s)
			return y, c, true
		}
		return m, nil, true
	}
	return m, nil, false
}
