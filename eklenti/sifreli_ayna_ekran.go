package eklenti

// sifreli_ayna_ekran.go — şifreli aynanın ekranları. Terminalde: grup
// panelinde a (Şifreli aynalar: listele, eşitle, ekle, kaldır, sıfırla) ve
// ana menüde Şifreli ayna (bu düğümün barındırdığı gruplar ve gelen
// istekler). Masaüstünde: grup görünümünde Şifreli aynalar bölümü ve giriş
// görünümünde barındırma bölümü.

import (
	"slices"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/pluginapi"
	"github.com/lucian95511/and/ui"
)

// saAynaSatiri, bir aynanın ekrandaki özetidir.
type saAynaSatiri struct {
	peer, ad, durum, stil, kullanim, son string
	bekliyor                             bool // istek gönderildi, yanıt bekleniyor
}

// saSatirlari, etkin grubun aynaları ve (yetkiliyse) yanıt bekleyen
// istekleridir.
func (m model) saSatirlari() []saAynaSatiri {
	g := m.aktifGrup
	if g == nil || m.sa == nil {
		return nil
	}
	an := simdi()
	var out []saAynaSatiri
	for _, a := range g.Aynalar {
		b := m.sa.ist.Baglantilar[saAnahtar(g.ID, a.PeerID)]
		s := saAynaSatiri{peer: a.PeerID, ad: m.aynaAdi(*g, a.PeerID)}
		s.durum, s.stil = saDurumMetni(b, m.erisilebilir(a.PeerID, b, an))
		if b != nil {
			if b.Kota > 0 || b.Kullanilan > 0 {
				s.kullanim = saKullanimMetni(b.Kullanilan, b.Kota)
			}
			son := b.SonAlim
			if b.SonYanit.After(son) {
				son = b.SonYanit
			}
			if !son.IsZero() {
				s.son = goreliZaman(son, an)
			}
			if n := len(b.Bekleyen); n > 0 && s.stil != "hata" {
				s.durum += " · " + dil.F("%d gönderim bekliyor", n)
			}
		}
		out = append(out, s)
	}
	if g.yetkiliMi(m.identity.PeerID) {
		var bekleyenler []string
		for k := range m.sa.ist.Istekler {
			if grup, peer, ok := strings.Cut(k, "/"); ok && grup == g.ID && !g.aynaMi(peer) {
				bekleyenler = append(bekleyenler, peer)
			}
		}
		sort.Strings(bekleyenler)
		for _, p := range bekleyenler {
			out = append(out, saAynaSatiri{peer: p, ad: kisaPeer(p), durum: dil.T("yanıt bekleniyor"), stil: "soluk", bekliyor: true})
		}
	}
	return out
}

func saRengi(stil string) lipgloss.TerminalColor {
	switch stil {
	case "iyi":
		return ui.P.Success
	case "uyari":
		return ui.P.Warning
	case "hata":
		return ui.P.Error
	}
	return ui.P.Muted
}

// seciliAyna, aynalar ekranında seçili aynadır (bekleyen istekler seçilemez).
func (m model) seciliAyna() (string, bool) {
	if m.aktifGrup == nil || m.sa == nil || m.sa.idx < 0 || m.sa.idx >= len(m.aktifGrup.Aynalar) {
		return "", false
	}
	return m.aktifGrup.Aynalar[m.sa.idx].PeerID, true
}

// aynaOnerileri, ayna olarak eklenebilecek bağlı AND düğümleridir (kendisi,
// üyeler ve zaten ayna olanlar hariç).
func (m model) aynaOnerileri() []pluginapi.PeerInfo {
	var out []pluginapi.PeerInfo
	for _, p := range m.esler {
		if p.AND && p.PeerID != m.identity.PeerID && m.aktifGrup != nil && !m.aktifGrup.uyeMi(p.PeerID) && !m.aktifGrup.aynaMi(p.PeerID) {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PeerID < out[j].PeerID })
	return out
}

// ─── Terminal: grubun aynaları ──────────────────────────────────────────────

func (m model) aynalariAc() model {
	m.sa.idx = 0
	m.notice = ""
	m.ekran = ekSifreliAynalar
	return m
}

func (m model) viewSifreliAynalar(w int) (string, []ui.Hint) {
	g := m.aktifGrup
	yetkili := g.yetkiliMi(m.identity.PeerID)
	var b strings.Builder
	b.WriteString(ui.S.Muted.Render(ui.Wrap(dil.T("Şifreli ayna, sürekli açık duran bir DeltaX'tir: grubun şifreli paketlerini saklar ve sonradan açılan üyelere iletir. Grup anahtarını bilmez, içerik göremez; gönderirken değişikliklerin oraya da bırakılır."), ui.Measure(w))) + "\n\n")
	if !m.saHazir() {
		b.WriteString(ui.Notice(ui.KindWarning, ui.Truncate(m.saKapaliMetni(), w-4)) + "\n\n")
	}
	satirlar := m.saSatirlari()
	b.WriteString(ui.Section(dil.F("Şifreli aynalar (%d)", len(g.Aynalar))) + "\n")
	if len(satirlar) == 0 {
		metin := dil.T("Bu grubun şifreli aynası yok. Kurucu ya da bir yönetici ekleyebilir.")
		if yetkili {
			metin = dil.T("Bu grubun şifreli aynası yok. n ile sürekli açık duran bir DeltaX'i (kendi sunucun, bir arkadaşının bilgisayarı) ayna olarak ekle.")
		}
		b.WriteString(ui.S.Muted.Render(ui.Wrap(metin, ui.Measure(w))) + "\n")
	}
	var adlar []string
	for _, s := range satirlar {
		adlar = append(adlar, s.ad)
	}
	adW := enGenis(adlar, 24)
	for i, s := range satirlar {
		segs := []ui.Seg{{Text: sutun(s.ad, adW), Bold: !s.bekliyor}, {Text: "  " + s.durum, Color: saRengi(s.stil)}}
		if s.kullanim != "" {
			segs = append(segs, ui.M("  · "+s.kullanim))
		}
		if s.son != "" {
			segs = append(segs, ui.M("  · "+s.son))
		}
		b.WriteString(ui.Row(w, i == m.sa.idx && !s.bekliyor, segs...) + "\n")
	}
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("seç"))}
	if len(g.Aynalar) > 0 {
		ipuclari = append(ipuclari, ui.H("e", dil.T("eşitle")))
	}
	if yetkili {
		ipuclari = append(ipuclari, ui.H("n", dil.T("ayna ekle")))
		if len(g.Aynalar) > 0 {
			ipuclari = append(ipuclari, ui.H("x", dil.T("kaldır")), ui.H("r", dil.T("sıfırla")))
		}
	}
	return b.String(), append(ipuclari, ui.H("esc", dil.T("geri")))
}

func (m model) keySifreliAynalar(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	g := m.aktifGrup
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekGrupPaneli
	case "up", "k":
		if m.sa.idx > 0 {
			m.sa.idx--
		}
	case "down", "j":
		if m.sa.idx < len(g.Aynalar)-1 {
			m.sa.idx++
		}
	case "e", "E":
		return m.aynalarlaEsitle()
	case "n", "N":
		if !g.yetkiliMi(m.identity.PeerID) {
			m.notice, m.isErr = dil.T("Şifreli aynayı yalnızca kurucu ya da bir yönetici ekleyebilir."), true
			return m, nil
		}
		m.sa.ekleIn.SetValue("")
		m.sa.ekleIn.Focus()
		m.sa.oneriIdx = -1
		m.sa.ekleGeri = ekSifreliAynalar
		m.notice = ""
		m.ekran = ekAynaEkle
		return m, peersPollCmd(m.client)
	case "x", "X", "r", "R":
		peer, ok := m.seciliAyna()
		if !ok || !g.yetkiliMi(m.identity.PeerID) {
			return m, nil
		}
		m.sa.secili = peer
		m.onayTip = onayAynaKaldir
		if k := msg.String(); k == "r" || k == "R" {
			m.onayTip = onayAynaSifirla
		}
		m.onayGeriEkran = ekSifreliAynalar
		m.notice = ""
		m.ekran = ekOnay
	}
	return m, nil
}

// ─── Terminal: ayna ekle ────────────────────────────────────────────────────

func (m model) viewAynaEkle(w int) (string, []ui.Hint) {
	var b strings.Builder
	b.WriteString(ui.S.Muted.Render(ui.Wrap(dil.T("Ayna olacak düğümün Peer ID'sini yaz. Ayna sahibi isteği kabul edince gruba eklenir. Ayna grubun adını, üyelerin Peer ID'lerini ve paketlerin boyutunu görür; içeriği göremez."), ui.Measure(w))) + "\n\n")
	b.WriteString(stBorder.Render(m.sa.ekleIn.View()) + "\n\n")
	oneriler := m.aynaOnerileri()
	b.WriteString(ui.Section(dil.T("Bağlı AND düğümleri")) + "\n")
	if len(oneriler) == 0 {
		b.WriteString(ui.S.Muted.Render(ui.Wrap(dil.T("Şu an önerilecek bağlı bir AND düğümü yok; Peer ID'yi elle yaz."), ui.Measure(w))) + "\n")
	}
	for i, p := range oneriler {
		b.WriteString(ui.Row(w, i == m.sa.oneriIdx, ui.T(safe(p.PeerID))) + "\n")
	}
	ipuclari := []ui.Hint{ui.H("enter", dil.T("istek gönder")), ui.H("esc", dil.T("vazgeç"))}
	if len(oneriler) > 0 {
		ipuclari = append([]ui.Hint{ui.H("↑↓", dil.T("öneriden seç"))}, ipuclari...)
	}
	return b.String(), ipuclari
}

func (m model) keyAynaEkle(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.ekran = ekSifreliAynalar
		if m.sa.ekleGeri == ekGrupPaneli {
			m.ekran = ekGrupPaneli
		}
		return m, nil
	case "up", "down":
		oneriler := m.aynaOnerileri()
		if len(oneriler) == 0 {
			return m, nil
		}
		if msg.String() == "down" {
			m.sa.oneriIdx = (m.sa.oneriIdx + 1) % len(oneriler)
		} else {
			m.sa.oneriIdx = (m.sa.oneriIdx - 1 + len(oneriler)) % len(oneriler)
		}
		m.sa.ekleIn.SetValue(oneriler[m.sa.oneriIdx].PeerID)
		m.sa.ekleIn.CursorEnd()
		return m, nil
	case "enter", "ctrl+s":
		return m.aynaEkle(m.sa.ekleIn.Value())
	}
	var cmd tea.Cmd
	m.sa.ekleIn, cmd = m.sa.ekleIn.Update(msg)
	return m, cmd
}

// ─── Terminal: barındırma (aynanın tarafı) ──────────────────────────────────

func (m model) barindirmayiAc() model {
	an := simdi()
	m.sa.gelen = aynaIstekleriOku(m.dataDir, an)
	m.sa.barindirilan = barindirilanlar(m.dataDir)
	m.sa.bIdx = 0
	m.notice = ""
	m.ekran = ekAynaBarindir
	return m
}

func (m model) viewAynaBarindir(w int) (string, []ui.Hint) {
	var b strings.Builder
	b.WriteString(ui.S.Muted.Render(ui.Wrap(dil.T("Sürekli açık duran DeltaX'in başka grupların şifreli aynası olabilir: şifreli paketlerini saklar ve üyelerine iletir, içeriklerini göremez. Bir grubun aynası olmak için Peer ID'ni grubun kurucusuna ver."), ui.Measure(w))) + "\n\n")
	b.WriteString(ui.KV(lipgloss.Width(dil.T("Peer ID"))+2, dil.T("Peer ID"), ui.Truncate(m.identity.PeerID, max(w-lipgloss.Width(dil.T("Peer ID"))-2, 10))) + "\n\n")
	if !m.saHazir() {
		b.WriteString(ui.Notice(ui.KindWarning, ui.Truncate(m.saKapaliMetni(), w-4)) + "\n\n")
	}
	an := simdi()
	b.WriteString(ui.Section(dil.F("Gelen istekler (%d)", len(m.sa.gelen))) + "\n")
	if len(m.sa.gelen) == 0 {
		b.WriteString(ui.S.Muted.Render(dil.T("Bekleyen istek yok.")) + "\n")
	}
	for i, ist := range m.sa.gelen {
		kim := ist.IsteyenAd
		if kim == "" {
			kim = kisaPeer(ist.Isteyen)
		}
		b.WriteString(ui.Row(w, i == m.sa.bIdx, ui.Seg{Text: safe(ist.Ad), Bold: true},
			ui.M(dil.F("  isteyen: %s · %d üye · %s", safe(kim), len(ist.Uyeler), goreliZaman(ist.Zaman, an)))) + "\n")
	}
	b.WriteString("\n" + ui.Section(dil.F("Barındırdığın gruplar (%d)", len(m.sa.barindirilan))) + "\n")
	if len(m.sa.barindirilan) == 0 {
		b.WriteString(ui.S.Muted.Render(dil.T("Henüz bir grubun aynası değilsin.")) + "\n")
	}
	for i, g := range m.sa.barindirilan {
		segs := []ui.Seg{{Text: safe(g.Ad), Bold: true}, ui.M("  " + dil.F("%d üye", len(g.Uyeler)) + " · " + saKullanimMetni(g.Kullanilan, g.Kota))}
		if g.Kullanilan >= g.Kota {
			segs = append(segs, ui.Seg{Text: "  " + dil.T("dolu"), Color: ui.P.Warning, Fixed: true})
		}
		if !g.SonEtkinlik.IsZero() {
			segs = append(segs, ui.M("  · "+goreliZaman(g.SonEtkinlik, an)))
		}
		b.WriteString(ui.Row(w, len(m.sa.gelen)+i == m.sa.bIdx, segs...) + "\n")
	}
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("seç"))}
	switch {
	case m.sa.bIdx < len(m.sa.gelen):
		ipuclari = append(ipuclari, ui.H("y", dil.T("kabul et")), ui.H("n", dil.T("reddet")))
	case m.sa.bIdx < len(m.sa.gelen)+len(m.sa.barindirilan):
		ipuclari = append(ipuclari, ui.H("x", dil.T("bırak")))
	}
	return b.String(), append(ipuclari, ui.H("esc", dil.T("geri")))
}

func (m model) keyAynaBarindir(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	toplam := len(m.sa.gelen) + len(m.sa.barindirilan)
	istekte := m.sa.bIdx < len(m.sa.gelen)
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.ekran = ekAnaMenu
	case "up", "k":
		if m.sa.bIdx > 0 {
			m.sa.bIdx--
		}
	case "down", "j":
		if m.sa.bIdx < toplam-1 {
			m.sa.bIdx++
		}
	case "y", "Y", "enter":
		if istekte {
			ist := m.sa.gelen[m.sa.bIdx]
			return m.barindirmayiKabulEt(ist.Grup, ist.Isteyen)
		}
	case "n", "N":
		if istekte {
			ist := m.sa.gelen[m.sa.bIdx]
			return m.barindirmayiReddet(ist.Grup, ist.Isteyen)
		}
	case "x", "X":
		if i := m.sa.bIdx - len(m.sa.gelen); !istekte && i >= 0 && i < len(m.sa.barindirilan) {
			m.sa.secili = m.sa.barindirilan[i].Grup
			m.onayTip = onayBarindirmaBirak
			m.onayGeriEkran = ekAynaBarindir
			m.notice = ""
			m.ekran = ekOnay
		}
	}
	return m, nil
}

// saOnayMetni, şifreli aynanın onaylarının başlığı ve satırlarıdır.
func (m model) saOnayMetni() (string, []string) {
	switch m.onayTip {
	case onayAynaKaldir:
		if m.aktifGrup == nil {
			return "", nil
		}
		return dil.T("Aynayı kaldır"), []string{dil.F("%s artık grubun şifreli aynası olmayacak.", m.aynaAdi(*m.aktifGrup, m.sa.secili)),
			dil.T("Sakladığı şifreli paketleri silmesi istenir; üyeler artık oradan almaz.")}
	case onayAynaSifirla:
		if m.aktifGrup == nil {
			return "", nil
		}
		return dil.T("Aynayı sıfırla"), []string{dil.F("%s grubun sakladığı bütün şifreli paketleri silecek.", m.aynaAdi(*m.aktifGrup, m.sa.secili)),
			dil.T("Üyeler bildiklerini kendiliğinden yeniden bırakır: ayna dolduğunda yer açar.")}
	case onayBarindirmaBirak:
		ad := m.sa.secili
		if b, err := barindirilanOku(m.dataDir, m.sa.secili); err == nil {
			ad = b.Ad
		}
		return dil.T("Barındırmayı bırak"), []string{dil.F("\"%s\" grubunun aynanda sakladığı her şey silinecek.", safe(ad)),
			dil.T("Grubun yetkililerine bildirilir; ayna gruptan çıkarılır.")}
	}
	return "", nil
}

// saOnaylandi, şifreli aynanın onaylanan işlemini yürütür.
func (m model) saOnaylandi() (tea.Model, tea.Cmd) {
	m.pending = false
	switch m.onayTip {
	case onayAynaKaldir:
		m.ekran = ekSifreliAynalar
		return m.aynaKaldir(m.sa.secili)
	case onayAynaSifirla:
		m.ekran = ekSifreliAynalar
		return m.aynaSifirla(m.sa.secili)
	case onayBarindirmaBirak:
		m.ekran = ekAynaBarindir
		return m.barindirmayiBirakOnayli(m.sa.secili)
	}
	return m, nil
}

// saGrupSatirlari, grup panelinin sağ sütunundaki aynalar bölümüdür.
func (m model) saGrupSatirlari(w int) string {
	g := m.aktifGrup
	if g == nil || len(g.Aynalar) == 0 || m.sa == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n" + ui.Section(dil.F("Şifreli aynalar (%d)", len(g.Aynalar))) + "\n")
	var satirlar []saAynaSatiri
	var adlar []string
	for _, s := range m.saSatirlari() {
		if !s.bekliyor {
			satirlar, adlar = append(satirlar, s), append(adlar, s.ad)
		}
	}
	adW := enGenis(adlar, 16)
	for _, s := range satirlar {
		b.WriteString(ui.Truncate(ui.S.Name.Render(sutun(s.ad, adW))+"  "+lipgloss.NewStyle().Foreground(saRengi(s.stil)).Render(s.durum), w) + "\n")
	}
	return b.String()
}

// barindirmaOzeti, ana menüdeki "Şifreli ayna" satırının açıklamasıdır.
func (m model) barindirmaOzeti() string {
	if m.sa == nil {
		return ""
	}
	if n := len(m.sa.gelen); n > 0 {
		return dil.F("%d ayna isteği bekliyor", n)
	}
	if n := len(m.sa.barindirilan); n > 0 {
		return dil.F("%d grubun şifreli paketlerini saklıyorsun", n)
	}
	return dil.T("başka grupların şifreli paketlerini sakla")
}

// ─── Masaüstü ───────────────────────────────────────────────────────────────

// aynalarBolumu, grup görünümündeki Şifreli aynalar bölümüdür.
func (m model) aynalarBolumu() arayuz.Oge {
	g := m.aktifGrup
	yetkili := g.yetkiliMi(m.identity.PeerID)
	var ogeler []arayuz.ListeOgesi
	for _, s := range m.saSatirlari() {
		o := arayuz.ListeOgesi{ID: s.peer, Baslik: s.ad, Alt: s.durum, Ikon: "kalkan", Sag: s.son}
		if s.kullanim != "" {
			o.Alt += " · " + s.kullanim
		}
		if s.bekliyor {
			o.Soluk = true
		} else if yetkili {
			o.Dugmeler = []arayuz.Oge{
				arayuz.Dugme("aynaSifirla", dil.T("Sıfırla"), arayuz.IleOnay(dil.T("Aynayı sıfırla"),
					dil.T("Ayna grubun sakladığı bütün şifreli paketleri silecek; üyeler bildiklerini kendiliğinden yeniden bırakır."), dil.T("Sıfırla"))),
				arayuz.Dugme("aynaKaldir", dil.T("Kaldır"), arayuz.Tehlikeli, arayuz.IleOnay(dil.T("Aynayı kaldır"),
					dil.T("Ayna gruptan çıkarılır ve sakladığı şifreli paketleri silmesi istenir."), dil.T("Kaldır"))),
			}
		}
		ogeler = append(ogeler, o)
	}
	var araclar []arayuz.Oge
	if len(g.Aynalar) > 0 {
		araclar = append(araclar, arayuz.Dugme("aynaEsitle", dil.T("Eşitle"), arayuz.Hayalet, arayuz.IleIkon("yenile")))
	}
	if yetkili {
		araclar = append(araclar, arayuz.Dugme("aynaEkle", dil.T("Ayna ekle"), arayuz.Hayalet, arayuz.IleIkon("arti")))
	}
	bos := dil.T("Bu grubun şifreli aynası yok.")
	return bolum(dil.T("Şifreli aynalar"), araclar,
		arayuz.Liste("aynalar", ogeler, arayuz.IleBos(bos)),
		arayuz.Metin(dil.T("Şifreli ayna, grubun şifreli paketlerini saklar ve sonradan açılan üyelere iletir; grup anahtarını bilmez, içerik göremez."), arayuz.Soluk, arayuz.IleBoyut("kucuk")))
}

// barindirmaBolumu, giriş görünümündeki barındırma bölümüdür (gösterilecek
// bir şey yoksa nil).
func (m model) barindirmaBolumu() *arayuz.Oge {
	if m.sa == nil || len(m.sa.gelen)+len(m.sa.barindirilan) == 0 {
		return nil
	}
	an := simdi()
	var cocuklar []arayuz.Oge
	if len(m.sa.gelen) > 0 {
		var ogeler []arayuz.ListeOgesi
		for _, ist := range m.sa.gelen {
			kim := ist.IsteyenAd
			if kim == "" {
				kim = kisaPeer(ist.Isteyen)
			}
			ogeler = append(ogeler, arayuz.ListeOgesi{ID: ist.Grup + "/" + ist.Isteyen, Baslik: safe(ist.Ad), Ikon: "kalkan",
				Alt: dil.F("isteyen: %s · %d üye", safe(kim), len(ist.Uyeler)), Sag: goreliZaman(ist.Zaman, an),
				Dugmeler: []arayuz.Oge{arayuz.Dugme("barindirKabul", dil.T("Kabul et"), arayuz.Birincil), arayuz.Dugme("barindirRed", dil.T("Reddet"))}})
		}
		cocuklar = append(cocuklar, arayuz.Metin(dil.T("Ayna olunca grubun şifreli paketlerini saklarsın; grup başına en çok 2 GB yer kullanılır, içerik görünmez."), arayuz.Soluk),
			arayuz.Liste("barindirmaIstekleri", ogeler))
	}
	if len(m.sa.barindirilan) > 0 {
		var ogeler []arayuz.ListeOgesi
		for _, g := range m.sa.barindirilan {
			o := arayuz.ListeOgesi{ID: g.Grup, Baslik: safe(g.Ad), Ikon: "kalkan",
				Alt: dil.F("%d üye", len(g.Uyeler)) + " · " + saKullanimMetni(g.Kullanilan, g.Kota),
				Dugmeler: []arayuz.Oge{arayuz.Dugme("barindirBirak", dil.T("Bırak"), arayuz.Tehlikeli,
					arayuz.IleOnay(dil.T("Barındırmayı bırak"), dil.T("Grubun aynanda sakladığı her şey silinir ve yetkililerine bildirilir."), dil.T("Bırak")))}}
			if !g.SonEtkinlik.IsZero() {
				o.Sag = goreliZaman(g.SonEtkinlik, an)
			}
			if g.Kullanilan >= g.Kota {
				o.Rozetler = []arayuz.Rozet{{Metin: dil.T("dolu"), Renk: "uyari"}}
			}
			ogeler = append(ogeler, o)
		}
		cocuklar = append(cocuklar, arayuz.Liste("barindirilanlar", ogeler))
	}
	b := bolum(dil.T("Şifreli ayna"), nil, cocuklar...)
	return &b
}

// sAynaOlayi, şifreli aynanın masaüstü olaylarıdır.
func (m model) sAynaOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch o.ID {
	case "aynaEkle":
		if m.aktifGrup == nil {
			return m, nil, true
		}
		m.ekran = ekSifreliAynalar
		y, c := m.tus("n")
		m.sa.ekleGeri = ekGrupPaneli // masaüstü: vazgeçince grup görünümüne
		return y, c, true
	case "aynaFormu":
		m.ekran = ekAynaEkle
		m.sa.ekleIn.SetValue(strings.TrimSpace(o.Degerler["peer"]))
		y, c := m.aynaEkle(m.sa.ekleIn.Value())
		if y.ekran == ekSifreliAynalar {
			y.ekran = ekGrupPaneli
		}
		return y, c, true
	case "aynaEsitle":
		y, c := m.aynalarlaEsitle()
		return y, c, true
	case "aynaKaldir", "aynaSifirla":
		if m.aktifGrup == nil || !m.aktifGrup.aynaMi(o.Deger) {
			return m, nil, true
		}
		var y model
		var c tea.Cmd
		if o.ID == "aynaKaldir" {
			y, c = m.aynaKaldir(o.Deger)
		} else {
			y, c = m.aynaSifirla(o.Deger)
		}
		return y, c, true
	case "barindirKabul", "barindirRed":
		grup, isteyen, ok := strings.Cut(o.Deger, "/")
		if !ok {
			return m, nil, true
		}
		var y model
		var c tea.Cmd
		if o.ID == "barindirKabul" {
			y, c = m.barindirmayiKabulEt(grup, isteyen)
		} else {
			y, c = m.barindirmayiReddet(grup, isteyen)
		}
		return y, c, true
	case "barindirBirak":
		if !slices.ContainsFunc(m.sa.barindirilan, func(b barindirilanGrup) bool { return b.Grup == o.Deger }) {
			return m, nil, true
		}
		y, c := m.barindirmayiBirakOnayli(o.Deger)
		return y, c, true
	}
	return m, nil, false
}

// aynaEkleDiyalogu, masaüstündeki ayna ekleme formudur.
func (m model) aynaEkleDiyalogu() *arayuz.Diyalog {
	var oneriler []arayuz.Oneri
	for _, p := range m.aynaOnerileri() {
		oneriler = append(oneriler, arayuz.Oneri{Deger: p.PeerID, Etiket: kisaPeer(p.PeerID)})
	}
	return formDiyalogu("aynaEkleD", dil.T("Ayna ekle"),
		dil.T("Ayna sahibi isteği kabul edince gruba eklenir. Ayna grubun adını, üyelerin Peer ID'lerini ve paketlerin boyutunu görür; içeriği göremez."),
		arayuz.Form("aynaFormu", arayuz.Girdi("peer", dil.T("Peer ID"), m.sa.ekleIn.Value(), arayuz.Odakli, arayuz.Zorunlu,
			arayuz.IleYerTutucu("12D3KooW…"), arayuz.IleOneriler(oneriler...),
			arayuz.IleAciklama(dil.T("Ayna sahibi kendi Peer ID'sini DeltaX'in giriş ekranından paylaşabilir.")))),
		dil.T("İstek gönder"))
}
