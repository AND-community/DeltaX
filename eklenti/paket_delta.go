package eklenti

// paket_delta.go — büyük depolar için artımlı paket aktarımı:
//
//   - Sınır: karşı tarafın bildiği ve gönderilen kayıtlara ebeveyn olan
//     kayıtların ağaçları ve dosyaları pakete girmez (karşı tarafta zaten
//     vardır); yalnızca yeni ve değişen nesneler gider.
//   - Delta: değişen bir dosya, karşı tarafın bildiği eski sürümüne (sınır
//     kaydında aynı yoldaki dosya) göre delta olarak gider (bkz. delta.go).
//     Delta yalnızca "delta" yeteneğini bildiren üyelere gönderilir; eski
//     sürümler tam nesne almaya devam eder.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

// deltaEki, paketteki bir delta girdisinin adının sonekidir: "<hash>.delta".
// Girdi, tabanın hash'i (64 karakter) ve ardından deltadır. Eski sürümler bu
// adı tanımaz ve atlar; bu yüzden yalnızca deltayı okuyabilen üyelere gider.
const deltaEki = ".delta"

// deltaEnKucuk ve deltaEnBuyuk, delta denenen nesne boyutunun sınırlarıdır:
// küçük dosyalarda kazanç yoktur, çok büyüklerinde bellek ve süre artar.
const (
	deltaEnKucuk = 256
	deltaEnBuyuk = 64 << 20
)

// yetenekDelta, paketteki delta girdilerini okuyabilen sürümlerin push/pull
// mesajlarında bildirdiği yetenektir.
const yetenekDelta = "delta"

// deltaxYetenekleri, bu sürümün push/pull mesajlarında bildirdiği yeteneklerdir.
var deltaxYetenekleri = []string{yetenekDelta}

// ─── Sınır ──────────────────────────────────────────────────────────────────

// paketSiniri, karşı tarafta olduğu bilinen kayıtların içeriğidir: ağaç ve
// dosya hash'leri (pakete girmez) ve delta tabanı olarak yol → dosya hash'i.
type paketSiniri struct {
	nesneler map[string]bool
	tabanlar map[string]string
}

// paketSiniriBul, köklerden (gönderilecek uç ve ek kökler) ebeveynlere
// yürüyüp bilinen kümesine ilk değdiği kayıtları bulur ve onların ağaçlarını
// toplar. Okunamayan kayıtlar atlanır (asıl tarama onları hata olarak bildirir).
func paketSiniriBul(dataDir, projeID string, kokler []string, bilinen map[string]bool) paketSiniri {
	s := paketSiniri{nesneler: map[string]bool{}, tabanlar: map[string]string{}}
	if len(bilinen) == 0 {
		return s
	}
	var sinir []string
	gorulen := map[string]bool{}
	kuyruk := slices.Clone(kokler)
	for len(kuyruk) > 0 {
		h := kuyruk[0]
		kuyruk = kuyruk[1:]
		if h == "" || gorulen[h] {
			continue
		}
		gorulen[h] = true
		if bilinen[h] {
			sinir = append(sinir, h)
			continue
		}
		if c, err := commitOku(dataDir, projeID, h); err == nil {
			kuyruk = append(kuyruk, c.Ebeveynler...)
		}
	}
	for _, h := range sinir {
		c, err := commitOku(dataDir, projeID, h)
		if err != nil || s.nesneler[c.Agac] {
			continue
		}
		agac, err := agacOku(dataDir, projeID, c.Agac)
		if err != nil {
			continue
		}
		s.nesneler[c.Agac] = true
		for _, g := range agac.Girdiler {
			s.nesneler[g.Hash] = true
			if _, varMi := s.tabanlar[g.Yol]; !varMi {
				s.tabanlar[g.Yol] = g.Hash
			}
		}
	}
	return s
}

// deltaGirdisi, ham nesne için bir delta girdisinin içeriğidir; delta işe
// yaramıyorsa (taban yok, okunamıyor, boyut sınırların dışında, delta
// nesnenin yarısından büyük) ok false'tur ve nesne tam gider.
func deltaGirdisi(dataDir, projeID, taban string, ham []byte) (icerik []byte, ok bool) {
	if taban == "" || len(ham) < deltaEnKucuk || len(ham) > deltaEnBuyuk {
		return nil, false
	}
	tabanHam, err := nesneHamOku(dataDir, projeID, taban)
	if err != nil || len(tabanHam) > deltaEnBuyuk || tabanHam[0] != ham[0] {
		return nil, false
	}
	d := deltaOlustur(tabanHam, ham)
	if len(taban)+len(d) >= len(ham)/2 {
		return nil, false
	}
	return append([]byte(taban), d...), true
}

// deltaGirdisiniCoz, paketteki bir delta girdisinden ham nesneyi kurar.
// Taban bu depoda yoksa hata döner (paket eksik kalırdı); bozuk delta ok
// false ile atlanır, hash'i tutmayan girdiler gibi.
func deltaGirdisiniCoz(dataDir, projeID, ad string, icerik []byte) (ham []byte, ok bool, err error) {
	if len(icerik) < 64 || !reHex64.MatchString(string(icerik[:64])) {
		return nil, false, nil
	}
	taban := string(icerik[:64])
	tabanHam, err := nesneHamOku(dataDir, projeID, taban)
	if err != nil {
		return nil, false, fmt.Errorf(dil.T("paketteki %s nesnesinin delta tabanı %s bu depoda yok — yerel depo eksik olabilir (bkz. deltax dogrula)"), kisaHash(ad), kisaHash(taban))
	}
	ham, derr := deltaUygula(tabanHam, icerik[64:])
	if derr != nil {
		return nil, false, nil
	}
	return ham, true, nil
}

// ─── Eşlerin yetenekleri ────────────────────────────────────────────────────

// esYetenekleriYolu, üyelerin push/pull mesajlarında bildirdiği yeteneklerin
// dosyasıdır (peerID → yetenekler). Yetenek, projeye değil üyenin DeltaX
// sürümüne bağlıdır.
func esYetenekleriYolu(dataDir string) string {
	return filepath.Join(kokDizin(dataDir), "es_yetenekleri.json")
}

func esYetenekleriOku(dataDir string) map[string][]string {
	out := map[string][]string{}
	if data, err := os.ReadFile(esYetenekleriYolu(dataDir)); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	return out
}

// esYetenekleriniKaydet, bir üyenin son mesajında bildirdiği yetenekleri
// yazar; bildirmeyen (eski sürüm ya da sürümünü düşürmüş) üyenin kaydı
// silinir. Yalnızca bilinen yetenekler tutulur.
func esYetenekleriniKaydet(dataDir, peer string, yetenekler []string) {
	var taninan []string
	for _, y := range yetenekler {
		if slices.Contains(deltaxYetenekleri, y) && !slices.Contains(taninan, y) {
			taninan = append(taninan, y)
		}
	}
	hepsi := esYetenekleriOku(dataDir)
	if slices.Equal(hepsi[peer], taninan) {
		return
	}
	if len(taninan) == 0 {
		delete(hepsi, peer)
	} else {
		hepsi[peer] = taninan
	}
	data, err := json.MarshalIndent(hepsi, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(kokDizin(dataDir), 0o700)
	_ = dosya.AtomikYaz(esYetenekleriYolu(dataDir), data, 0o600)
}

// uyeYetenekleriniAl, grubun bir üyesinden gelen push/pull mesajındaki
// yetenekleri kaydeder; üye olmayanlarınki yazılmaz.
func uyeYetenekleriniAl(dataDir, grupID, peer string, yetenekler []string) {
	if g, err := grupOku(dataDir, grupID); err == nil && g.uyeMi(peer) {
		esYetenekleriniKaydet(dataDir, peer, yetenekler)
	}
}

// esDeltaAlirMi, üyenin delta girdili paketleri okuyabildiğinin bilinip
// bilinmediğidir.
func esDeltaAlirMi(dataDir, peer string) bool {
	return slices.Contains(esYetenekleriOku(dataDir)[peer], yetenekDelta)
}

// deltaAdiMi, paket girdisinin adı bir delta girdisiyse nesnenin hash'idir.
func deltaAdiMi(ad string) (string, bool) {
	h, ok := strings.CutSuffix(ad, deltaEki)
	return h, ok && reHex64.MatchString(h)
}
