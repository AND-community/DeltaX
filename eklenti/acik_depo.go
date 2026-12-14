package eklenti

// acik_depo.go — bir projenin herkese açık katalogda yayınlanması. Grubun
// kurucusu ya da bir yöneticisi projeyi açar; kayıt onun kimliğiyle
// imzalanır (sahip odur). Kayıt projenin dallarının ve etiketlerinin
// uçlarını taşır: kodu kimin sunduğundan bağımsız olarak, klonlayan alacağı
// geçmişin sahibin yayınladığı geçmiş olduğunu doğrular. Dallar değiştikçe
// sahibin DeltaX'i kaydı kendiliğinden yeniden imzalayıp yayar; gizlemek bir
// mezar taşı yayınlar. Sorunlar ve çekme istekleri grupta kalır.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// AcikDepo, projenin katalogdaki yayınıdır; yalnızca yayınlayanın
// makinesinde tutulur (proje meta'sı ağa gitmez).
type AcikDepo struct {
	Sahip    string    `json:"sahip"`
	Aciklama string    `json:"aciklama,omitempty"`
	Konular  []string  `json:"konular,omitempty"`
	Sira     uint64    `json:"sira"`
	Ozet     string    `json:"ozet,omitempty"`
	Zaman    time.Time `json:"zaman"`
}

// acikKonulariAyristir, virgül ya da boşlukla ayrılmış konuları ayrıştırır:
// küçük harf, harf-rakam-tire, en çok 8.
func acikKonulariAyristir(s string) ([]string, error) {
	var out []string
	for _, k := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		if !reKatalogKonusu.MatchString(k) {
			return nil, errors.New(dil.F("%q geçerli bir konu değil: küçük harf, rakam ve tire kullan (en çok 24 karakter)", k))
		}
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	if len(out) > 8 {
		return nil, errors.New(dil.T("en çok 8 konu eklenebilir"))
	}
	return out, nil
}

// acikAciklamaDenetle, depo açıklamasını tek satıra indirip denetler.
func acikAciklamaDenetle(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if !katalogMetniGecerli(s, 280) {
		return "", errors.New(dil.T("açıklama en çok 280 karakter olabilir ve görünmez karakter içeremez"))
	}
	return s, nil
}

// katalogAdi, proje adının katalogda gösterilecek hâlidir.
func katalogAdi(ad string) string {
	ad = strings.Map(func(r rune) rune {
		if gorunmezKarakter(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(ad))
	if r := []rune(ad); len(r) > 64 {
		ad = string(r[:64])
	}
	if strings.TrimSpace(ad) == "" {
		ad = "proje"
	}
	return ad
}

// dilUzantilari, dosya uzantısından deponun dilinin adıdır (özel ad;
// çevrilmez). Belge ve veri biçimleri sayılmaz.
var dilUzantilari = map[string]string{
	".go": "Go", ".py": "Python", ".js": "JavaScript", ".mjs": "JavaScript", ".jsx": "JavaScript",
	".ts": "TypeScript", ".tsx": "TypeScript", ".rs": "Rust", ".c": "C", ".h": "C", ".cc": "C++",
	".cpp": "C++", ".hpp": "C++", ".cs": "C#", ".java": "Java", ".kt": "Kotlin", ".swift": "Swift",
	".m": "Objective-C", ".php": "PHP", ".rb": "Ruby", ".lua": "Lua", ".dart": "Dart", ".scala": "Scala",
	".hs": "Haskell", ".ex": "Elixir", ".exs": "Elixir", ".erl": "Erlang", ".clj": "Clojure", ".zig": "Zig",
	".nim": "Nim", ".r": "R", ".jl": "Julia", ".sh": "Shell", ".bash": "Shell", ".ps1": "PowerShell",
	".sql": "SQL", ".html": "HTML", ".css": "CSS", ".scss": "CSS", ".vue": "Vue", ".svelte": "Svelte",
}

// depoDili, ağaçta en çok yer tutan dildir (boyuta göre).
func depoDili(agac Agac) string {
	boyutlar := map[string]int64{}
	for _, g := range agac.Girdiler {
		if d, ok := dilUzantilari[strings.ToLower(path.Ext(g.Yol))]; ok {
			boyutlar[d] += max(g.Boyut, 1)
		}
	}
	enIyi, enBuyuk := "", int64(0)
	for d, b := range boyutlar {
		if b > enBuyuk || (b == enBuyuk && d < enIyi) {
			enIyi, enBuyuk = d, b
		}
	}
	return enIyi
}

// depoKaydiIcerigi, projenin katalog kaydının içeriğidir (sıra, zaman ve
// imza hariç).
func depoKaydiIcerigi(dataDir string, p Proje, a AcikDepo, yazarAd string) (KatalogKaydi, error) {
	k := KatalogKaydi{Tur: katalogDepo, YazarAd: katalogAdiKisalt(yazarAd), Depo: p.ID, Ad: katalogAdi(p.Ad),
		Aciklama: a.Aciklama, Konular: a.Konular, Dallar: map[string]string{}}
	if p.Kaynak != nil {
		// Bir klonun yayını, kaynağına bağlı bir çataldır (fork).
		kaynak := p.Kaynak.Adres
		k.Kaynak = &kaynak
	}
	type dal struct {
		ad string
		ts time.Time
	}
	var dallar []dal
	for ad, uc := range p.Dallar {
		if uc == "" || dalAdiDenetle(ad) != nil {
			continue
		}
		c, err := commitOku(dataDir, p.ID, uc)
		if err != nil {
			return k, err
		}
		dallar = append(dallar, dal{ad, c.TS})
		if c.TS.After(k.SonKayit) {
			k.SonKayit = c.TS.UTC()
		}
	}
	if len(dallar) == 0 {
		return k, errors.New(dil.T("önce en az bir kayıt (commit) oluşturmalısın"))
	}
	switch {
	case p.Dallar["ana"] != "":
		k.Varsayilan = "ana"
	case p.Dallar[p.AktifDal] != "":
		k.Varsayilan = p.AktifDal
	default:
		k.Varsayilan = slices.MinFunc(dallar, func(x, y dal) int { return strings.Compare(x.ad, y.ad) }).ad
	}
	sort.Slice(dallar, func(i, j int) bool {
		if dallar[i].ad == k.Varsayilan || dallar[j].ad == k.Varsayilan {
			return dallar[i].ad == k.Varsayilan
		}
		return dallar[i].ts.After(dallar[j].ts)
	})
	for _, d := range dallar[:min(len(dallar), katalogDalSiniri)] {
		k.Dallar[d.ad] = p.Dallar[d.ad]
	}
	type etiket struct {
		ad string
		e  Etiket
	}
	var etiketler []etiket
	for ad, e := range p.Etiketler {
		if etiketAdiDenetle(ad) == nil && reHex64.MatchString(e.Kayit) {
			etiketler = append(etiketler, etiket{ad, e})
		}
	}
	sort.Slice(etiketler, func(i, j int) bool { return etiketler[i].e.TS.After(etiketler[j].e.TS) })
	if len(etiketler) > 0 {
		k.Etiketler = map[string]string{}
		for _, e := range etiketler[:min(len(etiketler), katalogEtiketMax)] {
			k.Etiketler[e.ad] = e.e.Kayit
		}
	}
	if c, err := commitOku(dataDir, p.ID, k.Dallar[k.Varsayilan]); err == nil {
		if agac, err := agacOku(dataDir, p.ID, c.Agac); err == nil {
			k.Dil = depoDili(agac)
		}
	}
	return k, nil
}

// katalogAdiKisalt, kişi adının katalogdaki hâlidir (en çok 64 harf).
func katalogAdiKisalt(ad string) string {
	ad = katalogAdi(ad)
	if ad == "proje" {
		return ""
	}
	return ad
}

// icerikOzeti, kaydın sıra ve zaman dışındaki içeriğinin özetidir: değişince
// kayıt yeniden yayınlanır.
func icerikOzeti(k KatalogKaydi) string {
	k.Sira, k.Zaman = 0, time.Time{}
	b, _ := json.Marshal(k)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

// yeniSira, kaydın bir sonraki sırasıdır: öncekinden büyük, zamana bağlı.
func yeniSira(onceki uint64) uint64 {
	return max(onceki+1, uint64(simdi().UnixMilli()))
}

// acikYetkisi, kullanıcının grubun bir projesini açıp gizleyebilmesidir.
func acikYetkisi(g Grup, ben string) error {
	if !g.yetkiliMi(ben) {
		return errors.New(dil.T("Yalnızca grubun kurucusu ya da bir yöneticisi bir projeyi herkese açabilir ya da gizleyebilir."))
	}
	return nil
}

// baskasininYayini, projenin grubun başka bir üyesince yayınlanmış (gizlenmemiş)
// kaydıdır: aynı proje iki kez yayınlanmaz.
func baskasininYayini(k *katalog, g Grup, p Proje, ben string) (KatalogKaydi, bool) {
	if k == nil {
		return KatalogKaydi{}, false
	}
	for _, u := range g.Uyeler {
		if u.PeerID == ben {
			continue
		}
		if gd, ok := k.girdi(katalogDepo, u.PeerID, DepoAdresi{Sahip: u.PeerID, Depo: p.ID}); ok && !gd.K.Silindi {
			return gd.K, true
		}
	}
	return KatalogKaydi{}, false
}

// acikDepoYayinla, projeyi a'daki açıklama ve konularla yayınlar (ya da
// yayınını günceller): kaydı imzalar ve projeye yazar. Dönen kayıt kataloğa
// eklenip yayılmalıdır (bkz. katalogaYayinla). ben, imzalayanın Peer
// ID'sidir: grubun kurucusu ya da bir yöneticisi olmalıdır.
func acikDepoYayinla(dataDir, projeID, ben string, a AcikDepo, yazarAd string) (imzaliKayit, error) {
	p, err := acikProjesi(dataDir, projeID, ben)
	if err != nil {
		return imzaliKayit{}, err
	}
	if p.Acik != nil {
		a.Sira = max(a.Sira, p.Acik.Sira)
	}
	k, err := depoKaydiIcerigi(dataDir, p, a, yazarAd)
	if err != nil {
		return imzaliKayit{}, err
	}
	ozet := icerikOzeti(k)
	k.Sira, k.Zaman = yeniSira(a.Sira), simdi().UTC()
	h, err := katalogKaydiImzala(k)
	if err != nil {
		return imzaliKayit{}, err
	}
	var imzali KatalogKaydi
	_ = json.Unmarshal([]byte(h.Veri), &imzali)
	_, err = projeyiDegistir(dataDir, projeID, func(q *Proje) error {
		q.Acik = &AcikDepo{Sahip: imzali.Sahip, Aciklama: a.Aciklama, Konular: a.Konular, Sira: imzali.Sira, Ozet: ozet, Zaman: imzali.Zaman}
		return nil
	})
	return h, err
}

// acikDepoGizle, projenin yayınını kaldırır: mezar taşı imzalanır, projenin
// açık işareti silinir. Daha önce klonlananlar klonlayanlarda kalır.
func acikDepoGizle(dataDir, projeID, ben string) (imzaliKayit, error) {
	p, err := acikProjesi(dataDir, projeID, ben)
	if err != nil {
		return imzaliKayit{}, err
	}
	if p.Acik == nil {
		return imzaliKayit{}, errors.New(dil.T("proje herkese açık değil"))
	}
	h, err := katalogKaydiImzala(KatalogKaydi{Tur: katalogDepo, Depo: p.ID, Sira: yeniSira(p.Acik.Sira), Zaman: simdi().UTC(), Silindi: true})
	if err != nil {
		return imzaliKayit{}, err
	}
	_, err = projeyiDegistir(dataDir, projeID, func(q *Proje) error {
		q.Acik = nil
		return nil
	})
	return h, err
}

// acikProjesi, projeyi okur ve ben'in onu açıp gizleme yetkisini denetler;
// yayını başkası yaptıysa (proje bu makinede başka bir sahiple açıksa)
// reddeder.
func acikProjesi(dataDir, projeID, ben string) (Proje, error) {
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return p, err
	}
	g, err := grupOku(dataDir, p.GrupID)
	if err != nil {
		return p, err
	}
	if err := acikYetkisi(g, ben); err != nil {
		return p, err
	}
	if p.Acik != nil && p.Acik.Sahip != ben {
		return p, errors.New(dil.T("bu projenin yayını başka bir kimliğe ait"))
	}
	return p, nil
}

// ─── Kendiliğinden güncelleme ───────────────────────────────────────────────

// acikDepolarMsg, değişen açık projelerin yeniden imzalanan kayıtlarıdır.
type acikDepolarMsg struct {
	kayitlar []imzaliKayit
}

// acikDepolariDenetleCmd, sahibi olduğun açık projelerden içeriği (dallar,
// etiketler, ad…) son yayından beri değişenleri yeniden imzalar.
func (m model) acikDepolariDenetleCmd() tea.Cmd {
	if m.katAg == nil || m.katAg.denetleniyor {
		return nil
	}
	m.katAg.denetleniyor = true
	dataDir, ben, ad := m.dataDir, m.identity.PeerID, m.identity.Name
	return func() tea.Msg {
		var out []imzaliKayit
		for _, g := range gruplariListele(dataDir) {
			for _, p := range projeleriListele(dataDir, g.ID) {
				if p.Acik == nil || p.Acik.Sahip != ben {
					continue
				}
				k, err := depoKaydiIcerigi(dataDir, p, *p.Acik, ad)
				if err != nil || icerikOzeti(k) == p.Acik.Ozet {
					continue
				}
				if h, err := acikDepoYayinla(dataDir, p.ID, ben, *p.Acik, ad); err == nil {
					out = append(out, h)
				}
			}
		}
		return acikDepolarMsg{kayitlar: out}
	}
}

func (m model) acikDepolarYayinlandi(msg acikDepolarMsg) (tea.Model, tea.Cmd) {
	if m.katAg != nil {
		m.katAg.denetleniyor = false
	}
	for _, h := range msg.kayitlar {
		_ = m.katalogaYayinla(h)
	}
	if len(msg.kayitlar) > 0 && m.aktifProje != nil {
		m = m.projeyiTazele()
	}
	return m, m.katalogKuyrukCmd()
}
