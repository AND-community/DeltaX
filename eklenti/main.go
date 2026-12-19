// Package eklenti, AND eklentisi DeltaX'tir: gruplar kurup kendi sürüm
// kontrol sistemiyle birlikte proje geliştirmeyi sağlar. Tüm senkronizasyon,
// AND'ın merkezi forum/sohbet kanallarına hiç değmeden, yalnızca grup üyeleri
// arasında doğrudan (DM + dosya aktarımı) ve grup sırrıyla uçtan uca şifreli
// olarak gerçekleşir — grubun "kendi özel ağı" budur.
//
// İki biçimde çalışır: ayrı bir program olarak (Main; kökteki main.go) ve
// AND'ın kendi sürecinde (New; Android ve iOS, bkz. gomulu.go).
//
// Derleme:
//
//	go build -o and-plugin-DeltaX[.exe] ./Eklentiler/DeltaX
package eklenti

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/pluginapi"
	"github.com/lucian95511/and/pluginui"
	"github.com/lucian95511/and/ui"
)

// describeErr, ham bir Go/HTTP hatasını kullanıcıya gösterilecek anlaşılır bir
// metne çevirir. Tanınmayan hata sınıfları için (icat etmek yerine) ham
// err.Error() metnine düşülür — bilgi kaybetmemek daha önemli.
func describeErr(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()

	// pluginapi.Client'ın sunucu tarafı hataları "api: <AND'ın kendi
	// Türkçe mesajı>" biçiminde sarmalanır (bkz. pluginapi/api.go)
	// — önek zaten bilgi taşımıyor, atılabilir.
	if rest, ok := strings.CutPrefix(msg, "api: "); ok {
		return rest
	}

	// Bağlantı düzeyi hatalar (AND kapalı/AND_ENABLE_EXTERNAL_API kapalı/pipe
	// koptu) Go'nun net/http'sinden ham, İngilizce/işletim sistemi diliyle
	// gelir (ör. "dial unix ...: connectex: ..."); ortak alt dizgelerle tespit
	// edip tek, anlaşılır bir mesaja indirgiyoruz.
	lower := strings.ToLower(msg)
	for _, izVar := range []string{"connect", "dial", "refused", "timeout", "eof", "no such host", "broken pipe"} {
		if strings.Contains(lower, izVar) {
			return dil.T("AND'a bağlanılamadı — bağlantı kopmuş olabilir.")
		}
	}

	if errors.Is(err, fs.ErrNotExist) {
		return dil.T("Dosya/klasör bulunamadı.")
	}
	if errors.Is(err, fs.ErrPermission) {
		return dil.T("İzin reddedildi (dosya başka bir uygulama tarafından kullanılıyor olabilir).")
	}

	return msg
}

// Manifest, DeltaX'in tanımlayıcı bilgileridir: exe sürümü onu --manifest
// ile yazar, AND'ın mobil uygulaması süreç-içi kataloğunda buradan okur (bkz.
// gomulu.go).
var Manifest = pluginapi.Manifest{
	Name:        "DeltaX",
	Label:       "DeltaX",
	Version:     "2.17.1",
	Description: "Özel gruplar kurup kendi sürüm kontrol sistemiyle birlikte proje geliştirme — merkezi ağ dışında, yalnızca grup üyeleri arasında uçtan uca şifreli senkronizasyon",
	Author:      "AND",
	Category:    pluginapi.KategoriGelistirme,
	// p2p: herkese açık depoların kataloğu (bkz. katalog_ag.go); izin
	// verilmezse yalnızca Keşfet ve açık depolar kapanır.
	// background: AND'ın arka plan zamanlayıcısı DeltaX'i ScheduleSeconds'ta
	// bir uyandırır (kapatılmışsa yeniden başlatır): şifreli aynalarla
	// eşitleme ve aynanın sunumu sürer (bkz. sifreli_ayna_ag.go).
	Permissions:     []string{pluginapi.IzinDM, pluginapi.IzinDosya, pluginapi.IzinImza, pluginapi.IzinP2PKanal, pluginapi.IzinArkaPlan},
	ScheduleSeconds: 300,
	// UI: minimum gerekli AND arayüz protokolü sürümü (zengin WebUI sürüm 4+ gerektirir).
	UI: 1,
	// WebUI: proje görünümünün zengin sayfası (bkz. webui.go).
	WebUI: "index.html",
}

// Main, DeltaX'i ayrı bir program (and-plugin-DeltaX) olarak çalıştırır:
// AND'ın başlattığı eklenti, komut satırı (deltax) ya da Git'in uzak
// yardımcısı (git-remote-and). Kökteki main.go yalnızca bunu çağırır.
func Main() {
	if gitRemoteAndKomutuMu(os.Args[0]) {
		os.Exit(gitRemoteAndMain(os.Args[1:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "--manifest" {
		data, _ := json.Marshal(Manifest)
		fmt.Println(string(data))
		return
	}
	// Argümanla ya da AND'ın dışında çalıştırılınca komut satırıdır (bkz.
	// cli.go); AND eklentiyi argümansız ve kendi ortam değişkenleriyle açar.
	if len(os.Args) > 1 || os.Getenv("AND_API_ADDR") == "" {
		os.Exit(cliMain(os.Args[1:]))
	}

	// AND, eklentiyi kendi etkin dilinde açar (AND_DIL).
	dil.OrtamdanAyarla()

	client, err := pluginapi.NewClientFromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, "DeltaX:", err)
		os.Exit(1)
	}

	identity, err := client.Identity()
	if err != nil {
		fmt.Fprintln(os.Stderr, dil.T("DeltaX: kimlik alınamadı:"), err)
		os.Exit(1)
	}

	dataDir := pluginapi.DataDir()
	if dataDir == "" {
		fmt.Fprintln(os.Stderr, dil.T("DeltaX: AND_DATA_DIR tanımlı değil"))
		os.Exit(1)
	}
	// Komut satırı AND'a bağlanmaz; kayıtların yazar adını buradan alır.
	_ = kimligiKaydet(dataDir, Uye{Ad: identity.Name, PeerID: identity.PeerID})
	// Kayıtlar AND kimliğiyle imzalanır (sign izni; yoksa ya da AND eskiyse
	// kayıtlar imzasız kalır, bkz. imza.go).
	kayitImzalayicisi = tekDenemeli(identity.PeerID, func(veri []byte) ([]byte, string, error) {
		y, err := client.Sign(veri)
		return y.Imza, y.PeerID, err
	})

	// AND'ın o an aktif olan temasını (ör. Klasik) çek ve kendi stillerimize
	// uygula — böylece eklenti, ana uygulamayla aynı renk şemasında açılır.
	// Eski bir AND sürümünde bu uç nokta yoksa sessizce varsayılan renklerde
	// kalınır.
	if tema, err := client.GetTheme(); err == nil {
		uygulaTema(tema)
	}

	m := newModel(client, identity, dataDir)
	if arayuz.Etkin() {
		// AND masaüstü: ekran AND'ın bileşenleriyle çizilir (bkz. arayuz.go);
		// proje görünümünün zengin sayfası exe'nin yanına çıkarılır (webui.go).
		m.web.kok = eklentiKlasoru()
		if err := arayuz.Calistir(m); err != nil {
			fmt.Fprintln(os.Stderr, "DeltaX:", err)
			os.Exit(1)
		}
		return
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "DeltaX:", err)
		os.Exit(1)
	}
}

// ─── Terminal güvenliği ───────────────────────────────────────────────────────
//
// Grup üyelerinden gelen her string (grup adı, kullanıcı adı, commit
// mesajı, dosya yolu vb.) güvenilmezdir; terminale yazmadan önce ANSI
// escape dizileri temizlenir — bkz. pluginui.Safe.

func safe(s string) string { return pluginui.Safe(s) }

// klasoruAc, verilen dizini işletim sistemine özgü dosya yöneticisinde açar.
func klasoruAc(yol string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", yol).Start()
	case "darwin":
		return exec.Command("open", yol).Start()
	default:
		return exec.Command("xdg-open", yol).Start()
	}
}

// ─── Stiller ──────────────────────────────────────────────────────────────────

// Görünümler doğrudan AND'ın ortak stillerini (ui.S) kullanır; aşağıdakiler
// yalnızca giriş kutusu kartı ve fark satırları içindir.
var (
	stDim    lipgloss.Style
	stMuted  lipgloss.Style
	stBorder lipgloss.Style
	stAdd    lipgloss.Style
	stDel    lipgloss.Style
)

func init() { stilleriKur() }

func stilleriKur() {
	stDim = ui.S.Muted
	stMuted = ui.S.Muted
	stBorder = ui.S.CardFocus
	stAdd = ui.S.Success
	stDel = ui.S.Error
}

// uygulaTema, AND'ın GET /api/v1/theme'den döndürdüğü temayı ortak palete
// uygular ve stilleri yeniden kurar. Hata/başarı renkleri temadan
// etkilenmez — ui.Apply'ın kuralı.
func uygulaTema(t pluginapi.ThemeReq) {
	ui.Apply(ui.Theme(t))
	stilleriKur()
}
