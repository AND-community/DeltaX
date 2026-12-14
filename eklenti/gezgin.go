package eklenti

// gezgin.go — kod gezgini (GitHub'daki "Code" sekmesi): bir dalın, etiketin
// ya da kaydın ağacını klasör klasör gezme, her girdiyi son değiştiren kayıt,
// dosya içeriği ve klasörün README'si. Çalışma klasörüne dokunmaz; yalnızca
// kayıtlı geçmişi okur.

import (
	"errors"
	"fmt"
	"hash/fnv"
	"sort"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// gezginGirdisi, bir klasörün doğrudan içindeki bir dosya ya da klasördür.
type gezginGirdisi struct {
	Ad     string // klasör içindeki ad
	Yol    string // tam yol
	Klasor bool
	Boyut  int64 // dosyada bayt; klasörde içindeki (alt klasörler dahil) dosya sayısı
	Girdi  AgacGirdi
}

// gezginKlasoru, bir klasör yolunu biçimler: baştaki/sondaki "/" atılır,
// "." ve boş kök demektir.
func gezginKlasoru(yol string) string {
	yol = strings.Trim(strings.ReplaceAll(strings.TrimSpace(yol), "\\", "/"), "/")
	if yol == "." {
		return ""
	}
	return yol
}

// ustKlasor, bir klasörün bir üstüdür (kökün üstü yine köktür).
func ustKlasor(klasor string) string {
	if i := strings.LastIndex(klasor, "/"); i >= 0 {
		return klasor[:i]
	}
	return ""
}

// gezginAgaci, bir kayıt gösteriminin (boş: etkin dal) kaydını ve ağacını döndürür.
func gezginAgaci(dataDir string, p Proje, ref string) (string, Commit, map[string]AgacGirdi, error) {
	kayit, err := kayitCoz(dataDir, p, ref)
	if err != nil {
		return "", Commit{}, nil, err
	}
	c, err := commitOku(dataDir, p.ID, kayit)
	if err != nil {
		return "", Commit{}, nil, err
	}
	agac, err := agacHaritala(dataDir, p.ID, c.Agac)
	return kayit, c, agac, err
}

// klasorIcerigi, ağaçta klasörün doğrudan içindekileri döndürür: önce
// klasörler, sonra dosyalar, adlarına göre sıralı. Klasör ağaçta yoksa false.
func klasorIcerigi(agac map[string]AgacGirdi, klasor string) ([]gezginGirdisi, bool) {
	klasor = gezginKlasoru(klasor)
	onek := ""
	if klasor != "" {
		onek = klasor + "/"
	}
	klasorler := map[string]*gezginGirdisi{}
	var out []gezginGirdisi
	for yol, g := range agac {
		if !strings.HasPrefix(yol, onek) {
			continue
		}
		kalan := yol[len(onek):]
		if ad, _, altta := strings.Cut(kalan, "/"); altta {
			k, ok := klasorler[ad]
			if !ok {
				k = &gezginGirdisi{Ad: ad, Yol: onek + ad, Klasor: true}
				klasorler[ad] = k
			}
			k.Boyut++
			continue
		}
		out = append(out, gezginGirdisi{Ad: kalan, Yol: yol, Boyut: g.Boyut, Girdi: g})
	}
	for _, k := range klasorler {
		out = append(out, *k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Klasor != out[j].Klasor {
			return out[i].Klasor
		}
		return strings.ToLower(out[i].Ad) < strings.ToLower(out[j].Ad)
	})
	return out, len(out) > 0 || klasor == ""
}

// gezginSonSiniri, girdileri son değiştiren kayıtlar aranırken geriye doğru
// bakılan en çok kayıt sayısıdır.
const gezginSonSiniri = 300

// sonDegistirenler, klasördeki her girdiyi (ada göre) son değiştiren kaydı
// bulur: kayıttan ilk ebeveynler boyunca geriye gidip girdinin içeriğinin
// (klasörde altındaki bütün dosyaların) değiştiği ilk kaydı alır.
func sonDegistirenler(dataDir, projeID, kayit, klasor string, girdiler []gezginGirdisi) map[string]LogGirdisi {
	sonuc := map[string]LogGirdisi{}
	klasor = gezginKlasoru(klasor)
	kalan := map[string]bool{}
	for _, g := range girdiler {
		kalan[g.Ad] = true
	}
	onek := ""
	if klasor != "" {
		onek = klasor + "/"
	}
	imza := func(agacHash string) map[string]uint64 {
		out := map[string]uint64{}
		agac, err := agacHaritala(dataDir, projeID, agacHash)
		if err != nil {
			return out
		}
		for yol, g := range agac {
			if !strings.HasPrefix(yol, onek) {
				continue
			}
			ad, _, _ := strings.Cut(yol[len(onek):], "/")
			if !kalan[ad] {
				continue
			}
			h := fnv.New64a()
			h.Write([]byte(yol + "\x00" + g.Hash))
			out[ad] ^= h.Sum64()
		}
		return out
	}
	h := kayit
	c, err := commitOku(dataDir, projeID, h)
	if err != nil {
		return sonuc
	}
	simdiki := imza(c.Agac)
	for i := 0; i < gezginSonSiniri && len(kalan) > 0; i++ {
		var onceki map[string]uint64
		var oh string
		var oc Commit
		if len(c.Ebeveynler) > 0 {
			oh = c.Ebeveynler[0]
			if oc, err = commitOku(dataDir, projeID, oh); err != nil {
				oh = ""
			}
		}
		if oh != "" {
			onceki = imza(oc.Agac)
		}
		for ad := range kalan {
			if oh == "" || simdiki[ad] != onceki[ad] {
				sonuc[ad] = LogGirdisi{Hash: h, Commit: c}
				delete(kalan, ad)
			}
		}
		if oh == "" {
			break
		}
		h, c, simdiki = oh, oc, onceki
	}
	return sonuc
}

// gezginDosyaSiniri, gezginde gösterilen en büyük dosyadır.
const gezginDosyaSiniri = 1 << 20

var errIkiliGosterilmez = errors.New("ikili dosya")

// gezginDosyaOku, bir dosyanın içeriğini metin olarak okur: çok büyükse ya da
// ikiliyse hata döner (errIkiliGosterilmez).
func gezginDosyaOku(dataDir, projeID string, g AgacGirdi) (string, error) {
	if g.Boyut > gezginDosyaSiniri {
		return "", fmt.Errorf(dil.T("dosya gösterilemeyecek kadar büyük (%s)"), boyutYaz(g.Boyut))
	}
	_, data, err := nesneOku(dataDir, projeID, g.Hash)
	if err != nil {
		return "", err
	}
	if ikiliMi(data) {
		return "", errIkiliGosterilmez
	}
	return string(data), nil
}

// readmeAdlari, klasörün tanıtım dosyası sayılan adlardır (öncelik sırasıyla).
var readmeAdlari = []string{"readme.md", "readme.markdown", "okubeni.md", "readme.txt", "readme", "okubeni.txt"}

// readmeBul, klasörün doğrudan içindeki tanıtım dosyasını bulur.
func readmeBul(girdiler []gezginGirdisi) (gezginGirdisi, bool) {
	for _, ad := range readmeAdlari {
		for _, g := range girdiler {
			if !g.Klasor && strings.ToLower(g.Ad) == ad {
				return g, true
			}
		}
	}
	return gezginGirdisi{}, false
}
