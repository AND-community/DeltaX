package eklenti

// konu_etiket_ekran.go — etiket ve atamaların (bkz. konu_etiket.go)
// ekranları: listelerde süzgeç (terminalde e: etiket, b: bana atananlar),
// ayrıntıda e ile etiket formu (ekKonuEtiket) ve a ile kendini atama;
// masaüstünde süzgeç seçimleri ve ayrıntıda etiket/atama formu.

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// suzgec, verilen türün liste süzgecidir.
func (m model) suzgec(tur string) konuSuzgeci {
	if tur == olayIstek {
		return m.sorun.istekSuzgec
	}
	return m.sorun.sorunSuzgec
}

func (m model) suzgecAyarla(tur string, s konuSuzgeci) model {
	if tur == olayIstek {
		m.sorun.istekSuzgec, m.sorun.istekIdx = s, 0
	} else {
		m.sorun.sorunSuzgec, m.sorun.idx = s, 0
	}
	return m
}

// suzgecTusu, listelerde e (sonraki etiket) ve b (bana atananlar) tuşlarıdır;
// tuş süzgece ait değilse false döner.
func (m model) suzgecTusu(tur, tus string) (model, bool) {
	s := m.suzgec(tur)
	switch tus {
	case "e":
		etiketler := append([]string{""}, kullanilanEtiketler(m.sorun.konular, tur)...)
		i := slices.Index(etiketler, s.etiket)
		s.etiket = etiketler[(i+1)%len(etiketler)]
	case "b":
		s.bana = !s.bana
	default:
		return m, false
	}
	return m.suzgecAyarla(tur, s), true
}

// suzgecSatiri, etkin süzgecin terminaldeki açıklamasıdır (yoksa boş).
func (m model) suzgecSatiri(tur string) string {
	s := m.suzgec(tur)
	var parca []string
	if s.etiket != "" {
		parca = append(parca, "["+safe(s.etiket)+"]")
	}
	if s.bana {
		parca = append(parca, dil.T("bana atananlar"))
	}
	if len(parca) == 0 {
		return ""
	}
	return ui.S.Warning.Render(dil.F("Süzgeç: %s", strings.Join(parca, " · "))) + ui.S.Muted.Render("  "+dil.T("(e: etiket, b: bana atananlar)")) + "\n\n"
}

// konuEtiketSegleri, liste satırındaki etiket ve atanan parçalarıdır.
func (m model) konuEtiketSegleri(k Konu) []ui.Seg {
	var segs []ui.Seg
	for _, e := range k.Etiketler {
		segs = append(segs, ui.Seg{Text: "  [" + safe(e) + "]", Color: ui.P.Badge, Fixed: true})
	}
	if len(k.Atananlar) > 0 {
		segs = append(segs, ui.Seg{Text: "  → " + safe(atananAdlari(m.grup(), k.Atananlar)), Color: ui.P.Name, Fixed: true})
	}
	return segs
}

// konuEtiketSatiri, ayrıntı ekranındaki etiket ve atanan satırıdır (yoksa boş).
func (m model) konuEtiketSatiri(k Konu) string {
	var parca []string
	for _, e := range k.Etiketler {
		parca = append(parca, ui.S.Badge.Render("["+safe(e)+"]"))
	}
	if len(k.Atananlar) > 0 {
		parca = append(parca, ui.S.Name.Render("→ "+safe(atananAdlari(m.grup(), k.Atananlar))))
	}
	return strings.Join(parca, " ")
}

// ─── Ayrıntı: etiket formu ve kendini atama ─────────────────────────────────

func (m model) konuEtiketFormunuAc(k Konu) model {
	m.sorun.etiketlerIn.SetValue(strings.Join(k.Etiketler, ", "))
	m.sorun.etiketlerIn.CursorEnd()
	m.sorun.etiketlerIn.Focus()
	m.notice = ""
	m.ekran = ekKonuEtiket
	return m
}

func (m model) keyKonuEtiket(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k, ok := m.acikSorun()
	if !ok {
		m.ekran = ekProjePaneli
		return m, nil
	}
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.ekran = konuEkrani(k)
		return m, nil
	case "enter":
		return m.konuBilgisiniKaydet(k, m.sorun.etiketlerIn.Value(), k.Atananlar)
	}
	var cmd tea.Cmd
	m.sorun.etiketlerIn, cmd = m.sorun.etiketlerIn.Update(msg)
	return m, cmd
}

// beniAta, beni konuya atar ya da atamamı kaldırır.
func (m model) beniAta(k Konu) (tea.Model, tea.Cmd) {
	atananlar := slices.Clone(k.Atananlar)
	if i := slices.Index(atananlar, m.identity.PeerID); i >= 0 {
		atananlar = slices.Delete(atananlar, i, i+1)
	} else {
		atananlar = append(atananlar, m.identity.PeerID)
	}
	return m.konuBilgisiniKaydet(k, strings.Join(k.Etiketler, ","), atananlar)
}

// konuBilgisiniKaydet, konunun etiketlerini ve atananlarını (değiştiyse)
// yazar (iki arayüzde ortak).
func (m model) konuBilgisiniKaydet(k Konu, etiketMetni string, atananlar []string) (tea.Model, tea.Cmd) {
	if m.aktifProje == nil {
		return m, nil
	}
	etiketler, err := konuEtiketleriniAyristir(etiketMetni)
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	degisti := false
	if !slices.Equal(etiketler, k.Etiketler) {
		if _, err := konuyaEtiketKoy(m.dataDir, m.aktifProje.ID, m.grup(), k, etiketler, m.kendiUye()); err != nil {
			m.notice, m.isErr = describeErr(err), true
			return m, nil
		}
		degisti = true
	}
	if !slices.Equal(atananlar, k.Atananlar) {
		if _, err := konuyuAta(m.dataDir, m.aktifProje.ID, m.grup(), k, atananlar, m.kendiUye()); err != nil {
			m.notice, m.isErr = describeErr(err), true
			return m, nil
		}
		degisti = true
	}
	m.ekran = konuEkrani(k)
	if !degisti {
		m.notice, m.isErr = dil.T("Değişiklik yok."), false
		return m, nil
	}
	m = m.konulariYukle()
	m.notice, m.isErr = dil.T("Etiketler ve atananlar kaydedildi."), false
	return m, m.olaylariYayCmd()
}

func (m model) viewKonuEtiket() (string, []ui.Hint) {
	k, _ := m.acikSorun()
	aciklama := dil.F("%s için etiketleri virgülle ayırarak yaz (ör. hata, öneri); boş bırakırsan etiketler kalkar.", konuNo(k.ID))
	if kullanilan := kullanilanEtiketler(m.sorun.konular, k.Tur); len(kullanilan) > 0 {
		aciklama += " " + dil.F("Kullanılanlar: %s", strings.Join(kullanilan, ", "))
	}
	return m.viewGirdi(safe(aciklama), m.sorun.etiketlerIn.View(), ui.H("enter", dil.T("kaydet")), ui.H("esc", dil.T("vazgeç")))
}

// ─── Masaüstü ───────────────────────────────────────────────────────────────

// suzgecAraclari, masaüstündeki liste süzgeçleridir.
func (m model) suzgecAraclari(tur string) []arayuz.Oge {
	s := m.suzgec(tur)
	secenekler := []arayuz.Secenek{{Deger: "", Etiket: dil.T("Tüm etiketler")}}
	for _, e := range kullanilanEtiketler(m.sorun.konular, tur) {
		secenekler = append(secenekler, arayuz.Secenek{Deger: e, Etiket: safe(e)})
	}
	bana := "herkes"
	if s.bana {
		bana = "bana"
	}
	return []arayuz.Oge{
		arayuz.Secim("konuEtiketFiltresi:"+tur, "", s.etiket, secenekler, arayuz.Aninda),
		arayuz.Secim("atamaFiltresi:"+tur, "", bana, []arayuz.Secenek{{Deger: "herkes", Etiket: dil.T("Herkes")}, {Deger: "bana", Etiket: dil.T("Bana atananlar")}}, arayuz.Aninda),
	}
}

// konuListeEtiketleri, masaüstü liste öğesine etiket rozetlerini ve atananları ekler.
func (m model) konuListeEtiketleri(o *arayuz.ListeOgesi, k Konu) {
	for _, e := range k.Etiketler {
		o.Rozetler = append(o.Rozetler, arayuz.Rozet{Metin: safe(e), Renk: "notr"})
	}
	if len(k.Atananlar) > 0 {
		o.Alt += " · → " + safe(atananAdlari(m.grup(), k.Atananlar))
	}
}

// konuBilgiFormu, masaüstünde ayrıntıdaki etiket ve atama formudur.
func (m model) konuBilgiFormu(k Konu) arayuz.Oge {
	g := m.grup()
	aciklama := dil.T("Virgülle ayır (ör. hata, öneri).")
	if kullanilan := kullanilanEtiketler(m.sorun.konular, k.Tur); len(kullanilan) > 0 {
		aciklama += " " + dil.F("Kullanılanlar: %s", strings.Join(kullanilan, ", "))
	}
	cocuklar := []arayuz.Oge{arayuz.Girdi("etiketler", dil.T("Etiketler"), strings.Join(k.Etiketler, ", "), arayuz.IleEnUzun(400),
		arayuz.IleAciklama(safe(aciklama)))}
	var kutular []arayuz.Oge
	for _, u := range g.Uyeler {
		kutular = append(kutular, arayuz.OnayKutusu("ata:"+u.PeerID, safe(m.uyeAdi(u.PeerID)), slices.Contains(k.Atananlar, u.PeerID)))
	}
	if len(kutular) > 0 {
		cocuklar = append(cocuklar, arayuz.Metin(dil.T("Atananlar"), arayuz.Soluk), arayuz.SatirOge(kutular...))
	}
	cocuklar = append(cocuklar, arayuz.SatirOge(arayuz.Dugme("konuBilgiKaydet", dil.T("Değişiklikleri kaydet"), arayuz.Gonderir, arayuz.IleIkon("tamam"), arayuz.DevreDisiIse(m.pending))))
	return arayuz.Form("konuBilgiFormu", cocuklar...)
}

// konuEtiketOlayi, masaüstündeki süzgeç ve etiket/atama olaylarıdır.
func (m model) konuEtiketOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch {
	case strings.HasPrefix(o.ID, "konuEtiketFiltresi:"):
		tur := strings.TrimPrefix(o.ID, "konuEtiketFiltresi:")
		s := m.suzgec(tur)
		s.etiket = o.Deger
		return m.suzgecAyarla(tur, s), nil, true
	case strings.HasPrefix(o.ID, "atamaFiltresi:"):
		tur := strings.TrimPrefix(o.ID, "atamaFiltresi:")
		s := m.suzgec(tur)
		s.bana = o.Deger == "bana"
		return m.suzgecAyarla(tur, s), nil, true
	case o.ID == "konuBilgiFormu":
		k, ok := m.acikSorun()
		if !ok {
			return m, nil, true
		}
		var atananlar []string
		for _, u := range m.grup().Uyeler {
			if o.Degerler["ata:"+u.PeerID] == "1" {
				atananlar = append(atananlar, u.PeerID)
			}
		}
		// Sıra konudaki sırayı korusun: yalnızca işaret değişince olay yazılsın.
		var sirali []string
		for _, p := range k.Atananlar {
			if slices.Contains(atananlar, p) {
				sirali = append(sirali, p)
			}
		}
		for _, p := range atananlar {
			if !slices.Contains(sirali, p) {
				sirali = append(sirali, p)
			}
		}
		y, c := m.konuBilgisiniKaydet(k, o.Degerler["etiketler"], sirali)
		return y, c, true
	}
	return m, nil, false
}
