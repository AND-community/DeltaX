package eklenti

// gecmis_ekran.go — geçmişte ileri araçlar, iki arayüzde: Günlükte başka bir
// dalın kayıtları (terminalde d, masaüstünde dal seçimi), dal grafiği (v,
// ekGrafik), etkin dalda olmayan bir kaydı etkin dala uygulama (u, cherry-
// pick) ve kod gezgininde dosyanın satır geçmişi (b, blame).

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// grafikSiniri, grafikte gösterilen en çok kayıttır.
const grafikSiniri = 400

// blameSiniri, masaüstünde satır geçmişi tablosunun en çok satırıdır
// (protokolün liste sınırının altında).
const blameSiniri = 1500

// gunlukDali, Günlükte gösterilen daldır (seçilmemiş ya da artık yoksa etkin dal).
func (m model) gunlukDali() string {
	if m.aktifProje == nil {
		return ""
	}
	if _, ok := m.aktifProje.Dallar[m.gunlukDal]; ok && m.gunlukDal != "" {
		return m.gunlukDal
	}
	return m.aktifProje.AktifDal
}

// sonrakiGunlukDali, d tuşunun geçtiği daldır (dallar sırayla döner).
func (m model) sonrakiGunlukDali() string {
	dallar := dalAnahtarlari(m.aktifProje.Dallar)
	i := slices.Index(dallar, m.gunlukDali())
	return dallar[(i+1)%len(dallar)]
}

// etkinDaldaMi, kaydın etkin dalın geçmişinde olup olmadığıdır.
func etkinDaldaMi(dataDir string, p Proje, hash string) bool {
	head := p.Dallar[p.AktifDal]
	return head == hash || atalariTopla(dataDir, p.ID, head)[hash]
}

// grafikMetni, bütün dalların, etiketlerin ve uzak uçların grafiğidir.
func (m model) grafikMetni() string {
	p := *m.aktifProje
	var baslar []string
	for _, ad := range dalAnahtarlari(p.Dallar) {
		baslar = append(baslar, p.Dallar[ad])
	}
	for _, ad := range etiketAdlari(p.Etiketler) {
		baslar = append(baslar, p.Etiketler[ad].Kayit)
	}
	for _, h := range p.Uzaklar {
		baslar = append(baslar, h)
	}
	suslemeler := kayitSuslemeleri(p)
	var sb strings.Builder
	for _, g := range gunlukGrafigi(m.dataDir, p, baslar, grafikSiniri) {
		if g.hash == "" {
			sb.WriteString(g.cizgi + "\n")
			continue
		}
		satir := g.cizgi + " " + kisa7(g.hash)
		if s := suslemeler[g.hash]; len(s) > 0 {
			satir += " (" + strings.Join(s, ", ") + ")"
		}
		sb.WriteString(satir + " " + ilkSatirSafe(g.commit.Mesaj) + " · " + safe(g.commit.Yazar) + "\n")
	}
	if sb.Len() == 0 {
		return dil.T("Henüz kayıt yok.") + "\n"
	}
	return sb.String()
}

// grafigiAc, dal grafiğini açar.
func (m model) grafigiAc() model {
	m.grafik = m.grafikMetni()
	m.diffVP.SetContent(m.grafik)
	m.diffVP.GotoTop()
	m.notice = ""
	m.ekran = ekGrafik
	return m
}

func (m model) keyGrafik(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekGunluk
		return m, nil
	}
	var cmd tea.Cmd
	m.diffVP, cmd = m.diffVP.Update(msg)
	return m, cmd
}

func (m model) viewGrafik() (string, []ui.Hint) {
	return ui.S.Muted.Render(dil.T("Bütün dallar, etiketler ve üyelerden gelen uçlar")) + "\n\n" + m.diffVP.View() + "\n",
		[]ui.Hint{ui.H("↑↓", dil.T("kaydır")), ui.H("pgup/pgdn", dil.T("sayfa")), ui.H("esc", dil.T("günlük"))}
}

// kaydiUygulamayiSor, açık kaydı etkin dala uygulamak için onay ister.
func (m model) kaydiUygulamayiSor() model {
	k := m.kayit
	switch {
	case len(k.commit.Ebeveynler) > 1:
		m.notice, m.isErr = dil.T("birleştirme kayıtları uygulanamaz ya da tersine çevrilemez"), true
	case k.etkinDalda:
		m.notice, m.isErr = dil.T("Bu kayıt zaten etkin dalda."), true
	default:
		m.onayTip, m.onayGeriEkran = onayUygula, ekKayit
		m.ekran = ekOnay
	}
	return m
}

func kayitUygulaCmd(dataDir, projeID, hash, yazar string) tea.Cmd {
	return func() tea.Msg {
		b, err := kayitUygulaIslemi(dataDir, projeID, hash, yazar, false)
		return uygulamaSonucu{projeID: projeID, bilgi: b, err: err}
	}
}

// ─── Satır geçmişi ──────────────────────────────────────────────────────────

// blameYukle, açık dosyanın satır geçmişini okur.
func (m model) blameYukle() model {
	satirlar, err := satirGecmisi(m.dataDir, m.aktifProje.ID, m.gezgin.kayit, m.gezgin.dosya)
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m
	}
	m.gezgin.blame, m.gezgin.blameSatirlari = true, satirlar
	return m
}

// blameMetni, satır geçmişinin terminal görünümüdür.
func blameMetni(satirlar []satirSahibi) string {
	adW := 0
	for _, s := range satirlar {
		adW = max(adW, len([]rune(safe(s.Commit.Yazar))))
	}
	adW = min(adW, 16)
	w := len(fmt.Sprint(len(satirlar)))
	var sb strings.Builder
	for i, s := range satirlar {
		sb.WriteString(ui.S.Accent.Render(kisa7(s.Kayit)) + " " + ui.S.Name.Render(sutun(safe(s.Commit.Yazar), adW)) + " " +
			ui.S.Muted.Render(s.Commit.TS.Local().Format("2006-01-02")+fmt.Sprintf(" %*d ", w, i+1)) + safe(strings.ReplaceAll(s.Metin, "\t", "    ")) + "\n")
	}
	return sb.String()
}

// blameDegistir, dosya görünümünde içerik ile satır geçmişi arasında geçer.
func (m model) blameDegistir() model {
	if m.gezgin.dosyaHata != "" {
		return m
	}
	if m.gezgin.blame {
		m.gezgin.blame = false
		m.diffVP.SetContent(numaraliMetin(m.gezgin.icerik))
		return m
	}
	m = m.blameYukle()
	if m.gezgin.blame {
		m.diffVP.SetContent(blameMetni(m.gezgin.blameSatirlari))
	}
	return m
}

// ─── Masaüstü ───────────────────────────────────────────────────────────────

// gecmisAraclari, Geçmiş sekmesinin dal seçimi ve grafik düğmesidir.
func (m model) gecmisAraclari() []arayuz.Oge {
	var secenekler []arayuz.Secenek
	for _, d := range dalAnahtarlari(m.aktifProje.Dallar) {
		secenekler = append(secenekler, arayuz.Secenek{Deger: d, Etiket: "⎇ " + safe(d)})
	}
	return []arayuz.Oge{
		arayuz.Secim("gunlukDal", "", m.gunlukDali(), secenekler, arayuz.Aninda),
		arayuz.Dugme("grafikAc", dil.T("Grafik"), arayuz.Hayalet, arayuz.IleIkon("ag")),
	}
}

// grafikBolmesi, masaüstünde dal grafiğidir.
func (m model) grafikBolmesi() arayuz.Oge {
	return arayuz.Yigin(bolum(dil.T("Dal grafiği"), []arayuz.Oge{arayuz.Dugme("grafikKapat", dil.T("Kapat"), arayuz.Hayalet, arayuz.IleIkon("kapat"))},
		arayuz.Metin(dil.T("Bütün dallar, etiketler ve üyelerden gelen uçlar"), arayuz.Soluk),
		arayuz.Kod(m.grafik)))
}

// blameTablosu, masaüstünde dosyanın satır geçmişidir.
func (m model) blameTablosu() []arayuz.Oge {
	var satirlar []arayuz.TabloSatiri
	for i, s := range m.gezgin.blameSatirlari {
		if i >= blameSiniri {
			break
		}
		satirlar = append(satirlar, arayuz.TabloSatiri{ID: fmt.Sprint(i + 1), Hucreler: [][]arayuz.Parca{
			{{Metin: kisa7(s.Kayit), Stil: "kod"}}, {{Metin: safe(s.Commit.Yazar)}}, {{Metin: s.Commit.TS.Local().Format("02.01.2006"), Stil: "soluk"}},
			{{Metin: fmt.Sprint(i + 1), Stil: "soluk"}}, {{Metin: safe(s.Metin), Stil: "kod"}},
		}})
	}
	out := []arayuz.Oge{arayuz.Tablo("satirGecmisi", []arayuz.Sutun{{Baslik: dil.T("Kayıt")}, {Baslik: dil.T("Yazar")}, {Baslik: dil.T("Tarih")},
		{Baslik: dil.T("Satır"), Hizala: "son"}, {Baslik: dil.T("İçerik")}}, satirlar)}
	if n := len(m.gezgin.blameSatirlari) - blameSiniri; n > 0 {
		out = append(out, arayuz.Metin(dil.F("… %d satır daha", n), arayuz.Soluk))
	}
	return out
}

// gecmisOlayi, masaüstündeki geçmiş araçlarının olaylarıdır.
func (m model) gecmisOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch o.ID {
	case "gunlukDal":
		m.gunlukDal = o.Deger
		y, c := m.projeIsleminiCalistir("l")
		return y, c, true
	case "grafikAc":
		return m.grafigiAc(), nil, true
	case "grafikKapat":
		m.ekran = ekGunluk
		return m, nil, true
	case "uygula":
		m.ekran = ekKayit
		return m.kaydiUygulamayiSor(), nil, true
	case "gezginBlame":
		m.ekran = ekGezginDosya
		return m.blameDegistir(), nil, true
	}
	return m, nil, false
}
