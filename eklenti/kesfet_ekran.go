package eklenti

// kesfet_ekran.go — herkese açık depolar: Keşfet (katalogdaki depolar) ve
// bir projenin görünürlüğü. Terminalde ana menüdeki Keşfet (ekKesfet,
// ekKesfetDepo) ve proje panelindeki y (ekAcikDepo); masaüstünde girişteki
// Keşfet düğmesi (iki bölmeli sayfa) ve projenin araç çubuğundaki
// Görünürlük düğmesi (diyalog).
//
// Katalogdaki ad ve açıklamalar yazarlarının beyanıdır: sahibin adının
// yanında her zaman Peer ID'si gösterilir; sahip bir grup arkadaşınsa adı
// grubundaki adıdır ve işaretlenir (kimse başkasının adıyla görünemez).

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

// kesfetDurumu, Keşfet ekranının durumudur.
type kesfetDurumu struct {
	aramaIn    textinput.Model
	aramaAktif bool
	sirala     string
	idx        int
	// yildizli, listenin yalnızca kullanıcının yıldızladığı depoları
	// göstermesidir.
	yildizli bool
	// secili, ayrıntısı açık deponun adresidir.
	secili DepoAdresi
}

func yeniKesfetDurumu() kesfetDurumu {
	in := textinput.New()
	in.Placeholder = dil.T("Ara: ad, açıklama, dil ya da konu:etiket…")
	in.CharLimit = 100
	ui.StyleInput(&in)
	return kesfetDurumu{aramaIn: in, sirala: siralaEtkinlik}
}

// acikFormu, projenin görünürlük ekranındaki girdilerdir.
type acikFormu struct {
	aciklamaIn, konularIn textinput.Model
	odak                  int
	// taslak, onay bekleyen ilk yayının doğrulanmış içeriğidir.
	taslak AcikDepo
}

func yeniAcikFormu() acikFormu {
	a, k := textinput.New(), textinput.New()
	a.Placeholder, a.CharLimit = dil.T("Kısa açıklama (isteğe bağlı)…"), 280
	k.Placeholder, k.CharLimit = dil.T("Konular, ör. go, p2p, cli (isteğe bağlı)…"), 240
	ui.StyleInput(&a)
	ui.StyleInput(&k)
	return acikFormu{aciklamaIn: a, konularIn: k}
}

// kesfetSiralamalari, Keşfet'in sıralamalarıdır (terminalde s ile dolaşılır).
var kesfetSiralamalari = []struct{ kod, ad string }{
	{siralaEtkinlik, dil.K("son etkinlik")},
	{siralaYildiz, dil.K("yıldız")},
	{siralaAd, dil.K("ad")},
}

func kesfetSiralamaAdi(kod string) string {
	for _, s := range kesfetSiralamalari {
		if s.kod == kod {
			return dil.T(s.ad)
		}
	}
	return dil.T("son etkinlik")
}

// adresAnahtari, deponun liste kimliğidir.
func adresAnahtari(a DepoAdresi) string { return a.Sahip + "/" + a.Depo }

func adresCoz(s string) (DepoAdresi, bool) {
	sahip, depo, ok := strings.Cut(s, "/")
	return DepoAdresi{Sahip: sahip, Depo: depo}, ok && sahip != "" && depo != ""
}

// ─── Durum ──────────────────────────────────────────────────────────────────

// katalogDurumMetni, kataloğun bir satırlık durumudur; hata, katalog
// kullanılamıyorsa true'dur.
func (m model) katalogDurumMetni() (string, bool) {
	switch {
	case m.kat == nil || m.katAg == nil:
		return dil.T("Katalog açılamadı."), true
	case m.katAg.durum == katalogKapali && m.katAg.hata != "":
		return m.katAg.hata, true
	}
	s := dil.F("%d açık depo", len(m.kat.depolar("", ""))) + " · " + dil.F("%d katalog eşi", len(m.katAg.esler))
	if m.katAg.durum == katalogAciliyor {
		s += " · " + dil.T("Katalog kanalına bağlanılıyor…")
	}
	return s, false
}

// tanidikAdi, peer bir grup arkadaşınsa grubundaki adıdır.
func (m model) tanidikAdi(peer string) (string, bool) {
	for _, g := range m.gruplar {
		for _, u := range g.Uyeler {
			if u.PeerID == peer && u.Ad != "" {
				return safe(u.Ad), true
			}
		}
	}
	return "", false
}

// sahipEtiketi, deponun sahibinin gösterilen adıdır: sen, grup arkadaşının
// grubundaki adı ya da kaydın beyan ettiği ad; her durumda kısa Peer ID ile.
func (m model) sahipEtiketi(k KatalogKaydi) string {
	switch {
	case k.Sahip == m.identity.PeerID:
		return dil.T("sen")
	}
	if ad, ok := m.tanidikAdi(k.Sahip); ok {
		return ad + " ✓ · " + kisaPeer(k.Sahip)
	}
	if ad := safe(k.YazarAd); ad != "" {
		return ad + " · " + kisaPeer(k.Sahip)
	}
	return kisaPeer(k.Sahip)
}

func (m model) kesfetListesi() []katalogDepoOzeti {
	if m.kat == nil {
		return nil
	}
	liste := m.kat.depolar(m.kesfet.aramaIn.Value(), m.kesfet.sirala)
	if m.kesfet.yildizli {
		liste = slices.DeleteFunc(liste, func(o katalogDepoOzeti) bool { return !o.Yildizladim })
	}
	return liste
}

// kesfetiAc, Keşfet ekranını açar.
func (m model) kesfetiAc() model {
	if m.kesfet.aramaIn.CharLimit == 0 {
		m.kesfet = yeniKesfetDurumu()
	}
	m.kesfet.idx, m.notice, m.ekran = 0, "", ekKesfet
	return m
}

// kesfetSecili, ayrıntısı açık depodur (katalogdan kalktıysa false).
func (m model) kesfetSecili() (katalogDepoOzeti, bool) {
	if m.kat == nil || m.kesfet.secili.Depo == "" {
		return katalogDepoOzeti{}, false
	}
	return m.kat.depoOzeti(m.kesfet.secili)
}

// yazariGizle, bir yazarın kayıtlarını kataloğundan kaldırır.
func (m model) yazariGizle(peer string) model {
	if m.kat == nil || peer == "" || peer == m.identity.PeerID {
		return m
	}
	m.kat.gizle(peer)
	m.kesfet.secili, m.ekran = DepoAdresi{}, ekKesfet
	m.kesfet.idx = 0
	m.notice, m.isErr = dil.F("%s yazarının depoları gizlendi.", kisaPeer(peer)), false
	return m
}

// gizlemeleriKaldir, bütün gizlenen yazarları yeniden gösterir ve
// kayıtlarını eşlerden yeniden ister.
func (m model) gizlemeleriKaldir() (model, tea.Cmd) {
	if m.kat == nil {
		return m, nil
	}
	for _, p := range m.kat.gizliler() {
		m.kat.goster(p)
	}
	m.ekran = ekKesfet
	yeni, cmd := m.katalogYenile(true)
	if yeni.notice == "" || !yeni.isErr {
		yeni.notice, yeni.isErr = dil.T("Gizlenen yazarlar yeniden görünür; kayıtları eşlerden isteniyor."), false
	}
	return yeni, cmd
}

// ─── Terminal: Keşfet ───────────────────────────────────────────────────────

func (m model) keyKesfet(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.kesfet.aramaAktif {
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "esc":
			m.kesfet.aramaAktif = false
			m.kesfet.aramaIn.SetValue("")
			m.kesfet.aramaIn.Blur()
			m.kesfet.idx = 0
			return m, nil
		case "enter", "down":
			m.kesfet.aramaAktif = false
			m.kesfet.aramaIn.Blur()
			return m, nil
		}
		var cmd tea.Cmd
		m.kesfet.aramaIn, cmd = m.kesfet.aramaIn.Update(msg)
		m.kesfet.idx = 0
		return m, cmd
	}
	liste := m.kesfetListesi()
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		if m.kesfet.aramaIn.Value() != "" {
			m.kesfet.aramaIn.SetValue("")
			m.kesfet.idx = 0
			return m, nil
		}
		m.notice, m.ekran = "", ekAnaMenu
	case "up", "k":
		if m.kesfet.idx > 0 {
			m.kesfet.idx--
		}
	case "down", "j":
		if m.kesfet.idx < len(liste)-1 {
			m.kesfet.idx++
		}
	case "/":
		m.kesfet.aramaAktif = true
		m.kesfet.aramaIn.Focus()
	case "s":
		i := slices.IndexFunc(kesfetSiralamalari, func(s struct{ kod, ad string }) bool { return s.kod == m.kesfet.sirala })
		m.kesfet.sirala = kesfetSiralamalari[(i+1)%len(kesfetSiralamalari)].kod
		m.kesfet.idx = 0
	case "r":
		yeni, cmd := m.katalogYenile(false)
		return yeni, cmd
	case "y":
		if m.kesfet.idx < len(liste) {
			return m.yildizDegistir(liste[m.kesfet.idx].K.adres())
		}
	case "f":
		m.kesfet.yildizli = !m.kesfet.yildizli
		m.kesfet.idx = 0
	case "h":
		if m.kat != nil && len(m.kat.gizliler()) > 0 {
			m.onayTip, m.onayGeriEkran, m.ekran = onayGizlemeleriKaldir, ekKesfet, ekOnay
		}
	case "enter":
		if m.kesfet.idx < len(liste) {
			m.kesfet.secili = liste[m.kesfet.idx].K.adres()
			m.notice, m.ekran = "", ekKesfetDepo
		}
	}
	return m, nil
}

func (m model) viewKesfet(w int) (string, []ui.Hint) {
	var b strings.Builder
	ust := 3
	durum, hata := m.katalogDurumMetni()
	if hata {
		b.WriteString(ui.Notice(ui.KindError, durum) + "\n")
	} else {
		durum += " · " + dil.F("sıralama: %s", kesfetSiralamaAdi(m.kesfet.sirala))
		if m.kesfet.yildizli {
			// Süzgeç başta: dar terminalde kesilen satırda görünür kalsın.
			durum = "★ " + dil.T("yalnızca yıldızladıkların") + " · " + durum
		}
		b.WriteString(ui.S.Muted.Render(ui.Truncate(durum, w)) + "\n")
	}
	if m.kesfet.aramaAktif || m.kesfet.aramaIn.Value() != "" {
		b.WriteString(stBorder.Render(m.kesfet.aramaIn.View()) + "\n")
		ust += 3
	}
	b.WriteString("\n")
	liste := m.kesfetListesi()
	switch {
	case len(liste) == 0 && m.kesfet.aramaIn.Value() != "":
		b.WriteString(ui.S.Muted.Render(dil.T("Aramayla eşleşen açık depo yok.")) + "\n")
	case len(liste) == 0 && m.kesfet.yildizli:
		b.WriteString(ui.S.Muted.Render(ui.Wrap(dil.T("Henüz bir depo yıldızlamadın: bir depoda y'ye bas. Bütün depolar için f."), ui.Measure(w))) + "\n")
	case len(liste) == 0:
		b.WriteString(ui.S.Muted.Render(ui.Wrap(dil.T("Katalog henüz boş. Açık depolar, DeltaX kullanan eşlerden geldikçe burada görünür. Kendi projeni açmak için proje panelinde y'ye bas."), ui.Measure(w))) + "\n")
	}
	var adlar []string
	for _, o := range liste {
		adlar = append(adlar, safe(o.K.Ad))
	}
	adW := enGenis(adlar, 28) + 2
	satirlar := make([]string, len(liste))
	for i, o := range liste {
		segs := []ui.Seg{{Text: sutun(safe(o.K.Ad), adW), Bold: true}}
		if o.K.Dil != "" {
			segs = append(segs, ui.C(safe(o.K.Dil)+"  ", ui.P.Accent))
		}
		if o.Yildiz > 0 {
			segs = append(segs, ui.C("★ "+strconv.Itoa(o.Yildiz)+"  ", ui.P.Warning))
		}
		if o.K.Kaynak != nil {
			segs = append(segs, ui.M(dil.T("fork")+" · "))
		}
		segs = append(segs, ui.M(m.sahipEtiketi(o.K)+" · "+goreliZaman(depoEtkinligi(o.K), simdi())))
		if o.K.Aciklama != "" {
			segs = append(segs, ui.M("  — "+safe(o.K.Aciklama)))
		}
		satirlar[i] = ui.Row(w, i == m.kesfet.idx, segs...)
	}
	b.WriteString(pencereli(satirlar, m.kesfet.idx, m.govdeYuksekligi()-ust) + "\n")
	if m.kesfet.aramaAktif {
		return b.String(), []ui.Hint{ui.H("yaz", dil.T("süz")), ui.H("enter", dil.T("listeye geç")), ui.H("esc", dil.T("aramadan çık"))}
	}
	suzgec := dil.T("yıldızladıkların")
	if m.kesfet.yildizli {
		suzgec = dil.T("tümü")
	}
	ipuclari := []ui.Hint{ui.H("↑↓", dil.T("seç")), ui.H("enter", dil.T("ayrıntı")), ui.H("/", dil.T("ara")), ui.H("s", dil.T("sırala")), ui.H("f", suzgec), ui.H("r", dil.T("yenile"))}
	if m.kat != nil && len(m.kat.gizliler()) > 0 {
		ipuclari = append(ipuclari, ui.H("h", dil.T("gizlemeleri kaldır")))
	}
	return b.String(), append(ipuclari, ui.H("esc", dil.T("geri")))
}

// ─── Terminal: depo ayrıntısı ───────────────────────────────────────────────

func (m model) keyKesfetDepo(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.notice, m.ekran = "", ekKesfet
	case "g":
		if o, ok := m.kesfetSecili(); ok && o.K.Sahip != m.identity.PeerID {
			m.onayTip, m.onayGeriEkran, m.ekran = onayYazarGizle, ekKesfetDepo, ekOnay
		}
	case "k":
		return m.kesfetKlonTusu()
	case "o":
		return m.kesfetKlonuAc(), nil
	case "y":
		return m.yildizDegistir(m.kesfet.secili)
	case "u":
		return m.kaynagaGit(), nil
	}
	return m, nil
}

// depoAyrintisi, bir deponun etiketli satırlarıdır (iki arayüzde ortak).
func (m model) depoAyrintisi(o katalogDepoOzeti) []arayuz.Cift {
	k := o.K
	ciftler := []arayuz.Cift{{Anahtar: dil.T("Sahip"), Deger: m.sahipEtiketi(k)}}
	if k.Aciklama != "" {
		ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Açıklama"), Deger: safe(k.Aciklama)})
	}
	if len(k.Konular) > 0 {
		ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Konular"), Deger: safe(strings.Join(k.Konular, " · "))})
	}
	if k.Dil != "" {
		ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Dil"), Deger: safe(k.Dil)})
	}
	ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Varsayılan dal"), Deger: "⎇ " + safe(k.Varsayilan) + "  (" + dil.F("%d dal", len(k.Dallar)) + ")"})
	if len(k.Etiketler) > 0 {
		adlar := etiketAdlariSirali(k.Etiketler)
		metin := strings.Join(adlar[:min(len(adlar), 6)], ", ")
		if len(adlar) > 6 {
			metin += " " + dil.F("(+%d)", len(adlar)-6)
		}
		ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Etiketler"), Deger: safe(metin)})
	}
	if !k.SonKayit.IsZero() {
		ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Son kayıt"), Deger: goreliZaman(k.SonKayit, simdi())})
	}
	ilgi := fmt.Sprintf("★ %d · ", o.Yildiz) + dil.F("%d ayna", o.Ayna) + " · " + dil.F("%d fork", o.Fork)
	if o.Yildizladim {
		ilgi += " · " + dil.T("yıldızladın")
	}
	ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Yayın"), Deger: goreliZaman(k.Zaman, simdi())},
		arayuz.Cift{Anahtar: dil.T("İlgi"), Deger: ilgi})
	if k.Kaynak != nil {
		kaynak := kisaPeer(k.Kaynak.Sahip) + "/" + kisaHash(k.Kaynak.Depo)
		if ko, ok := m.kat.depoOzeti(*k.Kaynak); ok {
			kaynak = safe(ko.K.Ad) + " · " + m.sahipEtiketi(ko.K)
		}
		ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Kaynak"), Deger: kaynak})
	}
	if forklar := m.kat.forklari(k.adres()); len(forklar) > 0 {
		ciftler = append(ciftler, arayuz.Cift{Anahtar: dil.T("Fork'lar"), Deger: m.forkSatiri(forklar)})
	}
	ciftler = append(ciftler, m.klonSatirlari(k.adres())...)
	return append(ciftler, arayuz.Cift{Anahtar: dil.T("Peer ID"), Deger: k.Sahip, Kod: true, Kopyala: true},
		arayuz.Cift{Anahtar: dil.T("Depo"), Deger: k.Depo, Kod: true, Kopyala: true})
}

// etiketAdlariSirali, katalog kaydındaki etiket adlarıdır (sıralı).
func etiketAdlariSirali(e map[string]string) []string {
	adlar := make([]string, 0, len(e))
	for ad := range e {
		adlar = append(adlar, ad)
	}
	slices.Sort(adlar)
	return adlar
}

// depoImzaNotu, depo kaydının neyi garanti ettiğidir.
func depoImzaNotu() string {
	return dil.T("Kayıt sahibinin kimliğiyle imzalı: dalların ve etiketlerin uçlarını sahibi yayınladı, aktaran eşler değiştiremez. Ad ve açıklama sahibinin beyanıdır.")
}

func (m model) viewKesfetDepo(w int) (string, []ui.Hint) {
	o, ok := m.kesfetSecili()
	if !ok {
		return ui.S.Muted.Render(dil.T("Bu depo artık katalogda yok: sahibi gizlemiş olabilir.")) + "\n", []ui.Hint{ui.H("esc", dil.T("geri"))}
	}
	var b strings.Builder
	b.WriteString(ui.S.Bold.Render(safe(o.K.Ad)) + "\n\n")
	ciftler := m.depoAyrintisi(o)
	var anahtarlar []string
	for _, c := range ciftler {
		anahtarlar = append(anahtarlar, c.Anahtar)
	}
	etW := enGenis(anahtarlar, 20) + 2
	for _, c := range ciftler {
		deger := c.Deger
		if c.Kod {
			deger = ui.S.Muted.Render(deger)
		}
		b.WriteString(ui.KV(etW, c.Anahtar, ui.Truncate(deger, max(w-etW, 10))) + "\n")
	}
	b.WriteString("\n" + ui.S.Muted.Render(ui.Wrap(depoImzaNotu(), ui.Measure(w))) + "\n")
	yildiz := dil.T("yıldızla")
	if o.Yildizladim {
		yildiz = dil.T("yıldızı kaldır")
	}
	ipuclari := append(m.kesfetKlonIpuclari(o), ui.H("y", yildiz))
	if o.K.Kaynak != nil {
		ipuclari = append(ipuclari, ui.H("u", dil.T("kaynağa git")))
	}
	if o.K.Sahip != m.identity.PeerID {
		ipuclari = append(ipuclari, ui.H("g", dil.T("yazarı gizle")))
	}
	return b.String(), append(ipuclari, ui.H("esc", dil.T("geri")))
}

// ─── Masaüstü: Keşfet ───────────────────────────────────────────────────────

func (m model) kesfetAraclari() []arayuz.Oge {
	var secenekler []arayuz.Secenek
	for _, s := range kesfetSiralamalari {
		secenekler = append(secenekler, arayuz.Secenek{Deger: s.kod, Etiket: dil.T(s.ad)})
	}
	suzgec := suzgecTumu
	if m.kesfet.yildizli {
		suzgec = suzgecYildizli
	}
	return []arayuz.Oge{
		arayuz.Secim("kesfetSuzgec", "", suzgec, []arayuz.Secenek{
			{Deger: suzgecTumu, Etiket: dil.T("Bütün depolar")},
			{Deger: suzgecYildizli, Etiket: dil.T("Yıldızladıkların")},
		}, arayuz.Aninda),
		arayuz.Secim("kesfetSirala", "", m.kesfet.sirala, secenekler, arayuz.Aninda),
		arayuz.Dugme("kesfetYenile", dil.T("Yenile"), arayuz.Hayalet, arayuz.IleIkon("yenile")),
	}
}

// Keşfet süzgecinin masaüstü değerleri.
const (
	suzgecTumu     = "tumu"
	suzgecYildizli = "yildizli"
)

func (m model) kesfetGorunumu() arayuz.Oge {
	var ogeler []arayuz.ListeOgesi
	for _, o := range m.kesfetListesi() {
		alt := m.sahipEtiketi(o.K)
		if o.K.Aciklama != "" {
			alt = safe(o.K.Aciklama) + " · " + alt
		}
		lo := arayuz.ListeOgesi{ID: adresAnahtari(o.K.adres()), Baslik: safe(o.K.Ad), Alt: alt, Ikon: "kod",
			Sag: goreliZaman(depoEtkinligi(o.K), simdi())}
		if o.K.Dil != "" {
			lo.Rozetler = append(lo.Rozetler, arayuz.Rozet{Metin: safe(o.K.Dil)})
		}
		if o.Yildiz > 0 {
			lo.Rozetler = append(lo.Rozetler, arayuz.Rozet{Metin: "★ " + strconv.Itoa(o.Yildiz), Renk: "uyari"})
		}
		if o.K.Kaynak != nil {
			lo.Rozetler = append(lo.Rozetler, arayuz.Rozet{Metin: dil.T("fork")})
		}
		if o.K.Sahip == m.identity.PeerID {
			lo.Rozetler = append(lo.Rozetler, arayuz.Rozet{Metin: dil.T("senin"), Renk: "vurgu"})
		} else if _, ok := m.tanidikAdi(o.K.Sahip); ok {
			lo.Rozetler = append(lo.Rozetler, arayuz.Rozet{Metin: dil.T("grup arkadaşın"), Renk: "iyi"})
		}
		ogeler = append(ogeler, lo)
	}
	secili := ""
	if m.ekran == ekKesfetDepo || m.ekran == ekKlon || m.onayGeriEkran == ekKesfetDepo {
		secili = adresAnahtari(m.kesfet.secili)
	}
	solCocuklar := []arayuz.Oge{}
	if durum, hata := m.katalogDurumMetni(); hata {
		solCocuklar = append(solCocuklar, arayuz.Kart(arayuz.Metin(durum, arayuz.IleStil("hata"))))
	}
	bos := dil.T("Katalog henüz boş. Açık depolar, DeltaX kullanan eşlerden geldikçe burada görünür.")
	if m.kesfet.yildizli {
		bos = dil.T("Henüz bir depo yıldızlamadın: bir deponun ayrıntısındaki Yıldızla düğmesini kullan.")
	}
	solCocuklar = append(solCocuklar, bolum(dil.T("Açık depolar"), nil,
		arayuz.Liste("kesfetDepolari", ogeler, arayuz.Aranabilir, arayuz.IleSecili(secili), arayuz.IleBos(bos))))
	if m.kat != nil {
		if n := len(m.kat.gizliler()); n > 0 {
			solCocuklar = append(solCocuklar, arayuz.SatirOge(
				arayuz.Metin(dil.F("%d yazar gizli", n), arayuz.Soluk),
				arayuz.Dugme("gizlemeleriKaldir", dil.T("Gizlemeleri kaldır"), arayuz.Hayalet,
					arayuz.IleOnay(dil.T("Gizlemeleri kaldır"), dil.T("Gizlenen yazarların depoları yeniden görünür; kayıtları eşlerden yeniden istenir."), dil.T("Kaldır")))))
		}
	}
	return arayuz.Bolunmus(arayuz.Yigin(solCocuklar...), m.kesfetAyrintisi(secili != ""))
}

// kesfetAyrintisi, sağ bölmedir: seçili deponun kartı ya da kısa bir tanıtım.
func (m model) kesfetAyrintisi(secimVar bool) arayuz.Oge {
	o, ok := m.kesfetSecili()
	if !secimVar || !ok {
		return arayuz.Yigin(arayuz.Bos("kure", dil.T("Herkese açık depolar"),
			dil.T("DeltaX kullananların herkese açtığı projeler burada. Bir depo seçince ayrıntıları görünür. Kendi projeni açmak için projenin araç çubuğundaki Görünürlük düğmesini kullan.")))
	}
	kart := arayuz.Kart(arayuz.Baslik(2, safe(o.K.Ad)), arayuz.AnahtarDeger(m.depoAyrintisi(o)...),
		arayuz.Metin(depoImzaNotu(), arayuz.Soluk, arayuz.IleBoyut("kucuk")))
	dugmeler := append(m.kesfetKlonDugmeleri(o),
		arayuz.Dugme("yildizla", yildizEtiketi(o.Yildizladim), arayuz.IleIkon("yildiz"), arayuz.DevreDisiIse(m.pending)))
	if o.K.Kaynak != nil {
		dugmeler = append(dugmeler, arayuz.Dugme("kaynagaGit", dil.T("Kaynağı aç"), arayuz.Hayalet))
	}
	if o.K.Sahip != m.identity.PeerID {
		dugmeler = append(dugmeler, arayuz.Dugme("yazariGizle", dil.T("Yazarı gizle"), arayuz.Tehlikeli,
			arayuz.IleOnay(dil.T("Yazarı gizle"), dil.F("%s yazarının bütün depoları kataloğundan kaldırılır ve yenileri alınmaz.", m.sahipEtiketi(o.K)), dil.T("Gizle"))))
	}
	kart.Cocuklar = append(kart.Cocuklar, arayuz.SatirOge(dugmeler...))
	return arayuz.Yigin(kart)
}

// kesfetOlayi, Keşfet'in masaüstü olaylarıdır; işlenmediyse false döner.
func (m model) kesfetOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	kesfette := m.ekran == ekKesfet || m.ekran == ekKesfetDepo
	switch o.ID {
	case "kesfet":
		return m.kesfetiAc(), nil, true
	case "kesfetDepolari":
		a, ok := adresCoz(o.Deger)
		if !ok || !kesfette {
			return m, nil, true
		}
		m.kesfet.secili, m.notice, m.ekran = a, "", ekKesfetDepo
		return m, nil, true
	case "kesfetSirala":
		if slices.ContainsFunc(kesfetSiralamalari, func(s struct{ kod, ad string }) bool { return s.kod == o.Deger }) {
			m.kesfet.sirala = o.Deger
		}
		return m, nil, true
	case "kesfetSuzgec":
		m.kesfet.yildizli, m.kesfet.idx = o.Deger == suzgecYildizli, 0
		return m, nil, true
	case "yildizla":
		if kesfette {
			yeni, cmd := m.yildizDegistir(m.kesfet.secili)
			return yeni, cmd, true
		}
		return m, nil, true
	case "kaynagaGit":
		if kesfette {
			return m.kaynagaGit(), nil, true
		}
		return m, nil, true
	case "kesfetYenile":
		yeni, cmd := m.katalogYenile(false)
		return yeni, cmd, true
	case "yazariGizle":
		if s, ok := m.kesfetSecili(); ok && kesfette {
			return m.yazariGizle(s.K.Sahip), nil, true
		}
		return m, nil, true
	case "gizlemeleriKaldir":
		yeni, cmd := m.gizlemeleriKaldir()
		return yeni, cmd, true
	}
	return m, nil, false
}

// ─── Proje görünürlüğü ──────────────────────────────────────────────────────

// acikBilgisi, projenin görünürlüğü ve kullanıcının onu değiştirip
// değiştiremeyeceğidir.
type acikBilgisi struct {
	acik bool
	// engel, kullanıcının görünürlüğü neden değiştiremediğidir (boşsa
	// değiştirebilir).
	engel string
	// kanalHatasi, katalog kanalı kapalıysa nedenidir: yayın yapılamaz
	// (gizlemek yapılabilir; mezar taşı kanal açılınca gider).
	kanalHatasi string
}

func (m model) acikBilgisiAl() acikBilgisi {
	p, g, ben := m.aktifProje, m.grup(), m.identity.PeerID
	b := acikBilgisi{acik: p.Acik != nil}
	switch {
	case p.Acik != nil && p.Acik.Sahip != ben:
		b.engel = dil.T("bu projenin yayını başka bir kimliğe ait")
	case !g.yetkiliMi(ben):
		b.engel = dil.T("Yalnızca grubun kurucusu ya da bir yöneticisi bir projeyi herkese açabilir ya da gizleyebilir.")
	}
	if b.engel == "" && p.Acik == nil {
		if k, ok := baskasininYayini(m.kat, g, *p, ben); ok {
			b.engel = dil.F("Bu proje %s tarafından zaten herkese açık: yayınını o yönetir.", m.sahipEtiketi(k))
		}
	}
	if m.katAg != nil && m.katAg.durum == katalogKapali && m.katAg.hata != "" {
		b.kanalHatasi = m.katAg.hata
	}
	return b
}

// acikUyarilari, projeyi herkese açmanın sonuçlarıdır.
func acikUyarilari() []string {
	return []string{
		dil.T("Projenin adı, açıklaması, konuları, dallarının ve etiketlerinin adları ile senin Peer ID'n DeltaX kataloğunda herkese görünür."),
		dil.T("Bütün dalları ve etiketleri isteyen herkesçe klonlanabilir. Klonlanan kod geri alınamaz: projeyi sonradan gizlemek onu yalnızca katalogdan kaldırır."),
		dil.T("Yayınlamadan önce geçmişte parola, anahtar ya da kişisel veri olmadığından emin ol."),
		dil.T("Sorunlar, istekler ve sürüm notları grupta kalır."),
	}
}

// acikEkraniniAc, projenin görünürlük ekranını açar.
func (m model) acikEkraniniAc() model {
	if m.acik.aciklamaIn.CharLimit == 0 {
		m.acik = yeniAcikFormu()
	}
	m.acik.aciklamaIn.SetValue("")
	m.acik.konularIn.SetValue("")
	if a := m.aktifProje.Acik; a != nil {
		m.acik.aciklamaIn.SetValue(a.Aciklama)
		m.acik.konularIn.SetValue(strings.Join(a.Konular, ", "))
	}
	m.acik.odak = 0
	m.acik.aciklamaIn.Focus()
	m.acik.konularIn.Blur()
	m.notice, m.ekran = "", ekAcikDepo
	return m
}

func (m model) keyAcikDepo(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.notice, m.ekran = "", ekProjePaneli
		return m, nil
	case "tab", "shift+tab", "up", "down":
		m.acik.odak = 1 - m.acik.odak
		if m.acik.odak == 0 {
			m.acik.aciklamaIn.Focus()
			m.acik.konularIn.Blur()
		} else {
			m.acik.konularIn.Focus()
			m.acik.aciklamaIn.Blur()
		}
		return m, nil
	case "enter":
		return m.acikKaydet()
	case "ctrl+x":
		if b := m.acikBilgisiAl(); b.acik && b.engel == "" && !m.pending {
			m.onayTip, m.onayGeriEkran, m.ekran = onayAcikGizle, ekAcikDepo, ekOnay
		}
		return m, nil
	case "ctrl+r":
		// Klonun aynalığı (bkz. klon_ekran.go): yazı alanlarının ctrl+a'sı
		// satır başına gittiği için ctrl+r.
		return m.aynaDegistir()
	}
	var cmd tea.Cmd
	if m.acik.odak == 0 {
		m.acik.aciklamaIn, cmd = m.acik.aciklamaIn.Update(msg)
	} else {
		m.acik.konularIn, cmd = m.acik.konularIn.Update(msg)
	}
	return m, cmd
}

// acikKaydet, formu doğrular; ilk yayında onay sorar, güncellemeyi hemen
// yayınlar.
func (m model) acikKaydet() (tea.Model, tea.Cmd) {
	if m.pending {
		return m, nil
	}
	b := m.acikBilgisiAl()
	if b.engel != "" {
		m.notice, m.isErr = b.engel, true
		return m, nil
	}
	if b.kanalHatasi != "" {
		m.notice, m.isErr = b.kanalHatasi, true
		return m, nil
	}
	aciklama, err := acikAciklamaDenetle(m.acik.aciklamaIn.Value())
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	konular, err := acikKonulariAyristir(m.acik.konularIn.Value())
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	m.acik.taslak = AcikDepo{Aciklama: aciklama, Konular: konular}
	if !b.acik {
		m.onayTip, m.onayGeriEkran, m.ekran = onayAcikYayinla, ekAcikDepo, ekOnay
		return m, nil
	}
	return m.acikYayinlaBaslat(false)
}

// acikDepoSonucu, yayınlamanın ya da gizlemenin sonucudur.
type acikDepoSonucu struct {
	projeID       string
	h             imzaliKayit
	ilk, gizlendi bool
	err           error
}

// acikYayinlaBaslat, taslağı arka planda imzalayıp yayınlar.
func (m model) acikYayinlaBaslat(ilk bool) (tea.Model, tea.Cmd) {
	dataDir, projeID, ben, ad, a := m.dataDir, m.aktifProje.ID, m.identity.PeerID, m.identity.Name, m.acik.taslak
	m.pending = true
	return m, pendingCmd(m, func() tea.Msg {
		h, err := acikDepoYayinla(dataDir, projeID, ben, a, ad)
		return acikDepoSonucu{projeID: projeID, h: h, ilk: ilk, err: err}
	})
}

// acikGizleBaslat, projenin yayınını arka planda kaldırır.
func (m model) acikGizleBaslat() (tea.Model, tea.Cmd) {
	dataDir, projeID, ben := m.dataDir, m.aktifProje.ID, m.identity.PeerID
	m.pending = true
	return m, pendingCmd(m, func() tea.Msg {
		h, err := acikDepoGizle(dataDir, projeID, ben)
		return acikDepoSonucu{projeID: projeID, h: h, gizlendi: true, err: err}
	})
}

func (m model) acikDepoSonucuGeldi(msg acikDepoSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		if m.ekran == ekOnay {
			m.ekran = ekAcikDepo
		}
		m.notice, m.isErr = describeErr(msg.err), true
		return m, nil
	}
	if err := m.katalogaYayinla(msg.h); err != nil {
		m.notice, m.isErr = describeErr(err), true
	} else {
		switch {
		case msg.gizlendi:
			m.notice = dil.T("Proje gizlendi: katalogdan kaldırıldı. Daha önce klonlayanlardaki kopyalar kalır.")
		case msg.ilk:
			m.notice = dil.T("Proje herkese açık: katalogda yayınlandı. Dallar değiştikçe yayın kendiliğinden güncellenir.")
		default:
			m.notice = dil.T("Yayın güncellendi.")
		}
		m.isErr = false
	}
	if m.projeSonucuGuncelMi(msg.projeID) {
		m = m.projeyiTazele()
		if m.ekran == ekAcikDepo || m.ekran == ekOnay {
			m.ekran = ekProjePaneli
		}
	}
	return m, m.katalogKuyrukCmd()
}

func (m model) viewAcikDepo(w int) (string, []ui.Hint) {
	p := m.aktifProje
	b := m.acikBilgisiAl()
	var s strings.Builder
	if p.Acik != nil {
		s.WriteString(ui.S.Success.Render("● "+dil.T("Herkese açık")) + ui.S.Muted.Render("  "+dil.F("son yayın: %s", goreliZaman(p.Acik.Zaman, simdi()))) + "\n\n")
	} else {
		s.WriteString(ui.S.Muted.Render("○ "+dil.T("Gizli: yalnızca grup üyeleri görür.")) + "\n\n")
	}
	var ayna []ui.Hint
	if p.Kaynak != nil {
		s.WriteString(ui.S.Muted.Render(dil.T("Kaynak")+": ") + ui.Truncate(kaynakSatiri(*p), max(w-12, 10)) + "\n")
		s.WriteString(ui.S.Muted.Render(ui.Wrap(aynaMetni(*p), ui.Measure(w))) + "\n\n")
		ayna = []ui.Hint{ui.H("ctrl+r", dil.T("ayna"))}
	}
	if b.engel != "" {
		s.WriteString(ui.Notice(ui.KindWarning, b.engel) + "\n")
		return s.String(), append(ayna, ui.H("esc", dil.T("geri")))
	}
	if b.kanalHatasi != "" {
		s.WriteString(ui.Notice(ui.KindError, b.kanalHatasi) + "\n\n")
	}
	s.WriteString(ui.S.Muted.Render(dil.T("Açıklama")) + "\n" + stBorder.Render(m.acik.aciklamaIn.View()) + "\n")
	s.WriteString(ui.S.Muted.Render(dil.T("Konular (virgülle ayır: küçük harf, rakam ve tire; en çok 8)")) + "\n" + stBorder.Render(m.acik.konularIn.View()) + "\n\n")
	for _, u := range acikUyarilari() {
		s.WriteString(ui.S.Muted.Render(ui.Wrap("• "+u, ui.Measure(w))) + "\n")
	}
	kaydet := dil.T("herkese aç")
	if b.acik {
		kaydet = dil.T("güncelle")
	}
	ipuclari := []ui.Hint{ui.H("tab", dil.T("alan değiştir")), ui.H("enter", kaydet)}
	if b.acik {
		ipuclari = append(ipuclari, ui.H("ctrl+x", dil.T("gizle")))
	}
	return s.String(), append(append(ipuclari, ayna...), ui.H("esc", dil.T("vazgeç")))
}

// acikDepoDiyalogu, masaüstündeki görünürlük diyaloğudur.
func (m model) acikDepoDiyalogu() *arayuz.Diyalog {
	p := m.aktifProje
	b := m.acikBilgisiAl()
	govde := arayuz.Yigin()
	if p.Acik != nil {
		govde.Cocuklar = append(govde.Cocuklar, arayuz.Zengin(arayuz.Parca{Metin: "● " + dil.T("Herkese açık"), Stil: "iyi"},
			arayuz.Parca{Metin: "  " + dil.F("son yayın: %s", goreliZaman(p.Acik.Zaman, simdi())), Stil: "soluk"}))
	} else {
		govde.Cocuklar = append(govde.Cocuklar, arayuz.Metin("○ "+dil.T("Gizli: yalnızca grup üyeleri görür."), arayuz.Soluk))
	}
	if p.Kaynak != nil {
		etiket := dil.T("Ayna ol")
		if p.Kaynak.Ayna {
			etiket = dil.T("Aynalığı kapat")
		}
		govde.Cocuklar = append(govde.Cocuklar, arayuz.Kart(
			arayuz.AnahtarDeger(arayuz.Cift{Anahtar: dil.T("Kaynak"), Deger: kaynakSatiri(*p)}),
			arayuz.SatirOge(arayuz.Metin(aynaMetni(*p), arayuz.Soluk),
				arayuz.Dugme("aynaDegistir", etiket, arayuz.Hayalet, arayuz.DevreDisiIse(m.pending)))))
	}
	if b.engel != "" {
		govde.Cocuklar = append(govde.Cocuklar, arayuz.Metin(b.engel, arayuz.IleStil("uyari")))
		return &arayuz.Diyalog{ID: "acikDepoD", Baslik: dil.T("Görünürlük"), Govde: &govde, Dugmeler: []arayuz.Oge{arayuz.Dugme("vazgec", dil.T("Kapat"))}}
	}
	if b.kanalHatasi != "" {
		govde.Cocuklar = append(govde.Cocuklar, arayuz.Metin(b.kanalHatasi, arayuz.IleStil("hata")))
	}
	govde.Cocuklar = append(govde.Cocuklar, arayuz.Form("acikDepoFormu",
		arayuz.Girdi("aciklama", dil.T("Açıklama"), m.acik.aciklamaIn.Value(), arayuz.Odakli, arayuz.IleEnUzun(280),
			arayuz.IleYerTutucu(dil.T("Kısa açıklama (isteğe bağlı)…"))),
		arayuz.Girdi("konular", dil.T("Konular"), m.acik.konularIn.Value(), arayuz.IleEnUzun(240), arayuz.IleYerTutucu("go, p2p, cli"),
			arayuz.IleAciklama(dil.T("Virgülle ayır: küçük harf, rakam ve tire; en çok 8.")))))
	for _, u := range acikUyarilari() {
		govde.Cocuklar = append(govde.Cocuklar, arayuz.Metin("• "+u, arayuz.Soluk, arayuz.IleBoyut("kucuk")))
	}
	dugmeler := []arayuz.Oge{vazgecDugmesi()}
	kaydet := dil.T("Herkese aç")
	if b.acik {
		kaydet = dil.T("Güncelle")
		dugmeler = append(dugmeler, arayuz.Dugme("acikGizle", dil.T("Gizle"), arayuz.Tehlikeli, arayuz.DevreDisiIse(m.pending),
			arayuz.IleOnay(dil.T("Projeyi gizle"), dil.T("Proje katalogdan kaldırılır. Daha önce klonlayanlardaki kopyalar kalır."), dil.T("Gizle"))))
	}
	dugmeler = append(dugmeler, arayuz.Dugme("tamam", kaydet, arayuz.Birincil, arayuz.Gonderir, arayuz.DevreDisiIse(m.pending || b.kanalHatasi != "")))
	return &arayuz.Diyalog{ID: "acikDepoD", Baslik: dil.T("Görünürlük"), Govde: &govde, Dugmeler: dugmeler}
}

// acikDepoOlayi, görünürlüğün masaüstü olaylarıdır; işlenmediyse false döner.
func (m model) acikDepoOlayi(o arayuz.Olay) (tea.Model, tea.Cmd, bool) {
	switch o.ID {
	case "gorunurluk":
		m.ekran = ekProjePaneli
		yeni, cmd := m.projeIsleminiCalistir("y")
		return yeni, cmd, true
	case "acikDepoFormu":
		if m.ekran != ekAcikDepo {
			return m, nil, true
		}
		m.acik.aciklamaIn.SetValue(o.Degerler["aciklama"])
		m.acik.konularIn.SetValue(o.Degerler["konular"])
		yeni, cmd := m.acikKaydet()
		return yeni, cmd, true
	case "acikGizle":
		if m.ekran != ekAcikDepo || m.pending {
			return m, nil, true
		}
		if b := m.acikBilgisiAl(); !b.acik || b.engel != "" {
			return m, nil, true
		}
		yeni, cmd := m.acikGizleBaslat()
		return yeni, cmd, true
	}
	return m, nil, false
}

// ─── Onaylar ────────────────────────────────────────────────────────────────

// kesfetOnayMetni, Keşfet ve görünürlük onaylarının metnidir.
func (m model) kesfetOnayMetni() (baslik string, satirlar []string) {
	switch m.onayTip {
	case onayYazarGizle:
		o, ok := m.kesfetSecili()
		if !ok {
			return "", nil
		}
		return dil.T("Yazarı gizle"), []string{dil.F("%s yazarının bütün depoları kataloğundan kaldırılır ve yenileri alınmaz.", m.sahipEtiketi(o.K)),
			dil.T("Gizlemeyi Keşfet'te h ile kaldırabilirsin.")}
	case onayGizlemeleriKaldir:
		n := 0
		if m.kat != nil {
			n = len(m.kat.gizliler())
		}
		return dil.T("Gizlemeleri kaldır"), []string{dil.F("%d yazar gizli", n) + ".",
			dil.T("Gizlenen yazarların depoları yeniden görünür; kayıtları eşlerden yeniden istenir.")}
	case onayAcikYayinla:
		if m.aktifProje == nil {
			return "", nil
		}
		return dil.T("Herkese aç"), append([]string{dil.F("\"%s\" projesi herkese açılacak.", safe(m.aktifProje.Ad))}, acikUyarilari()...)
	case onayAcikGizle:
		if m.aktifProje == nil {
			return "", nil
		}
		return dil.T("Projeyi gizle"), []string{dil.F("\"%s\" projesi katalogdan kaldırılacak.", safe(m.aktifProje.Ad)),
			dil.T("Proje katalogdan kaldırılır. Daha önce klonlayanlardaki kopyalar kalır.")}
	}
	return "", nil
}

// kesfetOnaylandi, Keşfet ve görünürlük onaylarının "evet"idir.
func (m model) kesfetOnaylandi() (tea.Model, tea.Cmd) {
	switch m.onayTip {
	case onayYazarGizle:
		if o, ok := m.kesfetSecili(); ok {
			return m.yazariGizle(o.K.Sahip), nil
		}
		m.ekran = ekKesfet
	case onayGizlemeleriKaldir:
		return m.gizlemeleriKaldir()
	case onayAcikYayinla:
		if m.aktifProje != nil {
			return m.acikYayinlaBaslat(true)
		}
	case onayAcikGizle:
		if m.aktifProje != nil {
			return m.acikGizleBaslat()
		}
	}
	return m, nil
}

// gorunurlukDugmesi, projenin araç çubuğundaki görünürlük düğmesidir: proje
// herkese açıksa bunu söyler.
func (m model) gorunurlukDugmesi() arayuz.Oge {
	if m.aktifProje != nil && m.aktifProje.Acik != nil {
		return arayuz.Dugme("gorunurluk", dil.T("Herkese açık"), arayuz.Hayalet, arayuz.IleIkon("kure"), arayuz.DevreDisiIse(m.pending))
	}
	return arayuz.Dugme("gorunurluk", dil.T("Görünürlük"), arayuz.Hayalet, arayuz.IleIkon("kure"), arayuz.DevreDisiIse(m.pending))
}
