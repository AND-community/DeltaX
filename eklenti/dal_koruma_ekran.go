package eklenti

// dal_koruma_ekran.go — dal korumasının terminaldeki ekranı (Dallar'da p)
// ve masaüstündeki diyaloğu. Kuralı yalnızca grubun kurucusu ya da bir
// yönetici değiştirir; diğer üyeler okur. Kaydedilen kural üye listesi
// güncellemesiyle bütün üyelere gider (bkz. dal_koruma.go).

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// korumaTaslagi, düzenlenen dal korumasıdır.
type korumaTaslagi struct {
	kural     DalKurali
	vardi     bool // dal zaten korumalıydı
	geriEkran ekran
}

// dalKorumasiniAc, dalın koruma ekranını açar. Korumasız dal için öneri:
// değişiklikler yalnızca istekle.
func (m model) dalKorumasiniAc(dal string) model {
	g := m.grup()
	k, ok := g.dalKurali(m.aktifProje.ID, dal)
	if !ok {
		k = DalKurali{Proje: m.aktifProje.ID, Dal: dal, Istek: true}
	}
	geri := m.ekran
	if geri == 0 || geri == ekDalKoruma {
		geri = ekDallar
	}
	m.koruma = korumaTaslagi{kural: k, vardi: ok, geriEkran: geri}
	m.notice = ""
	m.ekran = ekDalKoruma
	return m
}

func (m model) dalKorumaGeri() model {
	geri := m.koruma.geriEkran
	if geri == 0 || geri == ekDalKoruma {
		geri = ekDallar
	}
	m.ekran = geri
	if geri == ekDallar && m.aktifProje != nil && len(m.dallar) == 0 {
		m.dallar = dalAnahtarlari(m.aktifProje.Dallar)
		m.dalIdx = max0(indexOf(m.dallar, m.aktifProje.AktifDal))
		m.dalSon = map[string]LogGirdisi{}
		for _, d := range m.dallar {
			if k := gunlukAl(m.dataDir, m.aktifProje.ID, m.aktifProje.Dallar[d], 1); len(k) > 0 {
				m.dalSon[d] = k[0]
			}
		}
	}
	return m
}

// korumaYetkisi, kullanıcının dal korumasını değiştirip değiştiremeyeceğidir.
func (m model) korumaYetkisi() bool {
	g := m.grup()
	return g.yetkiliMi(m.identity.PeerID)
}

func (m model) keyDalKoruma(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := &m.koruma.kural
	yetkili := m.korumaYetkisi()
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.notice = ""
		m = m.dalKorumaGeri()
		return m, nil
	}
	if !yetkili {
		return m, nil
	}
	switch msg.String() {
	case "i":
		k.Istek = !k.istekZorunlu()
		if !k.Istek {
			k.Onay, k.Kontrol = 0, false
		}
	case "+", "=", "right", "l":
		if k.Onay < enCokOnay {
			k.Onay++
			k.Istek = true
		}
	case "-", "left", "h":
		if k.Onay > 0 {
			k.Onay--
		}
	case "c":
		k.Kontrol = !k.Kontrol
		if k.Kontrol {
			k.Istek = true
		}
	case "s":
		k.Imza = !k.Imza
	case "enter", "ctrl+s":
		return m.dalKorumasiniKaydet()
	case "x", "delete":
		if m.koruma.vardi {
			m.onayTip, m.onayGeriEkran = onayKorumaKaldir, ekDalKoruma
			m.ekran = ekOnay
		}
	}
	return m, nil
}

// dalKorumasiniKaydet, taslağı kaydeder ve üyelere yayar.
func (m model) dalKorumasiniKaydet() (tea.Model, tea.Cmd) {
	if m.aktifGrup == nil {
		return m, nil
	}
	g, err := dalKuraliKoy(m.dataDir, *m.aktifGrup, m.kendiUye(), m.koruma.kural)
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	*m.aktifGrup = g
	m.gruplar = gruplariListele(m.dataDir)
	m.webVeriRev++
	k, _ := g.dalKurali(m.aktifProje.ID, m.koruma.kural.Dal)
	m.notice, m.isErr = dil.F("⎇ %s dalı korumalı: %s", safe(k.Dal), dalKuraliMetni(k)), false
	m = m.dalKorumaGeri()
	return m, tea.Batch(rosterYayinCmd(m.client, g, m.kendiUye()), m.cihazHemenEsitle(false))
}

// dalKorumasiniKaldir, dalın korumasını kaldırır ve üyelere yayar.
func (m model) dalKorumasiniKaldir() (tea.Model, tea.Cmd) {
	if m.aktifGrup == nil {
		return m, nil
	}
	dal := m.koruma.kural.Dal
	g, err := dalKuraliKaldir(m.dataDir, *m.aktifGrup, m.kendiUye(), m.aktifProje.ID, dal)
	m = m.dalKorumaGeri()
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	*m.aktifGrup = g
	m.gruplar = gruplariListele(m.dataDir)
	m.webVeriRev++
	m.notice, m.isErr = dil.F("⎇ %s dalının koruması kaldırıldı.", safe(dal)), false
	return m, tea.Batch(rosterYayinCmd(m.client, g, m.kendiUye()), m.cihazHemenEsitle(false))
}

// korumaAciklamasi, koruma ekranının ve diyaloğunun açıklamasıdır.
func korumaAciklamasi() string {
	return dil.T("Korunan dal silinemez ve geçmişi yeniden yazılamaz. Kural grubun bütün üyelerine gider; her üye kendi bilgisayarında uygular.")
}

func (m model) viewDalKoruma(w int) (string, []ui.Hint) {
	k := m.koruma.kural
	var b strings.Builder
	b.WriteString(ui.S.Muted.Render(ui.Wrap(korumaAciklamasi(), ui.Measure(w))) + "\n\n")
	kutu := func(acik bool) string {
		if acik {
			return "[x] "
		}
		return "[ ] "
	}
	onay := dil.T("yok")
	if k.Onay > 0 {
		onay = strconv.Itoa(k.Onay)
	}
	satirlar := []struct{ tus, metin string }{
		{"i", kutu(k.istekZorunlu()) + dil.T("Değişiklikler yalnızca birleştirme isteğiyle girer")},
		{"+ -", "    " + dil.F("Gereken onay: %s", onay)},
		{"c", kutu(k.Kontrol) + dil.T("Birleşmeden önce kontroller geçmeli (.deltax/checks.json)")},
		{"s", kutu(k.Imza) + dil.T("Yalnızca grup üyelerinin imzaladığı kayıtlar")},
	}
	for _, s := range satirlar {
		b.WriteString("  " + ui.Wrap(s.metin, max(ui.Measure(w)-4, 20)) + "\n")
	}
	ipuclari := []ui.Hint{ui.H("esc", dil.T("geri"))}
	if !m.korumaYetkisi() {
		b.WriteString("\n" + ui.S.Muted.Render(ui.Wrap(dil.T("Dal korumasını yalnızca grubun kurucusu ya da bir yönetici değiştirebilir."), ui.Measure(w))) + "\n")
		return b.String(), ipuclari
	}
	ipuclari = []ui.Hint{ui.H("i", dil.T("istek")), ui.H("+ -", dil.T("onay")), ui.H("c", dil.T("kontroller")), ui.H("s", dil.T("imza")), ui.H("enter", dil.T("kaydet"))}
	if m.koruma.vardi {
		ipuclari = append(ipuclari, ui.H("x", dil.T("korumayı kaldır")))
	}
	return b.String(), append(ipuclari, ui.H("esc", dil.T("vazgeç")))
}

// dalKorumaDiyalogu, masaüstündeki koruma diyaloğudur.
func (m model) dalKorumaDiyalogu() *arayuz.Diyalog {
	k := m.koruma.kural
	baslik := dil.F("⎇ %s dalının koruması", safe(k.Dal))
	if !m.korumaYetkisi() {
		govde := arayuz.Yigin(arayuz.Metin(korumaAciklamasi(), arayuz.Soluk))
		if m.koruma.vardi {
			govde.Cocuklar = append(govde.Cocuklar, arayuz.Metin(dalKuraliMetni(k), arayuz.Kalin))
		}
		govde.Cocuklar = append(govde.Cocuklar, arayuz.Metin(dil.T("Dal korumasını yalnızca grubun kurucusu ya da bir yönetici değiştirebilir."), arayuz.Soluk))
		return &arayuz.Diyalog{ID: "dalKorumaD", Baslik: baslik, Govde: &govde, Dugmeler: []arayuz.Oge{arayuz.Dugme("vazgec", dil.T("Kapat"))}}
	}
	secenekler := []arayuz.Secenek{{Deger: "0", Etiket: dil.T("Onay gerekmez")}}
	for i := 1; i <= enCokOnay; i++ {
		secenekler = append(secenekler, arayuz.Secenek{Deger: strconv.Itoa(i), Etiket: strconv.Itoa(i)})
	}
	govde := arayuz.Yigin(
		arayuz.Form("dalKorumaFormu",
			arayuz.OnayKutusu("istek", dil.T("Değişiklikler yalnızca birleştirme isteğiyle girer"), k.istekZorunlu()),
			arayuz.Secim("onay", dil.T("Gereken onay"), strconv.Itoa(k.Onay), secenekler),
			arayuz.OnayKutusu("kontrol", dil.T("Birleşmeden önce kontroller geçmeli (.deltax/checks.json)"), k.Kontrol),
			arayuz.OnayKutusu("imza", dil.T("Yalnızca grup üyelerinin imzaladığı kayıtlar"), k.Imza)),
		arayuz.Metin(korumaAciklamasi(), arayuz.Soluk))
	dugmeler := []arayuz.Oge{vazgecDugmesi()}
	if m.koruma.vardi {
		dugmeler = append(dugmeler, arayuz.Dugme("dalKorumaKaldir", dil.T("Korumayı kaldır"), arayuz.Tehlikeli,
			arayuz.IleOnay(dil.T("Dalın koruması kaldırılsın mı?"), safe(k.Dal), dil.T("Kaldır"))))
	}
	dugmeler = append(dugmeler, arayuz.Dugme("tamam", dil.T("Kaydet"), arayuz.Birincil, arayuz.Gonderir))
	return &arayuz.Diyalog{ID: "dalKorumaD", Baslik: baslik, Govde: &govde, Dugmeler: dugmeler}
}

// dalKorumaOlayi, masaüstündeki koruma olaylarıdır.
func (m model) dalKorumaOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch o.ID {
	case "dalKoruma":
		if o.Deger == "" {
			return m, nil, true
		}
		return m.dalKorumasiniAc(o.Deger), nil, true
	case "dalKorumaFormu":
		if m.ekran != ekDalKoruma {
			return m, nil, true
		}
		onay, _ := strconv.Atoi(o.Degerler["onay"])
		m.koruma.kural.Onay = min(max(onay, 0), enCokOnay)
		m.koruma.kural.Kontrol = o.Degerler["kontrol"] == "1"
		m.koruma.kural.Istek = o.Degerler["istek"] == "1" || m.koruma.kural.Onay > 0 || m.koruma.kural.Kontrol
		m.koruma.kural.Imza = o.Degerler["imza"] == "1"
		yeni, cmd := m.dalKorumasiniKaydet()
		return yeni, cmd, true
	case "dalKorumaKaldir":
		if m.ekran != ekDalKoruma {
			return m, nil, true
		}
		yeni, cmd := m.dalKorumasiniKaldir()
		return yeni, cmd, true
	}
	return m, nil, false
}
