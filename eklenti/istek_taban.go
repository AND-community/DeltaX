package eklenti

// istek_taban.go — birleşmiş bir isteğin özeti, hedef dalın birleşmeden
// önceki ucuna göre çıkar (bkz. istekOzetiCikar). O uç, isteği hedefe alan
// birleştirme kaydının ilk ebeveynidir. Dal ileri sarıldıysa birleştirme
// kaydı yoktur; uç yalnızca ileri sarmayı yapan bilgisayarın ileri sarma
// kayıtlarından (ILERI_SARMALAR.json) bulunur. Bu kayıtlar yereldir, üyelere
// gitmez.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/lucian95511/and/internal/dosya"
)

// ileriSarma, bir dalın ileri sarılmasıdır.
type ileriSarma struct {
	Dal  string    `json:"dal"`
	Eski string    `json:"eski,omitempty"` // dalın önceki ucu (boş: dal boştu)
	Yeni string    `json:"yeni"`
	TS   time.Time `json:"ts"`
}

// ileriSarmaSiniri, saklanan en çok ileri sarma kaydıdır (eskiler düşer).
const ileriSarmaSiniri = 200

func ileriSarmaYolu(dataDir, projeID string) string {
	return filepath.Join(projeKokDizini(dataDir, projeID), "ILERI_SARMALAR.json")
}

// ileriSarmalariOku, projenin ileri sarma kayıtlarıdır (eskiden yeniye).
func ileriSarmalariOku(dataDir, projeID string) []ileriSarma {
	var liste []ileriSarma
	if data, err := os.ReadFile(ileriSarmaYolu(dataDir, projeID)); err == nil {
		_ = json.Unmarshal(data, &liste)
	}
	return liste
}

// ileriSarmaKaydet, bir ileri sarmayı kaydeder; çağıran projenin kilidini
// tutmalıdır. Hata yok sayılır: kayıt yalnızca birleşmiş isteklerin özeti
// içindir, birleştirmeyi bozmamalıdır.
func ileriSarmaKaydet(dataDir, projeID, dal, eski, yeni string) {
	liste := append(ileriSarmalariOku(dataDir, projeID), ileriSarma{Dal: dal, Eski: eski, Yeni: yeni, TS: simdi()})
	if len(liste) > ileriSarmaSiniri {
		liste = liste[len(liste)-ileriSarmaSiniri:]
	}
	if data, err := json.Marshal(liste); err == nil {
		_ = dosya.AtomikYaz(ileriSarmaYolu(dataDir, projeID), data, 0o600)
	}
}

// icerirMi, uc'un x'in kendisi ya da bir atası olup olmadığıdır. ucAtalari
// (uc ve atalarıdır, bkz. atalariTopla) aramayı budar: uc'un bir atasından
// uc'a varılamaz. Böylece arama yalnızca x ile uc arasındaki kayıtları gezer.
func icerirMi(dataDir, projeID, x, uc string, ucAtalari map[string]bool) bool {
	gorulen := map[string]bool{}
	kuyruk := []string{x}
	for len(kuyruk) > 0 {
		h := kuyruk[0]
		kuyruk = kuyruk[1:]
		if h == uc {
			return true
		}
		if h == "" || gorulen[h] || ucAtalari[h] {
			continue
		}
		gorulen[h] = true
		c, err := commitOku(dataDir, projeID, h)
		if err != nil {
			continue
		}
		kuyruk = append(kuyruk, c.Ebeveynler...)
	}
	return false
}

// birlesmeOncesiHedef, birleşmiş bir isteğin hedef dalının birleşmeden önceki
// ucudur; birlesen (birleşti olayının kaydı) uc'u içermelidir. birlesen'den
// ilk ebeveynler boyunca geri gidilir: ilk ebeveyni uc'u içermeyen
// birleştirme kaydı isteği hedefe almıştır, onun ilk ebeveyni aranan uçtur.
// Böylece istek birleştirmeden sonraki bir kayıtta fark edilmiş olsa da uç
// bulunur. Yol uc'a varırsa dal ileri sarılmıştır: uç bu bilgisayarın ileri
// sarma kayıtlarından aranır; kayıt yoksa bulundu false'tur.
func birlesmeOncesiHedef(dataDir, projeID, dal, birlesen, uc string, ucAtalari map[string]bool) (hedef string, bulundu bool) {
	for c := birlesen; c != ""; {
		if c == uc {
			return ileriSarmaOncesi(dataDir, projeID, dal, uc, ucAtalari)
		}
		k, err := commitOku(dataDir, projeID, c)
		if err != nil || len(k.Ebeveynler) == 0 {
			return "", false
		}
		ilk := k.Ebeveynler[0]
		if len(k.Ebeveynler) > 1 && !icerirMi(dataDir, projeID, ilk, uc, ucAtalari) {
			return ilk, true
		}
		c = ilk
	}
	return "", false
}

// ileriSarmaOncesi, dal'ı uc'u içine alacak biçimde ileri saran kaydın
// önceki ucudur (dal boşken ileri sarıldıysa boş).
func ileriSarmaOncesi(dataDir, projeID, dal, uc string, ucAtalari map[string]bool) (string, bool) {
	for _, s := range ileriSarmalariOku(dataDir, projeID) {
		if s.Dal == dal && icerirMi(dataDir, projeID, s.Yeni, uc, ucAtalari) && !icerirMi(dataDir, projeID, s.Eski, uc, ucAtalari) {
			return s.Eski, true
		}
	}
	return "", false
}
