package eklenti

// cakisma.go — görsel çakışma çözücünün çekirdeği: çakışma işaretli bir
// dosyayı (bkz. ucluBirlestir) düz metin ve çakışma bölgelerine ayırır;
// kullanıcının her bölge için seçtiği tarafla (yerel, uzak ya da ikisi) dosyayı
// yeniden yazar. Seçilmeyen bölgeler işaretleriyle kalır, dosya sonra da
// çözülebilir. Yalnızca bekleyen işlemin çakışan dosyaları yazılır.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

// cakismaSecimi, bir çakışma bölgesinin çözümüdür.
type cakismaSecimi string

const (
	secimYok   cakismaSecimi = ""      // henüz seçilmedi: işaretler kalır
	secimYerel cakismaSecimi = "yerel" // etkin dalın hâli
	secimUzak  cakismaSecimi = "uzak"  // birleştirilen tarafın hâli
	secimIkisi cakismaSecimi = "ikisi" // önce yerel, sonra uzak
)

// cakismaSecimiAyristir, sayfadan ve komut satırından gelen seçimi çözer.
func cakismaSecimiAyristir(s string) (cakismaSecimi, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return secimYok, true
	case "yerel", "y", "ours", "current":
		return secimYerel, true
	case "uzak", "u", "theirs", "incoming":
		return secimUzak, true
	case "ikisi", "i", "both":
		return secimIkisi, true
	}
	return secimYok, false
}

// cakismaParcasi, işaretli dosyanın bir parçasıdır: düz metin (Cakisma false)
// ya da yerel ve uzak hâlleriyle bir çakışma bölgesi. Satırlar sonlarıyla
// birliktedir.
type cakismaParcasi struct {
	Cakisma bool
	Metin   []string // düz metin satırları
	Yerel   []string
	Uzak    []string
	// YerelAd ve UzakAd, işaret satırlarındaki adlardır (ör. "YEREL (ana)").
	YerelAd, UzakAd string
}

// cakismaDosyasi, ayrıştırılmış işaretli dosyadır.
type cakismaDosyasi struct {
	Parcalar []cakismaParcasi
	Bolge    int // çakışma bölgesi sayısı
}

// errCakismaBozuk, işaretlerin eşleşmediği dosyadır (elle yarı düzenlenmiş).
var errCakismaBozuk = errors.New("bozuk çakışma işaretleri")

// cakismaAyristir, işaretli içeriği parçalara ayırır. İşaretler eksik ya da
// sırasız ise errCakismaBozuk döner: kullanıcı dosyayı elle düzenlemiştir.
func cakismaAyristir(data []byte) (cakismaDosyasi, error) {
	var d cakismaDosyasi
	var duz []string
	var bolge *cakismaParcasi
	uzakta := false
	bitir := func() {
		if len(duz) > 0 {
			d.Parcalar = append(d.Parcalar, cakismaParcasi{Metin: duz})
			duz = nil
		}
	}
	for _, s := range satirlarSonlu(data) {
		govde := strings.TrimRight(s, "\r\n")
		switch {
		case strings.HasPrefix(s, isaretYerel):
			if bolge != nil {
				return d, errCakismaBozuk
			}
			bitir()
			bolge = &cakismaParcasi{Cakisma: true, YerelAd: strings.TrimPrefix(govde, isaretYerel)}
		case bolge != nil && !uzakta && govde == isaretAyrac:
			uzakta = true
		case bolge != nil && uzakta && strings.HasPrefix(s, isaretUzak):
			bolge.UzakAd = strings.TrimPrefix(govde, isaretUzak)
			d.Parcalar = append(d.Parcalar, *bolge)
			d.Bolge++
			bolge, uzakta = nil, false
		case bolge != nil && uzakta:
			bolge.Uzak = append(bolge.Uzak, s)
		case bolge != nil:
			bolge.Yerel = append(bolge.Yerel, s)
		case strings.HasPrefix(s, isaretUzak):
			return d, errCakismaBozuk
		default:
			duz = append(duz, s)
		}
	}
	if bolge != nil {
		return d, errCakismaBozuk
	}
	bitir()
	return d, nil
}

// coz, seçimlere göre dosyanın yeni içeriğidir; secimler bölge sırasıyladır
// (eksik olanlar seçilmemiş sayılır). kalan, hâlâ çözülmemiş bölge sayısıdır.
func (d cakismaDosyasi) coz(secimler []cakismaSecimi) (icerik []byte, kalan int) {
	var b strings.Builder
	yaz := func(satirlar []string) {
		for _, s := range satirlar {
			b.WriteString(s)
		}
	}
	i := 0
	for _, p := range d.Parcalar {
		if !p.Cakisma {
			yaz(p.Metin)
			continue
		}
		secim := secimYok
		if i < len(secimler) {
			secim = secimler[i]
		}
		i++
		switch secim {
		case secimYerel:
			yaz(p.Yerel)
		case secimUzak:
			yaz(p.Uzak)
		case secimIkisi:
			yaz(p.Yerel)
			if n := len(p.Yerel); n > 0 && !strings.HasSuffix(p.Yerel[n-1], "\n") && len(p.Uzak) > 0 {
				b.WriteByte('\n')
			}
			yaz(p.Uzak)
		default:
			kalan++
			b.WriteString(isaretYerel + p.YerelAd + "\n")
			yaz(p.Yerel)
			b.WriteString(isaretAyrac + "\n")
			yaz(p.Uzak)
			b.WriteString(isaretUzak + p.UzakAd + "\n")
		}
	}
	return []byte(b.String()), kalan
}

// cakismaSiniri, çözücünün açtığı en büyük dosyadır.
const cakismaSiniri = 2 << 20

// cakismaOku, bekleyen işlemin çakışan bir dosyasını çalışma klasöründen
// okuyup ayrıştırır.
func cakismaOku(dataDir, projeID, yol string) (cakismaDosyasi, error) {
	var d cakismaDosyasi
	tam, err := cakismaYolu(dataDir, projeID, yol)
	if err != nil {
		return d, err
	}
	bilgi, err := os.Stat(tam)
	if err != nil {
		return d, fmt.Errorf("%s: %w", yol, err)
	}
	if bilgi.Size() > cakismaSiniri {
		return d, fmt.Errorf(dil.T("%s çakışma çözücü için çok büyük — dosyayı bir düzenleyicide çöz"), yol)
	}
	data, err := os.ReadFile(tam)
	if err != nil {
		return d, err
	}
	if ikiliMi(data) {
		return d, fmt.Errorf(dil.T("%s ikili bir dosya: yerel ya da uzaktaki hâlini al"), yol)
	}
	if d, err = cakismaAyristir(data); err != nil {
		return d, fmt.Errorf(dil.T("%s dosyasındaki çakışma işaretleri bozulmuş — dosyayı bir düzenleyicide çöz"), yol)
	}
	return d, nil
}

// cakismaYolu, yolun bekleyen işlemin çakışan dosyalarından biri olduğunu
// denetler ve çalışma klasöründeki tam yolunu döndürür.
func cakismaYolu(dataDir, projeID, yol string) (string, error) {
	if !gecerliGoreliYol(yol) {
		return "", errors.New(dil.T("geçersiz dosya yolu"))
	}
	is, bekliyor := bekleyenIslemOku(dataDir, projeID)
	if !bekliyor {
		return "", hataCevir(errIslemYok)
	}
	bulundu := false
	for _, c := range is.Catismalar {
		bulundu = bulundu || c == yol
	}
	if !bulundu {
		return "", fmt.Errorf(dil.T("%s çakışan bir dosya değil"), yol)
	}
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return "", err
	}
	return filepath.Join(p.calismaDizini(dataDir), filepath.FromSlash(yol)), nil
}

// cakismaCozumuYaz, çakışan dosyayı seçimlere göre yeniden yazar. bolge,
// seçimlerin yapıldığı ayrıştırmanın bölge sayısıdır: dosya bu arada
// değiştiyse (bölge sayısı tutmuyorsa) hiçbir şey yazılmaz. kalan, dosyada
// hâlâ çözülmemiş bölge sayısıdır.
func cakismaCozumuYaz(dataDir, projeID, yol string, bolge int, secimler []cakismaSecimi) (kalan int, err error) {
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return 0, err
	}
	defer birak()
	d, err := cakismaOku(dataDir, projeID, yol)
	if err != nil {
		return 0, err
	}
	if d.Bolge != bolge || len(secimler) > bolge {
		return 0, fmt.Errorf(dil.T("%s bu arada değişti — çakışmaları yeniden aç"), yol)
	}
	tam, _ := cakismaYolu(dataDir, projeID, yol)
	icerik, kalan := d.coz(secimler)
	mod := os.FileMode(0o644)
	if bilgi, err := os.Stat(tam); err == nil {
		mod = bilgi.Mode().Perm()
	}
	if err := dosya.AtomikYaz(tam, icerik, mod); err != nil {
		return 0, err
	}
	return kalan, nil
}
