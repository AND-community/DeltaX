package eklenti

// konu_etiket.go — sorun ve isteklere etiket (GitHub'daki label: "hata",
// "öneri"…) ve atanan kişi. İkisi de imzalı olaydır (etiketle, ata) ve
// konunun etiketlerini/atananlarını bütünüyle yeniden belirler; zaman
// sırasında en son geçerli olay kazanır. Bunları imzalı her grup üyesi
// değiştirebilir; atananlar grup üyesi olmalıdır.

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// Olay türleri.
const (
	olayEtiketle = "etiketle" // KonuEtiketleri: konunun yeni etiketleri
	olayAta      = "ata"      // Atananlar: konunun yeni atananları (Peer ID)
)

const (
	enCokKonuEtiketi   = 10
	konuEtiketUzunlugu = 30
)

// konuEtiketleriniAyristir, virgülle ayrılmış etiketleri ayıklar: boşlar
// atılır, aynı etiket (büyük/küçük harf fark etmeden) bir kez sayılır.
func konuEtiketleriniAyristir(metin string) ([]string, error) {
	var out []string
	for parca := range strings.SplitSeq(metin, ",") {
		e := strings.Join(strings.Fields(parca), " ")
		if e == "" {
			continue
		}
		if utf8.RuneCountInString(e) > konuEtiketUzunlugu {
			return nil, fmt.Errorf(dil.T("etiket çok uzun: %s"), e)
		}
		if !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, e) }) {
			out = append(out, e)
		}
	}
	if len(out) > enCokKonuEtiketi {
		return nil, fmt.Errorf(dil.T("en çok %d etiket konabilir"), enCokKonuEtiketi)
	}
	return out, nil
}

// uyeleriCoz, virgülle ayrılmış üye adlarını (ya da Peer ID başlarını, ya da
// "ben") grup üyelerinin Peer ID'lerine çevirir.
func uyeleriCoz(g Grup, metin string, ben Uye) ([]string, error) {
	var out []string
	for parca := range strings.SplitSeq(metin, ",") {
		ad := strings.TrimSpace(parca)
		if ad == "" {
			continue
		}
		var bulunan []string
		if strings.EqualFold(ad, "ben") || strings.EqualFold(ad, "me") {
			bulunan = []string{ben.PeerID}
		} else {
			for _, u := range g.Uyeler {
				if strings.EqualFold(u.Ad, ad) || (len(ad) >= 8 && strings.HasPrefix(u.PeerID, ad)) {
					bulunan = append(bulunan, u.PeerID)
				}
			}
		}
		switch {
		case len(bulunan) == 0 || !g.uyeMi(bulunan[0]):
			return nil, fmt.Errorf(dil.T("bilinmeyen üye: %s"), ad)
		case len(bulunan) > 1:
			return nil, fmt.Errorf(dil.T("%s birden çok üyeye uyuyor; Peer ID'nin başını yaz"), ad)
		}
		if !slices.Contains(out, bulunan[0]) {
			out = append(out, bulunan[0])
		}
	}
	return out, nil
}

// konuyaEtiketKoy, konunun etiketlerini değiştirir.
func konuyaEtiketKoy(dataDir, projeID string, g Grup, k Konu, etiketler []string, ben Uye) (string, error) {
	if slices.Equal(etiketler, k.Etiketler) {
		return "", errors.New(dil.T("değişiklik yok"))
	}
	return konuyaOlayEkle(dataDir, projeID, g, k, ben.PeerID, Olay{Tur: olayEtiketle, KonuEtiketleri: etiketler,
		Metin: strings.Join(etiketler, ", "), Yazar: ben.Ad})
}

// konuyuAta, konunun atananlarını değiştirir.
func konuyuAta(dataDir, projeID string, g Grup, k Konu, atananlar []string, ben Uye) (string, error) {
	if slices.Equal(atananlar, k.Atananlar) {
		return "", errors.New(dil.T("değişiklik yok"))
	}
	var adlar []string
	for _, p := range atananlar {
		adlar = append(adlar, uyeAdiBul(g, p))
	}
	return konuyaOlayEkle(dataDir, projeID, g, k, ben.PeerID, Olay{Tur: olayAta, Atananlar: atananlar,
		Metin: strings.Join(adlar, ", "), Yazar: ben.Ad})
}

// kullanilanEtiketler, konularda geçen etiketlerdir (sıralı).
func kullanilanEtiketler(konular []Konu, tur string) []string {
	var out []string
	for _, k := range konular {
		if k.Tur != tur {
			continue
		}
		for _, e := range k.Etiketler {
			if !slices.Contains(out, e) {
				out = append(out, e)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

// konuSuzgeci, konu listelerinin süzgecidir.
type konuSuzgeci struct {
	etiket string // boş: hepsi
	bana   bool   // yalnızca bana atananlar
}

func (s konuSuzgeci) gecer(k Konu, ben string) bool {
	if s.etiket != "" && !slices.Contains(k.Etiketler, s.etiket) {
		return false
	}
	return !s.bana || slices.Contains(k.Atananlar, ben)
}

// atananAdlari, atananların adlarıdır.
func atananAdlari(g Grup, atananlar []string) string {
	var adlar []string
	for _, p := range atananlar {
		adlar = append(adlar, uyeAdiBul(g, p))
	}
	return strings.Join(adlar, ", ")
}
