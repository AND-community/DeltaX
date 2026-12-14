package eklenti

// etkinlik_ekran.go — projenin etkinlik sayfası (bkz. etkinlik.go).
// Terminalde tek kaydırılabilir sayfa (ekEtkinlik); masaüstünde Etkinlik
// sekmesi. Hesap arka planda yapılır.

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// etkinlikDurumu, etkinlik sayfasının durumudur.
type etkinlikDurumu struct {
	projeID string
	veri    *Etkinlik // nil: hesaplanıyor
	kaydir  int
}

type etkinlikSonucu struct {
	projeID string
	veri    Etkinlik
}

// etkinligiAc, etkinlik sayfasını açar ve hesabı arka planda başlatır.
func (m model) etkinligiAc() (model, tea.Cmd) {
	m.ekran = ekEtkinlik
	m.etkinlik.kaydir = 0
	if m.aktifProje == nil {
		return m, nil
	}
	if m.etkinlik.projeID != m.aktifProje.ID {
		m.etkinlik = etkinlikDurumu{projeID: m.aktifProje.ID}
	}
	dataDir, p, g := m.dataDir, *m.aktifProje, m.grup()
	return m, func() tea.Msg { return etkinlikSonucu{projeID: p.ID, veri: etkinlikHesapla(dataDir, p, g, simdi())} }
}

func (m model) etkinlikGeldi(msg etkinlikSonucu) (tea.Model, tea.Cmd) {
	if m.aktifProje != nil && msg.projeID == m.aktifProje.ID {
		v := msg.veri
		m.etkinlik.projeID, m.etkinlik.veri = msg.projeID, &v
	}
	return m, nil
}

func (m model) keyEtkinlik(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekProjePaneli
	case "up", "k":
		if m.etkinlik.kaydir > 0 {
			m.etkinlik.kaydir--
		}
	case "down", "j":
		if m.etkinlik.kaydir < len(m.etkinlikSatirlari(m.icW()))-m.govdeYuksekligi() {
			m.etkinlik.kaydir++
		}
	case "r":
		mm, cmd := m.etkinligiAc()
		return mm, cmd
	}
	return m, nil
}

// ─── Terminal görünümü ──────────────────────────────────────────────────────

func (m model) etkinlikSatirlari(w int) []string {
	e := m.etkinlik.veri
	if e == nil {
		return []string{ui.S.Muted.Render(dil.T("Etkinlik hesaplanıyor…"))}
	}
	var satirlar []string
	ozet := dil.F("Kayıt: %d · Katkıda bulunan: %d · Dal: %d · Etiket: %d · Sürüm: %d · Açık sorun: %d · Açık istek: %d",
		e.ToplamKayit, len(e.Katkilar), e.Dal, e.Etiket, e.Surum, e.AcikSorun, e.AcikIstek)
	for satir := range strings.SplitSeq(ui.Wrap(ozet, ui.Measure(w)), "\n") {
		satirlar = append(satirlar, ui.S.Bold.Render(satir))
	}
	if e.Sinirli {
		satirlar = append(satirlar, ui.S.Muted.Render(dil.F("(yalnızca en yeni %d kayıt sayıldı)", etkinlikKayitSiniri)))
	}
	satirlar = append(satirlar, "", ui.Section(dil.T("Katkıda bulunanlar")))
	var adlar []string
	for _, k := range e.Katkilar {
		adlar = append(adlar, safe(k.Ad)+" ✓")
	}
	adW := enGenis(adlar, 24)
	for _, k := range e.Katkilar {
		ad := safe(k.Ad)
		if k.Peer != "" {
			ad += " ✓"
		}
		satirlar = append(satirlar, ui.Truncate("  "+ui.S.Accent.Render(sutun(strconv.Itoa(k.Kayit), 6))+" "+ui.S.Name.Render(sutun(ad, adW))+
			ui.S.Muted.Render("  "+dil.F("%d dosya", k.Dosya)+" · "+goreliZaman(k.Son, simdi())), w))
	}
	satirlar = append(satirlar, "", ui.Section(dil.F("Son %d hafta", len(e.Haftalar))))
	enCok := 0
	for _, h := range e.Haftalar {
		enCok = max(enCok, h.Kayit)
	}
	cubukW := max(min(40, w-20), 5)
	for _, h := range e.Haftalar {
		satirlar = append(satirlar, "  "+ui.S.Muted.Render(h.Baslangic.Format("02.01"))+"  "+sutun(strconv.Itoa(h.Kayit), 4)+" "+ui.S.Accent.Render(cubuk(h.Kayit, enCok, cubukW)))
	}
	satirlar = append(satirlar, "", ui.Section(dil.T("Son etkinlik")))
	for _, a := range e.Akis {
		satirlar = append(satirlar, ui.Truncate("  "+ui.S.Muted.Render(sutun(goreliZaman(a.TS, simdi()), 14))+" "+safe(a.Metin), w))
	}
	return satirlar
}

func (m model) viewEtkinlik(w int) (string, []ui.Hint) {
	satirlar := m.etkinlikSatirlari(w)
	h := m.govdeYuksekligi()
	bas := min(m.etkinlik.kaydir, max(len(satirlar)-h, 0))
	son := min(bas+h, len(satirlar))
	return strings.Join(satirlar[bas:son], "\n") + "\n", []ui.Hint{ui.H("↑↓", dil.T("kaydır")), ui.H("r", dil.T("yenile")), ui.H("esc", dil.T("geri"))}
}

// ─── Masaüstü ───────────────────────────────────────────────────────────────

func (m model) etkinlikSekmesi() arayuz.Oge {
	e := m.etkinlik.veri
	if e == nil || m.aktifProje == nil || m.etkinlik.projeID != m.aktifProje.ID {
		return arayuz.Bos("bilgi", dil.T("Etkinlik hesaplanıyor…"), dil.T("Kayıtlar, katkıda bulunanlar ve son etkinlik birazdan burada."))
	}
	ozet := arayuz.Kart(arayuz.AnahtarDeger(
		arayuz.Cift{Anahtar: dil.T("Kayıt"), Deger: strconv.Itoa(e.ToplamKayit)},
		arayuz.Cift{Anahtar: dil.T("Katkıda bulunanlar"), Deger: strconv.Itoa(len(e.Katkilar))},
		arayuz.Cift{Anahtar: dil.T("Dallar"), Deger: strconv.Itoa(e.Dal)},
		arayuz.Cift{Anahtar: dil.T("Sürümler"), Deger: strconv.Itoa(e.Surum)},
		arayuz.Cift{Anahtar: dil.T("Açık sorunlar"), Deger: strconv.Itoa(e.AcikSorun)},
		arayuz.Cift{Anahtar: dil.T("Açık istekler"), Deger: strconv.Itoa(e.AcikIstek)},
	))
	if e.Sinirli {
		ozet.Cocuklar = append(ozet.Cocuklar, arayuz.Metin(dil.F("(yalnızca en yeni %d kayıt sayıldı)", etkinlikKayitSiniri), arayuz.Soluk))
	}
	var katkiSatirlari []arayuz.TabloSatiri
	for i, k := range e.Katkilar {
		ad := []arayuz.Parca{{Metin: safe(k.Ad)}}
		if k.Peer != "" {
			ad = append(ad, arayuz.Parca{Metin: "✓", Stil: "iyi"})
		}
		katkiSatirlari = append(katkiSatirlari, arayuz.TabloSatiri{ID: strconv.Itoa(i), Hucreler: [][]arayuz.Parca{
			ad, {{Metin: strconv.Itoa(k.Kayit)}}, {{Metin: strconv.Itoa(k.Dosya)}},
			{{Metin: k.Ilk.Local().Format("02.01.2006"), Stil: "soluk"}}, {{Metin: k.Son.Local().Format("02.01.2006"), Stil: "soluk"}},
		}})
	}
	katkilar := arayuz.Tablo("katkilar", []arayuz.Sutun{{Baslik: dil.T("Ad")}, {Baslik: dil.T("Kayıt"), Hizala: "son"}, {Baslik: dil.T("Dosya"), Hizala: "son"},
		{Baslik: dil.T("İlk kayıt")}, {Baslik: dil.T("Son kayıt")}}, katkiSatirlari, arayuz.IleBos(dil.T("Henüz kayıt yok.")))
	enCok := 0
	for _, h := range e.Haftalar {
		enCok = max(enCok, h.Kayit)
	}
	var haftaSatirlari []arayuz.TabloSatiri
	for i, h := range e.Haftalar {
		haftaSatirlari = append(haftaSatirlari, arayuz.TabloSatiri{ID: strconv.Itoa(i), Hucreler: [][]arayuz.Parca{
			{{Metin: h.Baslangic.Format("02.01.2006"), Stil: "soluk"}}, {{Metin: strconv.Itoa(h.Kayit)}}, {{Metin: cubuk(h.Kayit, enCok, 30), Stil: "vurgu"}},
		}})
	}
	haftalar := arayuz.Tablo("haftalar", []arayuz.Sutun{{Baslik: dil.T("Hafta")}, {Baslik: dil.T("Kayıt"), Hizala: "son"}, {Baslik: ""}}, haftaSatirlari)
	var akis []arayuz.ListeOgesi
	ikonlar := map[string]string{"kayit": "kod", olaySorun: "uyari", olayIstek: "yanitla", olaySurum: "yildiz"}
	for i, a := range e.Akis {
		akis = append(akis, arayuz.ListeOgesi{ID: strconv.Itoa(i), Baslik: safe(a.Metin), Ikon: ikonlar[a.Tur], Sag: a.TS.Local().Format(zamanBicimi)})
	}
	// Tablolar geniş: sayfa tam genişlikte tek sütundur.
	return arayuz.Yigin(ozet,
		bolum(dil.T("Katkıda bulunanlar"), []arayuz.Oge{arayuz.Dugme("etkinlikYenile", dil.T("Yenile"), arayuz.Hayalet, arayuz.IleIkon("yenile"))}, katkilar),
		bolum(dil.F("Son %d hafta", len(e.Haftalar)), nil, haftalar),
		bolum(dil.T("Son etkinlik"), nil, arayuz.Liste("etkinlikAkisi", akis, arayuz.IleBos(dil.T("Henüz etkinlik yok.")))))
}

// etkinlikOlayi, masaüstündeki etkinlik olaylarıdır; işlenmediyse false döner.
func (m model) etkinlikOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch o.ID {
	case "etkinlikYenile":
		mm, cmd := m.etkinligiAc()
		return mm, cmd, true
	case "etkinlikAkisi":
		return m, nil, true // akış satırları yalnızca bilgi
	}
	return m, nil, false
}
