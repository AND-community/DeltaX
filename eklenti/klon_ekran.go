package eklenti

// klon_ekran.go — açık depoyu klonlama ekranı (terminal ve masaüstü
// diyaloğu), Keşfet'teki klon bilgileri, kaynaktan güncelleme ve aynalık
// (bkz. acik_klon.go).

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// klonFormu, klonlama ekranının durumudur.
type klonFormu struct {
	adres   DepoAdresi
	gruplar []Grup
	idx     int
	ayna    bool
}

// klonNotlari, klonlamanın kullanıcıya açıklanan sonuçlarıdır.
func klonNotlari() []string {
	return []string{
		dil.T("Bütün dallar ve etiketler alınır; sorunlar, istekler ve sürüm notları sahibinin grubunda kalır."),
		dil.T("Gelen her şey sahibin imzalı yayınıyla karşılaştırılır; tutmayan paket reddedilir."),
		dil.T("Klon, seçtiğin grubun yeni bir projesi olur; grup arkadaşlarına sen gönderirsin."),
		dil.T("Ayna olursan Peer ID'n bu depoyu sunanlar arasında görünür; Görünürlük'ten istediğin zaman kapatabilirsin."),
	}
}

// klonEkraniniAc, Keşfet'te seçili depo için klonlama ekranını açar; depo
// zaten klonlandıysa ya da klonlanamıyorsa nedenini söyler.
func (m model) klonEkraniniAc() model {
	o, ok := m.kesfetSecili()
	if !ok {
		return m
	}
	a := o.K.adres()
	switch {
	case a.Sahip == m.identity.PeerID:
		m.notice, m.isErr = dil.T("Bu depo senin: klonlamana gerek yok."), true
		return m
	case m.klonOncesiEngel() != "":
		m.notice, m.isErr = m.klonOncesiEngel(), true
		return m
	}
	if _, ok := m.klonSuruyor(a); ok {
		m.notice, m.isErr = dil.T("Bu depo zaten isteniyor; gelince haber vereceğim."), false
		return m
	}
	if p, ok := klonu(m.dataDir, a); ok {
		m.notice, m.isErr = dil.F("Bu depo zaten klonlandı: \"%s\". Yenilerini almak için Kaynaktan güncelle'yi kullan.", safe(p.Ad)), false
		return m
	}
	gruplar := gruplariListele(m.dataDir)
	if len(gruplar) == 0 {
		m.notice, m.isErr = dil.T("Klonlamak için önce bir grup oluştur ya da bir gruba katıl: klon, bir grubun projesi olur."), true
		return m
	}
	m.klon = klonFormu{adres: a, gruplar: gruplar, ayna: true}
	if m.aktifGrup != nil {
		m.klon.idx = max0(slices.IndexFunc(gruplar, func(g Grup) bool { return g.ID == m.aktifGrup.ID }))
	}
	m.notice, m.ekran = "", ekKlon
	return m
}

// klonOncesiEngel, katalog kanalı kullanılamıyorsa nedenidir.
func (m model) klonOncesiEngel() string {
	switch {
	case m.katAg == nil || m.katAg.durum == katalogAcik:
		return ""
	case m.katAg.hata != "":
		return m.katAg.hata
	case m.katAg.durum == katalogAciliyor:
		return dil.T("Katalog kanalına bağlanılıyor; birazdan yeniden dene.")
	}
	return dil.T("Katalog kanalı kapalı: klonlamak için P2P bağlantısı gerekir.")
}

// klonBaslatFormdan, ekrandaki seçimle klonu başlatır ve depo ayrıntısına döner.
func (m model) klonBaslatFormdan() (tea.Model, tea.Cmd) {
	if len(m.klon.gruplar) == 0 {
		return m, nil
	}
	g := m.klon.gruplar[min(m.klon.idx, len(m.klon.gruplar)-1)]
	m.ekran = ekKesfetDepo
	return m.klonuBaslat(m.klon.adres, g.ID, "", m.klon.ayna)
}

func (m model) keyKlon(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.notice, m.ekran = "", ekKesfetDepo
	case "up", "k":
		if m.klon.idx > 0 {
			m.klon.idx--
		}
	case "down", "j":
		if m.klon.idx < len(m.klon.gruplar)-1 {
			m.klon.idx++
		}
	case "a", " ":
		m.klon.ayna = !m.klon.ayna
	case "enter":
		return m.klonBaslatFormdan()
	}
	return m, nil
}

func (m model) viewKlon(w int) (string, []ui.Hint) {
	var b strings.Builder
	o, ok := m.kat.depoOzeti(m.klon.adres)
	if !ok {
		return ui.S.Muted.Render(dil.T("Bu depo artık katalogda yok: sahibi gizlemiş olabilir.")) + "\n", []ui.Hint{ui.H("esc", dil.T("geri"))}
	}
	b.WriteString(ui.S.Bold.Render(dil.F("Klonla: %s", safe(o.K.Ad))) + "\n")
	b.WriteString(ui.S.Muted.Render(m.sahipEtiketi(o.K)) + "\n")
	b.WriteString(ui.Section(dil.T("Hangi grubun projesi olsun?")) + "\n")
	for i, g := range m.klon.gruplar {
		b.WriteString(ui.Row(w, i == m.klon.idx, ui.Seg{Text: safe(g.Ad), Bold: true}, ui.M("  "+dil.F("%d üye", len(g.Uyeler)))) + "\n")
	}
	kutu := "[ ] "
	if m.klon.ayna {
		kutu = "[✓] "
	}
	b.WriteString("\n" + kutu + dil.T("Ayna ol: bu depoyu başkalarına da sun") + "\n\n")
	for _, n := range klonNotlari() {
		b.WriteString(ui.S.Muted.Render(ui.Wrap("• "+n, ui.Measure(w))) + "\n")
	}
	return b.String(), []ui.Hint{ui.H("↑↓", dil.T("grup")), ui.H("a", dil.T("ayna")), ui.H("enter", dil.T("klonla")), ui.H("esc", dil.T("vazgeç"))}
}

// klonDiyalogu, masaüstündeki klonlama diyaloğudur.
func (m model) klonDiyalogu() *arayuz.Diyalog {
	o, ok := m.kat.depoOzeti(m.klon.adres)
	if !ok || len(m.klon.gruplar) == 0 {
		govde := arayuz.Metin(dil.T("Bu depo artık katalogda yok: sahibi gizlemiş olabilir."), arayuz.Soluk)
		return &arayuz.Diyalog{ID: "klonD", Baslik: dil.T("Klonla"), Govde: &govde, Dugmeler: []arayuz.Oge{arayuz.Dugme("vazgec", dil.T("Kapat"))}}
	}
	var secenekler []arayuz.Secenek
	for _, g := range m.klon.gruplar {
		secenekler = append(secenekler, arayuz.Secenek{Deger: g.ID, Etiket: safe(g.Ad)})
	}
	secili := m.klon.gruplar[min(m.klon.idx, len(m.klon.gruplar)-1)].ID
	govde := arayuz.Yigin(
		arayuz.Metin(m.sahipEtiketi(o.K), arayuz.Soluk),
		arayuz.Form("klonFormu",
			arayuz.Secim("grup", dil.T("Hangi grubun projesi olsun?"), secili, secenekler),
			arayuz.OnayKutusu("ayna", dil.T("Ayna ol: bu depoyu başkalarına da sun"), m.klon.ayna)))
	for _, n := range klonNotlari() {
		govde.Cocuklar = append(govde.Cocuklar, arayuz.Metin("• "+n, arayuz.Soluk, arayuz.IleBoyut("kucuk")))
	}
	return &arayuz.Diyalog{ID: "klonD", Baslik: dil.F("Klonla: %s", safe(o.K.Ad)), Govde: &govde,
		Dugmeler: []arayuz.Oge{vazgecDugmesi(), arayuz.Dugme("tamam", dil.T("Klonla"), arayuz.Birincil, arayuz.Gonderir, arayuz.DevreDisiIse(m.pending))}}
}

// ─── Keşfet'te klon bilgileri ───────────────────────────────────────────────

// depoErisimi, deponun şu an kimden alınabileceğidir.
func (m model) depoErisimi(a DepoAdresi) string {
	n := 0
	for _, p := range m.kat.aynalar(a) {
		if p != m.identity.PeerID && m.cevrimici[p] {
			n++
		}
	}
	switch {
	case m.cevrimici[a.Sahip] && n > 0:
		return dil.F("sahibi ve %d ayna çevrimiçi", n)
	case m.cevrimici[a.Sahip]:
		return dil.T("sahibi çevrimiçi")
	case n > 0:
		return dil.F("%d ayna çevrimiçi", n)
	}
	return dil.T("şu an çevrimiçi sunan yok")
}

// klonSatirlari, depo ayrıntısına eklenen klon satırlarıdır: erişim, bu
// bilgisayardaki klon ve süren klonun durumu.
func (m model) klonSatirlari(a DepoAdresi) []arayuz.Cift {
	if a.Sahip == m.identity.PeerID {
		return nil
	}
	ciftler := []arayuz.Cift{{Anahtar: dil.T("Erişim"), Deger: m.depoErisimi(a)}}
	if p, ok := klonu(m.dataDir, a); ok {
		deger := safe(p.Ad)
		if g, err := grupOku(m.dataDir, p.GrupID); err == nil {
			deger += " · " + safe(g.Ad)
		}
		ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Bu bilgisayarda"), Deger: deger})
	}
	if b, ok := m.klonSuruyor(a); ok {
		ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Durum"), Deger: m.klonDurumMetni(b)})
	}
	return ciftler
}

// keşfetKlonTusu, Keşfet depo ekranındaki k tuşudur: klonla ya da
// klonlandıysa kaynaktan güncelle.
func (m model) kesfetKlonTusu() (tea.Model, tea.Cmd) {
	o, ok := m.kesfetSecili()
	if !ok || o.K.Sahip == m.identity.PeerID {
		return m, nil
	}
	if p, ok := klonu(m.dataDir, o.K.adres()); ok {
		return m.kaynaktanGuncelle(p)
	}
	return m.klonEkraniniAc(), nil
}

// kesfetKlonuAc, Keşfet'te seçili deponun bu bilgisayardaki klonunu açar.
func (m model) kesfetKlonuAc() model {
	if o, ok := m.kesfetSecili(); ok {
		if p, ok := klonu(m.dataDir, o.K.adres()); ok {
			return m.projeyeGec(p)
		}
	}
	return m
}

// kesfetKlonIpuclari, Keşfet depo ekranının klon ipuçlarıdır.
func (m model) kesfetKlonIpuclari(o katalogDepoOzeti) []ui.Hint {
	if o.K.Sahip == m.identity.PeerID {
		return nil
	}
	if _, ok := klonu(m.dataDir, o.K.adres()); ok {
		return []ui.Hint{ui.H("k", dil.T("kaynaktan güncelle")), ui.H("o", dil.T("projeyi aç"))}
	}
	return []ui.Hint{ui.H("k", dil.T("klonla"))}
}

// kesfetKlonDugmeleri, Keşfet'teki deponun masaüstü klon düğmeleridir.
func (m model) kesfetKlonDugmeleri(o katalogDepoOzeti) []arayuz.Oge {
	if o.K.Sahip == m.identity.PeerID {
		return nil
	}
	_, suruyor := m.klonSuruyor(o.K.adres())
	if _, ok := klonu(m.dataDir, o.K.adres()); ok {
		return []arayuz.Oge{
			arayuz.Dugme("klonuAc", dil.T("Projeyi aç"), arayuz.Birincil, arayuz.IleIkon("dis")),
			arayuz.Dugme("kaynaktanGuncelle", dil.T("Kaynaktan güncelle"), arayuz.IleIkon("asagi"), arayuz.DevreDisiIse(suruyor)),
		}
	}
	return []arayuz.Oge{arayuz.Dugme("klonla", dil.T("Klonla"), arayuz.Birincil, arayuz.IleIkon("asagi"), arayuz.DevreDisiIse(suruyor))}
}

// ─── Kaynaktan güncelleme ───────────────────────────────────────────────────

// kaynaktanGuncelle, bir klonun kaynağındaki yenilikleri ister: gelen uçlar
// Uzak Dallar'da "Kaynak" olarak görünür.
func (m model) kaynaktanGuncelle(p Proje) (model, tea.Cmd) {
	if p.Kaynak == nil {
		return m, nil
	}
	if gd, ok := m.kat.girdi(katalogDepo, p.Kaynak.Adres.Sahip, p.Kaynak.Adres); ok && gd.K.Silindi {
		m.notice, m.isErr = dil.T("Sahibi bu depoyu gizlemiş: kaynaktan artık güncellenemez."), true
		return m, nil
	}
	return m.klonuBaslat(p.Kaynak.Adres, "", p.ID, false)
}

// kaynakSatiri, projenin kaynağının kısa anlatımıdır (klon değilse boş).
func kaynakSatiri(p Proje) string {
	if p.Kaynak == nil {
		return ""
	}
	s := safe(p.Kaynak.Ad)
	if p.Kaynak.SahipAd != "" {
		s += " · " + safe(p.Kaynak.SahipAd)
	}
	return s + " · " + kisaPeer(p.Kaynak.Adres.Sahip)
}

// ─── Aynalık ────────────────────────────────────────────────────────────────

// aynaSonucu, aynalığın açılıp kapatılmasının sonucudur.
type aynaSonucu struct {
	projeID string
	h       imzaliKayit
	acik    bool
	err     error
}

// aynaDegistir, etkin klonun aynalığını tersine çevirir.
func (m model) aynaDegistir() (tea.Model, tea.Cmd) {
	p := m.aktifProje
	if p == nil || p.Kaynak == nil || m.pending {
		return m, nil
	}
	acik := !p.Kaynak.Ayna
	if acik {
		if e := m.klonOncesiEngel(); e != "" {
			m.notice, m.isErr = e, true
			return m, nil
		}
	}
	dataDir, projeID := m.dataDir, p.ID
	m.pending = true
	return m, pendingCmd(m, func() tea.Msg {
		h, err := aynaAyarla(dataDir, projeID, acik)
		return aynaSonucu{projeID: projeID, h: h, acik: acik, err: err}
	})
}

func (m model) aynaSonucuGeldi(msg aynaSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		m.notice, m.isErr = describeErr(msg.err), true
		return m, nil
	}
	_ = m.katalogaYayinla(msg.h)
	if msg.acik {
		m.notice = dil.T("Ayna açık: bu depoyu isteyenlere sen de sunarsın.")
	} else {
		m.notice = dil.T("Ayna kapalı: bu depoyu artık başkalarına sunmuyorsun.")
	}
	m.isErr = false
	if m.projeSonucuGuncelMi(msg.projeID) {
		m = m.projeyiTazele()
	}
	return m, m.katalogKuyrukCmd()
}

// aynaMetni, Görünürlük ekranındaki klon bilgisidir.
func aynaMetni(p Proje) string {
	if p.Kaynak.Ayna {
		return dil.T("Ayna açık: bu depoyu isteyenlere sen de sunuyorsun.")
	}
	return dil.T("Ayna kapalı: bu depoyu başkalarına sunmuyorsun.")
}

// klonOlayi, klonlamanın masaüstü olaylarıdır; işlenmediyse false döner.
func (m model) klonOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch o.ID {
	case "klonla":
		if m.ekran == ekKesfetDepo {
			return m.klonEkraniniAc(), nil, true
		}
		return m, nil, true
	case "klonFormu":
		if m.ekran != ekKlon {
			return m, nil, true
		}
		if i := slices.IndexFunc(m.klon.gruplar, func(g Grup) bool { return g.ID == o.Degerler["grup"] }); i >= 0 {
			m.klon.idx = i
		}
		m.klon.ayna = o.Degerler["ayna"] == "1"
		yeni, cmd := m.klonBaslatFormdan()
		return yeni, cmd, true
	case "klonuAc":
		if m.ekran == ekKesfetDepo {
			return m.kesfetKlonuAc(), nil, true
		}
		return m, nil, true
	case "kaynaktanGuncelle":
		switch {
		case m.ekran == ekKesfetDepo:
			yeni, cmd := m.kesfetKlonTusu()
			return yeni, cmd, true
		case m.aktifProje != nil && projeEkraniMi(m.arkaPlanEkrani()):
			yeni, cmd := m.kaynaktanGuncelle(*m.aktifProje)
			return yeni, cmd, true
		}
		return m, nil, true
	case "aynaDegistir":
		if m.ekran == ekAcikDepo {
			yeni, cmd := m.aynaDegistir()
			return yeni, cmd, true
		}
		return m, nil, true
	}
	return m, nil, false
}
