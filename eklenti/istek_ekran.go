package eklenti

// istek_ekran.go — birleştirme isteklerinin (bkz. istek.go) ekranları.
// Terminalde: liste (ekIstekler), ayrıntı (ekIstek: kayıtlar, değişen
// dosyalar, zaman çizelgesi; f ile birleşik fark) ve yeni istek
// (ekIstekOlustur); yorum ekranı sorunlarla ortaktır (ekSorunYorum).
// Masaüstünde: İstekler sekmesi ve yeni istek diyaloğu.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// istekGirdileri, yeni istek formunun dal alanlarıdır.
func istekGirdileri() (kaynak, hedef textinput.Model) {
	kaynak, hedef = textinput.New(), textinput.New()
	kaynak.Placeholder = dil.T("Kaynak dal…")
	hedef.Placeholder = dil.T("Hedef dal…")
	kaynak.CharLimit, hedef.CharLimit = 60, 60
	ui.StyleInput(&kaynak)
	ui.StyleInput(&hedef)
	return kaynak, hedef
}

func istekEkraniMi(e ekran) bool { return e == ekIstekler || e == ekIstek || e == ekIstekOlustur }

// konuEkrani, bir konunun ayrıntı ekranıdır.
func konuEkrani(k Konu) ekran {
	if k.Tur == olayIstek {
		return ekIstek
	}
	return ekSorun
}

// istekler, etkin projenin birleştirme istekleridir (önce açık olanlar).
func (m model) istekler() []Konu {
	var out []Konu
	s := m.suzgec(olayIstek)
	for _, k := range m.sorun.konular {
		if k.Tur == olayIstek && s.gecer(k, m.identity.PeerID) {
			out = append(out, k)
		}
	}
	return out
}

// istekleriAc, İstekler ekranını açar (proje panelindeki i).
func (m model) istekleriAc() model {
	m = m.konulariYukle()
	m.sorun.istekIdx = min(m.sorun.istekIdx, max(len(m.istekler())-1, 0))
	m.ekran = ekIstekler
	return m
}

// istegiAc, bir isteğin ayrıntısını açar.
func (m model) istegiAc(id string) model {
	m.sorun.acik, m.sorun.kaydir, m.sorun.dosya = id, 0, ""
	m = m.istekOzetiniYenile()
	m.notice = ""
	m.ekran = ekIstek
	return m.acikOgeyiGorulduSay()
}

// istekOzetiniYenile, açık isteğin özetini (kayıtlar, dosyalar) yeniden çıkarır.
func (m model) istekOzetiniYenile() model {
	if k, ok := m.acikSorun(); ok && k.Tur == olayIstek && m.aktifProje != nil {
		m.sorun.ozet = istekOzetiCikar(m.dataDir, m.aktifProje.ID, *m.aktifProje, k)
	}
	return m
}

// istekOdakla, yeni istek formunda odağı alan'a verir (0 başlık, 1 kaynak,
// 2 hedef, 3 açıklama).
func (m model) istekOdakla(alan int) model {
	m.sorun.odak = (alan + 4) % 4
	girdiler := []*textinput.Model{&m.sorun.baslikIn, &m.sorun.kaynakIn, &m.sorun.hedefIn, &m.sorun.metinIn}
	for i, g := range girdiler {
		if i == m.sorun.odak {
			g.Focus()
		} else {
			g.Blur()
		}
	}
	return m
}

// ─── Tuşlar ─────────────────────────────────────────────────────────────────

func (m model) keyIstekler(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if mm, ok := m.suzgecTusu(olayIstek, msg.String()); ok {
		return mm, nil
	}
	liste := m.istekler()
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekProjePaneli
	case "up", "k":
		if m.sorun.istekIdx > 0 {
			m.sorun.istekIdx--
		}
	case "down", "j":
		if m.sorun.istekIdx < len(liste)-1 {
			m.sorun.istekIdx++
		}
	case "enter":
		if m.sorun.istekIdx < len(liste) {
			return m.istegiAc(liste[m.sorun.istekIdx].ID), nil
		}
	case "n":
		p := m.aktifProje
		m.sorun.baslikIn.SetValue("")
		m.sorun.metinIn.SetValue("")
		m.sorun.metinTaslak = ""
		m.sorun.kaynakIn.SetValue(p.AktifDal)
		m.sorun.hedefIn.SetValue(varsayilanHedefDal(*p, p.AktifDal))
		m.notice = ""
		m = m.istekOdakla(0)
		m.ekran = ekIstekOlustur
	case "r":
		m = m.konulariYukle()
	}
	return m, nil
}

func (m model) keyIstek(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k, ok := m.acikSorun()
	if !ok || k.Tur != olayIstek {
		m.ekran = ekIstekler
		return m, nil
	}
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.notice = ""
		m.ekran = ekIstekler
	case "up", "k":
		if m.sorun.kaydir > 0 {
			m.sorun.kaydir--
		}
	case "down", "j":
		if m.sorun.kaydir < len(m.istekSatirlari(k, m.icW()))-m.govdeYuksekligi() {
			m.sorun.kaydir++
		}
	case "enter", "f":
		return m.istekFarkiniGoster(k), nil
	case "y":
		m.sorun.yorumIn.SetValue("")
		m.sorun.yorumIn.Focus()
		m.notice = ""
		m.ekran = ekSorunYorum
	case "o":
		return m.konuyaOlayYaz(k, Olay{Tur: olayOnay})
	case "l":
		return m.satirYorumFormunuAc(k), nil
	case "e":
		return m.konuEtiketFormunuAc(k), nil
	case "a":
		return m.beniAta(k)
	case "x":
		tur := olayKapat
		if k.Durum != durumAcik {
			tur = olayYenidenAc
		}
		return m.konuyaOlayYaz(k, Olay{Tur: tur})
	case "b":
		return m.istekYonteminiAc(k), nil
	case "c":
		if m.kontrolSuruyor(k.ID) {
			return m.kontrolleriDurdur()
		}
		return m.kontrolleriBaslat(k)
	}
	return m, nil
}

func (m model) keyIstekOlustur(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.ekran = ekIstekler
		return m, nil
	case "tab", "down":
		return m.istekOdakla(m.sorun.odak + 1), nil
	case "shift+tab", "up":
		return m.istekOdakla(m.sorun.odak - 1), nil
	case "enter", "ctrl+s":
		return m.yeniIstekAc(m.sorun.baslikIn.Value(), m.sorun.metinIn.Value(), m.sorun.kaynakIn.Value(), m.sorun.hedefIn.Value())
	}
	return m.istekGirdisineIlet(msg)
}

// istekGirdisineIlet, mesajı yeni istek formunun odaklı alanına iletir.
func (m model) istekGirdisineIlet(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.sorun.odak {
	case 1:
		m.sorun.kaynakIn, cmd = m.sorun.kaynakIn.Update(msg)
	case 2:
		m.sorun.hedefIn, cmd = m.sorun.hedefIn.Update(msg)
	case 3:
		m.sorun.metinIn, cmd = m.sorun.metinIn.Update(msg)
	default:
		m.sorun.baslikIn, cmd = m.sorun.baslikIn.Update(msg)
	}
	return m, cmd
}

// ─── İşlemler ───────────────────────────────────────────────────────────────

// yeniIstekAc, isteği açar ve ayrıntısına geçer.
func (m model) yeniIstekAc(baslik, metin, kaynak, hedef string) (tea.Model, tea.Cmd) {
	if strings.TrimSpace(baslik) == "" {
		m.notice, m.isErr = dil.T("İsteğin başlığı boş olamaz."), true
		return m.istekOdakla(0), nil
	}
	if m.aktifProje == nil {
		return m, nil
	}
	id, err := istekAc(m.dataDir, m.aktifProje.ID, m.grup(), baslik, metin, kaynak, hedef, m.identity.Name)
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	m = m.konulariYukle()
	m.sorun.istekIdx = max(slices.IndexFunc(m.istekler(), func(k Konu) bool { return k.ID == id }), 0)
	m.sorun.metinTaslak = ""
	m = m.istegiAc(id)
	m.notice, m.isErr = dil.F("%s birleştirme isteği açıldı.", konuNo(id)), false
	return m, m.olaylariYayCmd()
}

// istekBirlestiSonucu, bir isteğin arka planda birleştirilmesinin sonucudur.
type istekBirlestiSonucu struct {
	projeID, konuID string
	yontem          istekYontemi
	bilgi           birlestirmeBilgisi
	err             error
}

// istegiBirlestir, isteği etkin dala yontem'le birleştirir (arka planda).
func (m model) istegiBirlestir(k Konu, yontem istekYontemi) (tea.Model, tea.Cmd) {
	if m.pending || m.aktifProje == nil {
		return m, nil
	}
	if m.aktifProje.AktifDal != k.HedefDal {
		m.notice, m.isErr = dil.F("Birleştirmek için önce isteğin hedef dalına geç: %s", safe(k.HedefDal)), true
		return m, nil
	}
	m.pending = true
	m.notice = ""
	dataDir, projeID, g, ben := m.dataDir, m.aktifProje.ID, m.grup(), m.kendiUye()
	return m, pendingCmd(m, func() tea.Msg {
		b, err := istekBirlestir(dataDir, projeID, g, k, ben, yontem)
		return istekBirlestiSonucu{projeID: projeID, konuID: k.ID, yontem: yontem, bilgi: b, err: err}
	})
}

func (m model) istekBirlesti(msg istekBirlestiSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	if msg.err != nil {
		m.notice, m.isErr = describeErr(msg.err), true
		return m, nil
	}
	m = m.projeyiTazele()
	m = m.konulariYukle()
	no := konuNo(msg.konuID)
	if len(msg.bilgi.catismalar) > 0 {
		m.sonCatismalar = msg.bilgi.catismalar
		m.notice, m.isErr = dil.F("%s birleştirilirken %d dosyada çakışma çıktı — Değişiklikler'de çözüp kaydedince istek birleşmiş olur.", no, len(msg.bilgi.catismalar)), true
		return m, nil
	}
	switch {
	case msg.bilgi.zatenGuncel:
		m.notice, m.isErr = dil.F("%s zaten güncel", safe(m.aktifProje.AktifDal)), false
	case msg.yontem == yontemSikistir:
		m.notice, m.isErr = dil.F("%s sıkıştırılarak birleştirildi: %s", no, kisaHash(msg.bilgi.yeniKayit)), false
	case msg.bilgi.ileriSarma:
		m.notice, m.isErr = dil.F("%s birleştirildi: %s dalı ileri sarıldı (%s).", no, safe(m.aktifProje.AktifDal), kisaHash(msg.bilgi.yeniKayit)), false
	default:
		m.notice, m.isErr = dil.F("%s birleştirildi: %s", no, kisaHash(msg.bilgi.yeniKayit)), false
	}
	return m, m.olaylariYayCmd()
}

// istekleriIlerlet, kayıt ve birleştirmeden sonra isteklerin durumunu yerel
// dallara göre ilerletir (bkz. istekleriEsle) ve değişeni üyelere gönderir.
func (m model) istekleriIlerlet() (model, tea.Cmd) {
	if m.aktifProje == nil || istekleriEsle(m.dataDir, m.aktifProje.ID, m.grup(), m.kendiUye()) == 0 {
		return m, nil
	}
	m = m.konulariYukle()
	return m, m.olaylariYayCmd()
}

// istekFarkiniGoster, isteğin bütün dosyalarının birleşik farkını fark
// ekranında açar.
func (m model) istekFarkiniGoster(k Konu) model {
	oz := m.sorun.ozet
	if oz.eksik {
		m.notice, m.isErr = dil.T("Bu isteğin kayıtları henüz bu bilgisayara gelmedi; isteği açan üyeden çek iste."), true
		return m
	}
	if oz.tabanBilinmiyor {
		m.notice, m.isErr = tabanBilinmiyorMetni(), true
		return m
	}
	var sb strings.Builder
	eklenen, silinen := 0, 0
	for _, d := range oz.dosyalar {
		sb.WriteString(ui.S.Accent.Render("── "+string(d.Tip)+" "+safe(d.Yol)) + "\n")
		satirlar, err := kayitlarArasiDosyaFarki(m.dataDir, m.aktifProje.ID, oz.taban, k.Uc, d.Yol)
		if err != nil {
			sb.WriteString(ui.S.Muted.Render(describeErr(err)) + "\n\n")
			continue
		}
		e, s := diffSay(satirlar)
		eklenen, silinen = eklenen+e, silinen+s
		sb.WriteString(diffMetni(satirlar))
		for _, y := range dosyaYorumlari(k, d.Yol) {
			sb.WriteString(ui.S.Warning.Render("  "+dil.F("satır %d", y.Satir)) + " " + ui.S.Name.Render(safe(y.Yazar)) + ": " + safe(strings.ReplaceAll(strings.TrimSpace(y.Metin), "\n", " ")) + "\n")
		}
		sb.WriteString("\n")
	}
	if len(oz.dosyalar) == 0 {
		sb.WriteString(ui.S.Muted.Render(dil.T("Bu istek dosya değiştirmiyor.")) + "\n")
	}
	m.diffVP.SetContent(sb.String())
	m.diffVP.GotoTop()
	m.diffEklenen, m.diffSilinen = eklenen, silinen
	m.diffSatirlar, m.diffBaslik, m.diffGeri = nil, konuNo(k.ID), ekIstek
	m.notice = ""
	m.ekran = ekDiff
	return m
}

// ─── Terminal görünümü ──────────────────────────────────────────────────────

func (m model) viewIstekler(w int) (string, []ui.Hint) {
	liste := m.istekler()
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("seç")), ui.H("enter", dil.T("aç")), ui.H("n", dil.T("yeni istek")), ui.H("e b", dil.T("süz")), ui.H("esc", dil.T("geri"))}
	suzgec := m.suzgecSatiri(olayIstek)
	if len(liste) == 0 && suzgec != "" {
		return suzgec + ui.S.Muted.Render(dil.T("Süzgece uyan yok.")) + "\n", ipuclari
	}
	if len(liste) == 0 {
		return ui.S.Muted.Render(dil.T("Henüz birleştirme isteği yok. Bir dalda çalışıp n ile isteğini aç; grup üyeleri değişiklikleri inceler, onaylar ve birleştirir.")) + "\n", ipuclari
	}
	var durumlar []string
	for _, k := range liste {
		durumlar = append(durumlar, durumAdi(k.Durum))
	}
	durumW := enGenis(durumlar, 12)
	satirlar := make([]string, len(liste))
	for i, k := range liste {
		ek := "  " + safe(k.KaynakDal) + " → " + safe(k.HedefDal) + " · " + safe(k.Yazar) + " · " + goreliZaman(k.Son, simdi())
		if n := len(k.Onaylayanlar); n > 0 {
			ek += " · " + dil.F("%d onay", n)
		}
		segs := []ui.Seg{{Text: konuNo(k.ID) + "  ", Color: ui.P.Accent, Fixed: true},
			{Text: sutun(durumAdi(k.Durum), durumW) + "  ", Color: durumRengiP(k.Durum), Fixed: true},
			{Text: safe(k.Baslik), Bold: true}}
		if _, gecti, varMi := k.kontrolDurumu(); varMi && gecti {
			segs = append(segs, ui.Seg{Text: "  ✓", Color: ui.P.Success, Fixed: true})
		} else if varMi {
			segs = append(segs, ui.Seg{Text: "  ✗", Color: ui.P.Error, Fixed: true})
		}
		if konuYeniMi(k, m.gorulen, m.kendiUye()) {
			segs = append(segs, ui.Seg{Text: "  ● " + dil.T("yeni"), Color: ui.P.Warning, Fixed: true})
		}
		segs = append(segs, m.konuEtiketSegleri(k)...)
		satirlar[i] = ui.Row(w, i == m.sorun.istekIdx, append(segs, ui.M(ek))...)
	}
	return suzgec + pencereli(satirlar, m.sorun.istekIdx, m.govdeYuksekligi()-strings.Count(suzgec, "\n")) + "\n", ipuclari
}

// istekSatirlari, bir isteğin ayrıntı ekranındaki satırlarıdır.
func (m model) istekSatirlari(k Konu, w int) []string {
	satirlar := m.sorunSatirlari(Konu{ID: k.ID, Baslik: k.Baslik, Durum: k.Durum, Yazar: k.Yazar, Acilis: k.Acilis, Imza: k.Imza, Etiketler: k.Etiketler, Atananlar: k.Atananlar}, w)
	satirlar = append(satirlar, dil.F("%s, %s dalını %s dalına birleştirmek istiyor", safe(k.Yazar), ui.S.Accent.Render(safe(k.KaynakDal)), ui.S.Accent.Render(safe(k.HedefDal)))+
		ui.S.Muted.Render(" · "+kisa7(k.Uc)))
	if len(k.Onaylayanlar) > 0 {
		var adlar []string
		for _, p := range k.Onaylayanlar {
			adlar = append(adlar, m.uyeAdi(p))
		}
		satirlar = append(satirlar, ui.S.Success.Render(dil.F("Onaylayanlar: %s", safe(strings.Join(adlar, ", ")))))
	}
	if metin, yeterli := istekOnayDurumu(m.grup(), m.aktifProje.ID, k); metin != "" && k.Durum == durumAcik {
		stil := ui.S.Success
		if !yeterli {
			stil = ui.S.Warning
		}
		satirlar = append(satirlar, stil.Render(metin))
	}
	satirlar = append(satirlar, m.kontrolSatirlari(k, w)...)
	if metin := strings.TrimSpace(k.Metin); metin != "" {
		satirlar = append(satirlar, "")
		satirlar = append(satirlar, strings.Split(ui.Wrap(safe(metin), ui.Measure(w)-2), "\n")...)
	}
	oz := m.sorun.ozet
	satirlar = append(satirlar, "")
	if oz.eksik {
		satirlar = append(satirlar, ui.S.Warning.Render(dil.T("Bu isteğin kayıtları henüz bu bilgisayara gelmedi; isteği açan üyeden çek iste.")))
	} else if oz.tabanBilinmiyor {
		for s := range strings.SplitSeq(ui.Wrap(tabanBilinmiyorMetni(), ui.Measure(w)-2), "\n") {
			satirlar = append(satirlar, ui.S.Muted.Render(s))
		}
	} else {
		satirlar = append(satirlar, ui.Section(dil.F("Kayıtlar (%d)", len(oz.kayitlar))))
		for _, g := range oz.kayitlar {
			satirlar = append(satirlar, ui.Truncate("  "+ui.S.Accent.Render(kisa7(g.Hash))+" "+safe(ilkSatir(g.Commit.Mesaj))+ui.S.Muted.Render(" · "+safe(g.Commit.Yazar)), w))
		}
		if kapanacak := kapatacagiSorunlar(m.sorun.konular, oz.kayitlar); len(kapanacak) > 0 && k.Durum == durumAcik {
			satirlar = append(satirlar, "", ui.Truncate(ui.S.Success.Render(dil.F("Birleşince kapanacak sorunlar: %s", safe(konuListesiMetni(kapanacak)))), w))
		}
		satirlar = append(satirlar, "", ui.Section(dil.F("Değişen dosyalar (%d)", len(oz.dosyalar))))
		for _, d := range oz.dosyalar {
			satirlar = append(satirlar, ui.Truncate("  "+degisiklikIsareti(d.Tip)+" "+safe(d.Yol), w))
		}
	}
	gecmis := m.sorunSatirlari(Konu{ID: k.ID, Gecmis: k.Gecmis}, w)
	return append(satirlar, gecmis[2:]...) // ilk iki satır boş konunun başlığıdır
}

// degisiklikIsareti, değişiklik türünün renkli işaretidir.
func degisiklikIsareti(tip byte) string {
	switch tip {
	case '+':
		return ui.S.Success.Render("+")
	case '-':
		return ui.S.Error.Render("−")
	}
	return ui.S.Warning.Render("~")
}

func (m model) viewIstek(w int) (string, []ui.Hint) {
	k, ok := m.acikSorun()
	if !ok {
		return "", []ui.Hint{ui.H("esc", dil.T("geri"))}
	}
	satirlar := m.istekSatirlari(k, w)
	h := m.govdeYuksekligi()
	bas := min(m.sorun.kaydir, max(len(satirlar)-h, 0))
	son := min(bas+h, len(satirlar))
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("kaydır")), ui.H("f", dil.T("fark")), ui.H("y", dil.T("yorum yaz"))}
	switch k.Durum {
	case durumAcik:
		if m.onaylayabilirMi(k) {
			ipuclari = append(ipuclari, ui.H("o", dil.T("onayla")))
		}
		ipuclari = append(ipuclari, ui.H("l", dil.T("satıra yorum")), ui.H("b", dil.T("birleştir")))
		if m.kontrolSuruyor(k.ID) {
			ipuclari = append(ipuclari, ui.H("c", dil.T("kontrolleri durdur")))
		} else if m.sorun.ozet.kontrol.varMi {
			ipuclari = append(ipuclari, ui.H("c", dil.T("kontroller")))
		}
		ipuclari = append(ipuclari, ui.H("x", dil.T("kapat")))
	case durumKapali:
		ipuclari = append(ipuclari, ui.H("x", dil.T("yeniden aç")))
	}
	return strings.Join(satirlar[bas:son], "\n") + "\n", append(ipuclari, ui.H("esc", dil.T("liste")))
}

func (m model) viewIstekOlustur() (string, []ui.Hint) {
	aciklama := dil.T("Bir dalın kayıtlarını başka bir dala almak için istek aç. İstek ve kaynak dalın kayıtları grup üyelerine gider; üyeler inceleyip onaylar, biri birleştirir.")
	alan := func(etiket, girdi string) string { return ui.S.Muted.Render(etiket) + "\n" + girdi }
	girdi := strings.Join([]string{
		alan(dil.T("Başlık"), m.sorun.baslikIn.View()),
		alan(dil.T("Kaynak dal"), m.sorun.kaynakIn.View()),
		alan(dil.T("Hedef dal"), m.sorun.hedefIn.View()),
		alan(dil.T("Açıklama (isteğe bağlı)"), m.sorun.metinIn.View()),
	}, "\n\n")
	return m.viewGirdi(aciklama, girdi, ui.H("tab", dil.T("alan değiştir")), ui.H("enter", dil.T("aç")), ui.H("esc", dil.T("vazgeç")))
}

// ─── Masaüstü ───────────────────────────────────────────────────────────────

// isteklerSekmesi, masaüstündeki İstekler sekmesidir.
func (m model) isteklerSekmesi(arka ekran) arayuz.Oge {
	k, ok := m.acikSorun()
	acik := (arka == ekIstek || arka == ekSorunYorum || arka == ekIstekSatirYorum || arka == ekKonuEtiket || (arka == ekDiff && m.diffGeri == ekIstek)) && ok && k.Tur == olayIstek
	secili := ""
	if acik {
		secili = k.ID
	}
	var ogeler []arayuz.ListeOgesi
	for _, i := range m.istekler() {
		alt := konuNo(i.ID) + " · " + safe(i.KaynakDal) + " → " + safe(i.HedefDal) + " · " + safe(i.Yazar)
		if n := len(i.Onaylayanlar); n > 0 {
			alt += " · " + dil.F("%d onay", n)
		}
		o := arayuz.ListeOgesi{ID: i.ID, Baslik: safe(i.Baslik), Ikon: "yanitla", Alt: alt,
			Sag: i.Son.Local().Format(zamanBicimi), Rozetler: []arayuz.Rozet{durumRozeti(i.Durum)}}
		if r, ok := kontrolRozeti(i); ok {
			o.Rozetler = append(o.Rozetler, r)
		}
		if konuYeniMi(i, m.gorulen, m.kendiUye()) {
			o.Rozetler = append(o.Rozetler, arayuz.Rozet{Metin: dil.T("yeni"), Renk: "uyari"})
		}
		m.konuListeEtiketleri(&o, i)
		ogeler = append(ogeler, o)
	}
	sol := bolum(dil.T("Birleştirme istekleri"), []arayuz.Oge{arayuz.Dugme("yeniIstek", dil.T("Yeni istek"), arayuz.Hayalet, arayuz.IleIkon("arti"))},
		arayuz.SatirOge(m.suzgecAraclari(olayIstek)...),
		arayuz.Liste("istekler", ogeler, arayuz.IleSecili(secili), arayuz.Aranabilir,
			arayuz.IleBos(dil.T("Henüz birleştirme isteği yok. Bir dalda çalışıp isteğini aç; grup üyeleri inceler, onaylar ve birleştirir."))))
	if !acik {
		return arayuz.Bolunmus(sol, arayuz.Bos("yanitla", dil.T("Bir istek seç"), dil.T("Seçtiğin isteğin kayıtları, değişen dosyaları ve yorumları burada görünür.")))
	}
	return arayuz.Bolunmus(sol, m.istekAyrintisi(k))
}

// onaylayabilirMi, bu kullanıcının k isteğini şimdi onaylayabilmesidir (bkz.
// konuOlayiDenetle): açık, imzalı, başkasının ve henüz onaylamadığı bir istek.
func (m model) onaylayabilirMi(k Konu) bool {
	return konuOlayiDenetle(k, m.grup(), m.identity.PeerID, Olay{Tur: olayOnay}) == nil
}

// istekAyrintisi, masaüstünde bir isteğin sağ bölmesidir.
func (m model) istekAyrintisi(k Konu) arayuz.Oge {
	g := m.grup()
	p := m.aktifProje
	oz := m.sorun.ozet
	kart := m.konuKarti(k)
	kart.Cocuklar = append(kart.Cocuklar, arayuz.Zengin(
		arayuz.Parca{Metin: "⎇ " + safe(k.KaynakDal), Stil: "kod"}, arayuz.Parca{Metin: "→"},
		arayuz.Parca{Metin: "⎇ " + safe(k.HedefDal), Stil: "kod"}, arayuz.Parca{Metin: kisa7(k.Uc), Stil: "soluk"}))
	if len(k.Onaylayanlar) > 0 {
		var adlar []string
		for _, peer := range k.Onaylayanlar {
			adlar = append(adlar, m.uyeAdi(peer))
		}
		kart.Cocuklar = append(kart.Cocuklar, arayuz.Metin(dil.F("Onaylayanlar: %s", safe(strings.Join(adlar, ", "))), arayuz.IleStil("iyi")))
	}
	onayYeterli := true
	if metin, yeterli := istekOnayDurumu(g, p.ID, k); metin != "" && k.Durum == durumAcik {
		onayYeterli = yeterli
		stil := "iyi"
		if !yeterli {
			stil = "uyari"
		}
		kart.Cocuklar = append(kart.Cocuklar, arayuz.Metin(metin, arayuz.IleStil(stil)))
	}
	if kapanacak := kapatacagiSorunlar(m.sorun.konular, oz.kayitlar); len(kapanacak) > 0 && k.Durum == durumAcik {
		kart.Cocuklar = append(kart.Cocuklar, arayuz.Metin(dil.F("Birleşince kapanacak sorunlar: %s", safe(konuListesiMetni(kapanacak))), arayuz.IleStil("iyi")))
	}
	kart.Cocuklar = append(kart.Cocuklar, m.kontrolOgeleri(k)...)
	acik := k.Durum == durumAcik
	hedefte := p.AktifDal == k.HedefDal
	dugmeler := []arayuz.Oge{
		arayuz.Dugme("istekBirlestir", dil.T("Birleştir"), arayuz.Birincil, arayuz.IleIkon("tamam"),
			arayuz.DevreDisiIse(!acik || oz.eksik || !hedefte || !onayYeterli || m.pending)),
		arayuz.Dugme("istekOnayla", dil.T("Onayla"), arayuz.Hayalet, arayuz.IleIkon("imza"), arayuz.DevreDisiIse(!m.onaylayabilirMi(k))),
	}
	switch k.Durum {
	case durumAcik:
		dugmeler = append(dugmeler, arayuz.Dugme("istekDurumu", dil.T("İsteği kapat"), arayuz.Hayalet, arayuz.IleIkon("kapat")))
	case durumKapali:
		dugmeler = append(dugmeler, arayuz.Dugme("istekDurumu", dil.T("Yeniden aç"), arayuz.Hayalet, arayuz.IleIkon("yenile")))
	}
	kart.Cocuklar = append(kart.Cocuklar, arayuz.SatirOge(dugmeler...))
	if acik && !hedefte {
		kart.Cocuklar = append(kart.Cocuklar, arayuz.SatirOge(
			arayuz.Metin(dil.F("Birleştirmek için önce isteğin hedef dalına geç: %s", safe(k.HedefDal)), arayuz.Soluk),
			arayuz.Dugme("hedefDalaGec", dil.F("⎇ %s dalına geç", safe(k.HedefDal)), arayuz.Hayalet, arayuz.DevreDisiIse(m.pending))))
	}
	sag := arayuz.Yigin(kart, m.konuBilgiFormu(k))
	if oz.eksik {
		sag.Cocuklar = append(sag.Cocuklar, arayuz.Kart(arayuz.Metin(dil.T("Bu isteğin kayıtları henüz bu bilgisayara gelmedi; isteği açan üyeden çek iste."), arayuz.IleStil("uyari"))))
	} else if oz.tabanBilinmiyor {
		sag.Cocuklar = append(sag.Cocuklar, arayuz.Kart(arayuz.Metin(tabanBilinmiyorMetni(), arayuz.Soluk)))
	} else {
		var kayitlar []arayuz.Oge
		for _, c := range oz.kayitlar {
			kayitlar = append(kayitlar, arayuz.Zengin(arayuz.Parca{Metin: kisa7(c.Hash), Stil: "kod"}, arayuz.Parca{Metin: ilkSatirSafe(c.Commit.Mesaj)},
				arayuz.Parca{Metin: safe(c.Commit.Yazar) + " · " + c.Commit.TS.Local().Format(zamanBicimi), Stil: "soluk"}))
		}
		if len(kayitlar) == 0 {
			kayitlar = append(kayitlar, arayuz.Metin(dil.T("Hedef dalda olmayan kayıt yok."), arayuz.Soluk))
		}
		sag.Cocuklar = append(sag.Cocuklar, bolum(dil.F("Kayıtlar (%d)", len(oz.kayitlar)), nil, kayitlar...))
		var dosyalar []arayuz.ListeOgesi
		durum := "M"
		for _, d := range oz.dosyalar {
			harf, renk := degisiklikHarfi(d.Tip)
			if d.Yol == m.sorun.dosya {
				durum = harf
			}
			dosyalar = append(dosyalar, arayuz.ListeOgesi{ID: d.Yol, Baslik: safe(d.Yol), Ikon: "belge", Rozetler: []arayuz.Rozet{{Metin: harf, Renk: renk}}})
		}
		sag.Cocuklar = append(sag.Cocuklar, bolum(dil.F("Değişen dosyalar (%d)", len(oz.dosyalar)), nil,
			arayuz.Liste("istekDosyalari", dosyalar, arayuz.IleSecili(m.sorun.dosya), arayuz.IleBos(dil.T("Bu istek dosya değiştirmiyor.")))))
		if m.sorun.dosya != "" {
			sag.Cocuklar = append(sag.Cocuklar, farkOgesi(m.diffSatirlar, m.sorun.dosya, durum))
			sag.Cocuklar = append(sag.Cocuklar, m.satirYorumBolmesi(k, durum)...)
		}
	}
	sag.Cocuklar = append(sag.Cocuklar, m.konuZamanCizelgesi(k, g)...)
	sag.Cocuklar = append(sag.Cocuklar, m.yorumFormu())
	return sag
}

// satirYorumBolmesi, masaüstünde açık dosyanın satır yorumları ve yeni satır
// yorumu formudur.
func (m model) satirYorumBolmesi(k Konu, durum string) []arayuz.Oge {
	var out []arayuz.Oge
	for _, e := range dosyaYorumlari(k, m.sorun.dosya) {
		c := arayuz.Kart(arayuz.Zengin(arayuz.Parca{Metin: dil.F("satır %d", e.Satir), Stil: "kod"},
			arayuz.Parca{Metin: safe(e.Yazar), Stil: "kalin"}, arayuz.Parca{Metin: e.TS.Local().Format(zamanBicimi), Stil: "soluk"}))
		if e.Alinti != "" {
			c.Cocuklar = append(c.Cocuklar, arayuz.Kod(safe(e.Alinti)))
		}
		c.Cocuklar = append(c.Cocuklar, arayuz.Metin(safe(strings.TrimSpace(e.Metin))))
		out = append(out, c)
	}
	if durum == "D" || k.Durum != durumAcik {
		return out
	}
	return append(out, arayuz.Form("satirYorumFormu",
		arayuz.Girdi("satir", dil.T("Satır"), "", arayuz.IleEnUzun(7), arayuz.IleYerTutucu("1"), arayuz.Zorunlu),
		arayuz.MetinAlani("metin", dil.T("Satıra yorum"), m.sorun.satirTaslak, arayuz.IleSatirSayisi(2), arayuz.IleEnUzun(maxMetin)),
		arayuz.SatirOge(arayuz.Dugme("satirYorumYap", dil.T("Satıra yorum yaz"), arayuz.Gonderir, arayuz.IleIkon("sohbet"), arayuz.DevreDisiIse(m.pending)))))
}

// satirYorumFormunuAc, terminalde satır yorumu formunu açar.
func (m model) satirYorumFormunuAc(k Konu) model {
	dosya := ""
	for _, d := range m.sorun.ozet.dosyalar {
		if d.Tip != '-' {
			dosya = d.Yol
			break
		}
	}
	m.sorun.satirDosyaIn.SetValue(dosya)
	m.sorun.satirNoIn.SetValue("1")
	m.sorun.yorumIn.SetValue("")
	m.notice = ""
	m = m.satirOdakla(2)
	m.ekran = ekIstekSatirYorum
	return m
}

func (m model) satirOdakla(alan int) model {
	m.sorun.odak = (alan + 3) % 3
	for i, g := range []*textinput.Model{&m.sorun.satirDosyaIn, &m.sorun.satirNoIn, &m.sorun.yorumIn} {
		if i == m.sorun.odak {
			g.Focus()
		} else {
			g.Blur()
		}
	}
	return m
}

func (m model) keyIstekSatirYorum(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.ekran = ekIstek
		return m, nil
	case "tab", "down":
		return m.satirOdakla(m.sorun.odak + 1), nil
	case "shift+tab", "up":
		return m.satirOdakla(m.sorun.odak - 1), nil
	case "enter", "ctrl+s":
		return m.satirYorumuYaz(m.sorun.satirDosyaIn.Value(), m.sorun.satirNoIn.Value(), m.sorun.yorumIn.Value())
	}
	return m.satirGirdisineIlet(msg)
}

func (m model) satirGirdisineIlet(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.sorun.odak {
	case 0:
		m.sorun.satirDosyaIn, cmd = m.sorun.satirDosyaIn.Update(msg)
	case 1:
		m.sorun.satirNoIn, cmd = m.sorun.satirNoIn.Update(msg)
	default:
		m.sorun.yorumIn, cmd = m.sorun.yorumIn.Update(msg)
	}
	return m, cmd
}

// satirYorumuYaz, açık isteğe satır yorumu yazar (iki arayüzde ortak).
func (m model) satirYorumuYaz(yol, satirMetni, metin string) (tea.Model, tea.Cmd) {
	k, ok := m.acikSorun()
	if !ok || k.Tur != olayIstek || m.aktifProje == nil {
		return m, nil
	}
	satir, err := strconv.Atoi(strings.TrimSpace(satirMetni))
	if err != nil {
		m.notice, m.isErr = dil.T("Satır numarası geçersiz."), true
		return m, nil
	}
	yol = strings.TrimSpace(yol)
	if _, err := istekSatirYorumu(m.dataDir, m.aktifProje.ID, m.grup(), k, yol, satir, metin, m.kendiUye()); err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	m = m.konulariYukle()
	m.sorun.satirTaslak = ""
	m.sorun.yorumIn.SetValue("")
	m.ekran = ekIstek
	m.notice, m.isErr = dil.F("%s satırına yorumun eklendi.", fmt.Sprintf("%s:%d", yol, satir)), false
	return m, m.olaylariYayCmd()
}

func (m model) viewIstekSatirYorum() (string, []ui.Hint) {
	k, _ := m.acikSorun()
	alan := func(etiket, girdi string) string { return ui.S.Muted.Render(etiket) + "\n" + girdi }
	girdi := strings.Join([]string{
		alan(dil.T("Dosya"), m.sorun.satirDosyaIn.View()),
		alan(dil.T("Satır"), m.sorun.satirNoIn.View()),
		alan(dil.T("Yorum"), m.sorun.yorumIn.View()),
	}, "\n\n")
	return m.viewGirdi(dil.F("%s isteğinin değiştirdiği bir dosyanın satırına yorum yaz; satır, isteğin son hâlindeki dosyaya göredir.", konuNo(k.ID)),
		girdi, ui.H("tab", dil.T("alan değiştir")), ui.H("enter", dil.T("gönder")), ui.H("esc", dil.T("vazgeç")))
}

// istekDiyalogu, masaüstündeki yeni istek diyaloğudur.
func (m model) istekDiyalogu() *arayuz.Diyalog {
	var secenekler []arayuz.Secenek
	for _, d := range dalAnahtarlari(m.aktifProje.Dallar) {
		secenekler = append(secenekler, arayuz.Secenek{Deger: d, Etiket: "⎇ " + safe(d)})
	}
	return formDiyalogu("istekD", dil.T("Yeni birleştirme isteği"),
		dil.T("İstek ve kaynak dalın kayıtları grup üyelerine gider; üyeler inceleyip onaylar, biri birleştirir."),
		arayuz.Form("istekFormu",
			arayuz.Girdi("baslik", dil.T("Başlık"), m.sorun.baslikIn.Value(), arayuz.Odakli, arayuz.Zorunlu, arayuz.IleEnUzun(maxBaslik)),
			arayuz.SatirOge(
				arayuz.Secim("kaynak", dil.T("Kaynak dal"), m.sorun.kaynakIn.Value(), secenekler),
				arayuz.Secim("hedef", dil.T("Hedef dal"), m.sorun.hedefIn.Value(), secenekler)),
			arayuz.MetinAlani("metin", dil.T("Açıklama (isteğe bağlı)"), m.sorun.metinTaslak, arayuz.IleSatirSayisi(6), arayuz.IleEnUzun(maxMetin))),
		dil.T("İsteği aç"))
}

// istekOlayi, masaüstündeki istek olaylarıdır; işlenmediyse false döner.
func (m model) istekOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	tusla := func(e ekran, tus string) (tea.Model, tea.Cmd, bool) {
		m.ekran = e
		y, c := m.tus(tus)
		return y, c, true
	}
	switch o.ID {
	case "istekler":
		i := slices.IndexFunc(m.istekler(), func(k Konu) bool { return k.ID == o.Deger })
		if i < 0 {
			return m, nil, true
		}
		m.sorun.istekIdx = i
		return tusla(ekIstekler, "enter")
	case "yeniIstek":
		return tusla(ekIstekler, "n")
	case "istekFormu":
		m.ekran = ekIstekOlustur
		m.sorun.baslikIn.SetValue(o.Degerler["baslik"])
		m.sorun.kaynakIn.SetValue(o.Degerler["kaynak"])
		m.sorun.hedefIn.SetValue(o.Degerler["hedef"])
		m.sorun.metinTaslak = o.Degerler["metin"]
		y, c := m.yeniIstekAc(o.Degerler["baslik"], o.Degerler["metin"], o.Degerler["kaynak"], o.Degerler["hedef"])
		return y, c, true
	case "istekBirlestir":
		if o.Deger == "" {
			return tusla(ekIstek, "b")
		}
		// Zengin sayfa yöntemi kendi seçer.
		y, c := m.yontemleBirlestir(o.Deger)
		return y, c, true
	case "istekYontemFormu":
		if m.ekran != ekIstekYontem {
			return m, nil, true
		}
		y, c := m.yontemleBirlestir(o.Degerler["yontem"])
		return y, c, true
	case "istekOnayla":
		return tusla(ekIstek, "o")
	case "istekDurumu":
		return tusla(ekIstek, "x")
	case "hedefDalaGec":
		if k, ok := m.acikSorun(); ok {
			return m.dalDegistirmeyiSor(k.HedefDal), nil, true
		}
		return m, nil, true
	case "satirYorumFormu":
		m.ekran = ekIstek
		m.sorun.satirTaslak = o.Degerler["metin"]
		y, c := m.satirYorumuYaz(m.sorun.dosya, o.Degerler["satir"], o.Degerler["metin"])
		return y, c, true
	case "istekDosyalari":
		k, ok := m.acikSorun()
		if !ok || m.aktifProje == nil {
			return m, nil, true
		}
		satirlar, err := kayitlarArasiDosyaFarki(m.dataDir, m.aktifProje.ID, m.sorun.ozet.taban, k.Uc, o.Deger)
		if err != nil {
			m.notice, m.isErr = describeErr(err), true
			return m, nil, true
		}
		m.ekran = ekIstek
		m.sorun.dosya, m.diffSatirlar = o.Deger, satirlar
		return m, nil, true
	}
	return m.kontrolMasaustuOlayi(o.ID)
}
