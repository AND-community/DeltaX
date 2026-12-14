package eklenti

// bakim.go — depo bakımı: eski (sıkıştırılmamış) nesneleri sıkıştırma (git
// gc), deponun bütünlüğünü doğrulama (git fsck) ve çalışma klasörünün hızlı
// durumu için dosya özeti önbelleği.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

// ─── Sıkıştırma ─────────────────────────────────────────────────────────────

type sikistirmaSonucu struct {
	toplam       int   // depodaki nesne sayısı
	sikistirilan int   // bu çalıştırmada sıkıştırılan
	kazanc       int64 // kazanılan bayt
}

// nesneDosyalari, nesne deposundaki her nesnenin hash'ini ve dosya yolunu
// verir.
func nesneDosyalari(dataDir, projeID string, fn func(hash, yol string) error) error {
	kok := projeNesneDizini(dataDir, projeID)
	return filepath.WalkDir(kok, func(yol string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		hash := filepath.Base(filepath.Dir(yol)) + d.Name()
		if !reHex64.MatchString(hash) {
			return nil // geçici dosya ya da yabancı bir şey
		}
		return fn(hash, yol)
	})
}

// nesneleriSikistir, depodaki sıkıştırılmamış nesneleri sıkıştırır (eski
// DeltaX'lerin yazdıkları). İçeriği hash'iyle uyuşmayan nesneye dokunulmaz.
func nesneleriSikistir(dataDir, projeID string) (sikistirmaSonucu, error) {
	var s sikistirmaSonucu
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return s, err
	}
	defer birak()
	err = nesneDosyalari(dataDir, projeID, func(hash, yol string) error {
		s.toplam++
		veri, err := os.ReadFile(yol)
		if err != nil {
			return err
		}
		if len(veri) == 0 || veri[0] == sikistirilmisNesne || blobHashHam(veri) != hash {
			return nil
		}
		yeni := nesneDosyaBicimi(veri)
		if len(yeni) >= len(veri) {
			return nil
		}
		if err := dosya.AtomikYaz(yol, yeni, 0o600); err != nil {
			return err
		}
		s.sikistirilan++
		s.kazanc += int64(len(veri) - len(yeni))
		return nil
	})
	return s, err
}

// blobHashHam, ham nesnenin (tip baytı dahil) adresidir.
func blobHashHam(full []byte) string {
	if len(full) == 0 {
		return ""
	}
	return blobHashTip(full[0], full[1:])
}

// ─── Doğrulama ──────────────────────────────────────────────────────────────

type dogrulamaSonucu struct {
	nesne    int      // denetlenen nesne sayısı
	sorunlar []string // bozuk ya da eksik nesneler
}

// depoyuDogrula, her nesnenin içeriğinin adıyla (hash) uyuştuğunu ve dalların,
// etiketlerin, uzak uçların, saklananların ve bekleyen işlemin ulaştığı her
// nesnenin depoda bulunduğunu denetler.
func depoyuDogrula(dataDir, projeID string) (dogrulamaSonucu, error) {
	var r dogrulamaSonucu
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return r, err
	}
	bozuk := map[string]bool{}
	err = nesneDosyalari(dataDir, projeID, func(hash, _ string) error {
		r.nesne++
		full, err := nesneHamOku(dataDir, projeID, hash)
		if err != nil || blobHashHam(full) != hash {
			bozuk[hash] = true
			r.sorunlar = append(r.sorunlar, dil.F("bozuk nesne: %s", hash))
		}
		return nil
	})
	if err != nil {
		return r, err
	}

	type is struct{ hash, nereden string }
	var kuyruk []is
	for ad, h := range p.Dallar {
		kuyruk = append(kuyruk, is{h, "⎇ " + ad})
	}
	for ad, e := range p.Etiketler {
		kuyruk = append(kuyruk, is{e.Kayit, dil.T("etiket:") + " " + ad})
	}
	for k, h := range p.Uzaklar {
		kuyruk = append(kuyruk, is{h, k})
	}
	for i, s := range saklananlariOku(dataDir, projeID) {
		kuyruk = append(kuyruk, is{s.Kayit, dil.F("saklanan %d", i)})
	}
	if b, var_ := bekleyenIslemOku(dataDir, projeID); var_ {
		kuyruk = append(kuyruk, is{b.Kayit, islemAdi(b.Tur)})
	}
	for _, h := range olayDizini(dataDir, projeID) {
		kuyruk = append(kuyruk, is{h, dil.T("sorun ve istek olayları")})
		if o, err := olayOku(dataDir, projeID, h); err == nil && (o.Tur == olayIstek || o.Tur == olayGuncelle || o.Tur == olaySurum || o.Tur == olayKapat) && reHex64.MatchString(o.Kayit) {
			kuyruk = append(kuyruk, is{o.Kayit, dil.T("birleştirme isteği") + " " + konuNo(cmp.Or(o.Hedef, h))})
		}
	}
	gorulen := map[string]bool{}
	eksik := func(h, nereden string) {
		r.sorunlar = append(r.sorunlar, dil.F("eksik nesne: %s (%s)", h, nereden))
	}
	for len(kuyruk) > 0 {
		x := kuyruk[0]
		kuyruk = kuyruk[1:]
		if x.hash == "" || gorulen[x.hash] || bozuk[x.hash] {
			continue
		}
		gorulen[x.hash] = true
		if !nesneVarMi(dataDir, projeID, x.hash) {
			eksik(x.hash, x.nereden)
			continue
		}
		tip, payload, err := nesneOku(dataDir, projeID, x.hash)
		if err != nil {
			continue // bozuk: yukarıda sayıldı
		}
		switch tip {
		case 'C':
			var c Commit
			if json.Unmarshal(payload, &c) != nil {
				continue
			}
			nereden := kisaHash(x.hash)
			kuyruk = append(kuyruk, is{c.Agac, nereden})
			for _, e := range c.Ebeveynler {
				kuyruk = append(kuyruk, is{e, nereden})
			}
		case 'T':
			var a Agac
			if json.Unmarshal(payload, &a) != nil {
				continue
			}
			for _, g := range a.Girdiler {
				if !gorulen[g.Hash] && !bozuk[g.Hash] && !nesneVarMi(dataDir, projeID, g.Hash) {
					gorulen[g.Hash] = true
					eksik(g.Hash, g.Yol)
				}
			}
		}
	}
	sort.Strings(r.sorunlar)
	return r, nil
}

// ─── Durum önbelleği ────────────────────────────────────────────────────────
//
// Değişiklikleri bulmak için her dosyanın içeriğini hash'lemek gerekir; büyük
// bir proje klasöründe bu her durum sorgusunda bütün dosyaları okumak demektir.
// Önbellek her dosyanın boyutunu, değiştirilme zamanını ve hash'ini saklar:
// boyutu ve zamanı değişmemiş dosya yeniden okunmaz. Zamanı çok yeni olan
// (son iki saniye) dosya önbelleğe alınmaz: aynı zaman damgası içinde yeniden
// yazılırsa değişikliği kaçırılmasın (git'in "racy clean" sorunu).

// dosyaOkumaSayaci, hash'lemek için okunan dosya sayısıdır (testler için;
// durum arka planda eşzamanlı hesaplanabildiği için atomiktir).
var dosyaOkumaSayaci atomic.Int64

const onbellekGuvenlikPayi = 2 * time.Second

type onbellekGirdisi struct {
	Boyut int64  `json:"b"`
	Zaman int64  `json:"z"`
	Hash  string `json:"h"`
}

func onbellekYolu(dataDir, projeID string) string {
	return filepath.Join(projeKokDizini(dataDir, projeID), "DURUM_ONBELLEK.json")
}

// durumOnbellegi, bir taramanın önbelleğidir; dataDir boşsa önbellek kullanılmaz.
type durumOnbellegi struct {
	dataDir, projeID string
	eski, yeni       map[string]onbellekGirdisi
	degisti          bool
}

func onbellekAc(dataDir, projeID string) *durumOnbellegi {
	o := &durumOnbellegi{dataDir: dataDir, projeID: projeID, eski: map[string]onbellekGirdisi{}, yeni: map[string]onbellekGirdisi{}}
	if dataDir == "" {
		return o
	}
	if data, err := os.ReadFile(onbellekYolu(dataDir, projeID)); err == nil {
		_ = json.Unmarshal(data, &o.eski)
	}
	return o
}

// hash, dosyanın önbellekteki hash'idir (boyutu ve zamanı değişmediyse).
func (o *durumOnbellegi) hash(d taranan) (string, bool) {
	g, ok := o.eski[d.rel]
	if !ok || g.Boyut != d.boyut || g.Zaman != d.zaman.UnixNano() {
		return "", false
	}
	return g.Hash, true
}

// kaydet, dosyanın hash'ini (zamanı yeterince eskiyse) önbelleğe yazar.
func (o *durumOnbellegi) kaydet(d taranan, hash string) {
	if time.Since(d.zaman) < onbellekGuvenlikPayi {
		o.degisti = true // yeni dosya önbellekte kalmasın
		return
	}
	g := onbellekGirdisi{Boyut: d.boyut, Zaman: d.zaman.UnixNano(), Hash: hash}
	o.yeni[d.rel] = g
	if o.eski[d.rel] != g {
		o.degisti = true
	}
}

// kapat, önbelleği (taramada görülen dosyalarla) diske yazar.
func (o *durumOnbellegi) kapat() {
	if o.dataDir == "" || (!o.degisti && len(o.yeni) == len(o.eski)) {
		return
	}
	if data, err := json.Marshal(o.yeni); err == nil {
		_ = dosya.AtomikYaz(onbellekYolu(o.dataDir, o.projeID), data, 0o600)
	}
}

// dosyaHashi, taranan dosyanın blob hash'idir; önbellekte yoksa okunur. veri,
// dosya okunduysa içeriğidir (okunmadıysa nil).
func (o *durumOnbellegi) dosyaHashi(d taranan) (hash string, veri []byte, err error) {
	if h, ok := o.hash(d); ok {
		o.kaydet(d, h)
		return h, nil, nil
	}
	veri, err = os.ReadFile(d.tam)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", d.rel, err)
	}
	dosyaOkumaSayaci.Add(1)
	h := blobHash(veri)
	o.kaydet(d, h)
	return h, veri, nil
}
