package eklenti

// acik_klon.go — açık depoların klonlanması. Klonlamak isteyen, deponun
// sahibine ya da bir aynasına katalog kanalında doğrudan bir "klon" isteği
// gönderir; sunan, deponun imzalı katalog kaydını ve kaydın dal ve etiket
// uçlarından ulaşılan kayıt, ağaç ve dosyaları tek bir paket olarak AND'ın
// dosya aktarımıyla gönderir (projeacik-<depo>-<istek>.pack). Paket
// şifresizdir: içeriği zaten herkese açıktır.
//
// Alan taraf paketi yalnızca kendi bekleyen isteğine, istediği eşten
// geliyorsa kabul eder ve içindeki hiçbir şeye güvenmez: kayıt sahibinin
// kimliğiyle imzalı, istenen depoya ait ve bildiğinden eski olmamalı (geri
// alma yok); her nesnenin adı içeriğinin hash'i olmalı; kaydın her ucundan
// ulaşılan bütün nesneler bulunmalı ve dosya yolları güvenli olmalı (.git,
// sürücü adı, ".." yok). Sorunlar, istekler ve sürüm notları gelmez: onlar
// grubundadır.
//
// Klonlayan, kapatmadıkça depoyu başkalarına da sunar (ayna): imzalı bir
// "ayna" kaydı yayınlar ve yalnızca sahibin imzalı kaydındaki uçları sunar.

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/pluginapi"
)

// Katalog iletisinin klon türleri (bkz. katalog_ag.go).
const (
	katalogMsgKlon      = "klon"
	katalogMsgKlonYanit = "klon_yanit"
)

const (
	acikPaketOneki = "projeacik-"
	// uzakKaynak, klonda kaynağın dallarının uzak anahtarındaki addır
	// ("kaynak/<dal>"; bir Peer ID bu biçimde olamaz).
	uzakKaynak = "kaynak"
	// klonAdaySiniri, bir klon için sırayla denenen en çok eştir.
	klonAdaySiniri = 6
	// klonBilinenSiniri, istekte "bende var" denebilecek en çok kayıttır.
	klonBilinenSiniri = 64
	// klonEsAraligi, bir eşin klon isteklerine uyulan en kısa aralıktır;
	// klonEsZamanli aynı anda hazırlanan ya da gönderilen en çok paket,
	// klonKuyrukSiniri sırada bekleyen en çok istektir.
	klonEsAraligi    = 30 * time.Second
	klonEsZamanli    = 2
	klonKuyrukSiniri = 8
	// acikManifestSiniri, paketteki imzalı kaydın (manifest) en büyük boyutudur.
	acikManifestSiniri = 64 << 10
)

// Değişkendir: testler kısaltır.
var (
	// klonCevapSuresi, bir eşin isteğe yanıt vermesi (paketi göndermeye
	// başlaması) için beklenen süredir; dolunca sıradaki eşe geçilir.
	klonCevapSuresi = 45 * time.Second
	// klonAktarimSuresi, kabul edilen bir paketin gelmesi için en çok süredir.
	klonAktarimSuresi = 30 * time.Minute
	// acikPaketSiniri, bir açık depo paketinin açılmış en büyük boyutudur.
	acikPaketSiniri int64 = 4 << 30
)

// Sunanın reddetme nedenleri.
const (
	klonYok    = "yok"    // bu depoyu sunmuyor
	klonMesgul = "mesgul" // şu an çok istek var
	klonEski   = "eski"   // kopyası istenenden eski
)

var reKlonIstek = regexp.MustCompile(`^[0-9a-f]{32}$`)

// KaynakDepo, açık bir depodan klonlanan projenin kaynağıdır (yalnızca
// klonlayanın makinesinde; ağdan gönderilmez).
type KaynakDepo struct {
	Adres   DepoAdresi `json:"adres"`
	Ad      string     `json:"ad"`
	SahipAd string     `json:"sahip_ad,omitempty"`
	// Kayit, alınan en son imzalı kayıttır: ayna olarak bu sunulur.
	Kayit  imzaliKayit `json:"kayit"`
	Sira   uint64      `json:"sira"`
	Alindi time.Time   `json:"alindi"`
	// Ayna, deponun başkalarına da sunulmasıdır; AynaSira, yayınlanan ayna
	// kaydının sırası.
	Ayna     bool   `json:"ayna,omitempty"`
	AynaSira uint64 `json:"ayna_sira,omitempty"`
}

// klonIstegi, bir açık deponun istenmesidir. EnAzSira, isteyenin bildiği
// kaydın sırasıdır (daha eskisi işe yaramaz); Bilinen, isteyende zaten olan
// kayıtlardır (kaynaktan güncellemede yalnızca yenileri gelsin).
type klonIstegi struct {
	ID       string   `json:"id"`
	Sahip    string   `json:"sahip"`
	Depo     string   `json:"depo"`
	EnAzSira uint64   `json:"sira,omitempty"`
	Bilinen  []string `json:"bilinen,omitempty"`
}

func (i klonIstegi) gecerli() bool {
	if !reKlonIstek.MatchString(i.ID) || !peerGecerli(i.Sahip) || !reRastgeleID.MatchString(i.Depo) || len(i.Bilinen) > klonBilinenSiniri {
		return false
	}
	for _, h := range i.Bilinen {
		if !reHex64.MatchString(h) {
			return false
		}
	}
	return true
}

func (i klonIstegi) adres() DepoAdresi { return DepoAdresi{Sahip: i.Sahip, Depo: i.Depo} }

// klonYaniti, sunanın isteği reddetmesidir (başarıda yanıt yerine paket gelir).
type klonYaniti struct {
	ID    string `json:"id"`
	Durum string `json:"durum"`
}

// acikPaketManifesti, açık depo paketinin ilk girdisidir.
type acikPaketManifesti struct {
	Kayit imzaliKayit `json:"kayit"`
	Istek string      `json:"istek"`
}

func acikPaketAdi(depo, istek string) string { return acikPaketOneki + depo + "-" + istek + ".pack" }

// acikPaketAyristir, açık depo paketinin dosya adından depo ve istek
// kimliklerini çıkarır.
func acikPaketAyristir(ad string) (depo, istek string, ok bool) {
	base, ok := strings.CutSuffix(filepath.Base(ad), ".pack")
	if !ok {
		return "", "", false
	}
	if base, ok = strings.CutPrefix(base, acikPaketOneki); !ok {
		return "", "", false
	}
	depo, istek, ok = strings.Cut(base, "-")
	if !ok || !reRastgeleID.MatchString(depo) || !reKlonIstek.MatchString(istek) {
		return "", "", false
	}
	return depo, istek, true
}

func klonIstekKimligi() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// kayitUclari, kaydın dal ve etiket uçlarıdır (sıralı, tekrarsız).
func kayitUclari(k KatalogKaydi) []string {
	var out []string
	for _, h := range k.Dallar {
		out = append(out, h)
	}
	for _, h := range k.Etiketler {
		out = append(out, h)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// acikYolGuvenli, açık bir depodan gelen dosya yolunun çalışma klasörüne
// yazılabileceğidir: göreli olmalı; "..", boş ya da "." parça, sürücü adı ya
// da alternatif veri akışı (":"), ters bölü, denetim karakteri ve ".git"
// klasörü (Windows sondaki nokta ve boşlukları attığı için ".git. " de)
// içermemeli — yoksa klasör sonradan git'le açıldığında kanca çalıştırabilirdi.
func acikYolGuvenli(yol string) bool {
	if len(yol) > 4096 || !gecerliGoreliYol(yol) || strings.ContainsAny(yol, `\:`) {
		return false
	}
	for _, r := range yol {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	for _, parca := range strings.Split(yol, "/") {
		if parca == "" || parca == "." || parca == ".." || strings.EqualFold(strings.TrimRight(parca, ". "), ".git") {
			return false
		}
	}
	return true
}

// ─── Sunan taraf ────────────────────────────────────────────────────────────

// klonKaynagi, isteğe sunulacak projeyi ve imzalı kaydı bulur. Kendi açık
// projende yayın içeriği değiştiyse kayıt önce yeniden imzalanır: istenen hep
// güncel uçlardır (yeni, kataloğa eklenip yayılmalıdır). Sunulamıyorsa durum
// nedenidir.
func klonKaynagi(dataDir, ben, ad string, kat *katalog, ist klonIstegi) (p Proje, h imzaliKayit, yeni *imzaliKayit, durum string) {
	adres := ist.adres()
	var katalogdaki *katalogGirdisi
	if kat != nil {
		if gd, ok := kat.girdi(katalogDepo, ist.Sahip, adres); ok {
			if gd.K.Silindi {
				// Sahibi gizledi: aynalar da artık sunmaz.
				return p, h, nil, klonYok
			}
			katalogdaki = &gd
		}
	}
	if ist.Sahip == ben {
		var err error
		if p, err = projeOku(dataDir, ist.Depo); err != nil || p.Acik == nil || p.Acik.Sahip != ben {
			return p, h, nil, klonYok
		}
		if k, err := depoKaydiIcerigi(dataDir, p, *p.Acik, ad); err == nil && (katalogdaki == nil || icerikOzeti(k) != p.Acik.Ozet) {
			if yh, err := acikDepoYayinla(dataDir, p.ID, ben, *p.Acik, ad); err == nil {
				return p, yh, &yh, ""
			}
		}
		if katalogdaki == nil {
			return p, h, nil, klonYok
		}
		return p, katalogdaki.Ham, nil, ""
	}
	durum = klonYok
	for _, q := range tumProjeler(dataDir) {
		if q.Kaynak == nil || q.Kaynak.Adres != adres || !q.Kaynak.Ayna {
			continue
		}
		if q.Kaynak.Sira < ist.EnAzSira {
			durum = klonEski
			continue
		}
		return q, q.Kaynak.Kayit, nil, ""
	}
	return p, h, nil, durum
}

// acikPaketiHazirla, isteğe yanıt olarak gönderilecek paketi geçici bir
// dosyaya yazar: imzalı kayıt (manifest) ve kaydın uçlarından ulaşılan,
// isteyenin bildiklerinin dışındaki nesneler. Olaylar (sorunlar, istekler)
// girmez.
func acikPaketiHazirla(dataDir, ben, ad string, kat *katalog, ist klonIstegi) (yol string, yeni *imzaliKayit, durum string, err error) {
	p, h, yeni, durum := klonKaynagi(dataDir, ben, ad, kat, ist)
	if durum != "" {
		return "", yeni, durum, nil
	}
	k, err := h.coz(simdi())
	if err != nil {
		return "", yeni, klonYok, nil
	}
	bilinen := map[string]bool{}
	for _, b := range ist.Bilinen {
		if nesneVarMi(dataDir, p.ID, b) {
			maps.Copy(bilinen, atalariTopla(dataDir, p.ID, b))
		}
	}
	manifest, err := json.Marshal(acikPaketManifesti{Kayit: h, Istek: ist.ID})
	if err != nil {
		return "", yeni, "", err
	}
	veri, _, err := paketYazHam(dataDir, p.ID, manifest, kayitUclari(k), bilinen, nil, false)
	if err != nil {
		return "", yeni, klonYok, err
	}
	gecici := gecicilerDizini(dataDir)
	if err := os.MkdirAll(gecici, 0o700); err != nil {
		return "", yeni, "", err
	}
	yol = filepath.Join(gecici, acikPaketAdi(ist.Depo, ist.ID))
	if err := os.WriteFile(yol, veri, 0o600); err != nil {
		return "", yeni, "", err
	}
	return yol, yeni, "", nil
}

// klonTalebi, başka bir eşin sıradaki klon isteğidir.
type klonTalebi struct {
	hedef string
	istek klonIstegi
}

// klonSunulduMsg, bir isteğe paketin hazırlanıp gönderilmesinin sonucudur.
type klonSunulduMsg struct {
	talep klonTalebi
	yeni  *imzaliKayit
	durum string
	err   error
}

func klonSunCmd(c istemci, dataDir, ben, ad string, kat *katalog, t klonTalebi) tea.Cmd {
	return func() tea.Msg {
		yol, yeni, durum, err := acikPaketiHazirla(dataDir, ben, ad, kat, t.istek)
		if durum != "" || err != nil {
			return klonSunulduMsg{talep: t, yeni: yeni, durum: durum, err: err}
		}
		defer os.Remove(yol) //nolint:errcheck
		return klonSunulduMsg{talep: t, yeni: yeni, err: c.SendFile(t.hedef, yol)}
	}
}

// klonSunumlariCmd, sıradaki klon isteklerinden aynı anda sunulabilecek
// kadarını başlatır.
func (m model) klonSunumlariCmd() []tea.Cmd {
	a := m.katAg
	var cmds []tea.Cmd
	for a != nil && a.sunuluyor < klonEsZamanli && len(a.sunumKuyrugu) > 0 {
		t := a.sunumKuyrugu[0]
		a.sunumKuyrugu = a.sunumKuyrugu[1:]
		a.sunuluyor++
		cmds = append(cmds, klonSunCmd(m.client, m.dataDir, m.identity.PeerID, m.identity.Name, m.kat, t))
	}
	return cmds
}

func (m model) klonSunuldu(msg klonSunulduMsg) (tea.Model, tea.Cmd) {
	a := m.katAg
	if a == nil {
		return m, nil
	}
	a.sunuluyor = max(a.sunuluyor-1, 0)
	if msg.yeni != nil {
		_ = m.katalogaYayinla(*msg.yeni)
	}
	if msg.durum != "" {
		a.kuyrugaEkle(msg.talep.hedef, katalogMesajiKodla(katalogMesaji{T: katalogMsgKlonYanit, Yanit: &klonYaniti{ID: msg.talep.istek.ID, Durum: msg.durum}}))
	}
	return m, tea.Batch(append(m.klonSunumlariCmd(), m.katalogKuyrukCmd())...)
}

// ─── İsteyen taraf ──────────────────────────────────────────────────────────

// bekleyenKlon, bu kullanıcının süren bir klonu ya da kaynaktan güncellemesidir.
type bekleyenKlon struct {
	istek klonIstegi
	ad    string
	// adaylar, sırayla denenecek eşlerdir; ilki şu an istenen.
	adaylar []string
	// grupID'ye yeni klon ya da projeID'nin kaynaktan güncellenmesi.
	grupID, projeID string
	ayna            bool
	// deneme, zaman aşımlarının hangi adıma ait olduğudur.
	deneme int
	// aktarim: paket kabul edildi, geliyor; sonrakine: istenen eş reddetti;
	// isleniyor: paket geldi, doğrulanıyor.
	aktarim, sonrakine, isleniyor bool
	// hata, son denemenin neden olmadığıdır.
	hata string
}

func (b *bekleyenKlon) hedef() string {
	if len(b.adaylar) == 0 {
		return ""
	}
	return b.adaylar[0]
}

// klonSuruyor, depo için süren bir klon ya da güncelleme olduğudur.
func (m model) klonSuruyor(a DepoAdresi) (*bekleyenKlon, bool) {
	if m.katAg == nil {
		return nil, false
	}
	for _, b := range m.katAg.klonlar {
		if b.istek.adres() == a {
			return b, true
		}
	}
	return nil, false
}

// klonAdaylari, depoyu isteyebileceğin eşlerdir: önce çevrimiçi olanlar
// (sahibi başta), sonra diğerleri; aynalar karışık sırada (yük dağılsın).
func (m model) klonAdaylari(a DepoAdresi) []string {
	var cevrimici, diger []string
	ekle := func(p string) {
		if p == "" || p == m.identity.PeerID || slices.Contains(cevrimici, p) || slices.Contains(diger, p) {
			return
		}
		if m.cevrimici[p] {
			cevrimici = append(cevrimici, p)
		} else {
			diger = append(diger, p)
		}
	}
	ekle(a.Sahip)
	aynalar := m.kat.aynalar(a)
	karistir(aynalar)
	for _, p := range aynalar {
		ekle(p)
	}
	out := append(cevrimici, diger...)
	return out[:min(len(out), klonAdaySiniri)]
}

// klonuBaslat, bir açık depoyu istemeye başlar: grupID'ye yeni bir klon ya da
// projeID'nin (bir klonun) kaynaktan güncellenmesi.
func (m model) klonuBaslat(adres DepoAdresi, grupID, projeID string, ayna bool) (model, tea.Cmd) {
	a := m.katAg
	if m.kat == nil || a == nil || a.durum != katalogAcik {
		m.notice, m.isErr = cmp.Or(m.klonOncesiEngel(), dil.T("Katalog kanalı kapalı: klonlamak için P2P bağlantısı gerekir.")), true
		return m, nil
	}
	if _, ok := m.klonSuruyor(adres); ok {
		m.notice, m.isErr = dil.T("Bu depo zaten isteniyor; gelince haber vereceğim."), false
		return m, nil
	}
	if adres.Sahip == m.identity.PeerID {
		m.notice, m.isErr = dil.T("Bu depo senin: klonlamana gerek yok."), true
		return m, nil
	}
	o, ok := m.kat.depoOzeti(adres)
	if !ok {
		m.notice, m.isErr = dil.T("Bu depo artık katalogda yok: sahibi gizlemiş olabilir."), true
		return m, nil
	}
	ist := klonIstegi{ID: klonIstekKimligi(), Sahip: adres.Sahip, Depo: adres.Depo, EnAzSira: o.K.Sira}
	if projeID != "" {
		p, err := projeOku(m.dataDir, projeID)
		if err != nil || p.Kaynak == nil {
			m.notice, m.isErr = dil.T("bu proje bir açık depodan klonlanmadı"), true
			return m, nil
		}
		ist.EnAzSira = max(ist.EnAzSira, p.Kaynak.Sira)
		ist.Bilinen = kaynakUclari(p)
	}
	b := &bekleyenKlon{istek: ist, ad: o.K.Ad, adaylar: m.klonAdaylari(adres), grupID: grupID, projeID: projeID, ayna: ayna}
	if len(b.adaylar) == 0 {
		m.notice, m.isErr = dil.T("Bu depoyu sunabilecek kimse yok."), true
		return m, nil
	}
	a.klonlar[ist.ID] = b
	return m.klonIste(b)
}

// kaynakUclari, klonda kaynaktan gelmiş uçlardır (Uzaklar["kaynak/<dal>"]).
func kaynakUclari(p Proje) []string {
	var out []string
	for k, h := range p.Uzaklar {
		if strings.HasPrefix(k, uzakKaynak+"/") && reHex64.MatchString(h) {
			out = append(out, h)
		}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return out[:min(len(out), klonBilinenSiniri)]
}

// klonIste, isteği sıradaki adaya gönderir.
func (m model) klonIste(b *bekleyenKlon) (model, tea.Cmd) {
	b.deneme++
	b.aktarim, b.sonrakine = false, false
	m.katAg.kuyrugaEkle(b.hedef(), katalogMesajiKodla(katalogMesaji{T: katalogMsgKlon, Klon: &b.istek}))
	m.notice, m.isErr = m.klonDurumMetni(b), false
	return m, tea.Batch(m.katalogKuyrukCmd(), klonZamanAsimiCmd(b.istek.ID, b.deneme, klonCevapSuresi))
}

// klonDurumMetni, süren klonun kullanıcıya gösterilen durumudur.
func (m model) klonDurumMetni(b *bekleyenKlon) string {
	switch {
	case b.isleniyor:
		return dil.F("\"%s\" doğrulanıyor…", safe(b.ad))
	case b.aktarim:
		return dil.F("\"%s\" alınıyor…", safe(b.ad))
	case b.hedef() == b.istek.Sahip:
		return dil.F("\"%s\" sahibinden isteniyor…", safe(b.ad))
	}
	return dil.F("\"%s\" bir aynadan isteniyor (%s)…", safe(b.ad), kisaPeer(b.hedef()))
}

// klonSonrakine, istenen eş olmadıysa sıradakine geçer; aday kalmadıysa
// klonu bırakır.
func (m model) klonSonrakine(b *bekleyenKlon) (model, tea.Cmd) {
	b.adaylar = b.adaylar[1:]
	b.aktarim, b.isleniyor = false, false
	if len(b.adaylar) == 0 {
		delete(m.katAg.klonlar, b.istek.ID)
		metin := dil.F("\"%s\" alınamadı: sahibi ve aynaları şu an yanıt vermiyor. Daha sonra yeniden dene.", safe(b.ad))
		if b.hata != "" {
			metin += " (" + b.hata + ")"
		}
		m.notice, m.isErr = metin, true
		return m, nil
	}
	return m.klonIste(b)
}

type klonZamanAsimiMsg struct {
	id     string
	deneme int
}

func klonZamanAsimiCmd(id string, deneme int, sure time.Duration) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(sure)
		return klonZamanAsimiMsg{id: id, deneme: deneme}
	}
}

func (m model) klonZamanAsimi(msg klonZamanAsimiMsg) (tea.Model, tea.Cmd) {
	if m.katAg == nil {
		return m, nil
	}
	b := m.katAg.klonlar[msg.id]
	if b == nil || b.deneme != msg.deneme || b.isleniyor {
		return m, nil
	}
	if b.aktarim {
		b.hata = dil.T("aktarım yarıda kaldı")
	} else {
		b.hata = dil.T("yanıt gelmedi")
	}
	return m.klonSonrakine(b)
}

// klonYanitMetni, sunanın reddetme nedeninin kullanıcıya gösterilen hâlidir.
func klonYanitMetni(durum string) string {
	switch durum {
	case klonMesgul:
		return dil.T("eş meşgul")
	case klonEski:
		return dil.T("eşin kopyası eski")
	}
	return dil.T("eş bu depoyu sunmuyor")
}

// klonIletisiIsle, katalog kanalındaki klon iletilerini işler (bkz.
// katalogIletisiIsle): başkasının isteği sıraya girer, kendi isteğine gelen
// ret işaretlenir (klonlariIlerlet sıradakine geçer).
func (m model) klonIletisiIsle(km katalogMesaji, gonderen string, dogrudan bool, simdi time.Time) {
	a := m.katAg
	if !dogrudan {
		return
	}
	switch km.T {
	case katalogMsgKlon:
		if km.Klon == nil || !km.Klon.gecerli() {
			return
		}
		if son, ok := a.sonKlon[gonderen]; ok && simdi.Sub(son) < klonEsAraligi {
			return
		}
		if len(a.sonKlon) >= katalogEsSiniri {
			clear(a.sonKlon)
		}
		a.sonKlon[gonderen] = simdi
		if len(a.sunumKuyrugu) >= klonKuyrukSiniri {
			a.kuyrugaEkle(gonderen, katalogMesajiKodla(katalogMesaji{T: katalogMsgKlonYanit, Yanit: &klonYaniti{ID: km.Klon.ID, Durum: klonMesgul}}))
			return
		}
		a.sunumKuyrugu = append(a.sunumKuyrugu, klonTalebi{hedef: gonderen, istek: *km.Klon})
	case katalogMsgKlonYanit:
		if km.Yanit == nil {
			return
		}
		if b := a.klonlar[km.Yanit.ID]; b != nil && b.hedef() == gonderen && !b.aktarim && !b.isleniyor {
			b.sonrakine, b.hata = true, klonYanitMetni(km.Yanit.Durum)
		}
	}
}

// klonlariIlerlet, reddedilen klonlarda sıradaki eşe geçer ve sıradaki
// sunumları başlatır.
func (m model) klonlariIlerlet() (model, []tea.Cmd) {
	var cmds []tea.Cmd
	if m.katAg == nil {
		return m, nil
	}
	ids := slices.Sorted(maps.Keys(m.katAg.klonlar))
	for _, id := range ids {
		if b := m.katAg.klonlar[id]; b != nil && b.sonrakine {
			var cmd tea.Cmd
			m, cmd = m.klonSonrakine(b)
			cmds = append(cmds, cmd)
		}
	}
	return m, append(cmds, m.klonSunumlariCmd()...)
}

// klonBekleyeni, gelen bir açık depo paketinin (dosya adı, doğrulanmış
// gönderen) ait olduğu bekleyen klondur; yoksa nil.
func (m model) klonBekleyeni(dosyaAdi, gonderen string) *bekleyenKlon {
	if m.katAg == nil {
		return nil
	}
	depo, id, ok := acikPaketAyristir(dosyaAdi)
	if !ok {
		return nil
	}
	b := m.katAg.klonlar[id]
	if b == nil || b.istek.Depo != depo || b.hedef() != gonderen || b.isleniyor {
		return nil
	}
	return b
}

// acikPaketOnayi, bir açık depo paketinin aktarım isteğidir: yalnızca
// bekleyen bir klona, istenen eşten ve sınırı aşmıyorsa kabul edilir; başka
// her şey sorulmadan reddedilir.
func (m model) acikPaketOnayi(req pluginapi.FileConsentReq) (model, tea.Cmd) {
	b := m.klonBekleyeni(req.Filename, req.SenderID)
	if b == nil || b.aktarim || req.Size > acikPaketSiniri {
		return m, onayCmd(m.client, req.TransferID, false)
	}
	b.aktarim = true
	b.deneme++
	m.notice, m.isErr = m.klonDurumMetni(b), false
	return m, tea.Batch(onayCmd(m.client, req.TransferID, true), klonZamanAsimiCmd(b.istek.ID, b.deneme, klonAktarimSuresi))
}

// klonAlindiMsg, gelen paketin doğrulanıp uygulanmasının sonucudur.
type klonAlindiMsg struct {
	id    string
	sonuc klonSonucu
	// ayna, yeni klonun yayınlanacak ayna kaydıdır.
	ayna *imzaliKayit
	err  error
}

// acikPaketiGeldi, aktarımı biten bir açık depo paketini arka planda
// doğrulamaya gönderir; beklenmeyen paket silinir.
func (m model) acikPaketiGeldi(fm pluginapi.FileMsg) (model, tea.Cmd) {
	b := m.klonBekleyeni(fm.Filename, fm.From)
	if b == nil || !b.aktarim {
		_ = os.Remove(fm.SavePath)
		return m, nil
	}
	b.isleniyor = true
	m.notice, m.isErr = m.klonDurumMetni(b), false
	h := klonHedefi{istek: b.istek, grupID: b.grupID, projeID: b.projeID, enAzSira: b.istek.EnAzSira}
	if gd, ok := m.kat.girdi(katalogDepo, b.istek.Sahip, b.istek.adres()); ok {
		h.enAzSira = max(h.enAzSira, gd.K.Sira)
		h.gizlendi = gd.K.Silindi
	}
	dataDir, ben, ayna, id, yol := m.dataDir, m.identity.PeerID, b.ayna, b.istek.ID, fm.SavePath
	return m, func() tea.Msg {
		defer os.Remove(yol) //nolint:errcheck
		s, err := acikPaketiAl(dataDir, yol, ben, h)
		msg := klonAlindiMsg{id: id, sonuc: s, err: err}
		if err == nil && s.yeni && ayna {
			if ah, err := aynaAyarla(dataDir, s.proje.ID, true); err == nil {
				msg.ayna = &ah
			}
		}
		return msg
	}
}

func (m model) klonAlindi(msg klonAlindiMsg) (tea.Model, tea.Cmd) {
	if m.katAg == nil {
		return m, nil
	}
	b := m.katAg.klonlar[msg.id]
	if b == nil {
		return m, nil
	}
	if msg.err != nil {
		b.hata = describeErr(msg.err)
		var ph klonPaketHatasi
		if errors.As(msg.err, &ph) {
			// Paket kusurlu: başka bir eş denenir.
			return m.klonSonrakine(b)
		}
		delete(m.katAg.klonlar, msg.id)
		m.notice, m.isErr = dil.F("\"%s\" alınamadı: %s", safe(b.ad), b.hata), true
		return m, nil
	}
	delete(m.katAg.klonlar, msg.id)
	if msg.ayna != nil {
		_ = m.katalogaYayinla(*msg.ayna)
	}
	s := msg.sonuc
	m.isErr = false
	switch {
	case s.yeni:
		grupAd := ""
		if g, err := grupOku(m.dataDir, s.proje.GrupID); err == nil {
			grupAd = g.Ad
		}
		m.notice = dil.F("\"%s\" klonlandı: %s grubunda yeni bir proje.", safe(s.proje.Ad), safe(grupAd))
		if m.ekran == ekKesfetDepo || m.ekran == ekKlon || m.ekran == ekKesfet {
			m = m.projeyeGec(s.proje)
		}
	case s.nesne == 0:
		m.notice = dil.F("\"%s\" güncel: kaynakta yeni bir şey yok.", safe(s.proje.Ad))
	default:
		m.notice = dil.F("Kaynaktan %d yeni nesne alındı: kaynağın dallarını Uzak Dallar'dan birleştirebilirsin.", s.nesne)
	}
	etkinID := ""
	if m.aktifProje != nil && m.aktifProje.ID == s.proje.ID {
		etkinID = s.proje.ID
	}
	var yansitCmd tea.Cmd
	m, yansitCmd = m.gelenVeriyiYansit(s.proje.GrupID, etkinID)
	return m, tea.Batch(yansitCmd, m.katalogKuyrukCmd())
}

// projeyeGec, bir projenin panelini açar (grubu da etkin olur).
func (m model) projeyeGec(p Proje) model {
	g, err := grupOku(m.dataDir, p.GrupID)
	if err != nil {
		return m
	}
	m.aktifGrup = &g
	m.projeler = projeleriListele(m.dataDir, g.ID)
	m.projeIdx = max0(slices.IndexFunc(m.projeler, func(q Proje) bool { return q.ID == p.ID }))
	m.aktifProje = &p
	m.projePanelIdx = 0
	m.ozet = nil
	m.web.sekme = ""
	m.ekran = ekProjePaneli
	return m
}

// ─── Paketin alınması ───────────────────────────────────────────────────────

// klonHedefi, gelen paketin beklentisi ve nereye yazılacağıdır.
type klonHedefi struct {
	istek klonIstegi
	// grupID'de yeni bir proje ya da projeID'nin güncellenmesi.
	grupID, projeID string
	// enAzSira, kabul edilecek en eski kayıttır; gizlendi, katalogda sahibin
	// silme kaydı olduğudur.
	enAzSira uint64
	gizlendi bool
}

// klonSonucu, alınan paketin uygulandığı projedir.
type klonSonucu struct {
	proje Proje
	yeni  bool
	nesne int
	kayit KatalogKaydi
}

// klonPaketHatasi, sunan eşin gönderdiği paketin kusurudur: başka bir eş
// denenebilir.
type klonPaketHatasi struct{ error }

func paketHatasi(metin string) error { return klonPaketHatasi{errors.New(metin)} }

// acikPaketiAl, bir açık depo paketini doğrular ve uygular (bkz. dosyanın
// başı). Yeni bir klonda proje yalnızca her şey doğrulanınca oluşur; bir
// hata olursa yarım proje silinir.
func acikPaketiAl(dataDir, yol, ben string, h klonHedefi) (s klonSonucu, err error) {
	f, err := os.Open(yol)
	if err != nil {
		return s, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return s, paketHatasi(dil.T("paket okunamadı"))
	}
	defer gz.Close()
	tr := tar.NewReader(gz)

	// 1. İlk girdi imzalı kayıttır: nesnelerden önce doğrulanır.
	hdr, err := tr.Next()
	if err != nil || hdr.Name != manifestGirdiAdi || hdr.Size <= 0 || hdr.Size > acikManifestSiniri {
		return s, paketHatasi(dil.T("paket okunamadı"))
	}
	ham := make([]byte, hdr.Size)
	if _, err := io.ReadFull(tr, ham); err != nil {
		return s, paketHatasi(dil.T("paket okunamadı"))
	}
	var man acikPaketManifesti
	if json.Unmarshal(ham, &man) != nil || man.Istek != h.istek.ID {
		return s, paketHatasi(dil.T("paket bu isteğe ait değil"))
	}
	k, err := man.Kayit.coz(simdi())
	if err != nil {
		return s, paketHatasi(dil.T("deponun imzalı kaydı doğrulanamadı"))
	}
	if k.Tur != katalogDepo || k.Silindi || k.Sahip != h.istek.Sahip || k.Depo != h.istek.Depo {
		return s, paketHatasi(dil.T("paket bu isteğe ait değil"))
	}
	if h.gizlendi {
		return s, errors.New(dil.T("sahibi depoyu gizlemiş"))
	}
	if k.Sira < h.enAzSira {
		return s, paketHatasi(dil.T("gelen kopya bildiğinden eski"))
	}
	s.kayit = k

	// 2. Hedef proje.
	var p Proje
	if h.projeID != "" {
		if p, err = projeOku(dataDir, h.projeID); err != nil {
			return s, err
		}
		if p.Kaynak == nil || p.Kaynak.Adres != h.istek.adres() {
			return s, errors.New(dil.T("bu proje bir açık depodan klonlanmadı"))
		}
		if k.Sira < p.Kaynak.Sira {
			return s, paketHatasi(dil.T("gelen kopya bildiğinden eski"))
		}
	} else {
		g, gerr := grupOku(dataDir, h.grupID)
		if gerr != nil {
			return s, gerr
		}
		if !g.uyeMi(ben) {
			return s, errors.New(dil.T("bu grubun üyesi değilsin"))
		}
		p = Proje{ID: rastgeleID(), GrupID: g.ID, Ad: klonAdi(dataDir, g.ID, k.Ad), OlusturmaTS: simdi().UTC()}
		s.yeni = true
		// err, fonksiyonun dönüş değeridir: hangi adımda hata olursa olsun
		// yarım proje kalmaz.
		defer func() {
			if err != nil {
				_ = os.RemoveAll(projeKokDizini(dataDir, p.ID))
			}
		}()
		if merr := os.MkdirAll(projeNesneDizini(dataDir, p.ID), 0o700); merr != nil {
			return s, merr
		}
	}

	// 3. Nesneler: adı içeriğinin hash'i olmalı; yalnızca kayıt, ağaç ve
	// dosya alınır (olay, delta ya da bilinmeyen girdi atlanır).
	var toplam int64
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return s, paketHatasi(dil.T("paket okunamadı"))
		}
		if !reHex64.MatchString(hdr.Name) {
			continue
		}
		if hdr.Size < 1 || hdr.Size > maxDosyaBoyutu+1 {
			return s, paketHatasi(dil.T("paket bozuk"))
		}
		if toplam += hdr.Size; toplam > acikPaketSiniri {
			return s, paketHatasi(dil.T("paket çok büyük"))
		}
		data := make([]byte, hdr.Size)
		if _, err := io.ReadFull(tr, data); err != nil {
			return s, paketHatasi(dil.T("paket okunamadı"))
		}
		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != hdr.Name {
			return s, paketHatasi(dil.T("paket bozuk"))
		}
		if tip := data[0]; tip != 'C' && tip != 'T' && tip != 'B' {
			continue
		}
		if !nesneVarMi(dataDir, p.ID, hdr.Name) {
			s.nesne++
		}
		if _, err := nesneYaz(dataDir, p.ID, data[0], data[1:]); err != nil {
			return s, err
		}
	}

	// 4. Bütünlük: kaydın her ucundan ulaşılan her şey bulunmalı.
	if err := kapanisiDogrula(dataDir, p.ID, kayitUclari(k)); err != nil {
		return s, err
	}

	// 5. Proje.
	kaynak := &KaynakDepo{Adres: h.istek.adres(), Ad: k.Ad, SahipAd: k.YazarAd, Kayit: man.Kayit, Sira: k.Sira, Alindi: simdi().UTC()}
	uzaklar := map[string]string{}
	for d, uc := range k.Dallar {
		uzaklar[uzakKaynak+"/"+d] = uc
	}
	etiketler := kaynakEtiketleri(dataDir, p.ID, k)
	if s.yeni {
		p.Dallar = maps.Clone(k.Dallar)
		p.AktifDal = k.Varsayilan
		p.Uzaklar = uzaklar
		p.Etiketler = etiketler
		p.Kaynak = kaynak
		c, err := commitOku(dataDir, p.ID, k.Dallar[k.Varsayilan])
		if err != nil {
			return s, err
		}
		calisma := p.calismaDizini(dataDir)
		if err := os.MkdirAll(calisma, 0o700); err != nil {
			return s, err
		}
		if err := dalaGec(dataDir, p.ID, calisma, "", c.Agac); err != nil {
			return s, err
		}
		if err := projeKaydet(dataDir, p); err != nil {
			return s, err
		}
		s.proje = p
		return s, nil
	}
	s.proje, err = projeyiDegistir(dataDir, p.ID, func(q *Proje) error {
		for anahtar := range q.Uzaklar {
			if strings.HasPrefix(anahtar, uzakKaynak+"/") {
				delete(q.Uzaklar, anahtar)
			}
		}
		if q.Uzaklar == nil {
			q.Uzaklar = map[string]string{}
		}
		maps.Copy(q.Uzaklar, uzaklar)
		gelenEtiketleriAl(dataDir, q, etiketler)
		if q.Kaynak == nil {
			return errors.New(dil.T("bu proje bir açık depodan klonlanmadı"))
		}
		q.Kaynak.Ad, q.Kaynak.SahipAd, q.Kaynak.Kayit, q.Kaynak.Sira, q.Kaynak.Alindi = kaynak.Ad, kaynak.SahipAd, kaynak.Kayit, kaynak.Sira, kaynak.Alindi
		return nil
	})
	return s, err
}

// kapanisiDogrula, uçlardan ulaşılan bütün kayıt, ağaç ve dosyaların yerelde
// bulunduğunu ve ağaçlardaki yolların güvenli olduğunu denetler.
func kapanisiDogrula(dataDir, projeID string, uclar []string) error {
	type is struct {
		hash string
		tip  byte
	}
	var kuyruk []is
	for _, u := range uclar {
		kuyruk = append(kuyruk, is{u, 'C'})
	}
	gorulen := map[string]bool{}
	eksik := 0
	for len(kuyruk) > 0 {
		x := kuyruk[len(kuyruk)-1]
		kuyruk = kuyruk[:len(kuyruk)-1]
		if gorulen[x.hash] {
			continue
		}
		gorulen[x.hash] = true
		if x.tip == 'B' {
			if !nesneVarMi(dataDir, projeID, x.hash) {
				eksik++
			}
			continue
		}
		tip, payload, err := nesneOku(dataDir, projeID, x.hash)
		if err != nil {
			eksik++
			continue
		}
		if tip != x.tip {
			return paketHatasi(dil.T("paket bozuk"))
		}
		switch tip {
		case 'C':
			var c Commit
			if json.Unmarshal(payload, &c) != nil || !reHex64.MatchString(c.Agac) {
				return paketHatasi(dil.T("paket bozuk"))
			}
			kuyruk = append(kuyruk, is{c.Agac, 'T'})
			for _, e := range c.Ebeveynler {
				if !reHex64.MatchString(e) {
					return paketHatasi(dil.T("paket bozuk"))
				}
				kuyruk = append(kuyruk, is{e, 'C'})
			}
		case 'T':
			var t Agac
			if json.Unmarshal(payload, &t) != nil {
				return paketHatasi(dil.T("paket bozuk"))
			}
			for _, g := range t.Girdiler {
				if !acikYolGuvenli(g.Yol) {
					return paketHatasi(fmt.Sprintf(dil.T("depoda güvensiz bir dosya yolu var: %q"), g.Yol))
				}
				if !reHex64.MatchString(g.Hash) {
					return paketHatasi(dil.T("paket bozuk"))
				}
				kuyruk = append(kuyruk, is{g.Hash, 'B'})
			}
		}
	}
	if eksik > 0 {
		return paketHatasi(dil.F("paket eksik: %d nesne yok", eksik))
	}
	return nil
}

// kaynakEtiketleri, kaydın etiketleridir (zamanı etiketlenen kaydınki).
func kaynakEtiketleri(dataDir, projeID string, k KatalogKaydi) map[string]Etiket {
	if len(k.Etiketler) == 0 {
		return nil
	}
	out := map[string]Etiket{}
	for ad, uc := range k.Etiketler {
		if etiketAdiDenetle(ad) != nil {
			continue
		}
		e := Etiket{Kayit: uc}
		if c, err := commitOku(dataDir, projeID, uc); err == nil {
			e.TS = c.TS
		}
		out[ad] = e
	}
	return out
}

// klonAdi, klonun gruptaki adıdır: aynı adlı bir proje varsa sonuna sayı
// eklenir.
func klonAdi(dataDir, grupID, ad string) string {
	ad = cmp.Or(strings.TrimSpace(ad), "proje")
	var adlar []string
	for _, p := range projeleriListele(dataDir, grupID) {
		adlar = append(adlar, p.Ad)
	}
	if !slices.Contains(adlar, ad) {
		return ad
	}
	for i := 2; ; i++ {
		if aday := fmt.Sprintf("%s (%d)", ad, i); !slices.Contains(adlar, aday) {
			return aday
		}
	}
}

// karistir, listeyi yerinde karıştırır.
func karistir(s []string) {
	for i := len(s) - 1; i > 0; i-- {
		var b [1]byte
		_, _ = rand.Read(b[:])
		j := int(b[0]) % (i + 1)
		s[i], s[j] = s[j], s[i]
	}
}

// ─── Ayna ───────────────────────────────────────────────────────────────────

// aynaAyarla, klonun başkalarına sunulmasını açar ya da kapatır; yayılacak
// imzalı ayna kaydını döner.
func aynaAyarla(dataDir, projeID string, acik bool) (imzaliKayit, error) {
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return imzaliKayit{}, err
	}
	if p.Kaynak == nil {
		return imzaliKayit{}, errors.New(dil.T("bu proje bir açık depodan klonlanmadı"))
	}
	h, err := katalogKaydiImzala(KatalogKaydi{Tur: katalogAyna, Sahip: p.Kaynak.Adres.Sahip, Depo: p.Kaynak.Adres.Depo,
		Sira: yeniSira(p.Kaynak.AynaSira), Zaman: simdi().UTC(), Silindi: !acik})
	if err != nil {
		return h, err
	}
	var k KatalogKaydi
	_ = json.Unmarshal([]byte(h.Veri), &k)
	_, err = projeyiDegistir(dataDir, projeID, func(q *Proje) error {
		if q.Kaynak == nil {
			return errors.New(dil.T("bu proje bir açık depodan klonlanmadı"))
		}
		q.Kaynak.Ayna, q.Kaynak.AynaSira = acik, k.Sira
		return nil
	})
	return h, err
}

// aynalar, deponun silinmemiş ayna kayıtlarının yazarlarıdır (sıralı).
func (k *katalog) aynalar(a DepoAdresi) []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []string
	for _, g := range k.kayitlar {
		if g.K.Tur == katalogAyna && !g.K.Silindi && g.K.adres() == a {
			out = append(out, g.K.Yazar)
		}
	}
	sort.Strings(out)
	return out
}

// klonu, depodan bu makinede klonlanmış bir proje varsa odur.
func klonu(dataDir string, a DepoAdresi) (Proje, bool) {
	for _, p := range tumProjeler(dataDir) {
		if p.Kaynak != nil && p.Kaynak.Adres == a {
			return p, true
		}
	}
	return Proje{}, false
}
