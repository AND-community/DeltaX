package eklenti

// sifreli_ayna.go — şifreli ayna (zero-knowledge seed): grubun sırrını hiç
// bilmeden şifreli paketlerini saklayan ve çevrimdışıyken gelen üyelere
// ileten düğüm.
//
// Gruplar arası eşitleme iki üyenin aynı anda açık olmasını ister (bkz.
// sync.go). Şifreli ayna bu boşluğu doldurur: bir grubun kurucusu ya da bir
// yöneticisi, sürekli açık duran bir DeltaX'i (kendi sunucusu, bir
// arkadaşının bilgisayarı) gruba ayna olarak ekler. Üyeler gönderdikleri
// paketleri aynaya da bırakır, sonradan açılan üye eksiklerini aynadan alır.
//
// Ayna içerik göremez: paketler üyenin makinesinde grup anahtarıyla
// (AES-256-GCM) şifrelenir; aynaya ne grup anahtarı ne de anahtardan türeyen
// bir değer gider. Ayna yalnızca şunları bilir: grubun kimliği ve adı,
// üyelerin Peer ID'leri ve adları, paketlerin boyutu, zamanı ve yükleyeni.
// Proje adları, dallar, kayıtlar, dosyalar, sorunlar paketin şifreli içinde
// durur. Ayna paketleri değiştiremez (GCM doğrulaması), yalnızca saklamayı
// bırakabilir ya da eski bir paketi yeniden sunabilir; alan üye, aynı
// üyenin aynı dalı için kendi gördüğünden eski bir ucu almaz.
//
// Denetim iletileri AND'ın eklenti P2P kanalında (katalog kanalı, yalnızca
// doğrudan) gider: gönderenin kimliği AND'ın imzasıyla doğrulanır. Paketler
// ve demetler AND'ın dosya aktarımıyla gider; ayna yalnızca grubun güncel
// üyelerinden yükleme kabul eder ve yalnızca onlara sunar, üye de yalnızca
// grubunun aynasından ve kendi istediği bir demeti kabul eder.

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
	"github.com/lucian95511/and/pluginapi"
)

// Denetim iletilerinin türleri (katalogMesaji.T).
const (
	saIste    = "sa_iste"    // yetkili → ayna: grubu barındır
	saYanit   = "sa_yanit"   // ayna → yetkili: kabul ya da ret
	saUyeler  = "sa_uyeler"  // yetkili → ayna: güncel üye listesi
	saBirak   = "sa_birak"   // yetkili → ayna: barındırmayı bırak; ayna → yetkili: bıraktım
	saSifirla = "sa_sifirla" // yetkili → ayna: saklananları sil, yeni nesil başlat
	saCek     = "sa_cek"     // üye → ayna: imlecimden sonrakileri gönder
	saDurum   = "sa_durum"   // ayna → üye: gönderecek bir şey yok ya da durum
)

// sAynaTuruMu, iletinin şifreli aynaya ait olduğudur.
func sAynaTuruMu(t string) bool { return strings.HasPrefix(t, "sa_") }

// Ayna durumları (sAynaMesaji.Durum ve saBaglanti.Durum).
const (
	saDurumYok    = "yok"    // ayna bu grubu barındırmıyor ya da isteyen üye değil
	saDurumDolu   = "dolu"   // ayna grubun alanını doldurdu
	saDurumMesgul = "mesgul" // ayna şu an başkasına sunuyor; sonra yeniden dene
)

// Sınırlar.
const (
	saKotaVarsayilan    = int64(2) << 30 // grup başına saklanan en çok bayt
	saPaketSiniri       = int64(1) << 30 // tek yükleme
	saDemetSiniri       = int64(64) << 20
	saDemetPaketSiniri  = 500
	saDemetAlimSiniri   = int64(4) << 30
	saBaslikSiniri      = 4 << 20
	saPaketBaslikSiniri = 64 << 10
	saPaketSayiSiniri   = 20000
	saIstekSiniri       = 20
	saIstekOmru         = 7 * 24 * time.Hour
	saUyeSiniri         = 500
	saAdSiniri          = 80
	saEsZamanliSunum    = 2
	saEnKucukSifreli    = 28 // GCM nonce + etiket
)

// Değişkendir: testler kısaltır.
var (
	saCekAraligi    = 5 * time.Minute  // bir aynadan kendiliğinden çekme aralığı
	saYanitBekleme  = 10 * time.Minute // istenen demetin gelmesi beklenen süre
	saSunumAraligi  = 10 * time.Second // aynanın aynı üyeye iki sunumu arası
	saIstekAraligi  = time.Minute      // aynı eşten iki barındırma isteği arası
	saUyeYenileme   = 6 * time.Hour    // yetkilinin üye listesini yeniden göndermesi
	saErisimSuresi  = 3 * time.Minute  // son yanıttan sonra ayna ulaşılabilir sayılır
	saZamanlayiciAz = 30 * time.Second // zamanlayıcı olayları arası en kısa süre
	saMesgulBekleme = 20 * time.Second // ayna meşgulken yeniden isteme süresi
	saYokBekleme    = time.Hour        // "barındırmıyor" diyen aynaya yeniden sorma
)

// Dosya adları: aynaya-<grup>-<rastgele>.pack (üye → ayna) ve
// aynadan-<grup>-<rastgele>.pack (ayna → üye).
const (
	saYuklemeOneki = "aynaya-"
	saDemetOneki   = "aynadan-"
)

func saDosyaAdi(onek, grupID string) string { return onek + grupID + "-" + rastgeleID() + ".pack" }

// saDosyaAyristir, adın verilen önekle bir şifreli ayna dosyası olup
// olmadığını ve grubunu söyler.
func saDosyaAyristir(ad, onek string) (grupID string, ok bool) {
	ad = filepath.Base(ad)
	if !strings.HasPrefix(ad, onek) || !strings.HasSuffix(ad, ".pack") {
		return "", false
	}
	parca := strings.Split(strings.TrimSuffix(strings.TrimPrefix(ad, onek), ".pack"), "-")
	if len(parca) != 2 || !reRastgeleID.MatchString(parca[0]) || !reRastgeleID.MatchString(parca[1]) {
		return "", false
	}
	return parca[0], true
}

// ─── İleti ──────────────────────────────────────────────────────────────────

// sAynaMesaji, şifreli ayna denetim iletisinin gövdesidir (katalogMesaji.SA).
// Hiçbir zaman grup anahtarı taşımaz.
type sAynaMesaji struct {
	Grup       string   `json:"g"`
	Ad         string   `json:"ad,omitempty"`
	Kurucu     string   `json:"kurucu,omitempty"`
	Yetkililer []string `json:"yetkililer,omitempty"`
	Uyeler     []Uye    `json:"uyeler,omitempty"`
	Kabul      bool     `json:"kabul,omitempty"`
	Nesil      string   `json:"nesil,omitempty"`
	Sonra      uint64   `json:"sonra,omitempty"`
	Son        uint64   `json:"son,omitempty"`
	Kullanilan int64    `json:"kullanilan,omitempty"`
	Kota       int64    `json:"kota,omitempty"`
	Durum      string   `json:"durum,omitempty"`
}

func saIletisi(tur string, sa sAynaMesaji) []byte {
	return katalogMesajiKodla(katalogMesaji{T: tur, SA: &sa})
}

// saUyeListesi, aynaya gidecek üye listesidir: yalnızca ad ve Peer ID.
func saUyeListesi(g Grup) []Uye {
	out := make([]Uye, 0, len(g.Uyeler))
	for _, u := range g.Uyeler {
		out = append(out, Uye{Ad: u.Ad, PeerID: u.PeerID})
	}
	return out
}

// saYetkilileri, grubun kurucusu ve yöneticileridir.
func saYetkilileri(g Grup) []string {
	out := []string{g.KurucuPeer}
	for _, y := range g.Yoneticiler {
		if !slices.Contains(out, y.PeerID) {
			out = append(out, y.PeerID)
		}
	}
	return out
}

// saAdTemizle, ağdan gelen bir adı kısaltır ve kontrol karakterlerinden arındırır.
func saAdTemizle(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || gorunmezKarakter(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if utf8.RuneCountInString(s) > saAdSiniri {
		s = string([]rune(s)[:saAdSiniri])
	}
	return s
}

// saUyeleriTemizle, ağdan gelen üye listesini doğrular: geçerli ve tekil
// Peer ID'ler, kısaltılmış adlar.
func saUyeleriTemizle(uyeler []Uye) []Uye {
	var out []Uye
	for _, u := range uyeler {
		if len(out) >= saUyeSiniri || !pluginapi.GecerliPeerID(u.PeerID) || slices.ContainsFunc(out, func(v Uye) bool { return v.PeerID == u.PeerID }) {
			continue
		}
		out = append(out, Uye{Ad: saAdTemizle(u.Ad), PeerID: u.PeerID})
	}
	return out
}

func saPeerleriTemizle(peerler []string) []string {
	var out []string
	for _, p := range peerler {
		if len(out) < saUyeSiniri && pluginapi.GecerliPeerID(p) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// ─── Şifreli paket ──────────────────────────────────────────────────────────

// saPaketBasligi, aynaya yüklenen paketin şifreli içindeki başlıktır: aynanın
// göremediği proje kimliği ve adı ile yükleyenin kendi beyanı.
type saPaketBasligi struct {
	Proje    string    `json:"proje"`
	Ad       string    `json:"ad,omitempty"`
	Yukleyen string    `json:"yukleyen"`
	Zaman    time.Time `json:"zaman"`
}

const (
	saPaketBuyusu = "DXSAP1\n"
	saDemetBuyusu = "DXSAD1\n"
)

// saCerceve, büyü + 4 baytlık uzunluk + JSON başlık + gövde biçimidir.
func saCerceve(buyu string, baslik any, govde []byte) ([]byte, error) {
	b, err := json.Marshal(baslik)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(buyu)+4+len(b)+len(govde))
	out = append(out, buyu...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(b)))
	out = append(out, b...)
	return append(out, govde...), nil
}

// saBaslikOku, r'den büyüyü ve en çok sinir baytlık JSON başlığı okur.
func saBaslikOku(r io.Reader, buyu string, sinir int, baslik any) error {
	bas := make([]byte, len(buyu)+4)
	if _, err := io.ReadFull(r, bas); err != nil || string(bas[:len(buyu)]) != buyu {
		return errors.New(dil.T("şifreli ayna dosyası bozuk"))
	}
	n := binary.BigEndian.Uint32(bas[len(buyu):])
	if n == 0 || n > uint32(sinir) {
		return errors.New(dil.T("şifreli ayna dosyası bozuk"))
	}
	veri := make([]byte, n)
	if _, err := io.ReadFull(r, veri); err != nil || json.Unmarshal(veri, baslik) != nil {
		return errors.New(dil.T("şifreli ayna dosyası bozuk"))
	}
	return nil
}

func saPaketKodla(b saPaketBasligi, tar []byte) ([]byte, error) {
	return saCerceve(saPaketBuyusu, b, tar)
}

func saPaketCoz(veri []byte) (saPaketBasligi, []byte, error) {
	var b saPaketBasligi
	r := bytes.NewReader(veri)
	if err := saBaslikOku(r, saPaketBuyusu, saPaketBaslikSiniri, &b); err != nil {
		return b, nil, err
	}
	return b, veri[len(veri)-r.Len():], nil
}

// ─── Barındırılan grup (aynanın tarafı) ─────────────────────────────────────

// aynaPaketi, aynada saklanan bir paketin dizin kaydıdır.
type aynaPaketi struct {
	Seq      uint64    `json:"seq"`
	Boyut    int64     `json:"boyut"`
	Yukleyen string    `json:"yukleyen"`
	Zaman    time.Time `json:"zaman"`
}

// barindirilanGrup, bu düğümün ayna olarak tuttuğu bir gruptur.
type barindirilanGrup struct {
	Grup        string       `json:"grup"`
	Ad          string       `json:"ad"`
	Isteyen     string       `json:"isteyen"`
	Kurucu      string       `json:"kurucu"`
	Yetkililer  []string     `json:"yetkililer"`
	Uyeler      []Uye        `json:"uyeler"`
	Nesil       string       `json:"nesil"`
	Son         uint64       `json:"son"`
	Kullanilan  int64        `json:"kullanilan"`
	Kota        int64        `json:"kota"`
	Kabul       time.Time    `json:"kabul"`
	SonEtkinlik time.Time    `json:"son_etkinlik,omitzero"`
	Paketler    []aynaPaketi `json:"paketler,omitempty"`
}

func (b barindirilanGrup) uyeMi(peer string) bool {
	return slices.ContainsFunc(b.Uyeler, func(u Uye) bool { return u.PeerID == peer })
}

func (b barindirilanGrup) yetkiliMi(peer string) bool {
	return peer != "" && (peer == b.Kurucu || slices.Contains(b.Yetkililer, peer))
}

func (b barindirilanGrup) durumIletisi() sAynaMesaji {
	d := sAynaMesaji{Grup: b.Grup, Nesil: b.Nesil, Son: b.Son, Kullanilan: b.Kullanilan, Kota: b.Kota}
	if b.Kullanilan >= b.Kota {
		d.Durum = saDurumDolu
	}
	return d
}

func saKok(dataDir string) string { return filepath.Join(kokDizin(dataDir), "sifreli_ayna") }
func barindirmaDizini(dataDir, grupID string) string {
	return filepath.Join(saKok(dataDir), "barindirilan", grupID)
}
func barindirmaDurumYolu(dataDir, grupID string) string {
	return filepath.Join(barindirmaDizini(dataDir, grupID), "durum.json")
}
func aynaPaketYolu(dataDir, grupID string, seq uint64) string {
	return filepath.Join(barindirmaDizini(dataDir, grupID), strconv.FormatUint(seq, 10)+".pack")
}

func barindirilanOku(dataDir, grupID string) (barindirilanGrup, error) {
	var b barindirilanGrup
	if !reRastgeleID.MatchString(grupID) {
		return b, os.ErrNotExist
	}
	veri, err := os.ReadFile(barindirmaDurumYolu(dataDir, grupID))
	if err != nil {
		return b, err
	}
	if err := json.Unmarshal(veri, &b); err != nil || b.Grup != grupID {
		return b, errors.New(dil.T("şifreli ayna dosyası bozuk"))
	}
	return b, nil
}

func barindirilanKaydet(dataDir string, b barindirilanGrup) error {
	if err := os.MkdirAll(barindirmaDizini(dataDir, b.Grup), 0o700); err != nil {
		return err
	}
	veri, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(barindirmaDurumYolu(dataDir, b.Grup), veri, 0o600)
}

// barindirilanlar, bu düğümün barındırdığı gruplardır (ada göre).
func barindirilanlar(dataDir string) []barindirilanGrup {
	girdiler, err := os.ReadDir(filepath.Join(saKok(dataDir), "barindirilan"))
	if err != nil {
		return nil
	}
	var out []barindirilanGrup
	for _, g := range girdiler {
		if b, err := barindirilanOku(dataDir, g.Name()); err == nil {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Ad) < strings.ToLower(out[j].Ad) })
	return out
}

// barindirmayiBaslat, kabul edilen bir isteğin grubunu barındırmaya başlar.
func barindirmayiBaslat(dataDir string, ist aynaIstegi, simdi time.Time) (barindirilanGrup, error) {
	if b, err := barindirilanOku(dataDir, ist.Grup); err == nil {
		return b, nil // zaten barındırılıyor: saklananlar korunur
	}
	b := barindirilanGrup{Grup: ist.Grup, Ad: ist.Ad, Isteyen: ist.Isteyen, Kurucu: ist.Kurucu, Yetkililer: ist.Yetkililer,
		Uyeler: ist.Uyeler, Nesil: rastgeleID(), Kota: saKotaVarsayilan, Kabul: simdi}
	return b, barindirilanKaydet(dataDir, b)
}

// barindirmayiBirak, grubun aynada saklanan her şeyini siler.
func barindirmayiBirak(dataDir, grupID string) error {
	if !reRastgeleID.MatchString(grupID) {
		return os.ErrNotExist
	}
	return os.RemoveAll(barindirmaDizini(dataDir, grupID))
}

// barindirmayiSifirla, saklanan paketleri siler ve yeni bir nesil başlatır:
// üyeler imleçlerini sıfırlar ve bildiklerini yeniden yükler.
func barindirmayiSifirla(dataDir, grupID string) (barindirilanGrup, error) {
	b, err := barindirilanOku(dataDir, grupID)
	if err != nil {
		return b, err
	}
	for _, p := range b.Paketler {
		_ = os.Remove(aynaPaketYolu(dataDir, grupID, p.Seq))
	}
	b.Paketler, b.Son, b.Kullanilan, b.Nesil = nil, 0, 0, rastgeleID()
	return b, barindirilanKaydet(dataDir, b)
}

// aynayaYuklemeKabulMu, bir üyenin yükleme isteğinin alınıp alınmayacağıdır
// (sorulmaz: yalnızca grubun üyesinden ve alan varsa).
func aynayaYuklemeKabulMu(dataDir, dosyaAdi, gonderen string, boyut int64) bool {
	grupID, ok := saDosyaAyristir(dosyaAdi, saYuklemeOneki)
	if !ok {
		return false
	}
	b, err := barindirilanOku(dataDir, grupID)
	if err != nil || !b.uyeMi(gonderen) || len(b.Paketler) >= saPaketSayiSiniri {
		return false
	}
	return boyut >= saEnKucukSifreli && boyut <= saPaketSiniri && b.Kullanilan+boyut <= b.Kota
}

// aynaPaketiEkle, bir üyenin yüklediği şifreli paketi grubun günlüğüne
// ekler. Dosya taşınır (olmazsa kopyalanır); kaynak her durumda silinir.
func aynaPaketiEkle(dataDir, dosyaYolu, gonderen string, simdi time.Time) (barindirilanGrup, aynaPaketi, error) {
	defer os.Remove(dosyaYolu) //nolint:errcheck
	var pk aynaPaketi
	grupID, ok := saDosyaAyristir(dosyaYolu, saYuklemeOneki)
	if !ok {
		return barindirilanGrup{}, pk, errors.New(dil.T("şifreli ayna dosyası bozuk"))
	}
	b, err := barindirilanOku(dataDir, grupID)
	if err != nil {
		return b, pk, err
	}
	if !b.uyeMi(gonderen) {
		return b, pk, errors.New(dil.T("gönderen bu grubun üyesi değil"))
	}
	bilgi, err := os.Stat(dosyaYolu)
	if err != nil {
		return b, pk, err
	}
	boyut := bilgi.Size()
	if boyut < saEnKucukSifreli || boyut > saPaketSiniri || b.Kullanilan+boyut > b.Kota || len(b.Paketler) >= saPaketSayiSiniri {
		return b, pk, errors.New(dil.T("aynada yer yok"))
	}
	pk = aynaPaketi{Seq: b.Son + 1, Boyut: boyut, Yukleyen: gonderen, Zaman: simdi.UTC()}
	hedef := aynaPaketYolu(dataDir, grupID, pk.Seq)
	if err := os.Rename(dosyaYolu, hedef); err != nil {
		if err := dosyaKopyala(dosyaYolu, hedef); err != nil {
			return b, pk, err
		}
	}
	b.Son, b.Kullanilan, b.SonEtkinlik = pk.Seq, b.Kullanilan+boyut, simdi.UTC()
	b.Paketler = append(b.Paketler, pk)
	if err := barindirilanKaydet(dataDir, b); err != nil {
		_ = os.Remove(hedef)
		return b, pk, err
	}
	return b, pk, nil
}

func dosyaKopyala(kaynak, hedef string) error {
	k, err := os.Open(kaynak)
	if err != nil {
		return err
	}
	defer k.Close()
	h, err := os.OpenFile(hedef, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(h, k); err != nil {
		h.Close()
		_ = os.Remove(hedef)
		return err
	}
	return h.Close()
}

// ─── Demet (aynadan üyeye) ──────────────────────────────────────────────────

// saDemetBasligi, aynanın bir üyeye gönderdiği paket demetinin başlığıdır.
// Aynanın beyanıdır: üye her paketi grup anahtarıyla doğrular.
type saDemetBasligi struct {
	Grup     string       `json:"grup"`
	Nesil    string       `json:"nesil"`
	Son      uint64       `json:"son"`
	Devam    bool         `json:"devam,omitempty"`
	Paketler []aynaPaketi `json:"paketler"`
}

// saDemetSec, imleçten sonraki paketlerden bir demete girecekleri seçer:
// en az bir, en çok saDemetPaketSiniri paket ve saDemetSiniri bayt.
func saDemetSec(paketler []aynaPaketi, sonra uint64) (secilen []aynaPaketi, devam bool) {
	var toplam int64
	for _, p := range paketler {
		if p.Seq <= sonra {
			continue
		}
		if len(secilen) > 0 && (len(secilen) >= saDemetPaketSiniri || toplam+p.Boyut > saDemetSiniri) {
			return secilen, true
		}
		secilen = append(secilen, p)
		toplam += p.Boyut
	}
	return secilen, false
}

// aynaDemetiYaz, barındırılan grubun imleçten sonraki paketlerini bir demet
// dosyasına yazar. Yazılacak paket yoksa yol boş döner. Diskte bulunamayan
// ya da boyutu tutmayan paket atlanır.
func aynaDemetiYaz(dataDir string, b barindirilanGrup, sonra uint64) (yol string, n int, err error) {
	secilen, devam := saDemetSec(b.Paketler, sonra)
	var gecerli []aynaPaketi
	for _, p := range secilen {
		if bilgi, err := os.Stat(aynaPaketYolu(dataDir, b.Grup, p.Seq)); err == nil && bilgi.Size() == p.Boyut {
			gecerli = append(gecerli, p)
		}
	}
	if len(gecerli) == 0 {
		return "", 0, nil
	}
	baslik := saDemetBasligi{Grup: b.Grup, Nesil: b.Nesil, Son: b.Son, Devam: devam, Paketler: gecerli}
	bas, err := saCerceve(saDemetBuyusu, baslik, nil)
	if err != nil {
		return "", 0, err
	}
	gecici := gecicilerDizini(dataDir)
	if err := os.MkdirAll(gecici, 0o700); err != nil {
		return "", 0, err
	}
	yol = filepath.Join(gecici, saDosyaAdi(saDemetOneki, b.Grup))
	f, err := os.OpenFile(yol, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", 0, err
	}
	w := bufio.NewWriter(f)
	err = func() error {
		if _, err := w.Write(bas); err != nil {
			return err
		}
		for _, p := range gecerli {
			k, err := os.Open(aynaPaketYolu(dataDir, b.Grup, p.Seq))
			if err != nil {
				return err
			}
			yazilan, err := io.Copy(w, io.LimitReader(k, p.Boyut))
			k.Close()
			if err != nil {
				return err
			}
			if yazilan != p.Boyut {
				return errors.New(dil.T("şifreli ayna dosyası bozuk"))
			}
		}
		return w.Flush()
	}()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(yol)
		return "", 0, err
	}
	return yol, len(gecerli), nil
}

// ─── Gelen barındırma istekleri (aynanın tarafı) ────────────────────────────

// aynaIstegi, bir grubun yetkilisinden gelen ve henüz yanıtlanmamış
// barındırma isteğidir.
type aynaIstegi struct {
	Grup       string    `json:"grup"`
	Ad         string    `json:"ad"`
	Isteyen    string    `json:"isteyen"`
	IsteyenAd  string    `json:"isteyen_ad,omitempty"`
	Kurucu     string    `json:"kurucu"`
	Yetkililer []string  `json:"yetkililer"`
	Uyeler     []Uye     `json:"uyeler"`
	Zaman      time.Time `json:"zaman"`
}

func aynaIstekleriYolu(dataDir string) string {
	return filepath.Join(saKok(dataDir), "gelen_istekler.json")
}

// aynaIstekleriOku, süresi dolmamış gelen istekleri okur.
func aynaIstekleriOku(dataDir string, simdi time.Time) []aynaIstegi {
	veri, err := os.ReadFile(aynaIstekleriYolu(dataDir))
	if err != nil {
		return nil
	}
	var hepsi, out []aynaIstegi
	if json.Unmarshal(veri, &hepsi) != nil {
		return nil
	}
	for _, i := range hepsi {
		if simdi.Sub(i.Zaman) < saIstekOmru {
			out = append(out, i)
		}
	}
	return out
}

func aynaIstekleriKaydet(dataDir string, istekler []aynaIstegi) error {
	if err := os.MkdirAll(saKok(dataDir), 0o700); err != nil {
		return err
	}
	veri, err := json.Marshal(istekler)
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(aynaIstekleriYolu(dataDir), veri, 0o600)
}

// ─── Üyenin aynalarla bağlantısı ────────────────────────────────────────────

// saBaglanti, bu üyenin bir grubun bir aynasıyla ilgili bildikleridir.
type saBaglanti struct {
	// Nesil, aynanın saklama dönemidir; değişirse ayna boşalmıştır: imleç
	// sıfırlanır, bilinenler yeniden yüklenir.
	Nesil string `json:"nesil,omitempty"`
	// Imlec, aynadan alınan son paketin sırasıdır.
	Imlec      uint64    `json:"imlec,omitempty"`
	Son        uint64    `json:"son,omitempty"`
	SonCek     time.Time `json:"son_cek,omitzero"`
	SonYanit   time.Time `json:"son_yanit,omitzero"`
	SonAlim    time.Time `json:"son_alim,omitzero"`
	SonYukleme time.Time `json:"son_yukleme,omitzero"`
	Kullanilan int64     `json:"kullanilan,omitempty"`
	Kota       int64     `json:"kota,omitempty"`
	Durum      string    `json:"durum,omitempty"`
	Hata       string    `json:"hata,omitempty"`
	// Bekleyen, aynaya henüz bırakılamamış gönderimlerdir ("projeID/dal").
	Bekleyen []string `json:"bekleyen,omitempty"`
}

// saIstemci, üyenin şifreli ayna durumudur (diske yazılır).
type saIstemci struct {
	// Baglantilar: "grupID/aynaPeer" → bağlantı.
	Baglantilar map[string]*saBaglanti `json:"baglantilar,omitempty"`
	// Istekler: yetkilinin gönderdiği, yanıt bekleyen barındırma istekleri
	// ("grupID/aynaPeer" → gönderilme zamanı).
	Istekler map[string]time.Time `json:"istekler,omitempty"`
}

func saIstemciYolu(dataDir string) string { return filepath.Join(saKok(dataDir), "baglantilar.json") }

func saIstemciOku(dataDir string) saIstemci {
	s := saIstemci{Baglantilar: map[string]*saBaglanti{}, Istekler: map[string]time.Time{}}
	if veri, err := os.ReadFile(saIstemciYolu(dataDir)); err == nil {
		_ = json.Unmarshal(veri, &s)
	}
	if s.Baglantilar == nil {
		s.Baglantilar = map[string]*saBaglanti{}
	}
	if s.Istekler == nil {
		s.Istekler = map[string]time.Time{}
	}
	return s
}

func (s saIstemci) kaydet(dataDir string) {
	if dataDir == "" {
		return
	}
	if err := os.MkdirAll(saKok(dataDir), 0o700); err != nil {
		return
	}
	if veri, err := json.Marshal(s); err == nil {
		_ = dosya.AtomikYaz(saIstemciYolu(dataDir), veri, 0o600)
	}
}

func saAnahtar(grupID, ayna string) string { return grupID + "/" + ayna }

// baglanti, grubun aynasıyla bağlantıdır (yoksa oluşturulur).
func (s saIstemci) baglanti(grupID, ayna string) *saBaglanti {
	k := saAnahtar(grupID, ayna)
	b := s.Baglantilar[k]
	if b == nil {
		b = &saBaglanti{}
		s.Baglantilar[k] = b
	}
	return b
}

// bekleyenEkle, aynaya bırakılamayan bir gönderimi sıraya koyar.
func (b *saBaglanti) bekleyenEkle(projeID, dal string) {
	k := projeID + "/" + dal
	if !slices.Contains(b.Bekleyen, k) && len(b.Bekleyen) < 200 {
		b.Bekleyen = append(b.Bekleyen, k)
	}
}

// ─── Aynaya yükleme ve aynadan alma (üyenin tarafı) ─────────────────────────

var errAynaGuncel = errors.New("ayna güncel")

// aynaPaketiHazirla, projenin dal ucunu (dal boşsa yalnızca olayları) aynada
// olmayanlarla birlikte şifreli bir ayna paketine koyar. Gidecek bir şey
// yoksa errAynaGuncel döner. Dönen bilgiler, gönderim başarılı olunca
// aynaGonderildi'ye verilir.
func aynaPaketiHazirla(dataDir string, g Grup, p Proje, ayna, dal, ben string, simdi time.Time) (sifreli []byte, nesne int, kokler []string, head string, olaySayisi int, err error) {
	if dal != "" {
		head = p.Dallar[dal]
	}
	olaylar := olayDizini(dataDir, p.ID)
	olayBasi := min(p.GonderilenOlay[ayna], len(olaylar))
	bilinen := uyeninBildikleri(dataDir, p, ayna)
	if head != "" && bilinen[head] {
		head = "" // dal ucu zaten aynada
	}
	if head == "" && olayBasi == len(olaylar) {
		return nil, 0, nil, "", len(olaylar), errAynaGuncel
	}
	for _, k := range olayKayitlari(dataDir, p.ID, olaylar[olayBasi:]) {
		if !bilinen[k] && !slices.Contains(kokler, k) {
			kokler = append(kokler, k)
		}
	}
	if head != "" {
		for _, k := range acikIstekUclari(dataDir, p.ID, g) {
			if !bilinen[k] && !slices.Contains(kokler, k) {
				kokler = append(kokler, k)
			}
		}
	}
	manifest := paketManifest{HeadHash: head}
	if head != "" {
		manifest.Dal = dal
		manifest.Etiketler = gonderilecekEtiketler(dataDir, p, head)
	}
	// Delta yok: farklı üyeler farklı anlarda alır, taban her zaman elde
	// olmayabilir.
	tar, nesne, err := paketYap(dataDir, p.ID, manifest, bilinen, kokler, olaylar[olayBasi:], false)
	if err != nil {
		return nil, 0, nil, "", 0, err
	}
	if nesne == 0 {
		return nil, 0, nil, head, len(olaylar), errAynaGuncel
	}
	duz, err := saPaketKodla(saPaketBasligi{Proje: p.ID, Ad: p.Ad, Yukleyen: ben, Zaman: simdi.UTC()}, tar)
	if err != nil {
		return nil, 0, nil, "", 0, err
	}
	sifreli, err = sirliSifrele(g.Sir, duz)
	if err != nil {
		return nil, 0, nil, "", 0, err
	}
	if int64(len(sifreli)) > saPaketSiniri {
		return nil, 0, nil, "", 0, errors.New(dil.T("paket şifreli ayna için çok büyük"))
	}
	return sifreli, nesne, kokler, head, len(olaylar), nil
}

// aynaGonderildi, aynaya bırakılan paketin içeriğini projeye işler: sonraki
// yüklemeler yalnızca yenileri gönderir.
func aynaGonderildi(dataDir, projeID, ayna, dal, head string, kokler []string, olaySayisi int) {
	_, _ = projeyiDegistir(dataDir, projeID, func(q *Proje) error {
		if q.Gonderilen == nil {
			q.Gonderilen = map[string]string{}
		}
		if head != "" {
			q.Gonderilen[ayna+"/"+dal] = head
		}
		for _, k := range kokler {
			q.Gonderilen[ayna+"/#"+k] = k
		}
		if q.GonderilenOlay == nil {
			q.GonderilenOlay = map[string]int{}
		}
		q.GonderilenOlay[ayna] = max(q.GonderilenOlay[ayna], olaySayisi)
		return nil
	})
}

// aynayaYukle, aynaPaketiHazirla'nın paketini aynaya dosya olarak gönderir.
func aynayaYukle(c istemci, dataDir string, g Grup, projeID, ayna, dal, ben string, simdi time.Time) (int, error) {
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return 0, err
	}
	sifreli, nesne, kokler, head, olaySayisi, err := aynaPaketiHazirla(dataDir, g, p, ayna, dal, ben, simdi)
	if err != nil {
		return 0, err
	}
	gecici := gecicilerDizini(dataDir)
	if err := os.MkdirAll(gecici, 0o700); err != nil {
		return 0, err
	}
	yol := filepath.Join(gecici, saDosyaAdi(saYuklemeOneki, g.ID))
	if err := os.WriteFile(yol, sifreli, 0o600); err != nil {
		return 0, err
	}
	defer os.Remove(yol) //nolint:errcheck
	if err := c.SendFile(ayna, yol); err != nil {
		return 0, err
	}
	aynaGonderildi(dataDir, projeID, ayna, dal, head, kokler, olaySayisi)
	return nesne, nil
}

// saAlim, bir demetin uygulanmasının özetidir.
type saAlim struct {
	paket, nesne, olay, hatali int
	imlec                      uint64
	son                        uint64
	nesil                      string
	devam                      bool
	sifirlandi                 bool
	yeniden                    []string // nesil değişince yeniden bırakılacak dallar
	projeler                   []string
	olaylar                    map[string][]string
	uclar                      []string // "yükleyen/dal" (bildirim için)
}

// aynaDemetiniUygula, aynadan gelen bir demetin paketlerini sırayla çözer ve
// uygular. Her paket grup anahtarıyla doğrulanır; çözülemeyen, başka bir
// grubun projesine yazmak isteyen ya da yükleyeni tutmayan paket atlanır.
// Nesil değiştiyse bağlantı önce sıfırlanır (sifirlandi). imlec, en son
// işlenen paketin sırasıdır (atlananlar dahil: aynı paket yeniden istenmez).
func aynaDemetiniUygula(dataDir string, g Grup, ayna, ben, yol string, bag saBaglanti) (saAlim, error) {
	var a saAlim
	f, err := os.Open(yol)
	if err != nil {
		return a, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var bas saDemetBasligi
	if err := saBaslikOku(r, saDemetBuyusu, saBaslikSiniri, &bas); err != nil {
		return a, err
	}
	if bas.Grup != g.ID || bas.Nesil == "" || len(bas.Paketler) == 0 {
		return a, errors.New(dil.T("şifreli ayna dosyası bozuk"))
	}
	a.nesil, a.son, a.devam, a.imlec = bas.Nesil, bas.Son, bas.Devam, bag.Imlec
	if bag.Nesil != bas.Nesil {
		a.sifirlandi, a.imlec = bag.Nesil != "", 0
		if a.sifirlandi {
			a.yeniden = aynaBildiklerininSifirla(dataDir, g.ID, ayna)
		}
	}
	a.olaylar = map[string][]string{}
	onceki := a.imlec
	for _, pk := range bas.Paketler {
		if pk.Seq <= onceki || pk.Boyut < saEnKucukSifreli || pk.Boyut > saPaketSiniri {
			return a, errors.New(dil.T("şifreli ayna dosyası bozuk"))
		}
		onceki = pk.Seq
		veri := make([]byte, pk.Boyut)
		if _, err := io.ReadFull(r, veri); err != nil {
			return a, errors.New(dil.T("şifreli ayna dosyası bozuk"))
		}
		a.imlec = pk.Seq
		if err := aynaPaketiniUygula(dataDir, g, ayna, ben, pk, veri, &a); err != nil {
			a.hatali++
			continue
		}
		a.paket++
	}
	return a, nil
}

// aynaPaketiniUygula, demetteki tek bir paketi doğrulayıp uygular.
func aynaPaketiniUygula(dataDir string, g Grup, ayna, ben string, pk aynaPaketi, sifreli []byte, a *saAlim) error {
	duz, err := sirliCoz(g.Sir, sifreli)
	if err != nil {
		return err
	}
	bas, tar, err := saPaketCoz(duz)
	if err != nil {
		return err
	}
	// Yükleyen, paketin şifreli içinde yükleyenin kendi beyanıdır; aynanın
	// (dosya aktarımıyla doğrulanmış) kaydıyla aynı ve grubun üyesi olmalıdır.
	if bas.Yukleyen != pk.Yukleyen || !g.uyeMi(bas.Yukleyen) || !reRastgeleID.MatchString(bas.Proje) {
		return errors.New(dil.T("şifreli ayna dosyası bozuk"))
	}
	if p, err := projeOku(dataDir, bas.Proje); err == nil {
		if p.GrupID != g.ID {
			return errors.New(dil.T("şifreli ayna dosyası bozuk"))
		}
	} else if os.IsNotExist(err) {
		if err := projeIskeletiKur(dataDir, g.ID, bas.Proje, saAdTemizle(bas.Ad)); err != nil {
			return err
		}
	} else {
		return err
	}
	olayOnce := len(olayDizini(dataDir, bas.Proje))
	manifest, n, err := paketUygula(dataDir, bas.Proje, tar)
	if err != nil {
		return err
	}
	olaySonra := len(olayDizini(dataDir, bas.Proje))
	a.nesne += n
	a.olay += manifest.AlinanOlay
	if manifest.AlinanOlay > 0 {
		a.olaylar[bas.Proje] = append(a.olaylar[bas.Proje], manifest.AlinanOlaylar...)
	}
	if !slices.Contains(a.projeler, bas.Proje) {
		a.projeler = append(a.projeler, bas.Proje)
	}
	_, err = projeyiDegistir(dataDir, bas.Proje, func(p *Proje) error {
		if p.Gonderilen == nil {
			p.Gonderilen = map[string]string{}
		}
		if p.GonderilenOlay == nil {
			p.GonderilenOlay = map[string]int{}
		}
		// Aynadan gelen olaylar aynada zaten var: hepsini daha önce
		// bıraktıysak yenileri de bırakılmış sayılır.
		if p.GonderilenOlay[ayna] >= olayOnce {
			p.GonderilenOlay[ayna] = olaySonra
		}
		if !reHex64.MatchString(manifest.HeadHash) || dalAdiDenetle(manifest.Dal) != nil {
			return nil
		}
		// Paketin ucu artık aynada bilinir.
		p.Gonderilen[ayna+"/~"+bas.Yukleyen+"/"+manifest.Dal] = manifest.HeadHash
		if bas.Yukleyen == ben {
			return nil
		}
		anahtar := bas.Yukleyen + "/" + manifest.Dal
		if !bas.Zaman.After(p.AynaZamanlari[anahtar]) {
			return nil // eski ya da yeniden sunulmuş bir uç: alınmaz
		}
		if p.AynaZamanlari == nil {
			p.AynaZamanlari = map[string]time.Time{}
		}
		p.AynaZamanlari[anahtar] = bas.Zaman
		uzakUcuKaydet(dataDir, p, bas.Yukleyen, manifest)
		if !slices.Contains(a.uclar, anahtar) {
			a.uclar = append(a.uclar, anahtar)
		}
		return nil
	})
	return err
}

// projeIskeletiKur, bu düğümde olmayan bir projenin boş kaydını açar.
func projeIskeletiKur(dataDir, grupID, projeID, ad string) error {
	if ad == "" {
		ad = dil.T("(alınan proje)")
	}
	if err := os.MkdirAll(projeCalismaDizini(dataDir, projeID), 0o700); err != nil {
		return err
	}
	p := Proje{ID: projeID, GrupID: grupID, Ad: ad, OlusturmaTS: time.Now().UTC(), Dallar: map[string]string{}, AktifDal: "ana"}
	return projeKaydet(dataDir, p)
}

// aynaBildiklerininSifirla, grubun projelerinde aynaya gönderildiği bilinen
// her şeyi unutur (aynanın nesli değişti: saklananlar silindi ya da ayna
// gruptan çıkarıldı). Daha önce aynaya bırakılmış dalları ("projeID/dal")
// döner: yeniden bırakılsınlar diye.
func aynaBildiklerininSifirla(dataDir, grupID, ayna string) []string {
	var yeniden []string
	for _, p := range projeleriListele(dataDir, grupID) {
		_, _ = projeyiDegistir(dataDir, p.ID, func(q *Proje) error {
			for k := range q.Gonderilen {
				dal, ok := strings.CutPrefix(k, ayna+"/")
				if !ok {
					continue
				}
				if dalAdiDenetle(dal) == nil {
					yeniden = append(yeniden, q.ID+"/"+dal)
				}
				delete(q.Gonderilen, k)
			}
			delete(q.GonderilenOlay, ayna)
			return nil
		})
	}
	sort.Strings(yeniden)
	return yeniden
}

// saDurumMetni, bağlantının kullanıcıya gösterilen durumudur.
func saDurumMetni(b *saBaglanti, cevrimici bool) (string, string) {
	switch {
	case b == nil:
		return dil.T("henüz eşitlenmedi"), "soluk"
	case b.Durum == saDurumYok:
		return dil.T("bu grubu barındırmıyor"), "hata"
	case b.Durum == saDurumDolu:
		return dil.T("dolu"), "uyari"
	case b.Hata != "":
		return b.Hata, "hata"
	case !cevrimici:
		return dil.T("çevrimdışı"), "soluk"
	case b.SonAlim.IsZero() && b.SonYanit.IsZero():
		return dil.T("henüz eşitlenmedi"), "soluk"
	}
	return dil.T("eşitlendi"), "iyi"
}

// saKullanimMetni, aynanın grup için kullandığı alanın özetidir.
func saKullanimMetni(kullanilan, kota int64) string {
	if kota <= 0 {
		return boyutYaz(kullanilan)
	}
	return fmt.Sprintf("%s / %s", boyutYaz(kullanilan), boyutYaz(kota))
}
