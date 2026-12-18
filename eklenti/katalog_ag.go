package eklenti

// katalog_ag.go — kataloğun ağ tarafı. Kayıtlar AND'ın eklenti P2P
// kanalında ("katalog", yalnızca DeltaX'in ad alanı) yayılır: her ileti
// gönderenin AND kimliğiyle imzalıdır, kayıtların kendisi de yazarlarınca
// imzalıdır (bkz. katalog.go) — kaydı aktaranın kim olduğu önemli değildir.
//
// Yayın yalnızca o an açık olanlara ulaşır; yeni açılan bir DeltaX, katalog
// iletisi gördüğü ya da grubundan tanıdığı birkaç eşten eksiklerini sayfa
// sayfa ister ("iste"). Giden iletiler AND'ın sınırının (dakikada 30) altında
// bir kuyruktan gider.

import (
	"bytes"
	"compress/gzip"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"math/rand/v2"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/pluginapi"
)

const katalogKanali = "katalog"

const (
	katalogIletiSiniri    = 46 << 10 // sıkıştırılmış ileti (AND: 48 KiB)
	katalogAcikSinir      = 1 << 20  // açılmış ileti
	katalogSayfaBoyu      = 200
	katalogSayfaSiniri    = 25 // bir eşten bir oturumda en çok sayfa
	katalogKuyrukSiniri   = 200
	katalogIstekAraligi   = 20 * time.Second
	katalogYenidenYayin   = 30 * time.Minute
	katalogBaslangicYayin = 30 * time.Second
	katalogEsTazeleme     = 30 * time.Minute
	katalogBosTazeleme    = 2 * time.Minute
	katalogEsSiniri       = 500
	katalogIlkIstekSayisi = 4
)

// Değişkendir: testler kısaltır.
var (
	katalogGonderAraligi = 3 * time.Second
	katalogPollAraligi   = 2 * time.Second
	katalogTikAraligi    = time.Minute
)

// Katalog iletisinin türleri.
const (
	katalogMsgKayitlar = "kayitlar"
	katalogMsgIste     = "iste"
)

// katalogMesaji, kanaldaki iletidir (gzip'li JSON).
type katalogMesaji struct {
	T        string        `json:"t"`
	Kayitlar []imzaliKayit `json:"k,omitempty"`
	// Isteyen, "iste"yi gönderendir; yanıt ona gider ve iletinin imzalı
	// göndereniyle aynı olmalıdır.
	Isteyen string `json:"isteyen,omitempty"`
	// Sonra, istenen kayıtların yanıtlayanda alınma zamanının alt sınırıdır;
	// Son, yanıttaki son kaydınki (bir sonraki sayfa için); Devam, başka
	// sayfa olduğudur.
	Sonra time.Time `json:"sonra,omitzero"`
	Son   time.Time `json:"son,omitzero"`
	Devam bool      `json:"devam,omitempty"`
	// Klon, "klon" isteğidir; Yanit, sunanın reddi ("klon_yanit"; bkz.
	// acik_klon.go).
	Klon  *klonIstegi `json:"klon,omitempty"`
	Yanit *klonYaniti `json:"yanit,omitempty"`
	// SA, şifreli ayna denetim iletisidir (sa_* türleri; bkz. sifreli_ayna.go).
	SA *sAynaMesaji `json:"sa,omitempty"`
}

func katalogMesajiKodla(m katalogMesaji) []byte {
	ham, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	_, _ = w.Write(ham)
	_ = w.Close()
	return b.Bytes()
}

var errKatalogIleti = errors.New("katalog iletisi geçersiz")

func katalogMesajiCoz(veri []byte) (katalogMesaji, error) {
	var m katalogMesaji
	r, err := gzip.NewReader(bytes.NewReader(veri))
	if err != nil {
		return m, errKatalogIleti
	}
	ham, err := io.ReadAll(io.LimitReader(r, katalogAcikSinir+1))
	if err != nil || len(ham) > katalogAcikSinir || json.Unmarshal(ham, &m) != nil {
		return m, errKatalogIleti
	}
	return m, nil
}

// katalogIletileri, kayıtları sınırı aşmayan iletilere böler; Son ve Devam
// yalnızca sonuncusunda gider.
func katalogIletileri(kayitlar []imzaliKayit, son time.Time, devam bool) [][]byte {
	var out [][]byte
	var bol func(parca []imzaliKayit, sonuncu bool)
	bol = func(parca []imzaliKayit, sonuncu bool) {
		m := katalogMesaji{T: katalogMsgKayitlar, Kayitlar: parca}
		if sonuncu {
			m.Son, m.Devam = son, devam
		}
		veri := katalogMesajiKodla(m)
		if len(veri) <= katalogIletiSiniri {
			if len(parca) > 0 || sonuncu {
				out = append(out, veri)
			}
			return
		}
		if len(parca) <= 1 {
			return // tek kayıt sığmıyor (olamaz: kayıt 8 KiB'tan küçük) — atla
		}
		yari := len(parca) / 2
		bol(parca[:yari], false)
		bol(parca[yari:], sonuncu)
	}
	bol(kayitlar, true)
	return out
}

// ─── Peer ID ────────────────────────────────────────────────────────────────

func base58Kodla(b []byte) string {
	x := new(big.Int).SetBytes(b)
	taban, kalan := big.NewInt(58), new(big.Int)
	var out []byte
	for x.Sign() > 0 {
		x.DivMod(x, taban, kalan)
		out = append(out, base58Alfabesi[kalan.Int64()])
	}
	for _, c := range b {
		if c != 0 {
			break
		}
		out = append(out, '1')
	}
	slices.Reverse(out)
	return string(out)
}

// peerIDAnahtardan, AND'ın P2P iletisindeki gönderen anahtarından (hex
// Ed25519) libp2p Peer ID'sini çıkarır.
func peerIDAnahtardan(anahtarHex string) (string, bool) {
	pub, err := hex.DecodeString(anahtarHex)
	if err != nil || len(pub) != 32 {
		return "", false
	}
	return base58Kodla(append(slices.Clone(ed25519PeerOneki), pub...)), true
}

// ─── Durum ──────────────────────────────────────────────────────────────────

type katalogDurumu int

const (
	katalogKapali katalogDurumu = iota
	katalogAciliyor
	katalogAcik
)

// katalogAgi, kataloğun ağ durumudur (modelde işaretçi; yalnızca Update
// içinde değişir).
type katalogAgi struct {
	durum katalogDurumu
	// hata, katalog kapalıysa nedenidir (kullanıcıya gösterilir).
	hata         string
	imlec        uint64
	kuyruk       []katalogGiden
	gonderiliyor bool
	// esler, katalog iletisi gelen eşlerdir (son görülme).
	esler map[string]time.Time
	// sonYanit, bir eşin isteğine son yanıt zamanıdır (hız sınırı).
	sonYanit map[string]time.Time
	// sayfalar, bu oturumda bir eşten istenen sayfa sayısıdır.
	sayfalar map[string]int
	// imlecler, eşin kataloğunda nereye kadar alındığıdır (Son).
	imlecler map[string]time.Time
	ilkIstek bool
	// denetleniyor, açık projelerin kendiliğinden güncellenmesi sürüyor mu.
	denetleniyor   bool
	katildiZaman   time.Time
	ilkTekrarYayin bool
	sonYayin       time.Time
	sonTazele      time.Time
	yenilendi      int

	// klonlar, bu kullanıcının süren klonlarıdır (istek kimliği →; bkz.
	// acik_klon.go). sunumKuyrugu başkalarının sıradaki klon istekleri,
	// sunuluyor şu an hazırlanan ya da gönderilen paket sayısı, sonKlon eş
	// başına son klon isteğidir (hız sınırı).
	klonlar      map[string]*bekleyenKlon
	sunumKuyrugu []klonTalebi
	sunuluyor    int
	sonKlon      map[string]time.Time
}

type katalogGiden struct {
	hedef string // boşsa kanala yayın
	veri  []byte
}

func yeniKatalogAgi() *katalogAgi {
	return &katalogAgi{esler: map[string]time.Time{}, sonYanit: map[string]time.Time{}, sayfalar: map[string]int{}, imlecler: map[string]time.Time{},
		klonlar: map[string]*bekleyenKlon{}, sonKlon: map[string]time.Time{}}
}

// kuyrugaEkle, bir iletiyi giden kuyruğuna koyar; kuyruk doluysa ileti
// düşer (yeniden yayın ve istekler sonra tekrar dener).
func (a *katalogAgi) kuyrugaEkle(hedef string, veriler ...[]byte) {
	for _, v := range veriler {
		if len(a.kuyruk) >= katalogKuyrukSiniri {
			return
		}
		a.kuyruk = append(a.kuyruk, katalogGiden{hedef: hedef, veri: v})
	}
}

// ─── Komutlar ve mesajlar ───────────────────────────────────────────────────

type katalogKatildiMsg struct{ err error }

type katalogPollMsg struct {
	msgs  []pluginapi.AppP2PMessage
	imlec uint64
	err   error
}

type katalogGonderildiMsg struct{ err error }

type katalogSiraMsg struct{}

type katalogTikMsg struct{}

type katalogKaydedildiMsg struct{}

// katalogBaslat, katalog kanalına katılır (model katalogsuzsa nil).
func (m model) katalogBaslat() tea.Cmd {
	if m.kat == nil || m.katAg == nil || m.katAg.durum != katalogKapali {
		return nil
	}
	m.katAg.durum = katalogAciliyor
	return katalogBaslatCmd(m.client)
}

func katalogBaslatCmd(c istemci) tea.Cmd {
	return func() tea.Msg { return katalogKatildiMsg{err: c.P2PJoin(katalogKanali)} }
}

func katalogPollCmd(c istemci, imlec uint64, bekle time.Duration) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(bekle)
		msgs, yeni, err := c.P2PPoll(imlec)
		return katalogPollMsg{msgs: msgs, imlec: yeni, err: err}
	}
}

func katalogTikCmd(bekle time.Duration) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(bekle)
		return katalogTikMsg{}
	}
}

func katalogKaydetCmd(k *katalog) tea.Cmd {
	return func() tea.Msg {
		_ = k.kaydet()
		return katalogKaydedildiMsg{}
	}
}

// katalogHatasi, katalog açılamadığında kullanıcıya gösterilen nedendir.
func katalogHatasi(err error) string {
	var ae *pluginapi.APIError
	switch {
	case pluginapi.IsForbidden(err):
		return dil.T("DeltaX'e AND'ın P2P kanalı izni verilmemiş: keşif ve açık depolar kapalı. İzni AND'ın Ayarlar › Eklentiler bölümünden verebilirsin.")
	case errors.As(err, &ae) && (ae.Status == 404 || ae.Status == 503):
		return dil.T("Bu AND sürümünde eklenti P2P kanalı yok ya da kapalı: keşif ve açık depolar için AND'ı güncelle.")
	}
	return dil.F("Katalog kanalına bağlanılamadı: %s", describeErr(err))
}

// ─── İşleyiciler ────────────────────────────────────────────────────────────

func (m model) katalogKatildi(msg katalogKatildiMsg) (tea.Model, tea.Cmd) {
	if m.katAg == nil {
		return m, nil
	}
	if msg.err != nil {
		m.katAg.durum, m.katAg.hata = katalogKapali, katalogHatasi(msg.err)
		return m, nil
	}
	m.katAg.durum, m.katAg.hata = katalogAcik, ""
	m.katAg.katildiZaman = simdi()
	return m, tea.Batch(katalogPollCmd(m.client, m.katAg.imlec, 0), katalogTikCmd(5*time.Second))
}

func (m model) katalogPollGeldi(msg katalogPollMsg) (tea.Model, tea.Cmd) {
	if m.katAg == nil || m.kat == nil || m.katAg.durum != katalogAcik {
		return m, nil
	}
	if msg.err != nil {
		return m, katalogPollCmd(m.client, m.katAg.imlec, 5*time.Second)
	}
	if msg.imlec > m.katAg.imlec {
		m.katAg.imlec = msg.imlec
	}
	simdi := simdi()
	yeni := 0
	var cmds []tea.Cmd
	for _, p := range msg.msgs {
		km, gonderen, ok := m.katalogIletisiCoz(p)
		if !ok {
			continue
		}
		if sAynaTuruMu(km.T) {
			var cmd tea.Cmd
			m, cmd = m.sAynaIletisiIsle(km, gonderen, p.FromName, p.Direct, simdi)
			cmds = append(cmds, cmd)
			continue
		}
		yeni += m.katalogCozulmusIsle(p, km, gonderen, simdi)
	}
	m.katAg.yenilendi += yeni
	bekle := katalogPollAraligi
	if len(msg.msgs) > 0 {
		bekle = 0
	}
	m, klonCmds := m.klonlariIlerlet()
	cmds = append(cmds, klonCmds...)
	return m, tea.Batch(append(cmds, katalogPollCmd(m.client, m.katAg.imlec, bekle), m.katalogKuyrukCmd())...)
}

// katalogIletisiCoz, katalog kanalındaki bir iletiyi çözer; gönderen,
// AND'ın imzaladığı anahtardan çıkan Peer ID'dir (kendi iletilerimiz sayılmaz).
func (m model) katalogIletisiCoz(p pluginapi.AppP2PMessage) (katalogMesaji, string, bool) {
	if p.Channel != katalogKanali {
		return katalogMesaji{}, "", false
	}
	gonderen, ok := peerIDAnahtardan(p.FromKey)
	if !ok || gonderen == m.identity.PeerID {
		return katalogMesaji{}, "", false
	}
	km, err := katalogMesajiCoz(p.Veri())
	if err != nil {
		return katalogMesaji{}, "", false
	}
	return km, gonderen, true
}

// katalogIletisiIsle, bir P2P iletisini işler; kataloğa eklenen kayıt
// sayısını döner.
func (m model) katalogIletisiIsle(p pluginapi.AppP2PMessage, simdi time.Time) int {
	km, gonderen, ok := m.katalogIletisiCoz(p)
	if !ok {
		return 0
	}
	return m.katalogCozulmusIsle(p, km, gonderen, simdi)
}

// katalogCozulmusIsle, çözülmüş bir katalog iletisini işler.
func (m model) katalogCozulmusIsle(p pluginapi.AppP2PMessage, km katalogMesaji, gonderen string, simdi time.Time) int {
	a := m.katAg
	switch km.T {
	case katalogMsgKayitlar:
		if len(a.esler) < katalogEsSiniri || !a.esler[gonderen].IsZero() {
			a.esler[gonderen] = simdi
		}
		yeni := 0
		for _, h := range km.Kayitlar {
			if _, degisti, err := m.kat.ekle(h, simdi); err == nil && degisti {
				yeni++
			}
		}
		if p.Direct && !km.Son.IsZero() {
			a.imlecler[gonderen] = km.Son
			if km.Devam && a.sayfalar[gonderen] < katalogSayfaSiniri {
				a.sayfalar[gonderen]++
				a.kuyrugaEkle(gonderen, katalogMesajiKodla(katalogMesaji{T: katalogMsgIste, Isteyen: m.identity.PeerID, Sonra: km.Son}))
			}
		}
		return yeni
	case katalogMsgIste:
		// Yalnızca doğrudan ve kendi adına gelen istekler yanıtlanır: yanıt
		// imzalı gönderene gider, başkasına yönlendirilemez.
		if !p.Direct || km.Isteyen != gonderen {
			return 0
		}
		if son, ok := a.sonYanit[gonderen]; ok && simdi.Sub(son) < katalogIstekAraligi {
			return 0
		}
		if len(a.kuyruk) > katalogKuyrukSiniri/2 {
			return 0
		}
		if len(a.sonYanit) >= katalogEsSiniri {
			clear(a.sonYanit)
		}
		a.sonYanit[gonderen] = simdi
		kayitlar, son, devam := m.kat.sayfa(km.Sonra, katalogSayfaBoyu)
		if len(kayitlar) == 0 {
			son = km.Sonra
		}
		a.kuyrugaEkle(gonderen, katalogIletileri(kayitlar, son, devam)...)
	case katalogMsgKlon, katalogMsgKlonYanit:
		m.klonIletisiIsle(km, gonderen, p.Direct, simdi)
	}
	return 0
}

// katalogKuyrukCmd, kuyrukta ileti varsa ve gönderim sürmüyorsa sıradakini
// gönderir.
func (m model) katalogKuyrukCmd() tea.Cmd {
	a := m.katAg
	if a == nil || a.gonderiliyor || len(a.kuyruk) == 0 || a.durum != katalogAcik {
		return nil
	}
	g := a.kuyruk[0]
	a.kuyruk = a.kuyruk[1:]
	a.gonderiliyor = true
	c := m.client
	return func() tea.Msg {
		var err error
		if g.hedef == "" {
			err = c.P2PPublish(katalogKanali, g.veri)
		} else {
			err = c.P2PSend(g.hedef, katalogKanali, g.veri)
		}
		time.Sleep(katalogGonderAraligi)
		return katalogGonderildiMsg{err: err}
	}
}

func (m model) katalogGonderildi(katalogGonderildiMsg) (tea.Model, tea.Cmd) {
	if m.katAg == nil {
		return m, nil
	}
	m.katAg.gonderiliyor = false
	return m, m.katalogKuyrukCmd()
}

// katalogTik, dakikalık işlerdir: kataloğu diske yazmak, yeni açılınca ve
// arada bir eşlerden eksikleri istemek, kendi kayıtlarını yeniden yaymak ve
// açık projelerin değişen kayıtlarını yayınlamak.
func (m model) katalogTik(katalogTikMsg) (tea.Model, tea.Cmd) {
	a := m.katAg
	if a == nil || m.kat == nil || a.durum != katalogAcik {
		return m, nil
	}
	simdi := simdi()
	cmds := []tea.Cmd{katalogTikCmd(katalogTikAraligi), katalogKaydetCmd(m.kat)}
	tazelemeAraligi := katalogEsTazeleme
	if len(m.kat.depolar("", "")) == 0 {
		tazelemeAraligi = katalogBosTazeleme
	}
	if !a.ilkIstek || simdi.Sub(a.sonTazele) > tazelemeAraligi {
		m.katalogIste(simdi, false)
	}
	yayinGerekli := simdi.Sub(a.sonYayin) > katalogYenidenYayin
	if !yayinGerekli && !a.ilkTekrarYayin && !a.katildiZaman.IsZero() && simdi.Sub(a.katildiZaman) >= katalogBaslangicYayin {
		a.ilkTekrarYayin = true
		yayinGerekli = true
	}
	if yayinGerekli {
		a.sonYayin = simdi
		if kendi := m.kat.kendiKayitlari(); len(kendi) > 0 {
			a.kuyrugaEkle("", katalogIletileri(kendi, time.Time{}, false)...)
		}
	}
	if cmd := m.acikDepolariDenetleCmd(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	cmds = append(cmds, m.sAynaTik(simdi, false)...)
	cmds = append(cmds, m.katalogKuyrukCmd())
	return m, tea.Batch(cmds...)
}

// katalogIste, birkaç çevrimiçi eşten eksik kayıtları ister; bastan,
// eşlerin bugüne kadar gönderdiklerini de yeniden ister (gizlemesi kaldırılan
// yazarların kayıtları için). İstenecek eş yoksa false döner.
func (m model) katalogIste(simdi time.Time, bastan bool) bool {
	a := m.katAg
	hedefler := m.katalogIstekHedefleri()
	if len(hedefler) == 0 {
		return false
	}
	a.ilkIstek, a.sonTazele = true, simdi
	for _, h := range hedefler {
		a.sayfalar[h] = 0
		if bastan {
			delete(a.imlecler, h)
		}
		a.kuyrugaEkle(h, katalogMesajiKodla(katalogMesaji{T: katalogMsgIste, Isteyen: m.identity.PeerID, Sonra: a.imlecler[h]}))
	}
	return true
}

// katalogYenile, Keşfet'teki Yenile'dir: eşlerden eksikleri hemen ister.
// Eşler aynı kişiye 20 saniyede bir yanıt verdiği için daha sık istemez.
func (m model) katalogYenile(bastan bool) (model, tea.Cmd) {
	a := m.katAg
	if m.kat == nil || a == nil || a.durum != katalogAcik {
		if a != nil && a.hata != "" {
			m.notice, m.isErr = a.hata, true
		}
		return m, nil
	}
	an := simdi()
	if !bastan && an.Sub(a.sonTazele) < katalogIstekAraligi {
		m.notice, m.isErr = dil.T("Katalog az önce yenilendi; yeni kayıtlar geldikçe liste kendiliğinden güncellenir."), false
		return m, nil
	}
	if !m.katalogIste(an, bastan) {
		m.notice, m.isErr = dil.T("Şu an kataloğu isteyebileceğin çevrimiçi bir eş yok; yeni kayıtlar yayınlandıkça yine gelir."), false
		return m, nil
	}
	m.notice, m.isErr = dil.T("Katalog eşlerden isteniyor…"), false
	return m, m.katalogKuyrukCmd()
}

// katalogIstekHedefleri, eksikleri istenecek çevrimiçi eşlerdir: önce
// katalog iletisi görülenler, sonra grup arkadaşları, yoksa rastgele
// çevrimiçi eşler.
func (m model) katalogIstekHedefleri() []string {
	var adaylar []string
	ekle := func(p string) {
		if p != "" && p != m.identity.PeerID && m.cevrimici[p] && !slices.Contains(adaylar, p) {
			adaylar = append(adaylar, p)
		}
	}
	esler := make([]string, 0, len(m.katAg.esler))
	for p := range m.katAg.esler {
		esler = append(esler, p)
	}
	slices.SortFunc(esler, func(x, y string) int { return m.katAg.esler[y].Compare(m.katAg.esler[x]) })
	for _, p := range esler {
		ekle(p)
	}
	for _, g := range m.gruplar {
		for _, u := range g.Uyeler {
			ekle(u.PeerID)
		}
	}
	if len(adaylar) < katalogIlkIstekSayisi {
		var rastgele []string
		for _, p := range m.esler {
			if p.AND {
				rastgele = append(rastgele, p.PeerID)
			}
		}
		rand.Shuffle(len(rastgele), func(i, j int) { rastgele[i], rastgele[j] = rastgele[j], rastgele[i] })
		for _, p := range rastgele {
			ekle(p)
			if len(adaylar) >= katalogIlkIstekSayisi {
				break
			}
		}
	}
	return adaylar[:min(len(adaylar), katalogIlkIstekSayisi)]
}

// katalogaYayinla, kendi imzaladığın bir kaydı kataloğa ekler ve kanala
// yayar.
func (m model) katalogaYayinla(h imzaliKayit) error {
	if m.kat == nil {
		return errors.New(dil.T("katalog açık değil"))
	}
	if _, _, err := m.kat.ekle(h, simdi()); err != nil && !errors.Is(err, errKatalogEski) {
		return err
	}
	if m.katAg != nil && m.katAg.durum == katalogAcik {
		m.katAg.kuyrugaEkle("", katalogIletileri([]imzaliKayit{h}, time.Time{}, false)...)
	}
	return nil
}
