package eklenti

// gomulu.go — DeltaX'in AND'ın kendi sürecinde çalışması (Android, iOS).
//
// Telefonda eklenti exe'si açılamaz: AND, DeltaX'i öbür resmi eklentiler
// gibi kendi sürecinde, bellek içi borular üzerinden çalıştırır (bkz. AND'da
// mobile/eklentiler_deltax.go ve masaustu.icBaslat). Ekran, olaylar ve zengin
// proje sayfası masaüstündekiyle aynıdır; farklar:
//
//   - Kullanıcının seçtiği bir klasör yoktur: projeler DeltaX'in kendi
//     klasöründe durur; klasör açma, klasör değiştirme ve dışa aktarma
//     gizlenir (bkz. gomuluIzinVermez).
//   - Kontroller (go test, npm test …) çalıştırılmaz: telefonda derleyici
//     yoktur ve başkasının komutunu telefonda çalıştırmak gerekmez.
//     Sonuçlar, onları masaüstünde çalıştıranların kayıtlarından okunur.
//   - Zengin sayfa exe'nin yanına değil DeltaX'in veri klasörüne çıkarılır;
//     AND onu WebUIDizini ile bulur.

import (
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/pluginapi"
)

// New, AND'ın DeltaX'i kendi sürecinde çalıştırırken kullandığı modeli
// kurar. DeltaX kimliksiz çalışmaz (kayıtların yazarı, grup üyeliği ve
// imzalar kimliğe bağlıdır): kimlik alınamazsa yeniden denenebilen bir
// bekleme ekranı açılır.
func New(client *pluginapi.Client, dataDir string) arayuz.Model {
	if client == nil {
		return kimlikBekleyen{dataDir: dataDir, hata: dil.T("AND'ın eklenti arayüzüne bağlanılamadı.")}
	}
	kimlik, err := client.Identity()
	if err != nil || kimlik.PeerID == "" {
		return kimlikBekleyen{client: client, dataDir: dataDir, hata: kimlikHatasi(err)}
	}
	return gomuluModel(client, kimlik, dataDir)
}

// gomuluModel, kimliği alınmış süreç-içi modeldir.
func gomuluModel(client *pluginapi.Client, kimlik pluginapi.IdentityInfo, dataDir string) model {
	imzaMu.Lock()
	kayitImzalayicisi = tekDenemeli(kimlik.PeerID, func(veri []byte) ([]byte, string, error) {
		y, err := client.Sign(veri)
		return y.Imza, y.PeerID, err
	})
	imzaMu.Unlock()
	m := newModel(client, kimlik, dataDir)
	m.gomulu = true
	m.web.kok = gomuluWebKoku(dataDir)
	return m
}

// gomuluWebKoku, zengin sayfanın süreç-içi çalışmada çıkarıldığı klasördür
// (sayfa kok/assets/ui'ye yazılır, bkz. webUIKur).
func gomuluWebKoku(dataDir string) string {
	return filepath.Join(kokDizin(dataDir), "arayuz")
}

// WebUIDizini, AND'ın zengin proje sayfasını bulduğu yerdir (süreç-içi
// çalışmada; exe'de AND sayfayı manifest'teki web_ui'den bulur). Sayfa
// DeltaX'in damgasıyla çıkarılmadıysa yok sayılır.
func (m model) WebUIDizini() (dizin, giris string, ok bool) {
	if !m.gomulu {
		return "", "", false
	}
	return gomuluWebUIDizini(m.web.kok)
}

// gomuluWebUIDizini, kok'e DeltaX'in damgasıyla çıkarılmış sayfadır.
func gomuluWebUIDizini(kok string) (dizin, giris string, ok bool) {
	if kok == "" {
		return "", "", false
	}
	dizin = filepath.Join(kok, "assets", "ui")
	if _, err := os.Stat(filepath.Join(dizin, webUIDamgaAdi)); err != nil {
		return "", "", false
	}
	if _, err := os.Stat(filepath.Join(dizin, "index.html")); err != nil {
		return "", "", false
	}
	return dizin, "index.html", true
}

// gomuluKlasorIslemi, süreç-içi çalışmada kapalı proje işlemleridir (proje
// paneli kısayolları): klasörü aç (o), dışa aktar (e), klasörü değiştir (w).
func gomuluKlasorIslemi(tus string) bool { return tus == "o" || tus == "e" || tus == "w" }

// gomuluUyar, süreç-içi çalışmada kapalı bir işleme girişildiğinde nedenini
// bildirir ve bir şey yapmaz.
func (m model) gomuluUyar(neden string) (tea.Model, tea.Cmd) {
	m.notice, m.isErr = neden, true
	return m, nil
}

func gomuluKlasorUyarisi() string {
	return dil.T("Telefonda klasör işlemleri yok: projeler DeltaX'in kendi klasöründe durur.")
}

func gomuluKontrolUyarisi() string {
	return dil.T("Kontroller telefonda çalıştırılmaz; sonuçları masaüstünde çalıştıranların kayıtlarından görürsün.")
}

func kimlikHatasi(err error) string {
	if err == nil {
		return dil.T("AND kimliği henüz hazır değil.")
	}
	return dil.F("AND kimliği alınamadı: %s", safe(err.Error()))
}

// ─── Kimlik beklenirken ──────────────────────────────────────────────────────

// kimlikBekleyen, AND'dan kimlik alınamadığında açılan ekrandır. "Yeniden
// dene" kimliği yeniden ister; gelince asıl model açılır ve AND'ın ilk
// mesajı (Merhaba) ona da iletilir.
type kimlikBekleyen struct {
	client    *pluginapi.Client
	dataDir   string
	hata      string
	deneniyor bool
	merhaba   *arayuz.Merhaba
}

type kimlikSonucuMsg struct {
	kimlik pluginapi.IdentityInfo
	err    error
}

func (k kimlikBekleyen) Init() tea.Cmd { return nil }

func (k kimlikBekleyen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case arayuz.Merhaba:
		k.merhaba = &msg
	case arayuz.Olay:
		if msg.ID == "kimlikYeniden" && k.client != nil && !k.deneniyor {
			k.deneniyor = true
			c := k.client
			return k, func() tea.Msg {
				kimlik, err := c.Identity()
				return kimlikSonucuMsg{kimlik: kimlik, err: err}
			}
		}
	case kimlikSonucuMsg:
		k.deneniyor = false
		if msg.err != nil || msg.kimlik.PeerID == "" {
			k.hata = kimlikHatasi(msg.err)
			return k, nil
		}
		m := gomuluModel(k.client, msg.kimlik, k.dataDir)
		cmds := []tea.Cmd{m.Init()}
		var yeni tea.Model = m
		if k.merhaba != nil {
			var cmd tea.Cmd
			yeni, cmd = m.Update(*k.merhaba)
			cmds = append(cmds, cmd)
		}
		return yeni, tea.Batch(cmds...)
	}
	return k, nil
}

func (k kimlikBekleyen) View() string {
	return "DeltaX: " + k.hata + "\n"
}

// WebUIDizini, asıl modelinkiyle aynı yerdir: AND oturumun sayfasını bu
// ekranla açılan oturumda da (kimlik gelip asıl model sayfayı çıkarınca)
// bulabilsin. Sayfa bu ekranda gösterilmez (bkz. Arayuz, WebGizle).
func (k kimlikBekleyen) WebUIDizini() (dizin, giris string, ok bool) {
	if k.client == nil {
		return "", "", false
	}
	return gomuluWebUIDizini(gomuluWebKoku(k.dataDir))
}

func (k kimlikBekleyen) Arayuz() arayuz.Ekran {
	govde := arayuz.Bos("uyari", dil.T("DeltaX açılamadı"), strings.TrimSpace(k.hata))
	// Önceki açılıştan kalan sayfa bağlansa bile bu ekranın üstüne çıkmasın.
	ekran := arayuz.Ekran{Baslik: "DeltaX", Ikon: "kod", Govde: &govde, Mesgul: k.deneniyor, WebGizle: true}
	if k.client != nil {
		ekran.Araclar = []arayuz.Oge{arayuz.Dugme("kimlikYeniden", dil.T("Yeniden dene"),
			arayuz.Birincil, arayuz.IleIkon("yenile"), arayuz.DevreDisiIse(k.deneniyor))}
	}
	return ekran
}
