package eklenti

// otomatik.go — grup üyeleri arasında kendiliğinden eşitleme.
//
// İki iş vardır:
//   - Duyuru (duyuruDurumu): çevrimiçi üyelere projelerin özetleri (ad,
//     etkin dal, son kayıt) gider. Her üyeye yalnızca henüz bilmediği
//     özetler gönderilir; bağlantısı gidip gelen bir üyeye aynı liste
//     yeniden yollanmaz.
//   - Çekme (cekmeTakibi): duyurulan ve burada olmayan bir kayıt üyelerden
//     istenir. Aynı kaydı birkaç üye duyurursa içerik yalnızca birinden
//     alınır; yanıt gelmezse sıradakinden istenir.
//
// Paketin kendisi ve çalışma klasörünün ileri sarılması isleyiciler.go'dadır
// (dosyalarGeldi).

import (
	"errors"
	"slices"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

const (
	// duyuruAraligi: çevrimiçi üyelere değişen projelerin ne sıklıkla
	// duyurulduğu. Arayüzde oluşan kayıtlar beklemez; bu tur komut satırıyla
	// alınanları ve ulaşmamış duyuruları yakalar.
	duyuruAraligi = time.Minute
	// duyuruOmru: yeniden bağlanan bir üyeye, değişmemiş olsa da özetler bu
	// süreden sonra bir kez daha gönderilir (AND'ın mesaj geçmişi sınırlıdır:
	// DeltaX'i uzun süre kapalı kalan üye eskisini kaçırmış olabilir).
	duyuruOmru = 30 * time.Minute
	// listeIstegiAraligi: yeniden bağlanan aynı üyeden proje listesi en sık
	// bu aralıkla istenir.
	listeIstegiAraligi = 10 * time.Minute

	// cekimSiniri: aynı anda beklenen paket sayısı. Yeni katılan bir üye
	// grubun onlarca projesini sırayla alır; hepsini birden istemek gönderenin
	// dosya gönderim sınırına takılırdı.
	cekimSiniri = 4
	// cekimYanitSuresi: istek gittikten sonra paketin gelmeye başlaması için
	// beklenen süre; dolarsa kayıt başka bir üyeden istenir.
	cekimYanitSuresi = time.Minute
	// cekimAktarimSuresi: gelmeye başlayan paketin bitmesi için beklenen süre.
	cekimAktarimSuresi = 15 * time.Minute
	// cekimDenemesi: bir üyeden aynı kayıt en çok kaç kez istenir.
	cekimDenemesi = 2
	// canliDuyuru: bu kadar yeni bir duyuruyu gönderen üye, çevrimiçi
	// listesinde henüz görünmese de ulaşılabilir sayılır.
	canliDuyuru = 2 * time.Minute
)

// ─── Duyuru ─────────────────────────────────────────────────────────────────

// uyeProje, bir üyenin bir projesidir.
type uyeProje struct{ grup, peer, proje string }

type duyuruKaydi struct {
	iz string
	at time.Time
}

// duyuruDurumu, hangi üyenin hangi proje özetini bildiğidir. Yalnızca
// bellektedir. Gönderimler arka planda yapılır: alanlar mu ile korunur.
// newModel'siz kurulan modelde (testler) nil'dir.
type duyuruDurumu struct {
	turMu sync.Mutex // aynı anda tek duyuru turu

	mu sync.Mutex
	// giden: üyeye en son duyurulan; gelen: üyenin kendi duyurduğu.
	giden, gelen map[uyeProje]duyuruKaydi
	// istendi: üyeden proje listesinin en son istendiği an (proje boş).
	istendi map[uyeProje]time.Time
	sonTur  time.Time
	yakinda bool
}

func yeniDuyuruDurumu() *duyuruDurumu {
	return &duyuruDurumu{giden: map[uyeProje]duyuruKaydi{}, gelen: map[uyeProje]duyuruKaydi{}, istendi: map[uyeProje]time.Time{}}
}

func ozetIzi(oz projeOzetPayload) string {
	return projeAdiTemizle(oz.Ad) + "\x00" + oz.AktifDal + "\x00" + oz.SonKayit
}

// bilir, üyenin bu özeti kendisinin duyurduğunu (ya da başka yoldan
// bildiğini) kaydeder: ona geri duyurulmaz.
func (d *duyuruDurumu) bilir(grup, peer string, ozetler ...projeOzetPayload) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, oz := range ozetler {
		d.gelen[uyeProje{grup, peer, oz.ID}] = duyuruKaydi{ozetIzi(oz), simdi()}
	}
}

// duyuruldu, özetlerin üyeye gönderildiğini kaydeder.
func (d *duyuruDurumu) duyuruldu(grup, peer string, ozetler ...projeOzetPayload) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, oz := range ozetler {
		d.giden[uyeProje{grup, peer, oz.ID}] = duyuruKaydi{ozetIzi(oz), simdi()}
	}
}

// eksikler, üyenin henüz bilmediği özetlerdir. omur sıfırdan büyükse o
// süreden önce duyurulmuş olanlar da eksik sayılır.
func (d *duyuruDurumu) eksikler(grup, peer string, ozetler []projeOzetPayload, omur time.Duration) []projeOzetPayload {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []projeOzetPayload
	for _, oz := range ozetler {
		a, iz := uyeProje{grup, peer, oz.ID}, ozetIzi(oz)
		if d.gelen[a].iz == iz {
			continue
		}
		if g := d.giden[a]; g.iz == iz && (omur <= 0 || simdi().Sub(g.at) < omur) {
			continue
		}
		out = append(out, oz)
	}
	return out
}

// duyur, özetleri üyeye canlı mesajla gönderir. Ulaşmayan duyuru kaydedilmez:
// sonraki tur yeniden dener.
func (d *duyuruDurumu) duyur(c istemci, g Grup, peer string, ozetler []projeOzetPayload, kendi Uye) error {
	if len(ozetler) == 0 {
		return nil
	}
	if err := ozetleriGonder(c.SendDM, g, peer, ozetler, kendi); err != nil {
		return err
	}
	d.duyuruldu(g.ID, peer, ozetler...)
	return nil
}

// listeIstenirMi, üyeden proje listesinin şimdi istenip istenmeyeceğidir;
// istenecekse zamanını kaydeder.
func (d *duyuruDurumu) listeIstenirMi(grup, peer string, aralik time.Duration) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	a := uyeProje{grup: grup, peer: peer}
	if son, ok := d.istendi[a]; ok && simdi().Sub(son) < aralik {
		return false
	}
	d.istendi[a] = simdi()
	return true
}

// turZamani, düzenli duyuru turunun şimdi yapılıp yapılmayacağıdır.
func (d *duyuruDurumu) turZamani() bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.yakinda && simdi().Sub(d.sonTur) < duyuruAraligi {
		return false
	}
	d.yakinda, d.sonTur = false, simdi()
	return true
}

// hemen, bir sonraki eş yoklamasında (birkaç saniye içinde) duyuru turu
// yapılmasını ister: arayüzde etkin dalın ucu değişti (birleştirme, geri
// alma, düzeltme…).
func (d *duyuruDurumu) hemen() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.yakinda = true
}

// tur, çevrimiçi üyelere bilmedikleri özetleri duyurur. yeniler, az önce
// çevrimiçi olanlardır: onlardan listeleri de istenir; duzenli değilse
// yalnızca onlara bakılır. Gruplar diskten okunur ki gruptan çıkarılmış bir
// üyeye duyuru gitmesin.
func (d *duyuruDurumu) tur(c istemci, dataDir string, kendi Uye, cevrimici, yeniler map[string]bool, duzenli bool) {
	d.turMu.Lock()
	defer d.turMu.Unlock()
	var ozetler map[string][]projeOzetPayload
	var wg sync.WaitGroup
	defer wg.Wait()
	for _, g := range gruplariListele(dataDir) {
		for _, u := range g.Uyeler {
			yeni := yeniler[u.PeerID]
			if u.PeerID == "" || u.PeerID == kendi.PeerID || !cevrimici[u.PeerID] || !(yeni || duzenli) {
				continue
			}
			if ozetler == nil {
				if ozetler = tumProjeOzetleri(dataDir); ozetler == nil {
					ozetler = map[string][]projeOzetPayload{}
				}
			}
			omur := time.Duration(0)
			if yeni {
				omur = duyuruOmru
			}
			eksik := d.eksikler(g.ID, u.PeerID, ozetler[g.ID], omur)
			iste := yeni && d.listeIstenirMi(g.ID, u.PeerID, listeIstegiAraligi)
			if len(eksik) == 0 && !iste {
				continue
			}
			wg.Go(func() {
				_ = d.duyur(c, g, u.PeerID, eksik, kendi)
				if iste {
					_ = projeListeIsteTekUyeGonder(c, g, u.PeerID, kendi)
				}
			})
		}
	}
}

func (m model) duyuruTuruCmd(yeniler map[string]bool, duzenli bool) tea.Cmd {
	d, c, dizin, kendi, cevrimici := m.duyuru, m.client, m.dataDir, m.kendiUye(), m.cevrimici
	return func() tea.Msg {
		d.tur(c, dizin, kendi, cevrimici, yeniler, duzenli)
		return nil
	}
}

// cevrimiciUyeler, grubun bu kullanıcı dışındaki çevrimiçi üyeleridir.
func (m model) cevrimiciUyeler(g Grup) []string {
	var out []string
	for _, u := range g.Uyeler {
		if u.PeerID != "" && u.PeerID != m.identity.PeerID && m.cevrimici[u.PeerID] {
			out = append(out, u.PeerID)
		}
	}
	return out
}

// projeyiDuyurCmd, projenin yeni kaydını çevrimiçi üyelere hemen duyurur.
func (m model) projeyiDuyurCmd(g Grup, p Proje) tea.Cmd {
	hedefler := m.cevrimiciUyeler(g)
	if len(hedefler) == 0 {
		return nil
	}
	d, c, kendi, oz := m.duyuru, m.client, m.kendiUye(), duyuruOzeti(p)
	return func() tea.Msg {
		var wg sync.WaitGroup
		for _, peer := range hedefler {
			wg.Go(func() { _ = d.duyur(c, g, peer, []projeOzetPayload{oz}, kendi) })
		}
		wg.Wait()
		return nil
	}
}

// grupProjeleriniEsitleCmd, grubun çevrimiçi üyelerinden proje listelerini
// ister ve kendi listesini duyurur; ikinci değer çevrimiçi üye sayısıdır.
// zorla (kullanıcının "Eşitle"si) beklemez ve bütün listeyi gönderir.
func (m model) grupProjeleriniEsitleCmd(g Grup, zorla bool) (tea.Cmd, int) {
	hedefler := m.cevrimiciUyeler(g)
	if len(hedefler) == 0 {
		return nil, 0
	}
	aralik := duyuruAraligi
	if zorla {
		aralik = 0
	}
	hedefler = slices.DeleteFunc(slices.Clone(hedefler), func(peer string) bool {
		return !m.duyuru.listeIstenirMi(g.ID, peer, aralik)
	})
	sayi := len(m.cevrimiciUyeler(g))
	if len(hedefler) == 0 {
		return nil, sayi
	}
	d, c, dizin, kendi := m.duyuru, m.client, m.dataDir, m.kendiUye()
	return func() tea.Msg {
		ozetler := grupProjeOzetleri(dizin, g.ID)
		var wg sync.WaitGroup
		for _, peer := range hedefler {
			wg.Go(func() {
				_ = projeListeIsteTekUyeGonder(c, g, peer, kendi)
				gidecek := ozetler
				if !zorla {
					gidecek = d.eksikler(g.ID, peer, ozetler, 0)
				}
				_ = d.duyur(c, g, peer, gidecek, kendi)
			})
		}
		wg.Wait()
		return nil
	}, sayi
}

// ─── Çekme ──────────────────────────────────────────────────────────────────

// cekimAdayi, burada olmayan bir kaydı duyuran üyedir.
type cekimAdayi struct {
	peer, dal, uc string
	duyuruldu     time.Time
	deneme        int
	// sonra: istek üyeye ulaşmadıysa bundan önce yeniden denenmez.
	sonra time.Time
}

// projeCekimi, bir projenin beklenen kayıtlarıdır. Aynı anda en çok bir
// üyeden paket beklenir: gelen paket çoğu zaman ötekilerin duyurduğu kayıtları
// da getirir.
type projeCekimi struct {
	grup, proje string
	adaylar     []cekimAdayi
	istenen     string // paketi beklenen üye; boş: istek yok
	son         time.Time
}

// cekmeTakibi, projelerin beklenen kayıtlarıdır (istenme sırasıyla). Yalnızca
// modelin Update'inde kullanılır.
type cekmeTakibi struct{ projeler []*projeCekimi }

func (t *cekmeTakibi) bul(proje string) *projeCekimi {
	if t == nil {
		return nil
	}
	for _, p := range t.projeler {
		if p.proje == proje {
			return p
		}
	}
	return nil
}

// ekle, peer'ın projede duyurduğu ucu bekleyenlere ekler. Bir üyeden hep
// etkin dalının o anki ucu gelir: eski duyurusunun yerini yenisi alır.
func (t *cekmeTakibi) ekle(grup, proje, peer, dal, uc string, an time.Time) {
	if t == nil {
		return
	}
	p := t.bul(proje)
	if p == nil {
		p = &projeCekimi{grup: grup, proje: proje}
		t.projeler = append(t.projeler, p)
	}
	yeni := cekimAdayi{peer: peer, dal: dal, uc: uc, duyuruldu: an}
	for i, a := range p.adaylar {
		if a.peer == peer {
			if p.istenen == peer && a.uc == uc {
				yeni.deneme = a.deneme // istek sürüyor
			}
			p.adaylar[i] = yeni
			return
		}
	}
	p.adaylar = append(p.adaylar, yeni)
}

// basladi, peer'dan beklenen paketin gelmeye başladığını kaydeder.
func (t *cekmeTakibi) basladi(proje, peer string, an time.Time) {
	if p := t.bul(proje); p != nil && p.istenen == peer {
		p.son = an.Add(cekimAktarimSuresi)
	}
}

// bitti, peer'a giden isteğin sonuçlandığını (paket geldi, işlenemedi ya da
// istek ulaşmadı) kaydeder; sıradaki istenebilir.
func (t *cekmeTakibi) bitti(proje, peer string) {
	if p := t.bul(proje); p != nil && p.istenen == peer {
		p.istenen = ""
	}
}

// ulasmadi, isteğin peer'a gönderilemediğini kaydeder: deneme sayılmaz,
// bir süre sonra yeniden denenir. Bu arada kaydı duyuran başka bir üye varsa
// ondan istenir.
func (t *cekmeTakibi) ulasmadi(proje, peer string, an time.Time) {
	p := t.bul(proje)
	if p == nil || p.istenen != peer {
		return
	}
	p.istenen = ""
	for i := range p.adaylar {
		if a := &p.adaylar[i]; a.peer == peer {
			a.deneme, a.sonra = max(0, a.deneme-1), an.Add(cekimYanitSuresi)
		}
	}
}

// cekim, bir üyeden istenecek ya da artık burada olan bir uçtur.
type cekim struct{ grup, proje, peer, dal, uc string }

// ilerlet, artık burada olan uçları ayıklar (alinan) ve şimdi istenecekleri
// döndürür (istenecek): bunlar istenmiş sayılır.
func (t *cekmeTakibi) ilerlet(an time.Time, burada func(proje, uc string) bool, ulasilir func(cekimAdayi) bool) (istenecek, alinan []cekim) {
	if t == nil {
		return nil, nil
	}
	suren := 0
	for _, p := range t.projeler {
		p.adaylar = slices.DeleteFunc(p.adaylar, func(a cekimAdayi) bool {
			if burada(p.proje, a.uc) {
				alinan = append(alinan, cekim{p.grup, p.proje, a.peer, a.dal, a.uc})
				return true
			}
			return false
		})
		if len(p.adaylar) == 0 || an.After(p.son) {
			p.istenen = ""
		}
		if p.istenen != "" {
			suren++
			continue
		}
		p.adaylar = slices.DeleteFunc(p.adaylar, func(a cekimAdayi) bool { return a.deneme >= cekimDenemesi })
	}
	t.projeler = slices.DeleteFunc(t.projeler, func(p *projeCekimi) bool { return len(p.adaylar) == 0 })
	for _, p := range t.projeler {
		if suren >= cekimSiniri {
			break
		}
		if p.istenen != "" {
			continue
		}
		secilen := -1
		for i, a := range p.adaylar {
			if !an.Before(a.sonra) && ulasilir(a) && (secilen < 0 || a.deneme < p.adaylar[secilen].deneme) {
				secilen = i
			}
		}
		if secilen < 0 {
			continue // duyuranların hiçbiri çevrimiçi değil: bağlanınca istenir
		}
		a := &p.adaylar[secilen]
		a.deneme++
		p.istenen, p.son = a.peer, an.Add(cekimYanitSuresi)
		istenecek = append(istenecek, cekim{p.grup, p.proje, a.peer, a.dal, a.uc})
		suren++
	}
	return istenecek, alinan
}

// otomatikCekSonucu, kendiliğinden gönderilen bir çek isteğinin üyeye ulaşıp
// ulaşmadığıdır.
type otomatikCekSonucu struct {
	proje, peer string
	err         error
}

func (m model) otomatikCekSonucuGeldi(msg otomatikCekSonucu) (model, tea.Cmd) {
	if msg.err == nil {
		return m, nil
	}
	m.cekme.ulasmadi(msg.proje, msg.peer, simdi())
	return m.cekmeyiIlerlet()
}

// cekmeyiIlerlet, sıradaki çek isteklerini gönderir ve başka bir üyeden
// alınmış kayıtları duyuranların uçlarını günceller.
func (m model) cekmeyiIlerlet() (model, tea.Cmd) {
	istenecek, alinan := m.cekme.ilerlet(simdi(),
		func(proje, uc string) bool { return nesneVarMi(m.dataDir, proje, uc) },
		func(a cekimAdayi) bool { return m.cevrimici[a.peer] || simdi().Sub(a.duyuruldu) < canliDuyuru })
	var cmds []tea.Cmd
	for _, a := range alinan {
		var cmd tea.Cmd
		m, cmd = m.uyeUcunuKaydet(a)
		cmds = append(cmds, cmd)
	}
	kendi := m.kendiUye()
	for _, i := range istenecek {
		g, gerr := grupOku(m.dataDir, i.grup)
		p, perr := projeOku(m.dataDir, i.proje)
		if gerr != nil || perr != nil || p.GrupID != g.ID || !g.uyeMi(i.peer) {
			m.cekme.bitti(i.proje, i.peer)
			continue
		}
		c := m.client
		cmds = append(cmds, func() tea.Msg {
			return otomatikCekSonucu{i.proje, i.peer, pullIste(c, Uye{PeerID: i.peer}, g, p, kendi)}
		})
	}
	cmds = slices.DeleteFunc(cmds, func(c tea.Cmd) bool { return c == nil })
	if len(cmds) == 0 {
		return m, nil
	}
	return m, tea.Batch(cmds...)
}

// uyeUcunuKaydet, üyenin duyurduğu ve burada zaten olan ucu onun uzak dalı
// olarak kaydeder: aynı içerik ondan ayrıca indirilmez.
func (m model) uyeUcunuKaydet(u cekim) (model, tea.Cmd) {
	p, err := projeOku(m.dataDir, u.proje)
	anahtar := u.peer + "/" + u.dal
	if err != nil || p.GrupID != u.grup || p.Uzaklar[anahtar] == u.uc || dalAdiDenetle(u.dal) != nil {
		return m, nil
	}
	if _, err := commitOku(m.dataDir, u.proje, u.uc); err != nil {
		return m, nil
	}
	if _, err := projeyiDegistir(m.dataDir, u.proje, func(p *Proje) error {
		if p.Uzaklar == nil {
			p.Uzaklar = map[string]string{}
		}
		p.Uzaklar[anahtar] = u.uc
		return nil
	}); err != nil {
		return m, nil
	}
	return m.gelenVeriyiYansit(u.grup, u.proje)
}

// duyurulanlariAl, bir üyenin duyurduğu projelerden burada olmayan kayıtları
// çekmeye alır. alindi, duyurunun geldiği andır (DeltaX kapalıyken gelmiş
// olabilir).
func (m model) duyurulanlariAl(g Grup, peer string, ozetler []projeOzetPayload, alindi time.Time) (model, tea.Cmd) {
	if peer == "" || peer == m.identity.PeerID {
		return m, nil
	}
	m.duyuru.bilir(g.ID, peer, ozetler...)
	var cmds []tea.Cmd
	for _, oz := range ozetler {
		if !reHex64.MatchString(oz.SonKayit) {
			continue
		}
		p, err := projeOku(m.dataDir, oz.ID)
		if err != nil || p.GrupID != g.ID {
			continue
		}
		dal := oz.AktifDal
		if dal == "" {
			dal = p.AktifDal
		}
		if nesneVarMi(m.dataDir, p.ID, oz.SonKayit) {
			var cmd tea.Cmd
			if m, cmd = m.uyeUcunuKaydet(cekim{g.ID, p.ID, peer, dal, oz.SonKayit}); cmd != nil {
				cmds = append(cmds, cmd)
			}
			continue
		}
		if dal == p.AktifDal {
			m.cekme.ekle(g.ID, p.ID, peer, dal, oz.SonKayit, alindi)
		}
	}
	m, cmd := m.cekmeyiIlerlet()
	if cmd != nil {
		cmds = append(cmds, cmd)
	}
	if len(cmds) == 0 {
		return m, nil
	}
	return m, tea.Batch(cmds...)
}

// ─── Çek isteğini yanıtlama ─────────────────────────────────────────────────

// cekYaniti, bir üyeye çek isteği üzerine gönderilen pakettir.
type cekYaniti struct {
	uc string // gönderilen uç
	// tekrar, gönderim sürerken gelen son istektir.
	tekrar *pullIstekPayload
}

// otomatikPushSonucu, bir çek isteğine verilen yanıtın sonucudur. Kullanıcının
// başlattığı bir işlem değildir (bkz. pushSonucu).
type otomatikPushSonucu struct {
	grup, proje string
	uye         Uye
	nesneSayisi int
	err         error
}

// cekIsteginiYanitla, üyeye projenin eksik kayıtlarını gönderir. Aynı üyeye
// aynı projenin paketi hazırlanırken gelen yeni istek beklemeye alınır.
func (m model) cekIsteginiYanitla(g Grup, p Proje, pp pullIstekPayload) (model, tea.Cmd) {
	anahtar := uyeProje{g.ID, pp.Isteyen.PeerID, p.ID}
	if y := m.cekYanitlari[anahtar]; y != nil {
		y.tekrar = &pp
		return m, nil
	}
	if m.cekYanitlari != nil {
		m.cekYanitlari[anahtar] = &cekYaniti{uc: p.Dallar[p.AktifDal]}
	}
	c, dizin := m.client, m.dataDir
	return m, func() tea.Msg {
		n, err := pushYap(c, dizin, g, p, pp.Isteyen, pp.BilinenHash)
		return otomatikPushSonucu{g.ID, p.ID, pp.Isteyen, n, err}
	}
}

func (m model) otomatikPushBitti(msg otomatikPushSonucu) (model, tea.Cmd) {
	anahtar := uyeProje{msg.grup, msg.uye.PeerID, msg.proje}
	y := m.cekYanitlari[anahtar]
	delete(m.cekYanitlari, anahtar)
	switch {
	case msg.err == nil:
		m = m.bildirGuncelle(dil.F("%s kullanıcısına %d nesne gönderildi.", safe(msg.uye.Ad), msg.nesneSayisi), false)
		if m.aktifProje != nil && m.aktifProje.ID == msg.proje {
			m = m.projeyiTazele()
		}
	case errors.As(msg.err, new(guncelHatasi)), errors.Is(msg.err, errKayitYok):
		// Üyenin isteyecek yeni bir şeyi yok.
	default:
		m = m.bildirGuncelle(safe(msg.uye.Ad)+dil.T(": gönderilemedi — ")+describeErr(msg.err), false)
	}
	if y == nil || y.tekrar == nil {
		return m, nil
	}
	// Gönderim sürerken yeni bir kayıt olduysa bekleyen istek onu alır;
	// olmadıysa istek az önce karşılandı.
	g, gerr := grupOku(m.dataDir, msg.grup)
	p, perr := projeOku(m.dataDir, msg.proje)
	if gerr != nil || perr != nil || !g.uyeMi(msg.uye.PeerID) || p.Dallar[p.AktifDal] == y.uc {
		return m, nil
	}
	return m.cekIsteginiYanitla(g, p, *y.tekrar)
}
