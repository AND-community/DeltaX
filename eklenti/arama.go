package eklenti

// arama.go — kodda arama (git grep): bir kaydın ağacındaki metin
// dosyalarında bir metni ya da düzenli ifadeyi arar; yolu eşleşen dosyaları
// da bulur. İkili ve çok büyük dosyalar atlanır.

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// aramaSecenekleri, aramanın biçimidir.
type aramaSecenekleri struct {
	harfDuyarli bool // büyük/küçük harf ayrımı
	duzenli     bool // sorgu düzenli ifade
}

// AramaSonucu, bir eşleşmedir: Satir 0 ise yalnızca dosyanın yolu eşleşti.
type AramaSonucu struct {
	Yol   string
	Satir int
	Metin string
}

// aramaSiniri, en çok eşleşme sayısıdır (fazlası Sinirli ile bildirilir).
const aramaSiniri = 1000

// aramaSonuclari, bir aramanın sonucudur.
type aramaSonuclari struct {
	Kayit    string
	Sonuclar []AramaSonucu
	Dosya    int  // eşleşen dosya sayısı
	Sinirli  bool // sınıra ulaşıldı
}

// eslestirici, sorguyu bir satır eşleştiricisine çevirir.
func eslestirici(sorgu string, s aramaSecenekleri) (func(string) bool, error) {
	if strings.TrimSpace(sorgu) == "" {
		return nil, errors.New(dil.T("aranacak metin boş olamaz"))
	}
	if s.duzenli {
		ifade := sorgu
		if !s.harfDuyarli {
			ifade = "(?i)" + ifade
		}
		re, err := regexp.Compile(ifade)
		if err != nil {
			return nil, fmt.Errorf(dil.T("geçersiz düzenli ifade: %v"), err)
		}
		return re.MatchString, nil
	}
	if s.harfDuyarli {
		return func(satir string) bool { return strings.Contains(satir, sorgu) }, nil
	}
	alt := strings.ToLower(sorgu)
	return func(satir string) bool { return strings.Contains(strings.ToLower(satir), alt) }, nil
}

// kodAra, ref'teki (boş: etkin dal) kaydın dosyalarında sorguyu arar.
func kodAra(dataDir string, p Proje, ref, sorgu string, s aramaSecenekleri) (aramaSonuclari, error) {
	var r aramaSonuclari
	eslesir, err := eslestirici(sorgu, s)
	if err != nil {
		return r, err
	}
	kayit, _, agac, err := gezginAgaci(dataDir, p, ref)
	if err != nil {
		return r, err
	}
	r.Kayit = kayit
	yollar := make([]string, 0, len(agac))
	for yol := range agac {
		yollar = append(yollar, yol)
	}
	sort.Strings(yollar)
	for _, yol := range yollar {
		if len(r.Sonuclar) >= aramaSiniri {
			r.Sinirli = true
			break
		}
		dosyaEslesti := false
		if eslesir(yol) {
			r.Sonuclar = append(r.Sonuclar, AramaSonucu{Yol: yol})
			dosyaEslesti = true
		}
		g := agac[yol]
		if g.Boyut > gezginDosyaSiniri {
			continue
		}
		_, data, err := nesneOku(dataDir, p.ID, g.Hash)
		if err != nil || ikiliMi(data) {
			continue
		}
		for i, satir := range strings.Split(string(data), "\n") {
			if !eslesir(satir) {
				continue
			}
			if len(r.Sonuclar) >= aramaSiniri {
				r.Sinirli = true
				break
			}
			r.Sonuclar = append(r.Sonuclar, AramaSonucu{Yol: yol, Satir: i + 1, Metin: strings.TrimRight(satir, "\r")})
			dosyaEslesti = true
		}
		if dosyaEslesti {
			r.Dosya++
		}
	}
	return r, nil
}
