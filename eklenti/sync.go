package eklenti

// sync.go — grup üyeleri arasında merkezi ağdan bağımsız özel senkronizasyon.
//
// İki kanal kullanılır:
//   - DM (AND'ın /api/v1/dm/*)  → küçük kontrol mesajları (davet, push
//     bildirimi, pull isteği). Metin alanına base64 JSON gömülür ve
//     protokolOnEki ile işaretlenir; bu sayede normal sohbet/DM
//     mesajlarından ayırt edilir (AND ve Özel Chat onları göstermez).
//     Grup durumunu değiştiren mesajlar (davet ve yanıtı, üye listesi,
//     ayrılma, kapatma) giden kutusuyla gider: alıcı çevrimdışıysa AND
//     bekletir, bağlandığında iletir. Alıcı tarafta DeltaX kapalıyken
//     gelenler de kaybolmaz (bkz. gecmis.go).
//   - Dosya aktarımı (AND'ın /api/v1/file/*) → asıl veri: proje
//     nesnelerinin (commit/ağaç/blob) grup sırrıyla AES-256-GCM ile
//     şifrelenmiş tar.gz paketi. AND'ın var olan onay akışı (consent)
//     korunur; yalnızca gönderenin peer ID'si bilinen bir grup üyesiyse
//     otomatik kabul edilir (bkz. main.go: consentPollResult işleyicisi).
//
// Bu tasarım gereği veriler AND'ın forum/sohbet pubsub kanallarına hiç
// değmez — yalnızca doğrudan (nokta-noktaya) libp2p akışları üzerinden,
// yalnızca ilgili grubun üyeleri arasında dolaşır: "merkezi ağ dışında
// özel bir ağ".

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/protokol"
)

// reRastgeleID, rastgeleID()'nin ürettiği biçimi (16 küçük harf hex
// karakteri) doğrular. paketAyristir bunu grupID/projeID'yi bir dosya
// adından çıkarırken kullanır — bunlar filepath.Join ile doğrudan disk
// yollarına eklendiğinden (bkz. projeKokDizini/projeCalismaDizini/
// projeNesneDizini), bu biçim kontrolü olmadan "../../../tmp/evil" gibi bir
// dosya adı, çalışma dizini dışına dizin/dosya oluşturulmasına (path
// traversal) yol açabilir.
var reRastgeleID = regexp.MustCompile(`^[0-9a-f]{16}$`)

const protokolOnEki = protokol.DeltaXOnEki + "1|"

type mesajTipi string

const (
	mDavet          mesajTipi = "davet"
	mUyeGuncelle    mesajTipi = "uye_guncelle"
	mDavetYanit     mesajTipi = "davet_yanit"
	mPushBildir     mesajTipi = "push_bildir"
	mPullIstek      mesajTipi = "pull_istek"
	mAyril          mesajTipi = "ayril"
	mGrupKapat      mesajTipi = "grup_kapat"
	mProjeDuyuru    mesajTipi = "proje_duyuru"
	mProjeListeIste mesajTipi = "proje_liste_iste"
)

type projeOzetPayload struct {
	ID          string    `json:"id"`
	Ad          string    `json:"ad"`
	AktifDal    string    `json:"aktif_dal,omitempty"`
	OlusturmaTS time.Time `json:"olusturma_ts,omitzero"`
	SonKayit    string    `json:"son_kayit,omitempty"`
}

type projeDuyuruPayload struct {
	Projeler []projeOzetPayload `json:"projeler"`
	Gonderen Uye                `json:"gonderen"`
}

type projeListeIstePayload struct {
	Isteyen Uye `json:"isteyen"`
}

type kontrolZarfi struct {
	Tip     mesajTipi       `json:"tip"`
	GrupID  string          `json:"grup_id,omitempty"`
	ProjeID string          `json:"proje_id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type davetPayload struct {
	GrupAd      string `json:"grup_ad"`
	Sir         string `json:"sir"`
	Kurucu      Uye    `json:"kurucu"`                // her zaman gerçek kurucu — değişmez
	Yoneticiler []Uye  `json:"yoneticiler,omitempty"` // kurucunun yetkilendirdiği yedek kurucular
	Uyeler      []Uye  `json:"uyeler"`
	// Gonderen, bu mesajı gönderen yetkilidir (kurucu ya da bir yönetici).
	// Alıcı, bunu zaten bildiği KurucuPeer ya da Yoneticiler listesiyle
	// karşılaştırıp doğrular — bkz. model.go: zarfIsle.
	Gonderen Uye `json:"gonderen"`
	// ImzaZorunlu, grubun imza kuralıdır; eski sürümler göndermez (nil:
	// alıcı bildiğini korur).
	ImzaZorunlu *bool `json:"imza_zorunlu,omitempty"`
	// DalKurallari, grubun dal korumalarıdır; eski sürümler göndermez (nil:
	// alıcı bildiğini korur). Kural yoksa boş liste gider.
	DalKurallari *[]DalKurali `json:"dal_kurallari,omitempty"`
	// Aynalar, grubun şifreli aynalarıdır; eski sürümler göndermez (nil:
	// alıcı bildiğini korur). Ayna yoksa boş liste gider.
	Aynalar *[]Uye `json:"aynalar,omitempty"`
	// Projeler, gruptaki projelerin kimlik/ad özetidir (eski sürümler
	// göndermez ve yok sayar).
	Projeler []projeOzetPayload `json:"projeler,omitempty"`
}

type davetYanitPayload struct {
	Kabul bool `json:"kabul"`
	Uye   Uye  `json:"uye"`
}

type pushBildirPayload struct {
	Dal         string `json:"dal"`
	HeadHash    string `json:"head_hash"`
	NesneSayisi int    `json:"nesne_sayisi"`
	DosyaAdi    string `json:"dosya_adi"`
	// Yetenekler, gönderenin okuyabildiği paket ekleridir (bkz.
	// paket_delta.go); eski sürümler göndermez ve yok sayar.
	Yetenekler []string `json:"yetenekler,omitempty"`
}

type pullIstekPayload struct {
	Dal         string `json:"dal"`
	BilinenHash string `json:"bilinen_hash"`
	Isteyen     Uye    `json:"isteyen"`
	// Yetenekler, pushBildirPayload'dakiyle aynıdır.
	Yetenekler []string `json:"yetenekler,omitempty"`
}

type ayrilPayload struct {
	Uye Uye `json:"uye"`
}

// grupKapatPayload, mGrupKapat mesajının gerçekten yetkili biri (kurucu ya
// da bir yönetici) tarafından gönderildiğini doğrulamak için kullanılır —
// davet/roster güncellemelerinde uygulanan aynı "yalnızca zaten bildiğimiz
// bir yetkiliden kabul et" ilkesi burada da geçerlidir.
type grupKapatPayload struct {
	Gonderen Uye `json:"gonderen"`
}

// maxZarfMetni, bir kontrol mesajının en çok uzunluğudur. AND'ın alıcısı bir
// özel mesaj paketinden en çok 16 KiB okur ve aşanı sessizce atar; gönderen
// taraf bunu göremez ("gönderildi" der). Pakette metnin yanında gönderenin
// adı, kimlik ve zaman da vardır: onlara 1 KiB kalır.
const maxZarfMetni = 15 * 1024

// maxZarfJSON, maxZarfMetni'ne sığan en uzun zarf JSON'udur (metin base64'tür).
const maxZarfJSON = (maxZarfMetni - len(protokolOnEki)) / 4 * 3

var errZarfBuyuk = errors.New(dil.K("mesaj çok büyük: grubun üye, kural ya da ayna listesi tek bir özel mesaja sığmıyor"))

func zarfKodla(z kontrolZarfi) (string, error) {
	data, err := json.Marshal(z)
	if err != nil {
		return "", err
	}
	if len(data) > maxZarfJSON {
		return "", hataCevir(errZarfBuyuk)
	}
	return protokolOnEki + base64.StdEncoding.EncodeToString(data), nil
}

func zarfCoz(metin string) (kontrolZarfi, bool) {
	if !strings.HasPrefix(metin, protokolOnEki) {
		return kontrolZarfi{}, false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(metin, protokolOnEki))
	if err != nil {
		return kontrolZarfi{}, false
	}
	var z kontrolZarfi
	if err := json.Unmarshal(raw, &z); err != nil {
		return kontrolZarfi{}, false
	}
	return z, true
}

// ─── Davetler ───────────────────────────────────────────────────────────────

func davetPayloadOlustur(g Grup, gonderen Uye) davetPayload {
	return davetPayload{
		GrupAd:       g.Ad,
		Sir:          g.Sir,
		Kurucu:       Uye{Ad: g.KurucuAd, PeerID: g.KurucuPeer},
		Yoneticiler:  g.Yoneticiler,
		Uyeler:       g.Uyeler,
		Gonderen:     gonderen,
		ImzaZorunlu:  &g.ImzaZorunlu,
		DalKurallari: dalKurallariYukunu(g),
		Aynalar:      aynalarYukunu(g),
	}
}

func davetPayloadProjeli(dataDir string, g Grup, gonderen Uye) davetPayload {
	dp := davetPayloadOlustur(g, gonderen)
	if dataDir != "" {
		dp.Projeler = grupProjeOzetleri(dataDir, g.ID)
	}
	return dp
}

func duyuruOzeti(p Proje) projeOzetPayload {
	return projeOzetPayload{
		ID:          p.ID,
		Ad:          projeAdiTemizle(p.Ad),
		AktifDal:    p.AktifDal,
		OlusturmaTS: p.OlusturmaTS,
		SonKayit:    p.Dallar[p.AktifDal],
	}
}

func grupProjeOzetleri(dataDir, grupID string) []projeOzetPayload {
	var out []projeOzetPayload
	for _, p := range projeleriListele(dataDir, grupID) {
		out = append(out, duyuruOzeti(p))
	}
	return out
}

// tumProjeOzetleri, bütün grupların proje özetleridir (grup kimliği →
// özetler); projeler klasörü bir kez okunur.
func tumProjeOzetleri(dataDir string) map[string][]projeOzetPayload {
	girdiler, err := os.ReadDir(projelerDizini(dataDir))
	if err != nil {
		return nil
	}
	out := map[string][]projeOzetPayload{}
	for _, e := range girdiler {
		if p, err := projeOku(dataDir, e.Name()); err == nil {
			out[p.GrupID] = append(out[p.GrupID], duyuruOzeti(p))
		}
	}
	return out
}

// sigdir, zarfın JSON'unda ozetler'e kalan bayt sayısına (yer) sığan ilk
// özetleri ve kalanı döndürür. İlk özet tek başına sığmıyorsa atlanır.
func sigdir(ozetler []projeOzetPayload, yer int) (sigan, kalan []projeOzetPayload) {
	for i, oz := range ozetler {
		veri, err := json.Marshal(oz)
		if err != nil || len(veri)+1 > yer {
			if i == 0 {
				return nil, ozetler[1:]
			}
			return ozetler[:i], ozetler[i:]
		}
		yer -= len(veri) + 1
	}
	return ozetler, nil
}

// duyuruZarfiOlustur, ozetler'i taşıyan tek bir duyuru mesajıdır.
func duyuruZarfiOlustur(g Grup, ozetler []projeOzetPayload, kendi Uye) (kontrolZarfi, error) {
	if ozetler == nil {
		ozetler = []projeOzetPayload{}
	}
	payload, err := json.Marshal(projeDuyuruPayload{Projeler: ozetler, Gonderen: kendi})
	if err != nil {
		return kontrolZarfi{}, err
	}
	z := kontrolZarfi{Tip: mProjeDuyuru, GrupID: g.ID, Payload: payload}
	if len(ozetler) == 1 {
		z.ProjeID = ozetler[0].ID
	}
	return z, nil
}

// duyuruMetinleri, proje özetlerini her biri AND'ın mesaj sınırına sığan
// duyurulara böler; alıcı her birini ayrı ayrı işler.
func duyuruMetinleri(g Grup, ozetler []projeOzetPayload, kendi Uye) ([]string, error) {
	bos, err := duyuruZarfiOlustur(g, nil, kendi)
	if err != nil {
		return nil, err
	}
	bosVeri, err := json.Marshal(bos)
	if err != nil {
		return nil, err
	}
	const projeAlani = 48 // tek projelik duyuruda "proje_id" alanı
	yer := maxZarfJSON - len(bosVeri) - projeAlani
	var metinler []string
	for len(ozetler) > 0 {
		var sayfa []projeOzetPayload
		if sayfa, ozetler = sigdir(ozetler, yer); len(sayfa) == 0 {
			continue
		}
		z, err := duyuruZarfiOlustur(g, sayfa, kendi)
		if err != nil {
			return nil, err
		}
		metin, err := zarfKodla(z)
		if err != nil {
			return nil, err
		}
		metinler = append(metinler, metin)
	}
	return metinler, nil
}

// projeDuyuruGonder, yeni açılan bir projeyi bütün üyelere duyurur;
// çevrimdışı olan, bağlandığında alır.
func projeDuyuruGonder(c istemci, g Grup, p Proje, kendi Uye) []error {
	metinler, err := duyuruMetinleri(g, []projeOzetPayload{duyuruOzeti(p)}, kendi)
	if err != nil {
		return []error{err}
	}
	var hatalar []error
	for _, metin := range metinler {
		hatalar = append(hatalar, herkeseGonder(c, g.Uyeler, kendi.PeerID, metin)...)
	}
	return hatalar
}

// ozetleriGonder, özetleri hedefe verilen gönderimle (canlı ya da kuyruklu)
// gereken sayıda mesajla iletir.
func ozetleriGonder(gonder func(peerID, metin string) error, g Grup, hedefPeer string, ozetler []projeOzetPayload, kendi Uye) error {
	metinler, err := duyuruMetinleri(g, ozetler, kendi)
	if err != nil {
		return err
	}
	for _, metin := range metinler {
		if err := gonder(hedefPeer, metin); err != nil {
			return err
		}
	}
	return nil
}

// projeListeIsteTekUyeGonder, çevrimiçi bir grup üyesinden grubun güncel proje
// listesini canlı DM ile ister.
func projeListeIsteTekUyeGonder(c istemci, g Grup, hedefPeer string, kendi Uye) error {
	payload, err := json.Marshal(projeListeIstePayload{Isteyen: kendi})
	if err != nil {
		return err
	}
	z := kontrolZarfi{Tip: mProjeListeIste, GrupID: g.ID, Payload: payload}
	metin, err := zarfKodla(z)
	if err != nil {
		return err
	}
	return c.SendDM(hedefPeer, metin)
}

// aynalarYukunu, grubun aynalarını üye listesi iletisine koyar: liste boş
// olsa da gider, böylece son aynanın kaldırılması da yayılır.
func aynalarYukunu(g Grup) *[]Uye {
	aynalar := saUyeleriTemizle(g.Aynalar)
	if aynalar == nil {
		aynalar = []Uye{}
	}
	return &aynalar
}

// davetGonder, kendi (kurucu ya da bir yönetici) adına hedefPeer'a davet
// gönderir.
func davetGonder(c istemci, hedefPeer string, g Grup, kendi Uye) error {
	return davetGonderYuku(c, hedefPeer, g.ID, davetPayloadOlustur(g, kendi))
}

// davetGonderProjeli, gruptaki mevcut projelerin özetlerini de davete ekler.
func davetGonderProjeli(c istemci, dataDir, hedefPeer string, g Grup, kendi Uye) error {
	return davetGonderYuku(c, hedefPeer, g.ID, davetPayloadProjeli(dataDir, g, kendi))
}

func davetGonderYuku(c istemci, hedefPeer, grupID string, dp davetPayload) error {
	metin, err := davetMetni(mDavet, grupID, dp)
	if err != nil {
		return err
	}
	return c.SendDMQueued(hedefPeer, metin)
}

// davetMetni, daveti ya da üye listesi güncellemesini mesaja çevirir. Proje
// özetlerinden sığanlar eklenir: kalanlar üye katılınca ayrıca duyurulur
// (bkz. yeniUyeyeDuyurCmd).
func davetMetni(tip mesajTipi, grupID string, dp davetPayload) (string, error) {
	kur := func() (kontrolZarfi, int, error) {
		payload, err := json.Marshal(dp)
		if err != nil {
			return kontrolZarfi{}, 0, err
		}
		z := kontrolZarfi{Tip: tip, GrupID: grupID, Payload: payload}
		veri, err := json.Marshal(z)
		return z, len(veri), err
	}
	projeler := dp.Projeler
	dp.Projeler = nil
	z, boy, err := kur()
	if err != nil {
		return "", err
	}
	if boy > maxZarfJSON {
		// Kalabalık grup: üyelerin genel anahtarları alıcıda kullanılmaz
		// (peer ID'den türer); onlarsız yaklaşık iki kat üye sığar.
		dp.Uyeler, dp.Yoneticiler = anahtarsiz(dp.Uyeler), anahtarsiz(dp.Yoneticiler)
		if z, boy, err = kur(); err != nil {
			return "", err
		}
	}
	const projelerAlani = 16 // ,"projeler":[]
	if dp.Projeler, _ = sigdir(projeler, maxZarfJSON-boy-projelerAlani); len(dp.Projeler) > 0 {
		if z, _, err = kur(); err != nil {
			return "", err
		}
	}
	return zarfKodla(z)
}

// anahtarsiz, üyelerin genel anahtarı çıkarılmış kopyasıdır.
func anahtarsiz(uyeler []Uye) []Uye {
	out := slices.Clone(uyeler)
	for i := range out {
		out[i].PubKey = ""
	}
	return out
}

func davetYanitGonder(c istemci, hedefPeer, grupID string, kabul bool, kendi Uye) error {
	payload, err := json.Marshal(davetYanitPayload{Kabul: kabul, Uye: kendi})
	if err != nil {
		return err
	}
	z := kontrolZarfi{Tip: mDavetYanit, GrupID: grupID, Payload: payload}
	metin, err := zarfKodla(z)
	if err != nil {
		return err
	}
	return c.SendDMQueued(hedefPeer, metin)
}

// uyeGuncellemesiYayinla, güncel üye/yönetici listesini gruptaki herkese
// (kendisi hariç) yeniden gönderir — böylece üyelik değişiklikleri tüm
// üyelerde yakınsar. Kurucu ya da bir yönetici çağırabilir.
func uyeGuncellemesiYayinla(c istemci, g Grup, kendi Uye) []error {
	metin, err := davetMetni(mUyeGuncelle, g.ID, davetPayloadOlustur(g, kendi))
	if err != nil {
		return []error{err}
	}
	return herkeseGonder(c, g.Uyeler, kendi.PeerID, metin)
}

// ayrilBildir, bir üyenin gruptan ayrıldığını kurucuya VE tüm yöneticilere
// bildirir (kurucu ulaşılamaz durumdaysa bir yönetici üyeyi listeden
// çıkarabilsin diye).
func ayrilBildir(c istemci, g Grup, kendi Uye) []error {
	payload, err := json.Marshal(ayrilPayload{Uye: kendi})
	if err != nil {
		return []error{err}
	}
	z := kontrolZarfi{Tip: mAyril, GrupID: g.ID, Payload: payload}
	metin, err := zarfKodla(z)
	if err != nil {
		return []error{err}
	}
	hedefler := append([]Uye{{PeerID: g.KurucuPeer, Ad: g.KurucuAd}}, g.Yoneticiler...)
	return herkeseGonder(c, hedefler, kendi.PeerID, metin)
}

// grupKapatBildir, grubun kapatıldığını (dağıtıldığını) gruptaki herkese
// (kendisi hariç) bildirir. Kurucu ya da bir yönetici çağırabilir.
func grupKapatBildir(c istemci, g Grup, kendi Uye) []error {
	payload, err := json.Marshal(grupKapatPayload{Gonderen: kendi})
	if err != nil {
		return []error{err}
	}
	z := kontrolZarfi{Tip: mGrupKapat, GrupID: g.ID, Payload: payload}
	metin, err := zarfKodla(z)
	if err != nil {
		return []error{err}
	}
	return herkeseGonder(c, g.Uyeler, kendi.PeerID, metin)
}

// herkeseGonder, metni hedeflere (kendisi ve tekrarlar hariç) giden kutusu
// üzerinden gönderir: çevrimdışı olan, bağlandığında alır. Gönderimler
// paraleldir; ulaşılamayan bir üyeye doğrudan gönderim denemesi (AND'da
// sıraya almadan önce birkaç saniye sürer) ötekileri bekletmez.
func herkeseGonder(c istemci, hedefler []Uye, kendiPeer, metin string) []error {
	var (
		mu      sync.Mutex
		hatalar []error
		wg      sync.WaitGroup
	)
	gorulen := map[string]bool{"": true, kendiPeer: true}
	for _, h := range hedefler {
		if gorulen[h.PeerID] {
			continue
		}
		gorulen[h.PeerID] = true
		wg.Go(func() {
			if err := c.SendDMQueued(h.PeerID, metin); err != nil {
				mu.Lock()
				hatalar = append(hatalar, fmt.Errorf("%s: %w", h.Ad, err))
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return hatalar
}

// ─── Paket oluşturma / uygulama ─────────────────────────────────────────────

type paketManifest struct {
	Dal      string `json:"dal"`
	HeadHash string `json:"head"`
	ProjeAd  string `json:"proje_ad,omitempty"`
	// Etiketler, gönderilen geçmişteki etiketlerdir (eski sürümler yok sayar).
	Etiketler map[string]Etiket `json:"etiketler,omitempty"`
	// AlinanOlay, alan tarafta paketten çıkan olay sayısıdır; AlinanOlaylar
	// onların hash'leri (gönderilmez).
	AlinanOlay    int      `json:"-"`
	AlinanOlaylar []string `json:"-"`
	// Cihaz, yalnızca kendi cihazlar arası pakette projenin kaydıdır (bkz.
	// cihaz_esitle.go); üyelerin paketlerinde yoktur ve okunmaz.
	Cihaz *cihazProjeKaydi `json:"cihaz,omitempty"`
}

const manifestGirdiAdi = "MANIFEST"

// paketOlustur, manifest.HeadHash'ten ulaşılabilen ve bilinenNesneler
// kümesinde olmayan tüm commit/ağaç/blob nesnelerini ve verilen olayları
// (bkz. olay.go) toplar ve manifest'le birlikte gzip'li bir tar arşivi
// olarak döndürür.
func paketOlustur(dataDir, projeID string, manifest paketManifest, bilinenNesneler map[string]bool, olaylar ...string) ([]byte, int, error) {
	return paketOlusturKoklu(dataDir, projeID, manifest, bilinenNesneler, nil, olaylar)
}

// paketOlusturKoklu, paketOlustur gibidir; ek olarak ekKokler'den (ör.
// birleştirme isteklerinin uçları) ulaşılabilen nesneleri de toplar.
func paketOlusturKoklu(dataDir, projeID string, manifest paketManifest, bilinenNesneler map[string]bool, ekKokler, olaylar []string) ([]byte, int, error) {
	return paketYap(dataDir, projeID, manifest, bilinenNesneler, ekKokler, olaylar, false)
}

// paketYap, paketOlusturKoklu'dur. Bilinen kayıtların sınırındaki ağaçlar ve
// dosyalar pakete girmez (bkz. paketSiniriBul); deltaIle ise değişen dosyalar
// sınırdaki eski sürümlerine göre delta olarak gider — alıcı yetenekDelta'yı
// bildirmiş olmalıdır.
func paketYap(dataDir, projeID string, manifest paketManifest, bilinenNesneler map[string]bool, ekKokler, olaylar []string, deltaIle bool) ([]byte, int, error) {
	manifestVeri, err := json.Marshal(manifest)
	if err != nil {
		return nil, 0, err
	}
	return paketYazHam(dataDir, projeID, manifestVeri, append([]string{manifest.HeadHash}, ekKokler...), bilinenNesneler, olaylar, deltaIle)
}

// paketYazHam, paketYap'ın kendisidir: manifest hazır JSON'dur, kökler
// nesnelerin toplandığı uçlardır (bkz. acik_klon.go: açık depo paketi).
func paketYazHam(dataDir, projeID string, manifestVeri []byte, kokler []string, bilinenNesneler map[string]bool, olaylar []string, deltaIle bool) ([]byte, int, error) {
	sinir := paketSiniriBul(dataDir, projeID, kokler, bilinenNesneler)
	toplanan := map[string]bool{}
	yollar := map[string]string{} // dosya hash'i → ağaçtaki yolu (delta tabanı için)
	var sirali []string
	kuyruk := slices.Clone(kokler)
	for len(kuyruk) > 0 {
		h := kuyruk[0]
		kuyruk = kuyruk[1:]
		if h == "" || toplanan[h] || bilinenNesneler[h] || sinir.nesneler[h] {
			continue
		}
		toplanan[h] = true
		sirali = append(sirali, h)
		tip, payload, err := nesneOku(dataDir, projeID, h)
		if err != nil {
			// h, kokCommit'ten ulaşılabilir görünen bir nesne (bir
			// commit/ağaç'ın işaret ettiği bir hash), yani yerel depoda
			// bulunması gerekirdi. Sessizce atlamak (eskiden olduğu gibi)
			// bu nesnenin çocuklarının (bir ağaç/blob'un referans ettiği
			// hash'lerin) de asla kuyruğa eklenmemesi anlamına gelirdi —
			// gönderilen paket, alıcı tarafın gerçekte eksik olduğunu asla
			// bilemeyeceği şekilde SESSİZCE eksik/kırık olurdu. Yerel depo
			// bozulmuşsa bunu push'u başarısız kılan bir hata olarak
			// bildirmek, "başarılı" görünen ama tamamlanamayan bir
			// senkronizasyondan çok daha güvenlidir.
			return nil, 0, fmt.Errorf(dil.T("nesne %s okunamadı — yerel depo bozuk olabilir: %w"), h, err)
		}
		switch tip {
		case 'C':
			var c Commit
			if json.Unmarshal(payload, &c) == nil {
				kuyruk = append(kuyruk, c.Agac)
				kuyruk = append(kuyruk, c.Ebeveynler...)
			}
		case 'T':
			var t Agac
			if json.Unmarshal(payload, &t) == nil {
				for _, girdi := range t.Girdiler {
					kuyruk = append(kuyruk, girdi.Hash)
					if _, varMi := yollar[girdi.Hash]; !varMi {
						yollar[girdi.Hash] = girdi.Yol
					}
				}
			}
		}
	}

	for _, h := range olaylar {
		if !toplanan[h] && reHex64.MatchString(h) && nesneVarMi(dataDir, projeID, h) {
			toplanan[h] = true
			sirali = append(sirali, h)
		}
	}

	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err != nil {
		return nil, 0, err
	}
	tw := tar.NewWriter(gz)

	if err := tw.WriteHeader(&tar.Header{Name: manifestGirdiAdi, Size: int64(len(manifestVeri)), Mode: 0o600, ModTime: time.Now()}); err != nil {
		return nil, 0, err
	}
	if _, err := tw.Write(manifestVeri); err != nil {
		return nil, 0, err
	}

	for _, h := range sirali {
		// Paket nesnenin ham hâlini taşır (diskte sıkıştırılmış olabilir):
		// alan taraf adı içeriğin hash'iyle doğrular; ağ biçimi değişmez.
		data, err := nesneHamOku(dataDir, projeID, h)
		if err != nil {
			// Az önce (yukarıdaki taramada) başarıyla okunmuştu — burada
			// başarısız olması bir yarış (paralel silme) ya da diskte
			// sonradan oluşan bir bozulma anlamına gelir. Eskiden bu da
			// sessizce atlanıp sirali/nesneSayisi'nde sayılmaya devam
			// ederdi, oysa nesne pakete hiç yazılmamış olurdu.
			return nil, 0, fmt.Errorf(dil.T("nesne %s okunamadı: %w"), h, err)
		}
		ad := h
		if deltaIle {
			if icerik, ok := deltaGirdisi(dataDir, projeID, sinir.tabanlar[yollar[h]], data); ok {
				ad, data = h+deltaEki, icerik
			}
		}
		if err := tw.WriteHeader(&tar.Header{Name: ad, Size: int64(len(data)), Mode: 0o600, ModTime: time.Now()}); err != nil {
			return nil, 0, err
		}
		if _, err := tw.Write(data); err != nil {
			return nil, 0, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, 0, err
	}
	if err := gz.Close(); err != nil {
		return nil, 0, err
	}
	return buf.Bytes(), len(sirali), nil
}

// paketUygula, şifresi çözülmüş bir paketin içindeki nesneleri doğrulayıp
// yerel nesne deposuna yazar. Her nesnenin hash'i yeniden hesaplanarak
// tar girdisinin adıyla eşleştiği doğrulanır — bütünlük ihlali olan
// girdiler sessizce atlanır. Paketin ucu (son kayıt) en son yazılır: işlem
// yarıda kalırsa uç burada görünmez ve paket yeniden istenir.
func paketUygula(dataDir, projeID string, veriler []byte) (paketManifest, int, error) {
	var manifest paketManifest
	gz, err := gzip.NewReader(bytes.NewReader(veriler))
	if err != nil {
		return manifest, 0, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)

	if err := os.MkdirAll(projeNesneDizini(dataDir, projeID), 0o700); err != nil {
		return manifest, 0, err
	}

	sayac := 0
	var olaylar []string
	var uc []byte
	defer func() {
		if len(olaylar) > 0 {
			olaylariDizineAlKilitli(dataDir, projeID, olaylar)
		}
	}()
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return manifest, sayac, err
		}
		// maxDosyaBoyutu (vcs.go) ile aynı sınır kullanılır: agacOlustur bir
		// commit'e bu boyuta kadar dosyaları dahil etmeye izin verir; burada
		// daha küçük, bağımsız bir sabit kullanmak (eskiden 64 MB), yerelde
		// geçerli kabul edilip commit'lenmiş 65-200 MB arası bir dosyanın,
		// alıcı tarafta hiçbir hata/uyarı olmadan sessizce atlanmasına
		// (dangling blob referansı bırakarak) yol açardı.
		if hdr.Size < 0 || hdr.Size > maxDosyaBoyutu {
			continue // tekil nesne için makul olmayan boyut — atla
		}
		data := make([]byte, hdr.Size)
		if _, err := io.ReadFull(tr, data); err != nil {
			return manifest, sayac, err
		}

		if hdr.Name == manifestGirdiAdi {
			_ = json.Unmarshal(data, &manifest)
			continue
		}
		ad := hdr.Name
		if h, ok := deltaAdiMi(ad); ok {
			ham, ok, err := deltaGirdisiniCoz(dataDir, projeID, h, data)
			if err != nil {
				return manifest, sayac, err
			}
			if !ok {
				continue // bozuk delta — atla
			}
			ad, data = h, ham
		}
		if !reHex64.MatchString(ad) || len(data) < 1 {
			continue
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != ad {
			continue // bütünlük hatası — atla
		}
		if ad == manifest.HeadHash {
			uc = data
			continue
		}
		if _, err := nesneYaz(dataDir, projeID, data[0], data[1:]); err != nil {
			return manifest, sayac, err
		}
		if data[0] == olayNesnesi {
			olaylar = append(olaylar, ad)
		}
		sayac++
	}
	if uc != nil {
		if _, err := nesneYaz(dataDir, projeID, uc[0], uc[1:]); err != nil {
			return manifest, sayac, err
		}
		sayac++
	}
	manifest.AlinanOlay, manifest.AlinanOlaylar = len(olaylar), olaylar
	return manifest, sayac, nil
}

// ─── Gönder (push) ──────────────────────────────────────────────────────────

func paketDosyaAdi(grupID, projeID string) string {
	return fmt.Sprintf("projeag-%s-%s-%d.pack", grupID, projeID, time.Now().UnixNano())
}

// paketAyristir, "projeag-<grupID>-<projeID>-<ts>.pack" biçimindeki dosya
// adından grup ve proje ID'lerini çıkarır.
func paketAyristir(dosyaAdi string) (grupID, projeID string, ok bool) {
	base := strings.TrimSuffix(filepath.Base(dosyaAdi), ".pack")
	parcalar := strings.Split(base, "-")
	if len(parcalar) != 4 || parcalar[0] != "projeag" {
		return "", "", false
	}
	// grupID/projeID her zaman rastgeleID()'nin ürettiği biçimde olmalı —
	// bkz. reRastgeleID'nin doc yorumu. Bu kontrol olmadan, gönderenin
	// seçtiği dosya adı doğrudan disk yollarına eklenir.
	if !reRastgeleID.MatchString(parcalar[1]) || !reRastgeleID.MatchString(parcalar[2]) {
		return "", "", false
	}
	return parcalar[1], parcalar[2], true
}

// guncelHatasi, üyeye gönderilecek yeni bir şey olmadığıdır.
type guncelHatasi struct{ ad string }

func (h guncelHatasi) Error() string { return dil.F("%s zaten güncel", h.ad) }

var errKayitYok = errors.New(dil.K("önce en az bir kayıt (commit) oluşturmalısın"))

// pushYap, aktif daldaki yeni nesneleri ve o üyeye henüz gönderilmemiş
// sorun/istek olaylarını hedef üyeye şifreli paket olarak gönderir ve
// ardından bir bildirim DM'i yollar. bilinenBaslangic boşsa (hiç senkron
// olmamışsa) tam paket (bütün olaylar dahil), doluysa yalnızca o commit'ten
// sonraki fark gönderilir.
func pushYap(c istemci, dataDir string, g Grup, p Proje, hedefUye Uye, bilinenBaslangic string) (int, error) {
	return paketGonder(c, dataDir, g, p, hedefUye, bilinenBaslangic, true)
}

// olaylariGonder, yalnızca hedef üyeye henüz gitmemiş sorun/istek olaylarını
// gönderir (kayıtlar paylaşılmaz).
func olaylariGonder(c istemci, dataDir string, g Grup, p Proje, hedefUye Uye) (int, error) {
	return paketGonder(c, dataDir, g, p, hedefUye, "", false)
}

func paketGonder(c istemci, dataDir string, g Grup, p Proje, hedefUye Uye, bilinenBaslangic string, kayitlarla bool) (int, error) {
	head := ""
	if kayitlarla {
		head = p.Dallar[p.AktifDal]
	}
	olaylar := olayDizini(dataDir, p.ID)
	olayBasi := 0
	if bilinenBaslangic != "" || !kayitlarla {
		olayBasi = min(p.GonderilenOlay[hedefUye.PeerID], len(olaylar))
	}
	if head == "" && olayBasi == len(olaylar) {
		if len(olaylar) > 0 || !kayitlarla {
			return 0, guncelHatasi{hedefUye.Ad}
		}
		return 0, hataCevir(errKayitYok)
	}
	bilinen := map[string]bool{}
	if bilinenBaslangic != "" {
		bilinen = atalariTopla(dataDir, p.ID, bilinenBaslangic)
		bilinen[bilinenBaslangic] = true
	}
	if bilinenBaslangic != "" || !kayitlarla {
		for h := range uyeninBildikleri(dataDir, p, hedefUye.PeerID) {
			bilinen[h] = true
		}
	}
	// Olayların işaret ettiği kayıtlar (isteklerin uçları) olayla birlikte
	// gider; kayıtlarla gönderimde açık isteklerin uçları da (önceki bir
	// paket kaybolduysa inceleyen yine alsın).
	kokler := olayKayitlari(dataDir, p.ID, olaylar[olayBasi:])
	if kayitlarla {
		kokler = append(kokler, acikIstekUclari(dataDir, p.ID, g)...)
	}
	var yeniKokler []string
	for _, k := range kokler {
		if !bilinen[k] && !slices.Contains(yeniKokler, k) {
			yeniKokler = append(yeniKokler, k)
		}
	}
	manifest := paketManifest{Dal: p.AktifDal, HeadHash: head, ProjeAd: p.Ad}
	if head != "" {
		manifest.Etiketler = gonderilecekEtiketler(dataDir, p, head)
	}
	paket, nesneSayisi, err := paketYap(dataDir, p.ID, manifest, bilinen, yeniKokler, olaylar[olayBasi:], esDeltaAlirMi(dataDir, hedefUye.PeerID))
	if err != nil {
		return 0, err
	}
	if nesneSayisi == 0 {
		return 0, guncelHatasi{hedefUye.Ad}
	}
	sifreli, err := sirliSifrele(g.Sir, paket)
	if err != nil {
		return 0, err
	}

	gecici := gecicilerDizini(dataDir)
	if err := os.MkdirAll(gecici, 0o700); err != nil {
		return 0, err
	}
	dosyaAdi := paketDosyaAdi(g.ID, p.ID)
	yol := filepath.Join(gecici, dosyaAdi)
	if err := os.WriteFile(yol, sifreli, 0o600); err != nil {
		return 0, err
	}
	defer os.Remove(yol) //nolint:errcheck

	if err := c.SendFile(hedefUye.PeerID, yol); err != nil {
		return 0, err
	}

	// Üyeye ulaşan uç kaydedilir: son kaydı düzeltme, paylaşılmış bir kaydı
	// sessizce yeniden yazmasın (bkz. paylasildiMi).
	_, _ = projeyiDegistir(dataDir, p.ID, func(q *Proje) error {
		if q.Gonderilen == nil {
			q.Gonderilen = map[string]string{}
		}
		if head != "" {
			q.Gonderilen[hedefUye.PeerID+"/"+p.AktifDal] = head
		}
		// İsteklerin gönderilen uçları da kaydedilir: bir sonraki gönderimde
		// yeniden gitmez, düzeltilmek istenirse paylaşılmış sayılır.
		for _, k := range yeniKokler {
			q.Gonderilen[hedefUye.PeerID+"/#"+k] = k
		}
		if q.GonderilenOlay == nil {
			q.GonderilenOlay = map[string]int{}
		}
		q.GonderilenOlay[hedefUye.PeerID] = len(olaylar)
		return nil
	})

	// Yalnızca olay taşıyan paket için bildirim DM'i yok: alan taraf paketi
	// işleyince kendisi bildirir. Paket üyeye ulaştı; bildirimin gitmemesi
	// gönderimi başarısız kılmaz.
	if head != "" {
		if bp, err := json.Marshal(pushBildirPayload{Dal: p.AktifDal, HeadHash: head, NesneSayisi: nesneSayisi, DosyaAdi: dosyaAdi, Yetenekler: deltaxYetenekleri}); err == nil {
			if metin, err := zarfKodla(kontrolZarfi{Tip: mPushBildir, GrupID: g.ID, ProjeID: p.ID, Payload: bp}); err == nil {
				_ = c.SendDM(hedefUye.PeerID, metin)
			}
		}
	}
	return nesneSayisi, nil
}

// ─── Çek (pull) isteği ──────────────────────────────────────────────────────

func pullIste(c istemci, hedefUye Uye, g Grup, p Proje, kendi Uye) error {
	bilinen := p.Dallar[p.AktifDal]
	payload, err := json.Marshal(pullIstekPayload{Dal: p.AktifDal, BilinenHash: bilinen, Isteyen: kendi, Yetenekler: deltaxYetenekleri})
	if err != nil {
		return err
	}
	z := kontrolZarfi{Tip: mPullIstek, GrupID: g.ID, ProjeID: p.ID, Payload: payload}
	metin, err := zarfKodla(z)
	if err != nil {
		return err
	}
	return c.SendDM(hedefUye.PeerID, metin)
}

// ─── Gelen paket işleme ─────────────────────────────────────────────────────

// paketGonderenGuvenilirMi, gelen bir dosya transferi isteğinin adından
// hedef grubu ayrıştırıp gönderenin O BELİRLİ grubun üyesi olup olmadığını
// kontrol eder — "gönderen herhangi bir grubumun üyesi mi" gibi gevşek bir
// kontrol, gönderenin üyesi olduğu bir grup için, üyesi olmadığı başka bir
// gruba ait paketi göndermesine izin verir (paket zaten pushPaketiIsle'de
// o grubun üyeliğine göre reddedilir, ama gereksiz bir dosya transferini
// baştan, onay ekranı göstermeden geçirmiş olur).
func paketGonderenGuvenilirMi(dataDir, dosyaAdi, gonderenPeerID string) bool {
	grupID, _, ok := paketAyristir(dosyaAdi)
	if !ok {
		return false
	}
	g, err := grupOku(dataDir, grupID)
	if err != nil {
		return false
	}
	return g.uyeMi(gonderenPeerID)
}

// pushPaketiIsle, dosya aktarımıyla gelen bir .pack dosyasını doğrular,
// şifresini çözer ve nesnelerini yerel depoya uygular. gonderenPeerID,
// AND'ın filemgr bileşeninden gelen doğrulanmış (sahte olamayan) libp2p
// eş kimliğidir — güvenlik kontrolü buna dayanır.
func pushPaketiIsle(dataDir, dosyaYolu, gonderenPeerID string) (grupID, projeID string, manifest paketManifest, nesneSayisi int, err error) {
	grupID, projeID, ok := paketAyristir(dosyaYolu)
	if !ok {
		return "", "", manifest, 0, errors.New(dil.T("proje ağı paketi değil"))
	}
	g, err := grupOku(dataDir, grupID)
	if err != nil {
		return grupID, projeID, manifest, 0, fmt.Errorf(dil.T("bilinmeyen grup: %w"), err)
	}
	if !g.uyeMi(gonderenPeerID) {
		return grupID, projeID, manifest, 0, fmt.Errorf(dil.T("gönderen %s grubunun üyesi değil"), g.Ad)
	}
	sifreli, err := os.ReadFile(dosyaYolu)
	if err != nil {
		return grupID, projeID, manifest, 0, err
	}
	acik, err := sirliCoz(g.Sir, sifreli)
	if err != nil {
		return grupID, projeID, manifest, 0, fmt.Errorf(dil.T("paket çözülemedi (yanlış grup anahtarı olabilir): %w"), err)
	}
	if err := projeIskeletiSagla(dataDir, grupID, projeID, "", "ana", time.Now().UTC()); err != nil {
		return grupID, projeID, manifest, 0, err
	}
	manifest, nesneSayisi, err = paketUygula(dataDir, projeID, acik)
	if err == nil && strings.TrimSpace(manifest.ProjeAd) != "" {
		if temizAd := projeAdiTemizle(manifest.ProjeAd); temizAd != "" {
			_, _ = projeyiDegistir(dataDir, projeID, func(p *Proje) error {
				if yerTutucuAdMi(p.Ad) {
					p.Ad = temizAd
				}
				return nil
			})
		}
	}
	return grupID, projeID, manifest, nesneSayisi, err
}

// uzakUcuKaydet, bir üyeden gelen paketin ucunu ve etiketlerini projeye
// yazar. Dal adı ve uç gönderenin beyanıdır: geçersiz bir dal adı (ör. "/"
// içeren, "peerID/dal" anahtarını bozacak) ya da hash olmayan bir uç alınmaz.
func uzakUcuKaydet(dataDir string, p *Proje, gonderen string, manifest paketManifest) {
	if dalAdiDenetle(manifest.Dal) == nil && reHex64.MatchString(manifest.HeadHash) {
		if p.Uzaklar == nil {
			p.Uzaklar = map[string]string{}
		}
		p.Uzaklar[gonderen+"/"+manifest.Dal] = manifest.HeadHash
	}
	gelenEtiketleriAl(dataDir, p, manifest.Etiketler)
}

// olaylariDizineAlKilitli, gelen olayları projenin kilidi altında dizine ekler.
func olaylariDizineAlKilitli(dataDir, projeID string, olaylar []string) {
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return
	}
	defer birak()
	_ = olaylariDizineEkle(dataDir, projeID, olaylar...)
}
