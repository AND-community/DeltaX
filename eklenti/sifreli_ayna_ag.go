package eklenti

// sifreli_ayna_ag.go — şifreli aynanın modeldeki işleyişi: denetim
// iletileri, aynaya bırakma ve aynadan alma, aynanın sunumu, dosya onayları
// ve dakikalık tur (bkz. sifreli_ayna.go). Tur, katalog turunda ve AND'ın
// arka plan zamanlayıcısı DeltaX'i uyandırdığında çalışır.

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/pluginapi"
	"github.com/lucian95511/and/ui"
)

// sAyna, modelin şifreli ayna durumudur (işaretçi; yalnızca Update içinde
// değişir).
type sAyna struct {
	ist saIstemci

	// Aynanın tarafı: gelen istekler ve barındırılan gruplar (ekran için
	// önbellek), eş başına son sunum ve son istek, süren sunum sayısı.
	gelen        []aynaIstegi
	barindirilan []barindirilanGrup
	sonSunum     map[string]time.Time
	sonIstek     map[string]time.Time
	sunuluyor    int

	// Üyenin tarafı: istenip beklenen demetler, süren yüklemeler, yetkilinin
	// aynaya son üye listesi gönderimi.
	cekiliyor      map[string]time.Time
	yukleniyor     map[string]bool
	sonUyeGonderim map[string]time.Time
	sonZamanlayici time.Time

	// Ekranlar.
	idx      int
	bIdx     int
	ekleIn   textinput.Model
	oneriIdx int
	secili   string // onaylanan işlemin hedefi (ayna Peer ID'si ya da grup)
	// ekleGeri, ayna ekleme ekranından vazgeçilince dönülen ekrandır
	// (terminalde aynalar listesi, masaüstünde grup görünümü).
	ekleGeri ekran
}

func yeniSAyna(dataDir string, simdi time.Time) *sAyna {
	in := textinput.New()
	in.Placeholder = dil.T("Ayna olacak düğümün Peer ID'si (12D3Koo…)")
	in.CharLimit = 128
	ui.StyleInput(&in)
	return &sAyna{ist: saIstemciOku(dataDir), gelen: aynaIstekleriOku(dataDir, simdi), barindirilan: barindirilanlar(dataDir),
		sonSunum: map[string]time.Time{}, sonIstek: map[string]time.Time{}, cekiliyor: map[string]time.Time{},
		yukleniyor: map[string]bool{}, sonUyeGonderim: map[string]time.Time{}, ekleIn: in, oneriIdx: -1}
}

// saHazir, şifreli aynanın kullanılabildiğidir (P2P kanalı açık).
func (m model) saHazir() bool {
	return m.sa != nil && m.katAg != nil && m.katAg.durum == katalogAcik
}

func (m model) saGonder(hedef, tur string, sa sAynaMesaji) {
	if m.katAg != nil {
		m.katAg.kuyrugaEkle(hedef, saIletisi(tur, sa))
	}
}

func (m model) saKaydet() {
	if m.sa != nil {
		m.sa.ist.kaydet(m.dataDir)
	}
}

// saGrubuGuncelle, değişen grubu modelin kopyalarına yazar.
func (m model) saGrubuGuncelle(g Grup) model {
	if m.aktifGrup != nil && m.aktifGrup.ID == g.ID {
		*m.aktifGrup = g
	}
	m.gruplar = gruplariListele(m.dataDir)
	return m
}

// erisilebilir, aynaya şu an dosya gönderilebilir mi: AND'a bağlı ya da az
// önce yanıt verdi.
func (m model) erisilebilir(ayna string, b *saBaglanti, simdi time.Time) bool {
	return m.cevrimici[ayna] || (b != nil && !b.SonYanit.IsZero() && simdi.Sub(b.SonYanit) < saErisimSuresi)
}

// ─── Denetim iletileri ──────────────────────────────────────────────────────

// sAynaIletisiIsle, katalog kanalından gelen bir şifreli ayna iletisini
// işler. Yalnızca doğrudan iletiler sayılır; gönderen, AND'ın imzasıyla
// doğrulanmış Peer ID'dir.
func (m model) sAynaIletisiIsle(km katalogMesaji, gonderen, gonderenAd string, dogrudan bool, simdi time.Time) (model, tea.Cmd) {
	sa := km.SA
	if m.sa == nil || !dogrudan || sa == nil || !reRastgeleID.MatchString(sa.Grup) || gonderen == m.identity.PeerID {
		return m, nil
	}
	switch km.T {
	case saIste:
		return m.saIstekGeldi(*sa, gonderen, gonderenAd, simdi), m.katalogKuyrukCmd()
	case saYanit:
		return m.saYanitGeldi(*sa, gonderen, gonderenAd, simdi)
	case saUyeler:
		if b, err := barindirilanOku(m.dataDir, sa.Grup); err == nil && b.yetkiliMi(gonderen) {
			if uyeler := saUyeleriTemizle(sa.Uyeler); len(uyeler) > 0 {
				b.Uyeler = uyeler
			}
			if ad := saAdTemizle(sa.Ad); ad != "" {
				b.Ad = ad
			}
			if gonderen == b.Kurucu && len(sa.Yetkililer) > 0 {
				b.Yetkililer = saPeerleriTemizle(sa.Yetkililer)
			}
			_ = barindirilanKaydet(m.dataDir, b)
			m.sa.barindirilan = barindirilanlar(m.dataDir)
		}
		return m, nil
	case saSifirla:
		if b, err := barindirilanOku(m.dataDir, sa.Grup); err == nil && b.yetkiliMi(gonderen) {
			if _, err := barindirmayiSifirla(m.dataDir, sa.Grup); err == nil {
				m.sa.barindirilan = barindirilanlar(m.dataDir)
				m = m.bildirGuncelle(dil.F("\"%s\" grubunun aynandaki paketleri yetkilisinin isteğiyle silindi.", safe(b.Ad)), false)
			}
		}
		return m, nil
	case saBirak:
		return m.saBirakGeldi(*sa, gonderen)
	case saCek:
		return m.saCekGeldi(*sa, gonderen, simdi)
	case saDurum:
		return m.saDurumGeldi(*sa, gonderen, simdi)
	}
	return m, nil
}

// saIstekGeldi: bir grubun yetkilisi bu düğümden ayna olmasını istiyor.
// İstek kullanıcıya sorulur; aynı grup zaten barındırılıyorsa ve isteyen
// onun yetkilisiyse hemen kabul edilir (gruba yeniden eklenme).
func (m model) saIstekGeldi(sa sAynaMesaji, gonderen, gonderenAd string, simdi time.Time) model {
	if son, ok := m.sa.sonIstek[gonderen]; ok && simdi.Sub(son) < saIstekAraligi {
		return m
	}
	if len(m.sa.sonIstek) >= katalogEsSiniri {
		clear(m.sa.sonIstek)
	}
	m.sa.sonIstek[gonderen] = simdi
	yetkililer := saPeerleriTemizle(sa.Yetkililer)
	uyeler := saUyeleriTemizle(sa.Uyeler)
	if !slices.Contains(yetkililer, gonderen) || len(uyeler) == 0 || !pluginapi.GecerliPeerID(sa.Kurucu) {
		return m
	}
	if b, err := barindirilanOku(m.dataDir, sa.Grup); err == nil {
		if b.yetkiliMi(gonderen) {
			b.Uyeler = uyeler
			_ = barindirilanKaydet(m.dataDir, b)
			m.saGonder(gonderen, saYanit, sAynaMesaji{Grup: b.Grup, Kabul: true, Nesil: b.Nesil, Kota: b.Kota})
		}
		return m
	}
	ist := aynaIstegi{Grup: sa.Grup, Ad: saAdTemizle(sa.Ad), Isteyen: gonderen, IsteyenAd: saAdTemizle(gonderenAd), Kurucu: sa.Kurucu,
		Yetkililer: yetkililer, Uyeler: uyeler, Zaman: simdi.UTC()}
	gelen := aynaIstekleriOku(m.dataDir, simdi)
	gelen = slices.DeleteFunc(gelen, func(i aynaIstegi) bool { return i.Grup == ist.Grup && i.Isteyen == ist.Isteyen })
	if len(gelen) >= saIstekSiniri {
		return m
	}
	gelen = append(gelen, ist)
	_ = aynaIstekleriKaydet(m.dataDir, gelen)
	m.sa.gelen = gelen
	kim := ist.IsteyenAd
	if kim == "" {
		kim = kisaPeer(gonderen)
	}
	return m.bildirGuncelle(dil.F("%s, \"%s\" grubu için şifreli ayna olmanı istiyor (Ana menü › Şifreli ayna).", safe(kim), safe(ist.Ad)), false)
}

// saYanitGeldi: istek gönderdiğimiz düğüm yanıt verdi. Kabul ettiyse gruba
// ayna olarak eklenir ve üyelere yayılır.
func (m model) saYanitGeldi(sa sAynaMesaji, gonderen, gonderenAd string, simdi time.Time) (model, tea.Cmd) {
	k := saAnahtar(sa.Grup, gonderen)
	if _, ok := m.sa.ist.Istekler[k]; !ok {
		return m, nil
	}
	delete(m.sa.ist.Istekler, k)
	defer m.saKaydet()
	g, err := grupOku(m.dataDir, sa.Grup)
	if err != nil || !g.yetkiliMi(m.identity.PeerID) {
		return m, nil
	}
	ad := saAdTemizle(gonderenAd)
	if ad == "" {
		ad = kisaPeer(gonderen)
	}
	if !sa.Kabul {
		return m.bildirGuncelle(dil.F("%s, \"%s\" grubunun şifreli aynası olmayı kabul etmedi.", safe(ad), safe(g.Ad)), false), nil
	}
	if !g.aynaMi(gonderen) {
		g.Aynalar = append(g.Aynalar, Uye{Ad: ad, PeerID: gonderen})
		if err := grupKaydet(m.dataDir, g); err != nil {
			return m.bildirGuncelle(dil.T("Grup kaydedilemedi: ")+describeErr(err), true), nil
		}
	}
	b := m.sa.ist.baglanti(g.ID, gonderen)
	b.Nesil, b.Kota, b.SonYanit, b.Durum, b.Hata = sa.Nesil, sa.Kota, simdi, "", ""
	m = m.saGrubuGuncelle(g)
	m = m.bildirGuncelle(dil.F("%s artık \"%s\" grubunun şifreli aynası: gönderirken değişikliklerin oraya da bırakılır.", safe(ad), safe(g.Ad)), false)
	return m, rosterYayinCmd(m.client, g, m.kendiUye())
}

// saBirakGeldi: ya bir yetkili bu düğümden grubu bırakmasını istiyor ya da
// grubun aynası barındırmayı bıraktığını bildiriyor.
func (m model) saBirakGeldi(sa sAynaMesaji, gonderen string) (model, tea.Cmd) {
	if b, err := barindirilanOku(m.dataDir, sa.Grup); err == nil && b.yetkiliMi(gonderen) {
		if barindirmayiBirak(m.dataDir, sa.Grup) == nil {
			m.sa.barindirilan = barindirilanlar(m.dataDir)
			m = m.bildirGuncelle(dil.F("\"%s\" grubu artık aynanda değil: yetkilisi aynayı gruptan çıkardı.", safe(b.Ad)), false)
		}
		return m, nil
	}
	g, err := grupOku(m.dataDir, sa.Grup)
	if err != nil || !g.aynaMi(gonderen) {
		return m, nil
	}
	ad := m.aynaAdi(g, gonderen)
	m.sa.ist.baglanti(g.ID, gonderen).Durum = saDurumYok
	m.saKaydet()
	if !g.yetkiliMi(m.identity.PeerID) {
		return m, nil
	}
	g.Aynalar = slices.DeleteFunc(g.Aynalar, func(u Uye) bool { return u.PeerID == gonderen })
	if err := grupKaydet(m.dataDir, g); err != nil {
		return m, nil
	}
	delete(m.sa.ist.Baglantilar, saAnahtar(g.ID, gonderen))
	m.saKaydet()
	aynaBildiklerininSifirla(m.dataDir, g.ID, gonderen)
	m = m.saGrubuGuncelle(g)
	m = m.bildirGuncelle(dil.F("%s, \"%s\" grubunun şifreli aynası olmayı bıraktı; gruptan çıkarıldı.", safe(ad), safe(g.Ad)), false)
	return m, rosterYayinCmd(m.client, g, m.kendiUye())
}

// saCekGeldi: bir üye imlecinden sonraki paketleri istiyor.
func (m model) saCekGeldi(sa sAynaMesaji, gonderen string, simdi time.Time) (model, tea.Cmd) {
	b, err := barindirilanOku(m.dataDir, sa.Grup)
	uye := err == nil && b.uyeMi(gonderen)
	if son, ok := m.sa.sonSunum[gonderen]; ok && simdi.Sub(son) < saSunumAraligi {
		// Çok sık: üyeye "meşgul" denir (az sonra yeniden ister), başkası
		// yanıtsız kalır.
		if uye {
			d := b.durumIletisi()
			d.Durum = saDurumMesgul
			m.saGonder(gonderen, saDurum, d)
			return m, m.katalogKuyrukCmd()
		}
		return m, nil
	}
	if len(m.sa.sonSunum) >= katalogEsSiniri {
		clear(m.sa.sonSunum)
	}
	m.sa.sonSunum[gonderen] = simdi
	if !uye {
		// Barındırılmayan grup ya da üye olmayan isteyen: bunu yalnızca
		// söyler, başka bir şey açığa vurmaz.
		m.saGonder(gonderen, saDurum, sAynaMesaji{Grup: sa.Grup, Durum: saDurumYok})
		return m, m.katalogKuyrukCmd()
	}
	sonra := sa.Sonra
	if sa.Nesil != b.Nesil {
		sonra = 0
	}
	if b.Son <= sonra {
		m.saGonder(gonderen, saDurum, b.durumIletisi())
		return m, m.katalogKuyrukCmd()
	}
	if m.sa.sunuluyor >= saEsZamanliSunum {
		d := b.durumIletisi()
		d.Durum = saDurumMesgul
		m.saGonder(gonderen, saDurum, d)
		return m, m.katalogKuyrukCmd()
	}
	m.sa.sunuluyor++
	return m, saSunCmd(m.client, m.dataDir, b, gonderen, sonra)
}

// saSunulduMsg, aynanın bir üyeye demet gönderiminin sonucudur.
type saSunulduMsg struct {
	grup, hedef string
	bos         bool
	err         error
}

func saSunCmd(c istemci, dataDir string, b barindirilanGrup, hedef string, sonra uint64) tea.Cmd {
	return func() tea.Msg {
		yol, n, err := aynaDemetiYaz(dataDir, b, sonra)
		if err != nil || n == 0 {
			return saSunulduMsg{grup: b.Grup, hedef: hedef, bos: true, err: err}
		}
		defer os.Remove(yol) //nolint:errcheck
		return saSunulduMsg{grup: b.Grup, hedef: hedef, err: c.SendFile(hedef, yol)}
	}
}

func (m model) saSunuldu(msg saSunulduMsg) (tea.Model, tea.Cmd) {
	if m.sa == nil {
		return m, nil
	}
	m.sa.sunuluyor = max(0, m.sa.sunuluyor-1)
	if msg.bos {
		// Dizindeki paketler diskte yok: üye boşuna beklemesin.
		if b, err := barindirilanOku(m.dataDir, msg.grup); err == nil {
			m.saGonder(msg.hedef, saDurum, b.durumIletisi())
		}
		return m, m.katalogKuyrukCmd()
	}
	return m, nil
}

// saDurumGeldi: aynanın durumu (gönderecek bir şey yok, dolu, meşgul ya da
// grubu barındırmıyor).
func (m model) saDurumGeldi(sa sAynaMesaji, gonderen string, simdi time.Time) (model, tea.Cmd) {
	g, err := grupOku(m.dataDir, sa.Grup)
	if err != nil || !g.aynaMi(gonderen) {
		return m, nil
	}
	k := saAnahtar(g.ID, gonderen)
	b := m.sa.ist.baglanti(g.ID, gonderen)
	delete(m.sa.cekiliyor, k)
	b.SonYanit, b.Durum, b.Hata = simdi, sa.Durum, ""
	if sa.Durum != saDurumYok {
		b.Son, b.Kullanilan, b.Kota = sa.Son, sa.Kullanilan, sa.Kota
	}
	if sa.Durum == saDurumMesgul {
		// Ayna meşgul: bir sonraki turda (aralığı beklemeden) yeniden istenir.
		b.SonCek = simdi.Add(saMesgulBekleme - saCekAraligi)
	}
	if sa.Nesil != "" && sa.Nesil != b.Nesil {
		if b.Nesil != "" {
			// Ayna boşaldı: bildiklerimizi yeniden bırakırız.
			for _, k := range aynaBildiklerininSifirla(m.dataDir, g.ID, gonderen) {
				pid, dal, _ := strings.Cut(k, "/")
				b.bekleyenEkle(pid, dal)
			}
		}
		b.Nesil, b.Imlec = sa.Nesil, 0
	}
	m.saKaydet()
	if sa.Durum == saDurumYok || sa.Durum == saDurumDolu {
		return m, nil
	}
	if cmd := m.saYuklemeCmd(g, gonderen, simdi, false); cmd != nil {
		return m, cmd
	}
	return m, nil
}

// ─── Tur ────────────────────────────────────────────────────────────────────

// sAynaTik, grupların aynalarıyla eşitlenmesidir: aralık dolduysa (ya da
// zorla) imleçten sonrakileri ister, bekleyen gönderimleri ve henüz
// bırakılmamış olayları aynaya bırakır; yetkili, aynanın üye listesini arada
// bir tazeler.
func (m model) sAynaTik(simdi time.Time, zorla bool) []tea.Cmd {
	if !m.saHazir() {
		return nil
	}
	var cmds []tea.Cmd
	for k, t := range m.sa.ist.Istekler {
		if simdi.Sub(t) > saIstekOmru {
			delete(m.sa.ist.Istekler, k)
		}
	}
	for _, g := range m.gruplar {
		for _, a := range g.Aynalar {
			if cmd := m.saEsitle(g, a.PeerID, simdi, zorla); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}
	m.saKaydet()
	return append(cmds, m.katalogKuyrukCmd())
}

// saEsitle, tek bir aynayla turdur.
func (m model) saEsitle(g Grup, ayna string, simdi time.Time, zorla bool) tea.Cmd {
	k := saAnahtar(g.ID, ayna)
	b := m.sa.ist.baglanti(g.ID, ayna)
	if b.Durum == saDurumYok && !zorla && simdi.Sub(b.SonCek) < saYokBekleme {
		// Ayna grubu barındırmıyor ya da bizi henüz üye bilmiyor (yeni
		// üyenin listesi aynaya sonra ulaşabilir): seyrek yeniden sorulur.
		return nil
	}
	if t, ok := m.sa.cekiliyor[k]; ok && simdi.Sub(t) > saYanitBekleme {
		delete(m.sa.cekiliyor, k)
		b.Hata = dil.T("yanıt vermedi")
	}
	if _, bekliyor := m.sa.cekiliyor[k]; !bekliyor && (zorla || simdi.Sub(b.SonCek) >= saCekAraligi) {
		b.SonCek = simdi
		m.sa.cekiliyor[k] = simdi
		m.saGonder(ayna, saCek, sAynaMesaji{Grup: g.ID, Nesil: b.Nesil, Sonra: b.Imlec})
	}
	if g.yetkiliMi(m.identity.PeerID) && (zorla || simdi.Sub(m.sa.sonUyeGonderim[k]) > saUyeYenileme) {
		m.sa.sonUyeGonderim[k] = simdi
		m.saGonder(ayna, saUyeler, saUyelerMesaji(g))
	}
	return m.saYuklemeCmd(g, ayna, simdi, false)
}

func saUyelerMesaji(g Grup) sAynaMesaji {
	sa := sAynaMesaji{Grup: g.ID, Ad: g.Ad, Kurucu: g.KurucuPeer, Yetkililer: saYetkilileri(g), Uyeler: saUyeListesi(g)}
	if len(saIletisi(saUyeler, sa)) > katalogIletiSiniri {
		// Çok kalabalık grup: adlar düşer, Peer ID'ler (yetki için yeterli) kalır.
		for i := range sa.Uyeler {
			sa.Uyeler[i].Ad = ""
		}
	}
	return sa
}

// zamanlayiciGeldi, AND'ın arka plan zamanlayıcısının uyandırmasıdır:
// aynalarla hemen eşitlenir (çok sık gelirse yok sayılır).
func (m model) zamanlayiciGeldi() (tea.Model, tea.Cmd) {
	if m.sa == nil {
		return m, nil
	}
	an := simdi()
	if !m.sa.sonZamanlayici.IsZero() && an.Sub(m.sa.sonZamanlayici) < saZamanlayiciAz {
		return m, nil
	}
	m.sa.sonZamanlayici = an
	return m, tea.Batch(m.sAynaTik(an, false)...)
}

// ─── Aynaya bırakma ─────────────────────────────────────────────────────────

// saYuklendiMsg, aynaya bırakma turunun sonucudur.
type saYuklendiMsg struct {
	grup, ayna string
	islenen    []string // bitenler ("projeID/dal"; dal boşsa olaylar)
	nesne      int
	err        error
	kullanici  bool // kullanıcının gönderiminden (bildirim gösterilir)
}

// saYuklemeCmd, aynaya bırakılacak bir şey varsa ve ayna erişilebilirse
// bırakma turunu başlatır: bekleyen gönderimler ve henüz bırakılmamış
// olaylar.
func (m model) saYuklemeCmd(g Grup, ayna string, simdi time.Time, kullanici bool) tea.Cmd {
	k := saAnahtar(g.ID, ayna)
	b := m.sa.ist.baglanti(g.ID, ayna)
	if m.sa.yukleniyor[k] || b.Durum == saDurumYok || b.Durum == saDurumDolu || !m.erisilebilir(ayna, b, simdi) {
		return nil
	}
	isler := slices.Clone(b.Bekleyen)
	for _, p := range projeleriListele(m.dataDir, g.ID) {
		if p.GonderilenOlay[ayna] < len(olayDizini(m.dataDir, p.ID)) && !slices.ContainsFunc(isler, func(s string) bool { return strings.HasPrefix(s, p.ID+"/") }) {
			isler = append(isler, p.ID+"/")
		}
	}
	if len(isler) == 0 {
		return nil
	}
	m.sa.yukleniyor[k] = true
	c, dataDir, ben := m.client, m.dataDir, m.identity.PeerID
	return func() tea.Msg {
		r := saYuklendiMsg{grup: g.ID, ayna: ayna, kullanici: kullanici}
		for _, is := range isler {
			pid, dal, _ := strings.Cut(is, "/")
			n, err := aynayaYukle(c, dataDir, g, pid, ayna, dal, ben, simdi)
			if err != nil && !errors.Is(err, errAynaGuncel) && !os.IsNotExist(err) {
				r.err = err
				break
			}
			r.nesne += n
			r.islenen = append(r.islenen, is)
		}
		return r
	}
}

func (m model) saYuklendi(msg saYuklendiMsg) (tea.Model, tea.Cmd) {
	if m.sa == nil {
		return m, nil
	}
	k := saAnahtar(msg.grup, msg.ayna)
	delete(m.sa.yukleniyor, k)
	b := m.sa.ist.baglanti(msg.grup, msg.ayna)
	b.Bekleyen = slices.DeleteFunc(b.Bekleyen, func(s string) bool { return slices.Contains(msg.islenen, s) })
	if msg.nesne > 0 {
		b.SonYukleme = simdi()
	}
	b.Hata = ""
	if msg.err != nil {
		b.Hata = dil.T("bırakılamadı")
	}
	m.saKaydet()
	if m.aktifProje != nil {
		m = m.projeyiTazele()
	}
	if !msg.kullanici {
		return m, nil
	}
	g, _ := grupOku(m.dataDir, msg.grup)
	ad := m.aynaAdi(g, msg.ayna)
	switch {
	case msg.err != nil:
		m = m.bildirGuncelle(dil.F("Şifreli aynaya (%s) bırakılamadı: %s", ad, describeErr(msg.err)), true)
	case msg.nesne > 0:
		m = m.bildirGuncelle(dil.F("Şifreli aynaya (%s) %d nesne bırakıldı; üyeler açılınca alacak.", ad, msg.nesne), false)
	}
	return m, nil
}

// aynalaraGonder, kullanıcının gönderimini grubun aynalarına da bırakır:
// erişilebilir aynalara hemen, diğerlerine bağlanınca. Bekleyen ayna
// sayısını ve hemen başlayan bırakmaları döner.
func (m model) aynalaraGonder(g Grup, p Proje, simdi time.Time) (int, []tea.Cmd) {
	if m.sa == nil || len(g.Aynalar) == 0 {
		return 0, nil
	}
	var cmds []tea.Cmd
	for _, a := range g.Aynalar {
		b := m.sa.ist.baglanti(g.ID, a.PeerID)
		b.bekleyenEkle(p.ID, p.AktifDal)
		if cmd := m.saYuklemeCmd(g, a.PeerID, simdi, true); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	m.saKaydet()
	return len(g.Aynalar), cmds
}

// olaylariAynalaraBirak, yeni olayları erişilebilir aynalara bırakır
// (erişilemeyenlere tur bırakır).
func (m model) olaylariAynalaraBirak() []tea.Cmd {
	if m.sa == nil || m.aktifGrup == nil {
		return nil
	}
	var cmds []tea.Cmd
	an := simdi()
	for _, a := range m.aktifGrup.Aynalar {
		if cmd := m.saYuklemeCmd(*m.aktifGrup, a.PeerID, an, false); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return cmds
}

// ─── Aynadan alma ───────────────────────────────────────────────────────────

// saAlindiMsg, aynadan gelen bir demetin uygulanmasının sonucudur.
type saAlindiMsg struct {
	grup, ayna string
	alim       saAlim
	err        error
}

func saDemetUygulaCmd(dataDir string, g Grup, ayna, ben, yol string, b saBaglanti) tea.Cmd {
	return func() tea.Msg {
		defer os.Remove(yol) //nolint:errcheck
		a, err := aynaDemetiniUygula(dataDir, g, ayna, ben, yol, b)
		return saAlindiMsg{grup: g.ID, ayna: ayna, alim: a, err: err}
	}
}

func (m model) saAlindi(msg saAlindiMsg) (tea.Model, tea.Cmd) {
	if m.sa == nil {
		return m, nil
	}
	k := saAnahtar(msg.grup, msg.ayna)
	delete(m.sa.cekiliyor, k)
	b := m.sa.ist.baglanti(msg.grup, msg.ayna)
	an := simdi()
	if msg.err != nil {
		b.Hata = dil.T("bozuk demet")
		m.saKaydet()
		return m, nil
	}
	a := msg.alim
	b.Nesil, b.Imlec, b.Son, b.SonAlim, b.SonYanit, b.Hata = a.nesil, a.imlec, a.son, an, an, ""
	if b.Durum == saDurumYok || b.Durum == saDurumMesgul {
		b.Durum = ""
	}
	for _, y := range a.yeniden {
		pid, dal, _ := strings.Cut(y, "/")
		b.bekleyenEkle(pid, dal)
	}
	var cmds []tea.Cmd
	if a.devam {
		b.SonCek = an
		m.sa.cekiliyor[k] = an
		m.saGonder(msg.ayna, saCek, sAynaMesaji{Grup: msg.grup, Nesil: b.Nesil, Sonra: b.Imlec})
		cmds = append(cmds, m.katalogKuyrukCmd())
	}
	m.saKaydet()
	if a.paket > 0 || a.hatali > 0 {
		m = m.aynadanGelenleriGoster(msg.grup, a)
	}
	for pid, olaylar := range a.olaylar {
		var bcmd tea.Cmd
		if m, bcmd, _ = m.olayBildir(pid, olaylar); bcmd != nil {
			cmds = append(cmds, bcmd)
		}
	}
	if g, err := grupOku(m.dataDir, msg.grup); err == nil {
		if cmd := m.saYuklemeCmd(g, msg.ayna, an, false); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return m, tea.Batch(cmds...)
}

// aynadanGelenleriGoster, alınan paketleri ekrana yansıtır ve bildirir.
func (m model) aynadanGelenleriGoster(grupID string, a saAlim) model {
	if m.aktifGrup != nil && m.aktifGrup.ID == grupID {
		m.projeler = projeleriListele(m.dataDir, grupID)
		if m.ekran == ekGrupPaneli {
			m = m.projeYenileriHesapla()
		}
	}
	if m.aktifProje != nil && slices.Contains(a.projeler, m.aktifProje.ID) {
		m = m.projeyiTazele()
		if len(a.olaylar[m.aktifProje.ID]) > 0 || istekEkraniMi(m.ekran) {
			m = m.konulariYukle()
		}
		if len(a.olaylar[m.aktifProje.ID]) > 0 {
			m = m.surumleriYukle().acikOgeyiGorulduSay()
		}
	}
	switch {
	case a.hatali > 0 && a.paket == 0:
		return m.bildirGuncelle(dil.F("Şifreli aynadan gelen %d paket doğrulanamadı ve atlandı.", a.hatali), true)
	case len(a.uclar) > 0:
		return m.bildirGuncelle(dil.F("Şifreli aynadan %d paket alındı (%d nesne) — Uzak Dallar'dan birleştirebilirsin.", a.paket, a.nesne), false)
	case a.paket > 0:
		return m.bildirGuncelle(dil.F("Şifreli aynadan %d paket alındı (%d nesne).", a.paket, a.nesne), false)
	}
	return m
}

// ─── Dosyalar ───────────────────────────────────────────────────────────────

// saDosyaOnayi, şifreli ayna dosyalarının onayıdır (sorulmaz). İkinci değer,
// dosyanın şifreli ayna dosyası olup olmadığıdır.
func (m model) saDosyaOnayi(req pluginapi.FileConsentReq) (tea.Cmd, bool) {
	ad := filepath.Base(req.Filename)
	if _, ok := saDosyaAyristir(ad, saYuklemeOneki); ok {
		return onayCmd(m.client, req.TransferID, aynayaYuklemeKabulMu(m.dataDir, ad, req.SenderID, req.Size)), true
	}
	if grupID, ok := saDosyaAyristir(ad, saDemetOneki); ok {
		return onayCmd(m.client, req.TransferID, m.saDemetBekleniyor(grupID, req.SenderID) && req.Size > 0 && req.Size <= saDemetAlimSiniri), true
	}
	return nil, false
}

// saDemetBekleniyor, grubun aynasından istenip beklenen bir demet var mı.
func (m model) saDemetBekleniyor(grupID, gonderen string) bool {
	if m.sa == nil {
		return false
	}
	t, ok := m.sa.cekiliyor[saAnahtar(grupID, gonderen)]
	if !ok || simdi().Sub(t) > saYanitBekleme {
		return false
	}
	g, err := grupOku(m.dataDir, grupID)
	return err == nil && g.aynaMi(gonderen)
}

// saDosyaGeldi, inen bir şifreli ayna dosyasını işler. İkinci değer,
// dosyanın şifreli ayna dosyası olup olmadığıdır.
func (m model) saDosyaGeldi(fm pluginapi.FileMsg) (model, tea.Cmd, bool) {
	ad := filepath.Base(fm.Filename)
	if _, ok := saDosyaAyristir(ad, saYuklemeOneki); ok {
		if _, _, err := aynaPaketiEkle(m.dataDir, fm.SavePath, fm.From, simdi()); err == nil && m.sa != nil {
			m.sa.barindirilan = barindirilanlar(m.dataDir)
		}
		return m, nil, true
	}
	grupID, ok := saDosyaAyristir(ad, saDemetOneki)
	if !ok {
		return m, nil, false
	}
	if !m.saDemetBekleniyor(grupID, fm.From) {
		_ = os.Remove(fm.SavePath)
		return m, nil, true
	}
	g, _ := grupOku(m.dataDir, grupID)
	b := *m.sa.ist.baglanti(grupID, fm.From)
	return m, saDemetUygulaCmd(m.dataDir, g, fm.From, m.identity.PeerID, fm.SavePath, b), true
}

// ─── Yetkilinin işlemleri ───────────────────────────────────────────────────

// aynaEkle, düğümden grubun şifreli aynası olmasını ister.
func (m model) aynaEkle(peer string) (model, tea.Cmd) {
	g := m.aktifGrup
	peer = strings.TrimSpace(peer)
	switch {
	case g == nil:
		return m, nil
	case !g.yetkiliMi(m.identity.PeerID):
		m.notice, m.isErr = dil.T("Şifreli aynayı yalnızca kurucu ya da bir yönetici ekleyebilir."), true
		return m, nil
	case !m.saHazir():
		m.notice, m.isErr = m.saKapaliMetni(), true
		return m, nil
	case peer == "":
		m.notice, m.isErr = dil.T("Peer ID boş olamaz."), true
		return m, nil
	case !pluginapi.GecerliPeerID(peer):
		m.notice, m.isErr = dil.T("Bu bir Peer ID değil (12D3KooW… ile başlar; kişi kendi ID'sini Kimlik ekranından paylaşabilir)."), true
		return m, nil
	case peer == m.identity.PeerID:
		m.notice, m.isErr = dil.T("Kendini ayna olarak ekleyemezsin: ayna, grubun dışında sürekli açık duran bir düğümdür."), true
		return m, nil
	case g.uyeMi(peer):
		m.notice, m.isErr = dil.T("Bu kişi grubun üyesi: üyeler zaten her şeyi bilir, ayna olamaz."), true
		return m, nil
	case g.aynaMi(peer):
		m.notice, m.isErr = dil.T("Bu düğüm zaten grubun şifreli aynası."), true
		return m, nil
	}
	ist := saUyelerMesaji(*g)
	m.saGonder(peer, saIste, ist)
	m.sa.ist.Istekler[saAnahtar(g.ID, peer)] = simdi()
	m.saKaydet()
	m.sa.ekleIn.SetValue("")
	m.notice, m.isErr = dil.T("İstek gönderildi: ayna sahibi kabul edince gruba eklenir ve üyelere yayılır."), false
	m.ekran = ekSifreliAynalar
	return m, m.katalogKuyrukCmd()
}

// aynaKaldir, aynayı gruptan çıkarır ve sakladıklarını silmesini ister.
func (m model) aynaKaldir(peer string) (model, tea.Cmd) {
	g := m.aktifGrup
	if g == nil || !g.yetkiliMi(m.identity.PeerID) || !g.aynaMi(peer) {
		return m, nil
	}
	ad := m.aynaAdi(*g, peer)
	yeni := *g
	yeni.Aynalar = slices.DeleteFunc(slices.Clone(g.Aynalar), func(u Uye) bool { return u.PeerID == peer })
	if err := grupKaydet(m.dataDir, yeni); err != nil {
		m.notice, m.isErr = dil.T("Grup kaydedilemedi: ")+describeErr(err), true
		return m, nil
	}
	m.saGonder(peer, saBirak, sAynaMesaji{Grup: g.ID})
	delete(m.sa.ist.Baglantilar, saAnahtar(g.ID, peer))
	m.saKaydet()
	aynaBildiklerininSifirla(m.dataDir, g.ID, peer)
	m = m.saGrubuGuncelle(yeni)
	m.sa.idx = max(0, min(m.sa.idx, len(yeni.Aynalar)-1))
	m.notice, m.isErr = dil.F("%s gruptan çıkarıldı; sakladıklarını silmesi istendi.", ad), false
	return m, tea.Batch(rosterYayinCmd(m.client, yeni, m.kendiUye()), m.katalogKuyrukCmd())
}

// aynaSifirla, aynadan grubun sakladıklarını silmesini ister: üyeler
// bildiklerini yeniden bırakır (ayna dolduğunda yer açar).
func (m model) aynaSifirla(peer string) (model, tea.Cmd) {
	g := m.aktifGrup
	if g == nil || !g.yetkiliMi(m.identity.PeerID) || !g.aynaMi(peer) || !m.saHazir() {
		return m, nil
	}
	m.saGonder(peer, saSifirla, sAynaMesaji{Grup: g.ID})
	b := m.sa.ist.baglanti(g.ID, peer)
	b.SonCek = time.Time{}
	m.saKaydet()
	m.notice, m.isErr = dil.F("%s sakladıklarını silip yeniden başlayacak; üyeler bildiklerini kendiliğinden yeniden bırakır.", m.aynaAdi(*g, peer)), false
	return m, m.katalogKuyrukCmd()
}

// aynalarlaEsitle, etkin grubun aynalarıyla hemen eşitlenir.
func (m model) aynalarlaEsitle() (model, tea.Cmd) {
	g := m.aktifGrup
	if g == nil || len(g.Aynalar) == 0 {
		return m, nil
	}
	if !m.saHazir() {
		m.notice, m.isErr = m.saKapaliMetni(), true
		return m, nil
	}
	an := simdi()
	var cmds []tea.Cmd
	for _, a := range g.Aynalar {
		if cmd := m.saEsitle(*g, a.PeerID, an, true); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	m.saKaydet()
	m.notice, m.isErr = dil.T("Şifreli aynalarla eşitleniyor…"), false
	return m, tea.Batch(append(cmds, m.katalogKuyrukCmd())...)
}

// aynalarDegisti, üye listesiyle gelen ayna listesinden çıkarılanların
// bağlantılarını unutur.
func (m model) aynalarDegisti(g Grup, yeni []Uye) {
	if m.sa == nil {
		return
	}
	degisti := false
	for _, a := range g.Aynalar {
		if !slices.ContainsFunc(yeni, func(u Uye) bool { return u.PeerID == a.PeerID }) {
			delete(m.sa.ist.Baglantilar, saAnahtar(g.ID, a.PeerID))
			degisti = true
		}
	}
	if degisti {
		m.saKaydet()
	}
}

// aynaAdi, aynanın grupta kayıtlı adıdır (yoksa kısa Peer ID).
func (m model) aynaAdi(g Grup, peer string) string {
	for _, a := range g.Aynalar {
		if a.PeerID == peer && a.Ad != "" {
			return safe(a.Ad)
		}
	}
	return kisaPeer(peer)
}

// saKapaliMetni, P2P kanalı açık değilken gösterilen nedendir.
func (m model) saKapaliMetni() string {
	if m.katAg != nil && m.katAg.hata != "" {
		return m.katAg.hata
	}
	return dil.T("AND'ın P2P kanalı henüz açık değil; birazdan yeniden dene.")
}

// ─── Aynanın işlemleri ──────────────────────────────────────────────────────

// barindirmayiKabulEt, gelen bir isteği kabul eder ve grubu barındırmaya
// başlar.
func (m model) barindirmayiKabulEt(grupID, isteyen string) (model, tea.Cmd) {
	an := simdi()
	gelen := aynaIstekleriOku(m.dataDir, an)
	i := slices.IndexFunc(gelen, func(x aynaIstegi) bool { return x.Grup == grupID && x.Isteyen == isteyen })
	if i < 0 {
		return m, nil
	}
	if !m.saHazir() {
		m.notice, m.isErr = m.saKapaliMetni(), true
		return m, nil
	}
	ist := gelen[i]
	b, err := barindirmayiBaslat(m.dataDir, ist, an)
	if err != nil {
		m.notice, m.isErr = dil.T("Barındırma başlatılamadı: ")+describeErr(err), true
		return m, nil
	}
	gelen = slices.Delete(gelen, i, i+1)
	_ = aynaIstekleriKaydet(m.dataDir, gelen)
	m.sa.gelen, m.sa.barindirilan = gelen, barindirilanlar(m.dataDir)
	m.saGonder(ist.Isteyen, saYanit, sAynaMesaji{Grup: b.Grup, Kabul: true, Nesil: b.Nesil, Kota: b.Kota})
	m.notice, m.isErr = dil.F("Artık \"%s\" grubunun şifreli aynasısın: en çok %s saklanır, içerik görünmez.", safe(b.Ad), boyutYaz(b.Kota)), false
	return m, m.katalogKuyrukCmd()
}

// barindirmayiReddet, gelen bir isteği reddeder.
func (m model) barindirmayiReddet(grupID, isteyen string) (model, tea.Cmd) {
	an := simdi()
	gelen := aynaIstekleriOku(m.dataDir, an)
	i := slices.IndexFunc(gelen, func(x aynaIstegi) bool { return x.Grup == grupID && x.Isteyen == isteyen })
	if i < 0 {
		return m, nil
	}
	gelen = slices.Delete(gelen, i, i+1)
	_ = aynaIstekleriKaydet(m.dataDir, gelen)
	m.sa.gelen = gelen
	m.saGonder(isteyen, saYanit, sAynaMesaji{Grup: grupID})
	m.notice, m.isErr = dil.T("İstek reddedildi."), false
	return m, m.katalogKuyrukCmd()
}

// barindirmayiBirakOnayli, grubun sakladıklarını siler ve yetkililerine
// bildirir: aynayı gruptan çıkarırlar.
func (m model) barindirmayiBirakOnayli(grupID string) (model, tea.Cmd) {
	b, err := barindirilanOku(m.dataDir, grupID)
	if err != nil {
		return m, nil
	}
	if err := barindirmayiBirak(m.dataDir, grupID); err != nil {
		m.notice, m.isErr = dil.T("Silinemedi: ")+describeErr(err), true
		return m, nil
	}
	m.sa.barindirilan = barindirilanlar(m.dataDir)
	m.sa.bIdx = max(0, min(m.sa.bIdx, len(m.sa.gelen)+len(m.sa.barindirilan)-1))
	for _, y := range saPeerleriTemizle(append([]string{b.Kurucu}, b.Yetkililer...)) {
		m.saGonder(y, saBirak, sAynaMesaji{Grup: grupID})
	}
	m.notice, m.isErr = dil.F("\"%s\" grubunun sakladıkları silindi; yetkililerine bildirildi.", safe(b.Ad)), false
	return m, m.katalogKuyrukCmd()
}
