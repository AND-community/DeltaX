package eklenti

// kontrol.go — DeltaX Kontrolleri (yerel CI): deponun .deltax/checks.json
// dosyasındaki test ve denetim komutları bir kaydın geçici bir kopyasında
// çalıştırılır; sonuç, birleştirme isteğine çalıştıranın AND kimliğiyle imzalı
// bir "kontrol" olayı (✓ geçti / ✗ kaldı rozeti) olarak eklenir ve öbür
// olaylar gibi şifreli paketlerle grup üyelerine gider. Eski DeltaX'ler
// bilmedikleri olay türünü saklar ama yok sayar.
//
// Güvenlik: kontroller deponun kodunu bu bilgisayarda çalıştırır. Bu yüzden
//   - hiçbir zaman kendiliğinden (eşitlemede, açılışta) çalışmaz;
//   - bir checks.json içeriği (SHA-256) bu bilgisayarda ilk kez
//     çalıştırılmadan önce komutları gösterilip onaylatılır, içerik değişince
//     yeniden sorulur (onay yereldir, eşlere gitmez);
//   - isteğin kodu kullanıcının çalışma klasörüne değil, geçici bir klasöre
//     çıkarılır;
//   - alt süreçlere AND'ın eklenti anahtarı (AND_* ortam değişkenleri) geçmez;
//   - her kontrolün süresi sınırlıdır; süre dolunca ya da iptalde bütün süreç
//     ağacı sonlandırılır;
//   - komutların çıktısı paylaşılmaz (yerel yollar ya da gizli bilgiler
//     içerebilir): imzalı sonuçta yalnızca kontrolün adı, sonucu ve süresi
//     vardır.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

// kontrolDosyasiYolu, kontrollerin depodaki tanım dosyasıdır.
const kontrolDosyasiYolu = ".deltax/checks.json"

const (
	kontrolEnFazla        = 20
	kontrolVarsayilanSure = 10 * time.Minute
	kontrolEnKisaSure     = time.Second
	kontrolEnUzunSure     = 2 * time.Hour
	kontrolDosyaSiniri    = 64 << 10 // checks.json'un en büyük boyutu
	kontrolKomutSiniri    = 4000     // bir komutun en uzun hâli (bayt)
	kontrolCiktiSiniri    = 64 << 10 // kontrol başına saklanan son çıktı
	kontrolGuvenSiniri    = 100      // hatırlanan onaylı checks.json sayısı
)

// Kontrol sonuçları. kontrolIptal yalnızca yereldir; imzalı olaya girmez.
const (
	kontrolGecti      = "gecti"
	kontrolKaldi      = "kaldi"
	kontrolZamanAsimi = "zaman_asimi"
	kontrolIptal      = "iptal"
)

// kontrolTanimi, checks.json'daki bir kontroldür.
type kontrolTanimi struct {
	Ad    string
	Kabuk string   // kabukla çalışan komut satırı ("run" metinse)
	Komut []string // doğrudan çalışan program ve argümanları ("run" diziyse)
	Dizin string   // depo köküne göre klasör (boş: kök)
	Sure  time.Duration
}

// komutMetni, kontrolün kullanıcıya gösterilen komutudur.
func (t kontrolTanimi) komutMetni() string {
	if t.Kabuk != "" {
		return t.Kabuk
	}
	parcalar := make([]string, len(t.Komut))
	for i, p := range t.Komut {
		if p == "" || strings.ContainsAny(p, " \t\"'") {
			p = fmt.Sprintf("%q", p)
		}
		parcalar[i] = p
	}
	return strings.Join(parcalar, " ")
}

// kontrolDosyasi, çözülmüş bir checks.json'dur.
type kontrolDosyasi struct {
	Ozet       string // dosyanın SHA-256'sı (hex): onay ve imzalı sonuç buna bağlıdır
	Kontroller []kontrolTanimi
}

// kontrolAdiRe: harf ya da rakamla başlayan, en çok 40 karakterlik ad.
var kontrolAdiRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._:/+-]{0,39}$`)

// kontrolDosyasiCoz, checks.json'u çözer ve denetler:
//
//	{"version": 1, "checks": [
//	  {"name": "test", "run": "go test ./...", "timeout": "15m"},
//	  {"name": "vet", "run": ["go", "vet", "./..."], "dir": "alt/klasor"}]}
//
// "run" metinse kabukla (Windows'ta cmd, öbürlerinde sh), diziyse doğrudan
// çalışır. Bilinmeyen alanlar yok sayılır (sonraki sürümler ekleyebilsin).
func kontrolDosyasiCoz(veri []byte) (kontrolDosyasi, error) {
	if len(veri) > kontrolDosyaSiniri {
		return kontrolDosyasi{}, errors.New(dil.T("checks.json çok büyük"))
	}
	var ham struct {
		Version int `json:"version"`
		Checks  []struct {
			Name    string          `json:"name"`
			Run     json.RawMessage `json:"run"`
			Timeout string          `json:"timeout"`
			Dir     string          `json:"dir"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(veri, &ham); err != nil {
		return kontrolDosyasi{}, fmt.Errorf(dil.T("checks.json okunamadı: %v"), err)
	}
	switch {
	case ham.Version > 1:
		return kontrolDosyasi{}, fmt.Errorf(dil.T("checks.json için daha yeni bir DeltaX gerekiyor (sürüm %d)"), ham.Version)
	case len(ham.Checks) == 0:
		return kontrolDosyasi{}, errors.New(dil.T("checks.json'da kontrol yok"))
	case len(ham.Checks) > kontrolEnFazla:
		return kontrolDosyasi{}, fmt.Errorf(dil.T("checks.json'da en çok %d kontrol olabilir"), kontrolEnFazla)
	}
	toplam := sha256.Sum256(veri)
	d := kontrolDosyasi{Ozet: hex.EncodeToString(toplam[:])}
	adlar := map[string]bool{}
	for _, c := range ham.Checks {
		t := kontrolTanimi{Ad: strings.TrimSpace(c.Name), Dizin: strings.TrimSpace(c.Dir), Sure: kontrolVarsayilanSure}
		if !kontrolAdiRe.MatchString(t.Ad) {
			return kontrolDosyasi{}, fmt.Errorf(dil.T("geçersiz kontrol adı: %q"), c.Name)
		}
		if adlar[strings.ToLower(t.Ad)] {
			return kontrolDosyasi{}, fmt.Errorf(dil.T("aynı adlı iki kontrol var: %s"), t.Ad)
		}
		adlar[strings.ToLower(t.Ad)] = true
		var metin string
		var dizi []string
		if json.Unmarshal(c.Run, &metin) == nil {
			t.Kabuk = strings.TrimSpace(metin)
		} else if json.Unmarshal(c.Run, &dizi) == nil && len(dizi) > 0 && strings.TrimSpace(dizi[0]) != "" {
			t.Komut = dizi
		}
		if gosterim := t.komutMetni(); gosterim == "" || len(gosterim) > kontrolKomutSiniri || strings.ContainsRune(gosterim, 0) {
			return kontrolDosyasi{}, fmt.Errorf(dil.T("%s kontrolünün komutu geçersiz"), t.Ad)
		}
		if c.Timeout != "" {
			s, err := time.ParseDuration(strings.TrimSpace(c.Timeout))
			if err != nil || s < kontrolEnKisaSure || s > kontrolEnUzunSure {
				return kontrolDosyasi{}, fmt.Errorf(dil.T("%s kontrolünün süresi geçersiz: %s (1s ile 2h arası olmalı)"), t.Ad, c.Timeout)
			}
			t.Sure = s
		}
		if t.Dizin == "." {
			t.Dizin = ""
		}
		if t.Dizin != "" && !gecerliGoreliYol(t.Dizin) {
			return kontrolDosyasi{}, fmt.Errorf(dil.T("%s kontrolünün klasörü geçersiz: %s"), t.Ad, c.Dir)
		}
		d.Kontroller = append(d.Kontroller, t)
	}
	return d, nil
}

// kayittakiKontrolDosyasi, kaydın ağacındaki checks.json'u okur; dosya yoksa
// var false döner.
func kayittakiKontrolDosyasi(dataDir, projeID, kayit string) (d kontrolDosyasi, varMi bool, err error) {
	harita, err := kayitAgacHaritasi(dataDir, projeID, kayit)
	if err != nil {
		return kontrolDosyasi{}, false, err
	}
	g, ok := harita[kontrolDosyasiYolu]
	if !ok {
		return kontrolDosyasi{}, false, nil
	}
	_, veri, err := nesneOku(dataDir, projeID, g.Hash)
	if err != nil {
		return kontrolDosyasi{}, true, err
	}
	d, err = kontrolDosyasiCoz(veri)
	return d, true, err
}

// klasordekiKontrolDosyasi, bir çalışma klasöründeki checks.json'u okur.
func klasordekiKontrolDosyasi(kok string) (d kontrolDosyasi, varMi bool, err error) {
	yol := filepath.Join(kok, filepath.FromSlash(kontrolDosyasiYolu))
	if bilgi, err := os.Stat(yol); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return kontrolDosyasi{}, false, nil
		}
		return kontrolDosyasi{}, false, err
	} else if bilgi.Size() > kontrolDosyaSiniri {
		return kontrolDosyasi{}, true, errors.New(dil.T("checks.json çok büyük"))
	}
	veri, err := os.ReadFile(yol)
	if err != nil {
		return kontrolDosyasi{}, true, err
	}
	d, err = kontrolDosyasiCoz(veri)
	return d, true, err
}

// ─── Onay (bu bilgisayarda, checks.json içeriğine bağlı) ────────────────────

func kontrolGuvenYolu(dataDir, projeID string) string {
	return filepath.Join(projeKokDizini(dataDir, projeID), "kontrol_guveni.json")
}

type kontrolGuvenDosyasi struct {
	Ozetler []string `json:"ozetler"`
}

func kontrolGuvenleri(dataDir, projeID string) []string {
	var d kontrolGuvenDosyasi
	if veri, err := os.ReadFile(kontrolGuvenYolu(dataDir, projeID)); err == nil {
		_ = json.Unmarshal(veri, &d)
	}
	return d.Ozetler
}

// kontrolGuveniliMi, bu checks.json içeriğinin bu bilgisayarda daha önce
// onaylanıp onaylanmadığıdır.
func kontrolGuveniliMi(dataDir, projeID, ozet string) bool {
	return ozet != "" && slices.Contains(kontrolGuvenleri(dataDir, projeID), ozet)
}

// kontrolaGuven, checks.json içeriğini onaylanmış olarak hatırlar.
func kontrolaGuven(dataDir, projeID, ozet string) error {
	l := kontrolGuvenleri(dataDir, projeID)
	if ozet == "" || slices.Contains(l, ozet) {
		return nil
	}
	l = append(l, ozet)
	if len(l) > kontrolGuvenSiniri {
		l = l[len(l)-kontrolGuvenSiniri:]
	}
	veri, err := json.Marshal(kontrolGuvenDosyasi{Ozetler: l})
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(kontrolGuvenYolu(dataDir, projeID), veri, 0o600)
}

// ─── Çalıştırma ─────────────────────────────────────────────────────────────

// kontrolSonucu, bir kontrolün imzalı olaya giren sonucudur.
type kontrolSonucu struct {
	Ad     string `json:"ad"`
	Sonuc  string `json:"sonuc"` // kontrolGecti, kontrolKaldi ya da kontrolZamanAsimi
	SureMs int64  `json:"sure_ms"`
}

// kontrolCalismasi, bir kontrolün bu bilgisayardaki çalışmasıdır.
type kontrolCalismasi struct {
	kontrolSonucu
	komut string
	cikis int    // çıkış kodu (-1: başlatılamadı ya da sonlandırıldı)
	cikti string // çıktının sonu (yalnızca bu bilgisayarda gösterilir)
}

// kontrolRaporu, bir kaydın kontrollerinin bu bilgisayardaki çalışmasıdır.
type kontrolRaporu struct {
	kayit, ozet, ortam string
	calismalar         []kontrolCalismasi
	iptal              bool
}

// gecti, bütün kontrollerin geçip geçmediğidir.
func (r kontrolRaporu) gecti() bool {
	for _, c := range r.calismalar {
		if c.Sonuc != kontrolGecti {
			return false
		}
	}
	return len(r.calismalar) > 0
}

// kontrolOrtamAdi, sonuçta gösterilen işletim sistemi ve mimaridir.
func kontrolOrtamAdi() string { return runtime.GOOS + "/" + runtime.GOARCH }

// kontrolOrtami, kontrol süreçlerinin ortam değişkenleridir: AND'ın eklentiye
// verdiği anahtar ve adresler (AND_*) geçmez; CI=true araçlara etkileşimsiz
// çalıştıklarını söyler.
func kontrolOrtami(ortam []string) []string {
	out := make([]string, 0, len(ortam)+2)
	for _, kv := range ortam {
		ad, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(ad), "AND_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "CI=true", "DELTAX_KONTROL=1")
}

// sonCikti, yazılanların yalnızca son kontrolCiktiSiniri baytını tutar.
type sonCikti struct {
	mu sync.Mutex
	b  []byte
}

func (s *sonCikti) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.b = append(s.b, p...)
	if fazla := len(s.b) - kontrolCiktiSiniri; fazla > 0 {
		s.b = append(s.b[:0], s.b[fazla:]...)
	}
	return len(p), nil
}

func (s *sonCikti) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.ToValidUTF8(string(s.b), "")
}

// kontrolleriCalistir, kontrolleri kok klasöründe sırayla çalıştırır; ctx
// iptal edilince kalanlar "iptal" olur. ilerleme (nil olabilir) her kontrol
// başlarken çağrılır.
func kontrolleriCalistir(ctx context.Context, kok string, d kontrolDosyasi, ilerleme func(i int)) []kontrolCalismasi {
	out := make([]kontrolCalismasi, 0, len(d.Kontroller))
	for i, t := range d.Kontroller {
		c := kontrolCalismasi{kontrolSonucu: kontrolSonucu{Ad: t.Ad}, komut: t.komutMetni(), cikis: -1}
		if ctx.Err() != nil {
			c.Sonuc = kontrolIptal
			out = append(out, c)
			continue
		}
		if ilerleme != nil {
			ilerleme(i)
		}
		out = append(out, kontrolCalistir(ctx, kok, t, c))
	}
	return out
}

// kontrolCalistir, bir kontrolü süresiyle sınırlı çalıştırır.
func kontrolCalistir(ctx context.Context, kok string, t kontrolTanimi, c kontrolCalismasi) kontrolCalismasi {
	sctx, iptal := context.WithTimeout(ctx, t.Sure)
	defer iptal()
	cmd := kontrolKomutu(sctx, t)
	cmd.Dir = filepath.Join(kok, filepath.FromSlash(t.Dizin))
	cmd.Env = kontrolOrtami(os.Environ())
	var cikti sonCikti
	cmd.Stdout, cmd.Stderr = &cikti, &cikti
	cmd.Cancel = func() error { return surecAgaciniSonlandir(cmd) }
	cmd.WaitDelay = 5 * time.Second
	bas := time.Now()
	err := cmd.Run()
	c.SureMs = time.Since(bas).Milliseconds()
	c.cikti = cikti.String()
	var ee *exec.ExitError
	switch {
	case err == nil:
		c.Sonuc, c.cikis = kontrolGecti, 0
	case ctx.Err() != nil:
		c.Sonuc = kontrolIptal
	case errors.Is(sctx.Err(), context.DeadlineExceeded):
		c.Sonuc = kontrolZamanAsimi
	case errors.As(err, &ee):
		c.Sonuc, c.cikis = kontrolKaldi, ee.ExitCode()
	default: // başlatılamadı (program yok, klasör yok…)
		c.Sonuc = kontrolKaldi
		c.cikti = strings.TrimSpace(c.cikti + "\n" + err.Error())
	}
	return c
}

// kayitKontrolleriniCalistir, kaydı geçici bir klasöre çıkarıp kontrollerini
// orada çalıştırır; klasör sonunda silinir.
func kayitKontrolleriniCalistir(ctx context.Context, dataDir, projeID, kayit string, d kontrolDosyasi, ilerleme func(i int)) (kontrolRaporu, error) {
	harita, err := kayitAgacHaritasi(dataDir, projeID, kayit)
	if err != nil {
		return kontrolRaporu{}, err
	}
	kok, err := os.MkdirTemp("", "deltax-kontrol-")
	if err != nil {
		return kontrolRaporu{}, err
	}
	defer os.RemoveAll(kok) //nolint:errcheck
	for _, g := range harita {
		if err := dosyayiCalismayaYaz(dataDir, projeID, kok, g); err != nil {
			return kontrolRaporu{}, err
		}
	}
	r := kontrolRaporu{kayit: kayit, ozet: d.Ozet, ortam: kontrolOrtamAdi()}
	r.calismalar = kontrolleriCalistir(ctx, kok, d, ilerleme)
	r.iptal = ctx.Err() != nil
	return r, nil
}

// ─── İmzalı sonuç (olay) ────────────────────────────────────────────────────

// kontrolOlayi, raporun isteğe eklenecek olayıdır.
func kontrolOlayi(r kontrolRaporu) Olay {
	o := Olay{Tur: olayKontrol, Kayit: r.kayit, KontrolDosyasi: r.ozet, Ortam: r.ortam}
	for _, c := range r.calismalar {
		o.Kontroller = append(o.Kontroller, c.kontrolSonucu)
	}
	return o
}

// kontrolSonuclariGecerli, bir kontrol olayının sonuçlarının biçimce geçerli
// olduğudur (eşten gelen olay da buradan geçer).
func kontrolSonuclariGecerli(s []kontrolSonucu) bool {
	if len(s) == 0 || len(s) > kontrolEnFazla {
		return false
	}
	for _, c := range s {
		if !kontrolAdiRe.MatchString(c.Ad) || c.SureMs < 0 {
			return false
		}
		switch c.Sonuc {
		case kontrolGecti, kontrolKaldi, kontrolZamanAsimi:
		default:
			return false
		}
	}
	return true
}

// kontrolKaydi, bir isteğe eklenmiş (imzası doğrulanmış) kontrol sonucudur.
type kontrolKaydi struct {
	Peer, Yazar, Kayit, Ozet, Ortam string
	TS                              time.Time
	Sonuclar                        []kontrolSonucu
}

func (c kontrolKaydi) gecti() bool {
	for _, s := range c.Sonuclar {
		if s.Sonuc != kontrolGecti {
			return false
		}
	}
	return len(c.Sonuclar) > 0
}

// kalanlar, geçmeyen kontrollerin adlarıdır.
func (c kontrolKaydi) kalanlar() []string {
	var out []string
	for _, s := range c.Sonuclar {
		if s.Sonuc != kontrolGecti {
			out = append(out, s.Ad)
		}
	}
	return out
}

// kontrolDurumu, isteğin güncel ucundaki kontrollerin rozetidir: her
// çalıştıranın son sonucuna bakılır; biri kaldıysa rozet "kaldı"dır (son o
// sonuçtur), yoksa en yeni sonuç. varMi false: uçta hiç kontrol çalışmamış.
func (k Konu) kontrolDurumu() (son kontrolKaydi, gecti, varMi bool) {
	sonlar := map[string]kontrolKaydi{}
	for _, c := range k.Kontroller {
		if c.Kayit != k.Uc {
			continue
		}
		if e, ok := sonlar[c.Peer]; !ok || !c.TS.Before(e.TS) {
			sonlar[c.Peer] = c
		}
	}
	if len(sonlar) == 0 {
		return kontrolKaydi{}, false, false
	}
	liste := make([]kontrolKaydi, 0, len(sonlar))
	for _, c := range sonlar {
		liste = append(liste, c)
	}
	sort.Slice(liste, func(i, j int) bool { return liste[i].TS.After(liste[j].TS) })
	for _, c := range liste {
		if !c.gecti() {
			return c, false, true
		}
	}
	return liste[0], true, true
}

// kontrolDegisiyor, açık isteğin kontrol tanımlarını (.deltax/checks.json)
// değiştirip değiştirmediğidir: kontroller isteğin kendi checks.json'uyla
// çalıştığından isteği açan onları zayıflatabilir; inceleyen bunu bilmeli.
func (o istekOzeti) kontrolDegisiyor() bool {
	return slices.ContainsFunc(o.dosyalar, func(d DosyaDegisikligi) bool { return d.Yol == kontrolDosyasiYolu })
}

// kontrolDegisiyorMetni, kontrolDegisiyor uyarısıdır.
func kontrolDegisiyorMetni() string {
	return dil.T("⚠ Bu istek .deltax/checks.json'u değiştiriyor: kontrol sonuçlarına güvenmeden önce farkı incele.")
}

// kontrolRozetMetni, rozetin tek satırlık metnidir (ad: çalıştıranın adı).
func kontrolRozetMetni(c kontrolKaydi, gecti bool, ad string, simdi time.Time) string {
	if gecti {
		return dil.F("✓ Kontroller geçti (%d) · %s · %s", len(c.Sonuclar), ad, goreliZaman(c.TS, simdi))
	}
	return dil.F("✗ Kontroller kaldı: %s · %s · %s", strings.Join(c.kalanlar(), ", "), ad, goreliZaman(c.TS, simdi))
}

// kontrolSonucAdi, bir sonucun gösterilen adıdır.
func kontrolSonucAdi(s string) string {
	switch s {
	case kontrolGecti:
		return dil.T("geçti")
	case kontrolKaldi:
		return dil.T("kaldı")
	case kontrolZamanAsimi:
		return dil.T("süre doldu")
	case kontrolIptal:
		return dil.T("durduruldu")
	}
	return s
}

// kontrolSuresi, bir sürenin kısa gösterimidir (850 ms, 12 sn, 3 dk 5 sn).
func kontrolSuresi(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	switch {
	case d < time.Second:
		return dil.F("%d ms", ms)
	case d < time.Minute:
		return dil.F("%d sn", int(d.Seconds()))
	case d < time.Hour && int(d.Seconds())%60 == 0:
		return dil.F("%d dk", int(d.Minutes()))
	case d < time.Hour:
		return dil.F("%d dk %d sn", int(d.Minutes()), int(d.Seconds())%60)
	}
	return dil.F("%d sa %d dk", int(d.Hours()), int(d.Minutes())%60)
}

// ciktiSonu, çıktının son n satırıdır.
func ciktiSonu(s string, n int) []string {
	satirlar := strings.Split(strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
	if len(satirlar) == 1 && satirlar[0] == "" {
		return nil
	}
	if len(satirlar) > n {
		satirlar = satirlar[len(satirlar)-n:]
	}
	return satirlar
}
