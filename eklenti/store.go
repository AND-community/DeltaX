package eklenti

// store.go — yerel kalıcılık katmanı: gruplar ve projeler.
//
// Hiçbir veri merkezi bir sunucuya gönderilmez. Her düğüm kendi
// AND_DATA_DIR/DeltaX/ dizininde grup ve proje durumunu tutar; eşler
// arası senkronizasyon sync.go içindeki DM + dosya aktarım protokolüyle
// yapılır (bkz. sync.go).

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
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

const pluginDirName = "DeltaX"

func kokDizin(dataDir string) string       { return filepath.Join(dataDir, pluginDirName) }
func gruplarDizini(dataDir string) string  { return filepath.Join(kokDizin(dataDir), "gruplar") }
func projelerDizini(dataDir string) string { return filepath.Join(kokDizin(dataDir), "projeler") }

// gecicilerDizini, AND'ın /api/v1/file/send güvenlik kısıtlamasına uyan
// (kullanıcı ana dizini içinde, fakat AND_DATA_DIR dışında) geçici paket
// dizinini döner. Öncelikle platformun kullanıcı önbellek dizinini
// (Windows: %LocalAppData%\DeltaX\gecici, Linux: ~/.cache/DeltaX/gecici,
// macOS: ~/Library/Caches/DeltaX/gecici) dener; o ana dizin dışındaysa ya da
// AND_DATA_DIR içindeyse os.TempDir() ve ~/.cache/DeltaX/gecici seçeneklerine
// düşer.
func gecicilerDizini(dataDir string) string {
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		var adaylar []string
		if cache, cerr := os.UserCacheDir(); cerr == nil && cache != "" {
			adaylar = append(adaylar, filepath.Join(cache, pluginDirName, "gecici"))
		}
		if tmp := os.TempDir(); tmp != "" {
			adaylar = append(adaylar, filepath.Join(tmp, "deltax-gecici"))
		}
		adaylar = append(adaylar, filepath.Join(home, ".cache", pluginDirName, "gecici"))
		for _, aday := range adaylar {
			if yolIcinde(aday, home) && (dataDir == "" || !yolIcinde(aday, dataDir)) {
				return aday
			}
		}
	}
	return filepath.Join(os.TempDir(), "deltax-gecici")
}

// geciciOmru, geçici klasörde bundan eski bir paketin yarıda kalmış bir
// gönderimden (çökme, bilgisayarın kapanması) kaldığı kabul edilir.
const geciciOmru = 24 * time.Hour

// gecicileriTemizle, yarıda kalmış gönderimlerin geçici klasörde kalan
// paketlerini siler (gönderim bitince paket zaten silinir). Yalnızca
// DeltaX'in kendi adlandırdığı dosyalara dokunur.
func gecicileriTemizle(dataDir string, an time.Time) {
	// kokDizin/gecici: 2.17.1'den önceki yer.
	for _, dizin := range []string{gecicilerDizini(dataDir), filepath.Join(kokDizin(dataDir), "gecici")} {
		girdiler, err := os.ReadDir(dizin)
		if err != nil {
			continue
		}
		for _, g := range girdiler {
			bizim := slices.ContainsFunc([]string{"projeag-", acikPaketOneki, saYuklemeOneki, saDemetOneki, "cihaz-"},
				func(onek string) bool { return strings.HasPrefix(g.Name(), onek) })
			if !bizim {
				continue
			}
			if bilgi, err := g.Info(); err == nil && an.Sub(bilgi.ModTime()) > geciciOmru {
				_ = os.RemoveAll(filepath.Join(dizin, g.Name()))
			}
		}
	}
}

func yolIcinde(hedef, dizin string) bool {
	if hedef == "" || dizin == "" {
		return false
	}
	absHedef, err := filepath.Abs(hedef)
	if err != nil {
		absHedef = filepath.Clean(hedef)
	}
	absDizin, err := filepath.Abs(dizin)
	if err != nil {
		absDizin = filepath.Clean(dizin)
	}
	absHedef = cozulmusYol(absHedef)
	absDizin = cozulmusYol(absDizin)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		absHedef = strings.ToLower(absHedef)
		absDizin = strings.ToLower(absDizin)
	}
	return absHedef == absDizin || strings.HasPrefix(absHedef, absDizin+string(os.PathSeparator))
}

func cozulmusYol(yol string) string {
	kalan := ""
	for p := yol; ; {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(r, kalan)
		}
		ust := filepath.Dir(p)
		if ust == p {
			return yol
		}
		kalan = filepath.Join(filepath.Base(p), kalan)
		p = ust
	}
}

func rastgeleID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ─── Bekleyen davetler ──────────────────────────────────────────────────────
//
// Kabul edilmeden eklenti kapatılırsa/AND yeniden başlatılırsa davetin iz
// bırakmadan kaybolmaması için (öncesinde yalnızca bellekte tutuluyordu)
// diske yazılır — grup/proje dosyalarıyla aynı kalıcılık deseni.

func davetlerYolu(dataDir string) string {
	return filepath.Join(kokDizin(dataDir), "bekleyen_davetler.json")
}

func davetleriKaydet(dataDir string, davetler []bekleyenDavet) error {
	if dataDir == "" {
		return errors.New(dil.T("AND_DATA_DIR tanımlı değil"))
	}
	if err := os.MkdirAll(kokDizin(dataDir), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(davetler, "", "  ")
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(davetlerYolu(dataDir), data, 0o600)
}

// davetleriYukle, kalıcı davet listesini okur — dosya yoksa ya da
// bozuksa (gruplariListele/projeleriListele ile aynı hoşgörülü desen) boş
// slice döner, eklenti başlangıçta hiç davet yokmuş gibi devam eder.
func davetleriYukle(dataDir string) []bekleyenDavet {
	data, err := os.ReadFile(davetlerYolu(dataDir))
	if err != nil {
		return nil
	}
	var davetler []bekleyenDavet
	if json.Unmarshal(data, &davetler) != nil {
		return nil
	}
	return davetler
}

// ─── Üye / Grup ─────────────────────────────────────────────────────────────

// Uye bir grup üyesinin kimlik bilgilerini tutar.
type Uye struct {
	Ad     string `json:"ad"`
	PeerID string `json:"peer_id"`
	PubKey string `json:"pub_key,omitempty"`
}

// Grup, merkezi ağdan bağımsız özel bir topluluktur. Sir alanı grup
// üyeleri arasında paylaşılan AES-256 anahtarıdır — proje paketleri bu
// anahtarla şifrelenir, böylece veriler yalnızca grup üyeleri tarafından
// çözülebilir (bkz. crypto.go, sync.go).
type Grup struct {
	ID         string `json:"id"`
	Ad         string `json:"ad"`
	Sir        string `json:"sir"`
	KurucuAd   string `json:"kurucu_ad"`
	KurucuPeer string `json:"kurucu_peer"`
	Uyeler     []Uye  `json:"uyeler"`
	// Yoneticiler, kurucu tarafından yetkilendirilmiş "yedek kurucu"
	// üyelerdir — kurucuyla aynı şekilde üye davet edebilir ve grubu
	// kapatabilirler. Kurucunun cihazı/erişimi kaybolursa grup yönetimsiz
	// kalmasın diye vardır. Yalnızca gerçek kurucu bu listeyi değiştirebilir.
	Yoneticiler []Uye     `json:"yoneticiler,omitempty"`
	OlusturmaTS time.Time `json:"olusturma_ts"`
	// ImzaZorunlu, grupta yalnızca imzalı kayıt ve olayların kabul edildiğidir
	// (bkz. imza_kurali.go).
	ImzaZorunlu bool `json:"imza_zorunlu,omitempty"`
	// DalKurallari, projelerin korunan dallarıdır (bkz. dal_koruma.go).
	DalKurallari []DalKurali `json:"dal_kurallari,omitempty"`
	// Aynalar, grubun şifreli aynalarıdır: grup anahtarını bilmeden şifreli
	// paketleri saklayan düğümler (bkz. sifreli_ayna.go).
	Aynalar []Uye `json:"aynalar,omitempty"`
	// Guncelleme, kaydın bu kimlikle en son değiştiği andır (bkz. grupKaydet).
	// Kendi cihazlar arasında eşitlemede yeni olan kayıt kazanır (bkz.
	// cihaz_esitle.go); üyelere gönderilmez.
	Guncelleme time.Time `json:"guncelleme,omitzero"`
	// Katildi, bu kimliğin grubu kurduğu ya da davetini kabul ettiği andır:
	// bir cihazda gruptan çıkılması, ancak bu andan sonraysa öbür cihazlarda
	// grubu siler (yeniden katılma çıkmayı geçersiz kılar). Gönderilmez.
	Katildi time.Time `json:"katildi,omitzero"`
}

func (g *Grup) aynaMi(peerID string) bool {
	return peerID != "" && slices.ContainsFunc(g.Aynalar, func(u Uye) bool { return u.PeerID == peerID })
}

func (g *Grup) benKurucuMuyum(kendiPeerID string) bool { return g.KurucuPeer == kendiPeerID }

func (g *Grup) yoneticiMi(peerID string) bool {
	for _, y := range g.Yoneticiler {
		if y.PeerID == peerID {
			return true
		}
	}
	return false
}

// yetkiliMi, peerID'nin kurucu ya da yönetici olup olmadığını (yani üye
// davet etme / grubu kapatma yetkisi olup olmadığını) döndürür.
func (g *Grup) yetkiliMi(peerID string) bool {
	return g.benKurucuMuyum(peerID) || g.yoneticiMi(peerID)
}

func (g *Grup) uyeMi(peerID string) bool {
	for _, u := range g.Uyeler {
		if u.PeerID == peerID {
			return true
		}
	}
	return false
}

// uyeEkleGuncelle üyeyi ekler ya da peer ID eşleşiyorsa bilgilerini günceller.
func (g *Grup) uyeEkleGuncelle(u Uye) {
	for i, mevcut := range g.Uyeler {
		if mevcut.PeerID == u.PeerID {
			g.Uyeler[i] = u
			return
		}
	}
	g.Uyeler = append(g.Uyeler, u)
}

// uyeCikar, peer ID'si eşleşen üyeyi listeden kaldırır.
func (g *Grup) uyeCikar(peerID string) {
	for i, u := range g.Uyeler {
		if u.PeerID == peerID {
			g.Uyeler = append(g.Uyeler[:i], g.Uyeler[i+1:]...)
			return
		}
	}
}

// yoneticiDurumunuDegistir, u'yu yönetici yapar (varMi=true) ya da
// yöneticilikten çıkarır (varMi=false). Kurucu bu şekilde yönetici
// atayamaz/görevden alamaz — kurucu zaten benKurucuMuyum ile ayrı kontrol edilir.
func (g *Grup) yoneticiDurumunuDegistir(u Uye, varMi bool) {
	for i, y := range g.Yoneticiler {
		if y.PeerID == u.PeerID {
			if !varMi {
				g.Yoneticiler = append(g.Yoneticiler[:i], g.Yoneticiler[i+1:]...)
			}
			return
		}
	}
	if varMi {
		g.Yoneticiler = append(g.Yoneticiler, u)
	}
}

func grupYolu(dataDir, id string) string { return filepath.Join(gruplarDizini(dataDir), id+".json") }

// reKimlik, ağdan gelen grup ve proje kimliklerinin dosya yoluna girebilecek
// biçimidir. Kimlikler rastgeleID ile üretilir (16 hex); bir davetteki
// "../../ayarlar" gibi bir kimlik ise gruplar klasörünün dışındaki bir
// dosyanın üzerine yazdırırdı.
var reKimlik = regexp.MustCompile(`^[0-9A-Za-z_-]{1,64}$`)

// kimlikDenetle, kimliğin dosya yoluna girebileceğini denetler.
func kimlikDenetle(id string) error {
	if !reKimlik.MatchString(id) {
		return errors.New(dil.T("geçersiz grup veya proje kimliği"))
	}
	return nil
}

// grupSil, grubun yerel kaydını siler. Grubun projeleri (nesneler, çalışma
// klasörü) kasıtlı olarak diskte bırakılır — kaydedilmemiş yerel çalışma bu
// yüzden kaybolmaz; kullanıcı gruba tekrar katılırsa proje verileri yerinde
// kalmaya devam eder. Silme kendi cihazlara da gitsin diye zamanı saklanır
// (bkz. silinenGruplar).
func grupSil(dataDir, id string) error {
	return grupSilZamanla(dataDir, id, simdi().UTC())
}

// grupSilZamanla, grupSil'dir; silmenin zamanı verilir (eşitlemede öbür
// cihazın sildiği an).
func grupSilZamanla(dataDir, id string, an time.Time) error {
	if err := kimlikDenetle(id); err != nil {
		return err
	}
	err := os.Remove(grupYolu(dataDir, id))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	silinenGrupKaydet(dataDir, id, an)
	return nil
}

// grupKaydet, grubu yazar ve değiştiği anı (Guncelleme) işler.
func grupKaydet(dataDir string, g Grup) error {
	g.Guncelleme = simdi().UTC()
	return grupYaz(dataDir, g)
}

// grupYaz, grubu olduğu gibi yazar (kendi cihazdan gelen kayıt kendi
// zamanını korur). Grup yeniden var olduğu için silinme kaydı kalkar.
func grupYaz(dataDir string, g Grup) error {
	if dataDir == "" {
		return errors.New(dil.T("AND_DATA_DIR tanımlı değil"))
	}
	if err := kimlikDenetle(g.ID); err != nil {
		return err
	}
	if err := os.MkdirAll(gruplarDizini(dataDir), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	if err := dosya.AtomikYaz(grupYolu(dataDir, g.ID), data, 0o600); err != nil {
		return err
	}
	silinenGrupKaldir(dataDir, g.ID)
	return nil
}

// ─── Silinen gruplar ────────────────────────────────────────────────────────
//
// Bir cihazda gruptan çıkılınca (ya da grup kapatılınca) öbür kendi cihazlar
// grubu yeniden getirmesin diye silinme anı saklanır. Kayıtlar
// silinenGrupOmru sonra düşer.

const silinenGrupOmru = 180 * 24 * time.Hour

var silinenGrupMu sync.Mutex

func silinenGruplarYolu(dataDir string) string {
	return filepath.Join(kokDizin(dataDir), "silinen_gruplar.json")
}

// silinenGruplar, grup kimliği → silinme anıdır (eskiyenler atılmış).
func silinenGruplar(dataDir string) map[string]time.Time {
	silinenGrupMu.Lock()
	defer silinenGrupMu.Unlock()
	return silinenGruplarOkuKilitli(dataDir)
}

func silinenGruplarOkuKilitli(dataDir string) map[string]time.Time {
	out := map[string]time.Time{}
	data, err := os.ReadFile(silinenGruplarYolu(dataDir))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(data, &out)
	sinir := simdi().Add(-silinenGrupOmru)
	for id, an := range out {
		if !reRastgeleID.MatchString(id) || an.Before(sinir) {
			delete(out, id)
		}
	}
	return out
}

func silinenGruplarYazKilitli(dataDir string, liste map[string]time.Time) {
	if len(liste) == 0 {
		_ = os.Remove(silinenGruplarYolu(dataDir))
		return
	}
	if err := os.MkdirAll(kokDizin(dataDir), 0o700); err != nil {
		return
	}
	if data, err := json.Marshal(liste); err == nil {
		_ = dosya.AtomikYaz(silinenGruplarYolu(dataDir), data, 0o600)
	}
}

func silinenGrupKaydet(dataDir, id string, an time.Time) {
	if dataDir == "" || !reRastgeleID.MatchString(id) {
		return
	}
	silinenGrupMu.Lock()
	defer silinenGrupMu.Unlock()
	liste := silinenGruplarOkuKilitli(dataDir)
	if an.After(liste[id]) {
		liste[id] = an
	}
	silinenGruplarYazKilitli(dataDir, liste)
}

func silinenGrupKaldir(dataDir, id string) {
	silinenGrupMu.Lock()
	defer silinenGrupMu.Unlock()
	liste := silinenGruplarOkuKilitli(dataDir)
	if _, varMi := liste[id]; !varMi {
		return
	}
	delete(liste, id)
	silinenGruplarYazKilitli(dataDir, liste)
}

func grupOku(dataDir, id string) (Grup, error) {
	var g Grup
	if err := kimlikDenetle(id); err != nil {
		return g, err
	}
	data, err := os.ReadFile(grupYolu(dataDir, id))
	if err != nil {
		return g, err
	}
	err = json.Unmarshal(data, &g)
	return g, err
}

func gruplariListele(dataDir string) []Grup {
	entries, err := os.ReadDir(gruplarDizini(dataDir))
	if err != nil {
		return nil
	}
	var out []Grup
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if g, err := grupOku(dataDir, id); err == nil {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OlusturmaTS.After(out[j].OlusturmaTS) })
	return out
}

// gruplarFiltrele, grup adı ya da kurucu adına göre (büyük/küçük harf duyarsız,
// alt dizge) filtreler — gunlukFiltrele (vcs.go) ile aynı desen.
func gruplarFiltrele(gruplar []Grup, sorgu string) []Grup {
	sorgu = strings.TrimSpace(sorgu)
	if sorgu == "" {
		return gruplar
	}
	q := strings.ToLower(sorgu)
	var out []Grup
	for _, g := range gruplar {
		if strings.Contains(strings.ToLower(g.Ad), q) || strings.Contains(strings.ToLower(g.KurucuAd), q) {
			out = append(out, g)
		}
	}
	return out
}

// ─── Proje ──────────────────────────────────────────────────────────────────

// Proje bir grup içindeki tek bir sürüm kontrollü depoyu temsil eder.
// Dallar dal adı → commit hash eşlemesidir; Uzaklar ise "peerID/dal"
// biçiminde anahtarlarla diğer üyelerden alınan en son bilinen uç
// noktaları (bir üyenin ulaştığı en son kayıt) tutar.
type Proje struct {
	ID          string            `json:"id"`
	GrupID      string            `json:"grup_id"`
	Ad          string            `json:"ad"`
	OlusturmaTS time.Time         `json:"olusturma_ts"`
	Dallar      map[string]string `json:"dallar"`
	AktifDal    string            `json:"aktif_dal"`
	Uzaklar     map[string]string `json:"uzaklar,omitempty"`
	// CalismaYolu, projenin dosyalarının durduğu, kullanıcının seçtiği
	// klasördür (git'te deponun klasörü gibi). Boşsa DeltaX'in kendi veri
	// klasöründeki calisma/ kullanılır (bkz. calismaDizini). Bu makineye
	// özgüdür; ağ üzerinden gönderilmez.
	CalismaYolu string `json:"calisma_yolu,omitempty"`
	// Etiketler, kayıtlara verilmiş adlardır (bkz. etiket.go).
	Etiketler map[string]Etiket `json:"etiketler,omitempty"`
	// Gonderilen, "peerID/dal" başına o üyeye en son gönderilen uçtur: son
	// kaydı düzeltmeden önce paylaşılıp paylaşılmadığı buradan anlaşılır.
	Gonderilen map[string]string `json:"gonderilen,omitempty"`
	// GonderilenOlay, üye (Peer ID) başına olay dizininin (bkz. olay.go)
	// kaçıncı girdisine kadar o üyeye gönderildiğidir.
	GonderilenOlay map[string]int `json:"gonderilen_olay,omitempty"`
	// Acik, proje herkese açık katalogda yayınlandıysa yayının bilgisidir
	// (yalnızca yayınlayanın makinesinde; bkz. acik_depo.go).
	Acik *AcikDepo `json:"acik,omitempty"`
	// Kaynak, proje bir açık depodan klonlandıysa o depodur (yalnızca
	// klonlayanın makinesinde; bkz. acik_klon.go).
	Kaynak *KaynakDepo `json:"kaynak,omitempty"`
	// AynaZamanlari, şifreli aynadan alınan uçların ("peerID/dal")
	// yükleyenin beyan ettiği zamanıdır: ayna eski bir paketi yeniden
	// sunarsa uç geri gitmez.
	AynaZamanlari map[string]time.Time `json:"ayna_zamanlari,omitempty"`
	// CihazUclari, kendi cihaz kimliği başına o cihazın dallarının son
	// eşitlemedeki uçlarıdır (dal → uç): bir dalın orada yeni açıldığı mı,
	// burada silindiği mi buradan ayrılır (bkz. cihaz_esitle.go).
	CihazUclari map[string]map[string]string `json:"cihaz_uclari,omitempty"`
}

// calismaDizini, projenin çalışma klasörüdür.
func (p Proje) calismaDizini(dataDir string) string {
	if p.CalismaYolu != "" {
		return p.CalismaYolu
	}
	return projeCalismaDizini(dataDir, p.ID)
}

func projeKokDizini(dataDir, id string) string {
	return filepath.Join(projelerDizini(dataDir), id)
}
func projeMetaYolu(dataDir, id string) string {
	return filepath.Join(projeKokDizini(dataDir, id), "meta.json")
}
func projeNesneDizini(dataDir, id string) string {
	return filepath.Join(projeKokDizini(dataDir, id), "nesneler")
}
func projeCalismaDizini(dataDir, id string) string {
	return filepath.Join(projeKokDizini(dataDir, id), "calisma")
}
func projeBirlesmeYolu(dataDir, id string) string {
	return filepath.Join(projeKokDizini(dataDir, id), "MERGE_HEAD")
}

// projeOlustur yeni bir proje oluşturur. klasor boş değilse proje o klasörde
// çalışır (içindeki dosyalar ilk kayıtta kaydedilecek yeni dosyalardır); boşsa
// DeltaX'in kendi veri klasöründe.
func projeOlustur(dataDir, grupID, ad, klasor string) (Proje, error) {
	p := Proje{
		ID:          rastgeleID(),
		GrupID:      grupID,
		Ad:          ad,
		OlusturmaTS: time.Now().UTC(),
		Dallar:      map[string]string{"ana": ""},
		AktifDal:    "ana",
	}
	if strings.TrimSpace(klasor) != "" {
		yol, err := calismaKlasoruDogrula(dataDir, p.ID, klasor)
		if err != nil {
			return p, err
		}
		if yol != projeCalismaDizini(dataDir, p.ID) {
			p.CalismaYolu = yol
		}
	}
	if err := os.MkdirAll(projeNesneDizini(dataDir, p.ID), 0o700); err != nil {
		return p, err
	}
	if err := os.MkdirAll(p.calismaDizini(dataDir), 0o700); err != nil {
		return p, err
	}
	return p, projeKaydet(dataDir, p)
}

// maxGrupProjesi, bir grupta ağdan gelen duyuru ya da paketle açılabilecek
// proje sayısıdır: bir üye sınırsız sayıda klasör açtıramaz. Kullanıcının
// kendi açtığı projeleri sınırlamaz.
const maxGrupProjesi = 500

// projeIskeletiSagla, uzak üyeden proje özeti veya push paketi alındığında
// yerelde henüz meta.json yoksa boş bir Proje iskeleti oluşturur. Var olan
// projeye dokunmaz; yalnızca yer tutucu ada gerçek ad gelirse günceller.
func projeIskeletiSagla(dataDir, grupID, projeID, ad, aktifDal string, ts time.Time) error {
	_, err := iskeletSagla(dataDir, grupID, projeOzetPayload{ID: projeID, Ad: ad, AktifDal: aktifDal, OlusturmaTS: ts},
		func() bool { return len(projeleriListele(dataDir, grupID)) < maxGrupProjesi })
	return err
}

// yerTutucuAdMi, adın gerçek adı bilinmeden alınmış bir projenin yer
// tutucusu olup olmadığıdır (kullanıcının verdiği bir ad hiçbir zaman değil).
func yerTutucuAdMi(ad string) bool {
	return ad == "" || ad == alinanProjeAdi || ad == dil.T(alinanProjeAdi)
}

// iskeletSagla, projeIskeletiSagla'dır; yeni proje yalnızca acilabilir true
// dönerse açılır. degisti, projenin açıldığını ya da adının değiştiğini
// bildirir. Yazma projenin kilidi altındadır: aynı anda alınan bir kaydın dal
// ucu eski bir kopyayla ezilmez.
func iskeletSagla(dataDir, grupID string, oz projeOzetPayload, acilabilir func() bool) (degisti bool, err error) {
	if !reRastgeleID.MatchString(grupID) || !reRastgeleID.MatchString(oz.ID) {
		return false, errors.New(dil.T("geçersiz grup veya proje kimliği"))
	}
	temizAd := projeAdiTemizle(oz.Ad)
	adVer := func(p Proje) bool { return temizAd != "" && temizAd != p.Ad && yerTutucuAdMi(p.Ad) }

	mevcut, err := projeOku(dataDir, oz.ID)
	switch {
	case err == nil:
		if mevcut.GrupID != grupID {
			return false, errors.New(dil.T("proje farklı bir gruba ait"))
		}
		if !adVer(mevcut) {
			return false, nil
		}
		_, err = projeyiDegistir(dataDir, oz.ID, func(p *Proje) error {
			if degisti = adVer(*p); degisti {
				p.Ad = temizAd
			}
			return nil
		})
		return degisti && err == nil, err
	case !errors.Is(err, os.ErrNotExist):
		return false, err
	case !acilabilir():
		return false, errors.New(dil.F("grupta çok fazla proje var (en çok %d)", maxGrupProjesi))
	}

	for _, d := range []string{projeNesneDizini(dataDir, oz.ID), projeCalismaDizini(dataDir, oz.ID)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return false, err
		}
	}
	birak, err := projeKilitle(dataDir, oz.ID)
	if err != nil {
		return false, err
	}
	defer birak()
	if _, err := projeOku(dataDir, oz.ID); err == nil {
		return false, nil // bu arada açıldı
	}
	p := Proje{ID: oz.ID, GrupID: grupID, Ad: temizAd, OlusturmaTS: oz.OlusturmaTS, AktifDal: oz.AktifDal, Uzaklar: map[string]string{}}
	if p.Ad == "" {
		p.Ad = alinanProjeAdi
	}
	if p.OlusturmaTS.IsZero() {
		p.OlusturmaTS = time.Now().UTC()
	}
	if dalAdiDenetle(p.AktifDal) != nil {
		p.AktifDal = "ana"
	}
	p.Dallar = map[string]string{p.AktifDal: ""}
	return true, projeKaydet(dataDir, p)
}

// projeOzetlerindenUygula, davet veya proje_duyuru içindeki proje özetlerini
// yerel depoya yazar ve yeni eklenen veya adı güncellenen proje sayısını döner.
func projeOzetlerindenUygula(dataDir, grupID string, ozetler []projeOzetPayload) int {
	degisen, kalan := 0, -1
	acilabilir := func() bool {
		if kalan < 0 { // yalnızca yeni bir proje varsa sayılır
			kalan = max(0, maxGrupProjesi-len(projeleriListele(dataDir, grupID)))
		}
		kalan--
		return kalan >= 0
	}
	for _, oz := range ozetler {
		if degisti, err := iskeletSagla(dataDir, grupID, oz, acilabilir); err == nil && degisti {
			degisen++
		}
	}
	return degisen
}

func projeKaydet(dataDir string, p Proje) error {
	if dataDir == "" {
		return errors.New(dil.T("AND_DATA_DIR tanımlı değil"))
	}
	if err := os.MkdirAll(projeKokDizini(dataDir, p.ID), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(projeMetaYolu(dataDir, p.ID), data, 0o600)
}

func projeOku(dataDir, id string) (Proje, error) {
	var p Proje
	if err := kimlikDenetle(id); err != nil {
		return p, err
	}
	data, err := os.ReadFile(projeMetaYolu(dataDir, id))
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(data, &p)
	if p.Dallar == nil {
		p.Dallar = map[string]string{}
	}
	return p, err
}

func projeleriListele(dataDir, grupID string) []Proje {
	entries, err := os.ReadDir(projelerDizini(dataDir))
	if err != nil {
		return nil
	}
	var out []Proje
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p, err := projeOku(dataDir, e.Name())
		if err != nil || p.GrupID != grupID {
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OlusturmaTS.After(out[j].OlusturmaTS) })
	return out
}

func birlesmeBekleniyorMu(dataDir, projeID string) (string, bool) {
	data, err := os.ReadFile(projeBirlesmeYolu(dataDir, projeID))
	if err != nil {
		return "", false
	}
	h := strings.TrimSpace(string(data))
	return h, h != ""
}

func birlesmeIsaretle(dataDir, projeID, ebeveynHash string) error {
	return dosya.AtomikYaz(projeBirlesmeYolu(dataDir, projeID), []byte(ebeveynHash), 0o600)
}

// birlesmeTemizle, bekleyen birleştirmenin durumunu (bkz. birlestir.go) siler.
func birlesmeTemizle(dataDir, projeID string) {
	_ = os.Remove(islemYolu(dataDir, projeID))
	_ = os.Remove(projeBirlesmeYolu(dataDir, projeID))
}
