package eklenti

// cihaz_ag.go — kendi cihazlar eşitlemesinin (bkz. cihaz_esitle.go) AND'la
// konuşan ve arayüze yansıyan tarafı.
//
// İki zincir çalışır: tik (cihazTikAraligi) AND'dan kendi cihazların
// listesini alır ve özet değiştiyse ya da cihaz yeni göründüyse özeti
// gönderir; yoklama (cihazPollAraligi) gelen iletileri ve paketleri işler.
// AND eskiyse (API 6 öncesi) ya da izin yoksa özellik sessizce kapanır.

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/pluginapi"
	"github.com/lucian95511/and/ui"
)

const (
	cihazTikAraligi   = 10 * time.Second
	cihazPollAraligi  = 3 * time.Second
	cihazOzetYenileme = 5 * time.Minute
	cihazHataAraligi  = 30 * time.Second
	// cihazEskiIleti: DeltaX açılmadan önce gelmiş özet ve istekler bayattır
	// (açılışta yenisi gider), işlenmez; paketler ve gruplar işlenir.
	cihazEskiIleti = 2 * time.Minute
)

type cihazDurumKodu int

const (
	cihazBekliyor cihazDurumKodu = iota // ilk yoklama sürüyor
	cihazAcik
	cihazKapali // AND eski ya da izin yok: özellik gizli
)

type cihazGonderim struct {
	iz string
	an time.Time
}

// cihazDurumu, modelin kopyaları arasında paylaşılır (işaretçi).
type cihazDurumu struct {
	durum    cihazDurumKodu
	hata     string
	ben      pluginapi.OwnDevice
	cihazlar []pluginapi.OwnDevice
	kayitlar map[string]cihazKaydi
	imlec    uint64
	// baslangic, bu sürecin açılışıdır (bkz. cihazEskiIleti).
	baslangic time.Time
	// gonderilen: cihaz → ona en son giden özet; alinan: cihaz → ondan en
	// son gelen özetin izi; sonIz: bu cihazın en son hesaplanan özet izi.
	gonderilen map[string]cihazGonderim
	alinan     map[string]string
	sonIz      string
	// Tik zinciri: aynı anda tek tik; nesil bekleyen zamanlayıcıyı
	// geçersiz kılar; tekrar, süren tik biter bitmez yenisini başlatır.
	tikSuruyor  bool
	tikNesil    int
	tekrar      bool
	zorla       bool
	pollBasladi bool
	// esitleniyor, kullanıcının "Şimdi eşitle"sinin sonucunu bekliyor.
	esitleniyor bool
}

func yeniCihazDurumu(dataDir string) *cihazDurumu {
	return &cihazDurumu{kayitlar: cihazKayitlari(dataDir), baslangic: time.Now(),
		gonderilen: map[string]cihazGonderim{}, alinan: map[string]string{}}
}

// cevrimiciCihazlar, bu cihaz dışındaki çevrimiçi kendi cihazlardır.
func (d *cihazDurumu) cevrimiciCihazlar() []pluginapi.OwnDevice {
	var out []pluginapi.OwnDevice
	for _, c := range d.cihazlar {
		if c.Online && c.ID != d.ben.ID {
			out = append(out, c)
		}
	}
	return out
}

// sonEsitleme, herhangi bir kendi cihazla son eşitleme anıdır.
func (d *cihazDurumu) sonEsitleme() time.Time {
	var son time.Time
	for _, k := range d.kayitlar {
		if k.SonEsitleme.After(son) {
			son = k.SonEsitleme
		}
	}
	return son
}

// cihazGorunur, kendi cihazlar bölümünün gösterilip gösterilmeyeceğidir.
func (m model) cihazGorunur() bool { return m.cihaz != nil && m.cihaz.durum == cihazAcik }

// ─── Mesajlar ───────────────────────────────────────────────────────────────

type cihazTikZamaniMsg struct{ nesil int }

type cihazTikSonucu struct {
	ben        pluginapi.OwnDevice
	cihazlar   []pluginapi.OwnDevice
	err        error
	iz         string
	gonderilen []string
	gonderHata error
	kayitlar   map[string]cihazKaydi
}

type cihazPollMsg struct {
	imlec uint64
	n     int
	err   error
	islem cihazIslemSonucu
}

// cihazOzetBilgisi, işlenen bir özetin gönderenidir.
type cihazOzetBilgisi struct {
	cihaz, iz, bildigi string
}

// cihazIslemSonucu, bir yoklamada gelenlerin burada yaptıklarıdır.
type cihazIslemSonucu struct {
	projeler []cihazUygulamaSonucu
	kaynak   map[string]string // proje → değişikliğin geldiği cihazın adı
	gruplar  bool              // bir grup kaydı değişti
	silinen  []string          // silinen gruplar
	ozetler  []cihazOzetBilgisi
	hatalar  []string
	tekrar   []string // geçici hatayla yarım kalan: el sıkışma bu cihazlarla yeniden başlar
	kayitlar map[string]cihazKaydi
}

// ─── Komutlar ───────────────────────────────────────────────────────────────

// cihazBaslat, ilk tiki başlatır (açılışta).
func (m model) cihazBaslat() tea.Cmd {
	if m.cihaz == nil || m.cihaz.durum == cihazKapali || m.cihaz.tikSuruyor {
		return nil
	}
	return m.cihazTikBaslat()
}

func (m model) cihazTikBaslat() tea.Cmd {
	d := m.cihaz
	d.tikSuruyor = true
	zorla := d.zorla
	d.zorla = false
	return cihazTikCmd(m.client, m.dataDir, maps.Clone(d.gonderilen), maps.Clone(d.alinan), zorla)
}

// cihazHemenEsitle, özeti beklemeden gönderir; zorla, değişmemiş olsa da.
func (m model) cihazHemenEsitle(zorla bool) tea.Cmd {
	d := m.cihaz
	if d == nil || d.durum == cihazKapali {
		return nil
	}
	if zorla {
		d.zorla = true
	}
	if d.tikSuruyor {
		d.tekrar = true
		return nil
	}
	d.tikNesil++ // bekleyen zamanlayıcı geçersiz
	return m.cihazTikBaslat()
}

func (m model) cihazSonrakiTik(bekle time.Duration) tea.Cmd {
	d := m.cihaz
	if d.tekrar {
		d.tekrar = false
		return m.cihazTikBaslat()
	}
	d.tikNesil++
	nesil := d.tikNesil
	return func() tea.Msg {
		time.Sleep(bekle)
		return cihazTikZamaniMsg{nesil: nesil}
	}
}

// cihazTikCmd, kendi cihazları alır ve özeti, değiştiyse (ya da süresi
// geçtiyse, zorla ise) çevrimiçi cihazlara gönderir.
func cihazTikCmd(c istemci, dataDir string, onceki map[string]cihazGonderim, alinan map[string]string, zorla bool) tea.Cmd {
	return func() tea.Msg {
		ben, cihazlar, err := c.OwnDevices()
		s := cihazTikSonucu{ben: ben, cihazlar: cihazlar, err: err}
		if err != nil {
			return s
		}
		var hedefler []string
		for _, d := range cihazlar {
			if d.ID == ben.ID || !cihazKimligiGecerli(d.ID) {
				continue
			}
			s.kayitlar = cihazKaydiGuncelle(dataDir, d.ID, func(k *cihazKaydi) {
				if ad := projeAdiTemizle(d.Name); ad != "" {
					k.Ad = ad
				}
				if d.Platform != "" {
					k.Platform = projeAdiTemizle(d.Platform)
				}
			})
			if d.Online {
				hedefler = append(hedefler, d.ID)
			}
		}
		if len(hedefler) == 0 {
			return s
		}
		cihazGonderMu.Lock()
		defer cihazGonderMu.Unlock()
		sayfalar, iz := cihazOzetiHazirla(dataDir)
		s.iz = iz
		an := time.Now()
		for _, h := range hedefler {
			if o, ok := onceki[h]; ok && !zorla && o.iz == iz && an.Sub(o.an) < cihazOzetYenileme {
				continue
			}
			if err := cihazOzetiGonder(c, h, sayfalar, iz, alinan[h]); err != nil {
				s.gonderHata = err
				continue
			}
			s.gonderilen = append(s.gonderilen, h)
		}
		return s
	}
}

func cihazOzetiGonder(c istemci, cihazID string, sayfalar []cihazMesaji, iz, bildigi string) error {
	for _, sayfa := range sayfalar {
		sayfa.Iz, sayfa.Bildigi = iz, bildigi
		veri, err := json.Marshal(sayfa)
		if err != nil {
			return err
		}
		if err := c.OwnDeviceSend(cihazID, cihazKanali, veri); err != nil {
			return err
		}
	}
	return nil
}

func cihazPollCmd(c istemci, dataDir, yazar string, imlec uint64, bekle time.Duration, baslangic time.Time) tea.Cmd {
	return func() tea.Msg {
		if bekle > 0 {
			time.Sleep(bekle)
		}
		msgs, yeni, err := c.OwnDevicePoll(imlec)
		if err != nil {
			return cihazPollMsg{imlec: imlec, err: err}
		}
		return cihazPollMsg{imlec: max(yeni, imlec), n: len(msgs), islem: cihazIletileriniIsle(c, dataDir, yazar, msgs, baslangic)}
	}
}

// cihazIletileriniIsle, kendi cihazlardan gelen iletileri ve dosyaları
// sırayla işler. Dosyalar işlendikten sonra silinir.
func cihazIletileriniIsle(c istemci, dataDir, yazar string, msgs []pluginapi.OwnDeviceMessage, baslangic time.Time) cihazIslemSonucu {
	s := cihazIslemSonucu{kaynak: map[string]string{}}
	esitlenen := map[string]bool{}
	istenenGruplar := map[string]map[string]bool{}
	bayat := baslangic.Add(-cihazEskiIleti)
	hata := func(err error) {
		if err != nil && len(s.hatalar) < 5 {
			s.hatalar = append(s.hatalar, describeErr(err))
		}
	}
	for _, msg := range msgs {
		if msg.Channel != cihazKanali || !cihazKimligiGecerli(msg.Device) {
			cihazDosyasiniSil(msg)
			continue
		}
		ad := projeAdiTemizle(msg.DeviceName)
		if ad == "" {
			ad = cihazAdiBul(msg.Device)
		}
		if msg.File != "" {
			switch {
			case strings.HasPrefix(msg.FileName, cihazPaketOneki):
				u, err := cihazPaketiIsle(dataDir, msg.Device, ad, yazar, msg.File, msg.FileName)
				hata(err)
				if err == nil {
					esitlenen[msg.Device] = true
				}
				if u.degisti {
					s.projeler = append(s.projeler, u)
					s.kaynak[u.projeID] = ad
				}
			case strings.HasPrefix(msg.FileName, cihazGrupOneki):
				if g, err := cihazGrupDosyasiOku(msg.File); err != nil {
					hata(err)
				} else if degisti, err := cihazGrubuUygula(dataDir, g); err != nil {
					hata(err)
				} else if degisti {
					s.gruplar = true
				}
			}
			cihazDosyasiniSil(msg)
			continue
		}
		var cm cihazMesaji
		if json.Unmarshal(msg.Veri(), &cm) != nil || cm.V != cihazSurumu {
			continue // bozuk ya da başka sürüm
		}
		switch cm.Tur {
		case cihazOzet:
			if msg.At.Before(bayat) {
				continue
			}
			ozetAnahtar := msg.Device + "\x00" + cm.Iz
			istenen := istenenGruplar[ozetAnahtar]
			if istenen == nil {
				istenen = map[string]bool{}
				istenenGruplar[ozetAnahtar] = istenen
			}
			r := cihazOzetiIsleGruplu(dataDir, msg.Device, ad, yazar, cm, istenen)
			iz := cm.Iz
			for _, sayfa := range r.iste {
				if err := c.OwnDeviceSend(msg.Device, cihazKanali, sayfa); err != nil {
					if cihazGeciciHata(err) {
						// İstek gidemedi: karşı tarafın hâlini bilmiyormuş gibi
						// davranılır; özetini yeniden gönderir, eksik yeniden istenir.
						iz = ""
						s.tekrar = append(s.tekrar, msg.Device)
					} else {
						hata(err)
					}
					break
				}
			}
			s.silinen = append(s.silinen, r.silinen...)
			for _, u := range r.projeler {
				s.projeler = append(s.projeler, u)
				s.kaynak[u.projeID] = ad
			}
			s.ozetler = append(s.ozetler, cihazOzetBilgisi{cihaz: msg.Device, iz: iz, bildigi: cm.Bildigi})
			esitlenen[msg.Device] = true
		case cihazIste:
			if msg.At.Before(bayat) {
				continue
			}
			cihazGonderMu.Lock()
			err := cihazIstegiIsle(c, dataDir, msg.Device, cm)
			cihazGonderMu.Unlock()
			if cihazGeciciHata(err) {
				// Özet o cihaza yeniden gider; gelmeyeni yeniden ister.
				s.tekrar = append(s.tekrar, msg.Device)
			} else {
				hata(err)
			}
		case cihazGrup:
			if cm.Grup == nil {
				continue
			}
			degisti, err := cihazGrubuUygula(dataDir, *cm.Grup)
			hata(err)
			if degisti {
				s.gruplar = true
			}
		}
	}
	an := simdi().UTC()
	for id := range esitlenen {
		s.kayitlar = cihazKaydiGuncelle(dataDir, id, func(k *cihazKaydi) { k.SonEsitleme = an })
	}
	return s
}

func cihazDosyasiniSil(msg pluginapi.OwnDeviceMessage) {
	if msg.File != "" {
		_ = os.Remove(msg.File)
	}
}

// cihazGrupDosyasiOku, dosyayla gelen (iletiye sığmayan) grup kaydını okur.
func cihazGrupDosyasiOku(yol string) (Grup, error) {
	f, err := os.Open(yol)
	if err != nil {
		return Grup{}, err
	}
	defer f.Close()
	veri, err := io.ReadAll(io.LimitReader(f, cihazAzamiGrupDosyasi+1))
	if err != nil {
		return Grup{}, err
	}
	if len(veri) > cihazAzamiGrupDosyasi {
		return Grup{}, errors.New(dil.T("geçersiz grup kaydı"))
	}
	var cm cihazMesaji
	if err := json.Unmarshal(veri, &cm); err != nil || cm.V != cihazSurumu || cm.Tur != cihazGrup || cm.Grup == nil {
		return Grup{}, errors.New(dil.T("geçersiz grup kaydı"))
	}
	return *cm.Grup, nil
}

// cihazOzelligiYok, AND'ın bu özelliği sunmadığıdır (eski sürüm ya da izin
// yok): özellik bu oturumda kapanır.
func cihazOzelligiYok(err error) bool {
	var ae *pluginapi.APIError
	return pluginapi.IsNotFound(err) || pluginapi.IsForbidden(err) ||
		errors.As(err, &ae) && ae.Status == 503 // AND'da kanal açılamadı
}

// cihazGeciciHata, birkaç saniyede kendiliğinden geçen gönderim hatasıdır
// (hız sınırı, cihaz o an ağdan düştü): kullanıcıya hata olarak gösterilmez,
// sonraki turda yeniden denenir.
func cihazGeciciHata(err error) bool {
	var ae *pluginapi.APIError
	return errors.As(err, &ae) && (ae.Status == 429 || ae.Status == 409)
}

// ─── İşleyiciler ────────────────────────────────────────────────────────────

func (m model) cihazTikZamani(msg cihazTikZamaniMsg) (tea.Model, tea.Cmd) {
	d := m.cihaz
	if d == nil || msg.nesil != d.tikNesil || d.tikSuruyor || d.durum == cihazKapali {
		return m, nil
	}
	return m, m.cihazTikBaslat()
}

func (m model) cihazTikGeldi(msg cihazTikSonucu) (tea.Model, tea.Cmd) {
	d := m.cihaz
	if d == nil {
		return m, nil
	}
	d.tikSuruyor = false
	if msg.kayitlar != nil {
		d.kayitlar = msg.kayitlar
	}
	if msg.err != nil {
		if cihazOzelligiYok(msg.err) {
			d.durum, d.tekrar, d.esitleniyor = cihazKapali, false, false
			return m, nil
		}
		d.hata = describeErr(msg.err)
		if d.esitleniyor {
			d.esitleniyor = false
			m = m.bildirGuncelle(dil.T("Cihazlarınla eşitlenemedi: ")+d.hata, true)
		}
		return m, m.cihazSonrakiTik(cihazHataAraligi)
	}
	d.durum, d.hata = cihazAcik, ""
	d.ben, d.cihazlar = msg.ben, msg.cihazlar
	if msg.iz != "" {
		d.sonIz = msg.iz
	}
	an := time.Now()
	for _, h := range msg.gonderilen {
		d.gonderilen[h] = cihazGonderim{iz: msg.iz, an: an}
	}
	var cmds []tea.Cmd
	if !d.pollBasladi {
		d.pollBasladi = true
		cmds = append(cmds, cihazPollCmd(m.client, m.dataDir, m.identity.Name, d.imlec, 0, d.baslangic))
	}
	if d.esitleniyor && !d.tekrar {
		d.esitleniyor = false
		switch n := len(d.cevrimiciCihazlar()); {
		case msg.gonderHata != nil && cihazGeciciHata(msg.gonderHata):
			m = m.bildirGuncelle(dil.T("Eşitleme şu an gönderilemedi; birkaç saniye içinde kendiliğinden yeniden denenecek."), false)
		case msg.gonderHata != nil:
			m = m.bildirGuncelle(dil.T("Cihazlarınla eşitlenemedi: ")+describeErr(msg.gonderHata), true)
		case n == 0:
			m = m.bildirGuncelle(dil.T("Aynı ağda açık başka bir cihazın yok; açılınca kendiliğinden eşitlenir."), false)
		default:
			m = m.bildirGuncelle(dil.F("Eşitleme %d cihaza gönderildi; değişiklikler birkaç saniye içinde gelir.", n), false)
		}
	}
	return m, tea.Batch(append(cmds, m.cihazSonrakiTik(cihazTikAraligi))...)
}

func (m model) cihazPollGeldi(msg cihazPollMsg) (tea.Model, tea.Cmd) {
	d := m.cihaz
	if d == nil || d.durum == cihazKapali {
		return m, nil
	}
	if msg.err != nil {
		if cihazOzelligiYok(msg.err) {
			d.durum = cihazKapali
			return m, nil
		}
		return m, cihazPollCmd(m.client, m.dataDir, m.identity.Name, d.imlec, cihazHataAraligi, d.baslangic)
	}
	d.imlec = max(d.imlec, msg.imlec)
	if msg.islem.kayitlar != nil {
		d.kayitlar = msg.islem.kayitlar
	}
	var cmds []tea.Cmd
	yanitla := false
	for _, id := range msg.islem.tekrar {
		delete(d.gonderilen, id) // sonraki tikte özet yeniden gider
	}
	for _, o := range msg.islem.ozetler {
		d.alinan[o.cihaz] = o.iz
		if d.sonIz == "" || o.bildigi != d.sonIz {
			// Karşı taraf bu cihazın son hâlini bilmiyor (ör. yeni açıldı).
			delete(d.gonderilen, o.cihaz)
			yanitla = true
		}
	}
	m = m.cihazSonuclariniYansit(msg.islem)
	if m.aktifProje != nil {
		for _, u := range msg.islem.projeler {
			if u.projeID == m.aktifProje.ID {
				p := *m.aktifProje
				cmds = append(cmds,
					projeOzetiCmd(m.dataDir, p, m.calismaDir()),
					durumCmd(m.dataDir, p.ID, m.calismaDir(), p.Dallar[p.AktifDal]),
				)
				break
			}
		}
	}
	if yanitla || len(msg.islem.projeler) > 0 || msg.islem.gruplar || len(msg.islem.silinen) > 0 {
		cmds = append(cmds, m.cihazHemenEsitle(false))
	}
	bekle := cihazPollAraligi
	if msg.n > 0 {
		bekle = 0
	}
	cmds = append(cmds, cihazPollCmd(m.client, m.dataDir, m.identity.Name, d.imlec, bekle, d.baslangic))
	if m.ekran == ekAnaMenu && len(msg.islem.projeler) > 0 {
		cmds = append(cmds, sonKayitlarCmd(m.dataDir))
	}
	return m, tea.Batch(cmds...)
}

// cihazSonuclariniYansit, eşitlemenin değiştirdiklerini açık ekranlara
// yansıtır ve kullanıcıya bildirir.
func (m model) cihazSonuclariniYansit(s cihazIslemSonucu) model {
	if s.gruplar || len(s.silinen) > 0 || len(s.projeler) > 0 {
		m.gruplar = gruplariListele(m.dataDir)
	}
	if m.aktifGrup != nil {
		if g, err := grupOku(m.dataDir, m.aktifGrup.ID); err != nil {
			m.aktifGrup, m.aktifProje = nil, nil
			m.ekran = ekGrupListesi
			m.grupIdx = min(m.grupIdx, max0(len(m.gruplar)-1))
			return m.bildirGuncelle(dil.T("Bu gruptan başka bir cihazında çıkıldı."), false)
		} else if s.gruplar {
			m.aktifGrup = &g
		}
		for _, u := range s.projeler {
			if u.grupID == m.aktifGrup.ID {
				m.projeler = projeleriListele(m.dataDir, m.aktifGrup.ID)
				m.projeSonKayit = sonKayitlari(m.dataDir, m.projeler)
				if m.ekran == ekGrupPaneli {
					m = m.projeYenileriHesapla()
				}
				break
			}
		}
	}
	for _, u := range s.projeler {
		if m.aktifProje != nil && m.aktifProje.ID == u.projeID {
			m = m.projeyiTazele()
			if len(u.olaylar) > 0 {
				m = m.konulariYukle().surumleriYukle()
			}
			if m.ekran == ekUzakDallar {
				m.uzakAnahtarlari = uzakAnahtarlariSirali(m.aktifProje.Uzaklar)
			}
		}
	}
	if s.gruplar || len(s.silinen) > 0 || len(s.projeler) > 0 {
		m.webVeriRev++
	}
	if bildirim, hata := cihazBildirimi(s); bildirim != "" {
		m = m.bildirGuncelle(bildirim, hata)
	}
	return m
}

// cihazBildirimi, eşitlemenin kullanıcıya söylenecek özetidir: ayrışma ve
// engeller önce, yoksa gelenler.
func cihazBildirimi(s cihazIslemSonucu) (string, bool) {
	for _, u := range s.projeler {
		if u.engel != "" {
			return dil.F("%s: %s cihazından gelen kayıtlar etkin dala alınamadı (%s) — Uzak Dallar'dan birleştirebilirsin.",
				safe(u.ad), s.kaynak[u.projeID], safe(u.engel)), true
		}
	}
	for _, u := range s.projeler {
		if len(u.ayrisan) > 0 {
			return dil.F("%s: %s dalı %s cihazındakinden ayrıştı — Uzak Dallar'dan birleştirebilirsin.",
				safe(u.ad), safe(strings.Join(u.ayrisan, ", ")), s.kaynak[u.projeID]), false
		}
	}
	switch len(s.projeler) {
	case 0:
		if len(s.hatalar) > 0 {
			return dil.T("Cihaz eşitlemesi: ") + s.hatalar[0], true
		}
		return "", false
	case 1:
		u := s.projeler[0]
		if u.yeni {
			return dil.F("%s projesi %s cihazından alındı.", safe(u.ad), s.kaynak[u.projeID]), false
		}
		return dil.F("%s projesi %s cihazıyla eşitlendi.", safe(u.ad), s.kaynak[u.projeID]), false
	}
	return dil.F("%d proje kendi cihazlarınla eşitlendi.", len(s.projeler)), false
}

// ─── Görünüm ────────────────────────────────────────────────────────────────

// cihazAdi, listedeki kendi cihazın gösterilecek adıdır.
func cihazAdi(c pluginapi.OwnDevice) string {
	if ad := projeAdiTemizle(c.Name); ad != "" {
		return safe(ad)
	}
	return cihazAdiBul(c.ID)
}

// cihazDurumMetni, cihazın satırının alt yazısıdır: çevrimiçi mi ve onunla
// son eşitleme ne zaman.
func (m model) cihazDurumMetni(c pluginapi.OwnDevice) string {
	durum := dil.T("çevrimdışı")
	if c.Online {
		durum = dil.T("çevrimiçi")
	}
	if son := m.cihaz.kayitlar[c.ID].SonEsitleme; !son.IsZero() {
		return durum + " · " + dil.F("son eşitleme %s", goreliZaman(son, simdi()))
	}
	return durum + " · " + dil.T("henüz eşitlenmedi")
}

// esitleyebilirMi, "Şimdi eşitle"nin işe yarayacağıdır.
func (m model) esitleyebilirMi() bool {
	return m.cihazGorunur() && !m.cihaz.esitleniyor && len(m.cihaz.cevrimiciCihazlar()) > 0
}

// cihazlariEsitle, kullanıcının "Şimdi eşitle"sidir (arayüzde düğme,
// terminalde ana menüde e).
func (m model) cihazlariEsitle() (tea.Model, tea.Cmd) {
	if !m.cihazGorunur() {
		return m, nil
	}
	if len(m.cihaz.cevrimiciCihazlar()) == 0 {
		m.notice, m.isErr = dil.T("Aynı ağda açık başka bir cihazın yok; açılınca kendiliğinden eşitlenir."), false
		return m, nil
	}
	m.cihaz.esitleniyor = true
	m.notice, m.isErr = dil.T("Kendi cihazlarınla eşitleniyor…"), false
	return m, m.cihazHemenEsitle(true)
}

// cihazKarti, giriş görünümündeki "Cihazlarım" bölümüdür (AND eskiyse yok).
func (m model) cihazKarti() *arayuz.Oge {
	if !m.cihazGorunur() {
		return nil
	}
	var ogeler []arayuz.ListeOgesi
	for _, c := range m.cihaz.cihazlar {
		if c.ID == m.cihaz.ben.ID {
			continue
		}
		o := arayuz.ListeOgesi{ID: c.ID, Baslik: cihazAdi(c), Ikon: "ag", Alt: m.cihazDurumMetni(c), Soluk: !c.Online}
		if c.Online {
			o.Rozetler = []arayuz.Rozet{{Metin: dil.T("çevrimiçi"), Renk: "iyi"}}
		}
		ogeler = append(ogeler, o)
	}
	dugme := arayuz.Dugme("cihazEsitle", dil.T("Şimdi eşitle"), arayuz.Hayalet, arayuz.IleIkon("yenile"), arayuz.DevreDisiIse(!m.esitleyebilirMi()))
	b := bolum(dil.T("Cihazlarım"), []arayuz.Oge{dugme},
		arayuz.Metin(dil.T("Aynı hesabın açık olduğu cihazlarınla aynı ağdayken gruplar ve projeler kendiliğinden eşitlenir; ayrışan dallar Uzak Dallar'da birleştirmeni bekler."), arayuz.Soluk),
		arayuz.Liste("cihazlar", ogeler, arayuz.IleBos(dil.T("Bu hesap başka bir cihazda açık değil. AND'da Ayarlar › Hesap › Cihaz ekle ile telefonuna ya da öbür bilgisayarına al."))))
	return &b
}

// cihazOzetSatiri, terminalde ana menünün özetindeki satırdır.
func (m model) cihazOzetSatiri() string {
	n := len(m.cihaz.cevrimiciCihazlar())
	metin := dil.F(" %d cihazın çevrimiçi", n)
	if son := m.cihaz.sonEsitleme(); !son.IsZero() {
		metin += " · " + dil.F("son eşitleme %s", goreliZaman(son, simdi()))
	}
	return ui.Dot(n > 0) + metin
}
