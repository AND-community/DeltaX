package eklenti

// istek_yontem_ekran.go — isteği birleştirmeden önce birleştirme yönteminin
// seçildiği ekran (terminal) ve pencere (masaüstü); bkz. istek_yontem.go.
// Son seçilen yöntem hatırlanır.

import (
	"slices"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"

	tea "github.com/charmbracelet/bubbletea"
)

// istekYonteminiAc, açık isteğin birleştirme yöntemi seçimini açar.
func (m model) istekYonteminiAc(k Konu) model {
	if m.pending || m.aktifProje == nil {
		return m
	}
	if k.Durum != durumAcik {
		m.notice, m.isErr = dil.T("yalnızca açık bir istek birleştirilebilir"), true
		return m
	}
	if m.aktifProje.AktifDal != k.HedefDal {
		m.notice, m.isErr = dil.F("Birleştirmek için önce isteğin hedef dalına geç: %s", safe(k.HedefDal)), true
		return m
	}
	m.sorun.yontemIdx = max(slices.Index(istekYontemleri, m.sorun.yontem), 0)
	m.notice = ""
	m.ekran = ekIstekYontem
	return m
}

// yontemKullanilirMi, yöntemin açık istek için seçilebildiğidir; değilse
// nedeni döner. Dallar diskten okunur: modeldeki kopya, komut satırının ya da
// gelen bir uç birleştirmesinin değiştirdiği dalı henüz bilmeyebilir.
func (m model) yontemKullanilirMi(k Konu, y istekYontemi) (bool, string) {
	if y != yontemIleri || m.aktifProje == nil {
		return true, ""
	}
	p, err := projeOku(m.dataDir, m.aktifProje.ID)
	if err != nil {
		p = *m.aktifProje
	}
	if !istekIleriSarilirMi(m.dataDir, p, k) {
		return false, dil.F("%s dalında isteğin kaynağında olmayan kayıtlar var", safe(k.HedefDal))
	}
	return true, ""
}

// yontemleBirlestir, açık isteği adı verilen yöntemle birleştirir.
func (m model) yontemleBirlestir(ad string) (tea.Model, tea.Cmd) {
	k, ok := m.acikSorun()
	if !ok || k.Tur != olayIstek {
		return m, nil
	}
	y, err := istekYontemiAyristir(ad)
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	if kullanilir, neden := m.yontemKullanilirMi(k, y); !kullanilir {
		m.notice, m.isErr = dil.F("İleri sarılamaz: %s", neden), true
		return m, nil
	}
	m.sorun.yontem = y
	m.ekran = ekIstek
	return m.istegiBirlestir(k, y)
}

func (m model) keyIstekYontem(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekIstek
		return m, nil
	case "up", "k":
		if m.sorun.yontemIdx > 0 {
			m.sorun.yontemIdx--
		}
	case "down", "j":
		if m.sorun.yontemIdx < len(istekYontemleri)-1 {
			m.sorun.yontemIdx++
		}
	case "enter":
		return m.yontemleBirlestir(string(istekYontemleri[m.sorun.yontemIdx]))
	}
	return m, nil
}

func (m model) viewIstekYontem(w int) (string, []ui.Hint) {
	k, ok := m.acikSorun()
	if !ok {
		return "", []ui.Hint{ui.H("esc", dil.T("geri"))}
	}
	var b strings.Builder
	b.WriteString(ui.S.Muted.Render(ui.Wrap(dil.F("%s isteği ⎇ %s dalına nasıl girsin?", konuNo(k.ID), safe(k.HedefDal)), ui.Measure(w))) + "\n\n")
	for i, y := range istekYontemleri {
		ad := ui.Seg{Text: y.adi(), Bold: true}
		kullanilir, neden := m.yontemKullanilirMi(k, y)
		if !kullanilir {
			ad = ui.Seg{Text: y.adi(), Color: ui.P.Muted}
		}
		b.WriteString(ui.Row(w, i == m.sorun.yontemIdx, ad) + "\n")
		aciklama := y.aciklamasi()
		if !kullanilir {
			aciklama = neden
		}
		for _, s := range strings.Split(ui.Wrap(aciklama, max(ui.Measure(w)-4, 20)), "\n") {
			b.WriteString("    " + ui.S.Muted.Render(s) + "\n")
		}
	}
	return b.String(), []ui.Hint{ui.H("↑↓", dil.T("seç")), ui.H("enter", dil.T("birleştir")), ui.H("esc", dil.T("geri"))}
}

// istekYontemDiyalogu, masaüstündeki yöntem seçimi penceresidir.
func (m model) istekYontemDiyalogu() *arayuz.Diyalog {
	k, ok := m.acikSorun()
	if !ok {
		return nil
	}
	var secenekler []arayuz.Secenek
	govde := arayuz.Yigin()
	for _, y := range istekYontemleri {
		kullanilir, neden := m.yontemKullanilirMi(k, y)
		if kullanilir {
			secenekler = append(secenekler, arayuz.Secenek{Deger: string(y), Etiket: y.adi()})
			govde.Cocuklar = append(govde.Cocuklar, arayuz.Metin(y.adi()+": "+y.aciklamasi(), arayuz.Soluk))
		} else {
			govde.Cocuklar = append(govde.Cocuklar, arayuz.Metin(y.adi()+": "+neden, arayuz.Soluk))
		}
	}
	secili := string(istekYontemleri[min(max(m.sorun.yontemIdx, 0), len(istekYontemleri)-1)])
	if !slices.ContainsFunc(secenekler, func(s arayuz.Secenek) bool { return s.Deger == secili }) {
		secili = string(yontemKayit)
	}
	govde.Cocuklar = append([]arayuz.Oge{arayuz.Form("istekYontemFormu",
		arayuz.Secim("yontem", dil.T("Birleştirme yöntemi"), secili, secenekler))}, govde.Cocuklar...)
	return &arayuz.Diyalog{
		ID:       "istekYontemD",
		Baslik:   dil.F("%s isteğini birleştir", konuNo(k.ID)),
		Govde:    &govde,
		Dugmeler: []arayuz.Oge{vazgecDugmesi(), arayuz.Dugme("tamam", dil.T("Birleştir"), arayuz.Birincil, arayuz.Gonderir)},
	}
}
