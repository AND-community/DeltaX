package eklenti

// ignore.go — çalışma klasöründe sürüm kontrolünün dışında tutulacak
// dosyalar (yok sayma) ve klasörün taranması.
//
// Kurallar her klasördeki üç dosyadan bu sırayla okunur; sonra gelen kural
// öncekini, alt klasördeki dosyanın kuralı üst klasörünkini ezer:
//   - .gitignore     — klasör aynı zamanda bir git deposuysa aynı kurallar geçerli olsun diye
//   - .deltaxignore  — DeltaX'e özgü kurallar
//   - .projeagignore — eski adı; hâlâ okunur
//
// Alt klasördeki bir kural dosyasının desenleri o klasöre görelidir (git'teki
// gibi). Yok sayma yalnızca izlenmeyen dosyalara uygulanır: son kayıtta olan
// bir dosya sonradan bir kurala uysa da izlenmeye devam eder; bırakmak için
// "deltax izlemeyi-birak" (git rm --cached) kullanılır.
//
// Sözdizimi .gitignore'unkidir:
//   - "#" ile başlayan satır yorumdur; "\#" ve "\!" baştaki karakteri kaçırır.
//   - Eğik çizgi içermeyen desen (ör. "node_modules", "*.log") her düzeydeki
//     dosya ya da klasör adıyla eşleşir.
//   - Başta ya da ortada eğik çizgi içeren desen (ör. "/kok.txt",
//     "src/gizli.txt") köke göre tam yol olarak eşleşir.
//   - Sonda "/" olan desen yalnızca klasörlerle eşleşir.
//   - "**" sıfır ya da daha çok klasör demektir ("**/gecici", "a/**/b").
//   - "!" ile başlayan desen, önceki bir kuralın yok saydığını yeniden dahil
//     eder; ama yok sayılan bir klasörün içindeki dosya yeniden dahil edilemez.
//
// Kural dosyalarının kendisi normal birer proje dosyası olarak izlenir, böylece
// kurallar grup üyeleri arasında da paylaşılır. .git klasörü ve AND'ın atomik
// yazmalarının geçici dosyaları kuraldan bağımsız olarak her zaman yok sayılır.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

const (
	deltaxIgnoreDosyasi  = ".deltaxignore"
	projeAgIgnoreDosyasi = ".projeagignore"
)

// yokSayKuraliDosyalari, okunma sırasıyla kural dosyalarıdır.
var yokSayKuraliDosyalari = []string{".gitignore", deltaxIgnoreDosyasi, projeAgIgnoreDosyasi}

type yokSayKurali struct {
	taban       []string // kural dosyasının bulunduğu klasör (kökte boş)
	parcalar    []string // "/" ile bölünmüş desen
	olumsuz     bool     // "!" ile başlıyor: yeniden dahil eder
	yalnizDizin bool     // sonda "/" vardı
	kokeBagli   bool     // desen eğik çizgi içeriyordu: tam yol olarak eşleşir
}

// yokSayici, bir çalışma klasörünün yok sayma kurallarıdır. Sıfır değeri
// yalnızca her zaman yok sayılanları (.git, geçici dosyalar) uygular. Kurallar
// üst klasörden alta doğru sıralıdır: sonra gelen (daha derindeki) kazanır.
type yokSayici struct {
	kurallar []yokSayKurali
}

// yokSayiciOku, calismaDir kökündeki kural dosyalarını okur. Olmayan ya da
// okunamayan dosya kuralsız sayılır. (Alt klasörlerinkini tarama okur.)
func yokSayiciOku(calismaDir string) yokSayici {
	var y yokSayici
	y.klasorKurallariniOku(calismaDir, "", nil)
	return y
}

// klasorKurallariniOku, dizin klasöründeki (rel: köke göre yolu) kural
// dosyalarını okuyup kurallara ekler. girdiler verilmişse yalnızca orada
// bulunan kural dosyaları okunur (her klasörde boşuna dosya açılmaz).
func (y *yokSayici) klasorKurallariniOku(dizin, rel string, girdiler []fs.DirEntry) {
	var taban []string
	if rel != "" {
		taban = strings.Split(rel, "/")
	}
	for _, ad := range yokSayKuraliDosyalari {
		if girdiler != nil && !slices.ContainsFunc(girdiler, func(d fs.DirEntry) bool { return d.Name() == ad && d.Type().IsRegular() }) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dizin, ad))
		if err != nil {
			continue
		}
		for _, s := range strings.Split(string(data), "\n") {
			if k, ok := kuralAyristir(s); ok {
				k.taban = taban
				y.kurallar = append(y.kurallar, k)
			}
		}
	}
}

// yokSayiciKur, kural satırlarından (kökteki bir kural dosyası gibi) bir
// yokSayici kurar.
func yokSayiciKur(satirlar ...string) yokSayici {
	var y yokSayici
	for _, s := range satirlar {
		if k, ok := kuralAyristir(s); ok {
			y.kurallar = append(y.kurallar, k)
		}
	}
	return y
}

func kuralAyristir(satir string) (yokSayKurali, bool) {
	var k yokSayKurali
	satir = strings.TrimSuffix(satir, "\r")
	// Sondaki boşluklar, "\ " ile kaçırılmadıkça yok sayılır.
	for strings.HasSuffix(satir, " ") && !strings.HasSuffix(satir, `\ `) {
		satir = satir[:len(satir)-1]
	}
	if satir == "" || strings.HasPrefix(satir, "#") {
		return k, false
	}
	switch {
	case strings.HasPrefix(satir, "!"):
		k.olumsuz = true
		satir = satir[1:]
	case strings.HasPrefix(satir, `\!`), strings.HasPrefix(satir, `\#`):
		satir = satir[1:]
	}
	if strings.HasSuffix(satir, "/") {
		k.yalnizDizin = true
		satir = strings.TrimRight(satir, "/")
	}
	if strings.HasPrefix(satir, "/") {
		k.kokeBagli = true
		satir = strings.TrimLeft(satir, "/")
	}
	if strings.Contains(satir, "/") {
		k.kokeBagli = true
	}
	if satir == "" {
		return k, false
	}
	k.parcalar = strings.Split(satir, "/")
	return k, true
}

// yokSayilsinMi, "/"-ayrılmış göreli bir yolun (dizin: klasör mü) sürüm
// kontrolünün dışında kalıp kalmadığını söyler. Yolun bir üst klasörü yok
// sayılıyorsa yolun kendisi de yok sayılır.
func (y yokSayici) yokSayilsinMi(rel string, dizin bool) bool {
	if herZamanYokSayilir(rel) {
		return true
	}
	if len(y.kurallar) == 0 {
		return false
	}
	parcalar := strings.Split(rel, "/")
	for i := 1; i < len(parcalar); i++ {
		if y.eslesir(parcalar[:i], true) {
			return true
		}
	}
	return y.eslesir(parcalar, dizin)
}

// herZamanYokSayilir, kurallardan ve izlenmekten bağımsız olarak hiç
// taranmayan yollardır: .git klasörü ve AND'ın atomik yazmalarının geçici
// dosyaları.
func herZamanYokSayilir(rel string) bool {
	if strings.HasSuffix(rel, dosya.GeciciEk) {
		return true
	}
	return slices.Contains(strings.Split(rel, "/"), ".git")
}

// eslesir, yola uyan son kuralın sonucunu verir: "!" ile başlayan kural
// yeniden dahil eder, diğerleri yok sayar. Hiçbiri uymazsa yok sayılmaz. Bir
// alt klasörün kuralı yalnızca o klasörün içindeki yollara, o klasöre göre
// uygulanır.
func (y yokSayici) eslesir(parcalar []string, dizin bool) bool {
	sonuc := false
	for _, k := range y.kurallar {
		if k.yalnizDizin && !dizin {
			continue
		}
		if len(k.taban) >= len(parcalar) || !slices.Equal(k.taban, parcalar[:len(k.taban)]) {
			continue
		}
		kalan := parcalar[len(k.taban):]
		var uyar bool
		if k.kokeBagli {
			uyar = parcalarEslesir(k.parcalar, kalan)
		} else {
			uyar = globEslesir(k.parcalar[0], kalan[len(kalan)-1])
		}
		if uyar {
			sonuc = !k.olumsuz
		}
	}
	return sonuc
}

// parcalarEslesir, desen parçalarını yol parçalarıyla eşler; "**" sıfır ya da
// daha çok parçayla eşleşir.
func parcalarEslesir(desen, yol []string) bool {
	if len(desen) == 0 {
		return len(yol) == 0
	}
	if desen[0] == "**" {
		for i := 0; i <= len(yol); i++ {
			if parcalarEslesir(desen[1:], yol[i:]) {
				return true
			}
		}
		return false
	}
	if len(yol) == 0 {
		return false
	}
	return globEslesir(desen[0], yol[0]) && parcalarEslesir(desen[1:], yol[1:])
}

// globEslesir tek bir yol parçasını eşler. path.Match (filepath.Match değil)
// kullanılır: Windows'ta filepath.Match "\"yi ayraç sayar ve kaçırma
// karakteri olarak tanımaz.
func globEslesir(desen, parca string) bool {
	ok, err := path.Match(desen, parca)
	return err == nil && ok
}

// ─── Çalışma klasörünün taranması ─────────────────────────────────────────────

// taranan, çalışma klasöründe sürüm kontrolüne giren tek bir dosyadır.
type taranan struct {
	rel   string // "/"-ayrılmış göreli yol
	tam   string // diskteki tam yol
	boyut int64
	zaman time.Time
}

// calismaTara, çalışma klasöründeki izlenecek dosyaları listeler (bkz.
// calismaTaraIzlenen); izlenen yolları bilmeyen yerler (dosya düzenleyicisi,
// dışa aktarma, klasör denetimi) içindir.
func calismaTara(calismaDir string) (dosyalar []taranan, atlanan []string, err error) {
	return calismaTaraIzlenen(calismaDir, nil)
}

// calismaTaraIzlenen, çalışma klasöründeki izlenecek dosyaları listeler. Her
// klasörün kural dosyaları, içine bakılmadan önce okunur. Yok sayılan
// klasörlere (ve .git'e) girilmez — içinde izlenen bir dosya yoksa; izlenen
// (izlenen'deki) dosyalar kurala uysa da listelenir. Sembolik bağlantılar ve
// sıradan dosya olmayan girdiler izlenmez. maxDosyaBoyutu'ndan büyük dosyalar
// atlanan listesine yazılır.
func calismaTaraIzlenen(calismaDir string, izlenen map[string]bool) (dosyalar []taranan, atlanan []string, err error) {
	info, err := os.Stat(calismaDir)
	if err != nil {
		return nil, nil, fmt.Errorf(dil.T("çalışma klasörüne erişilemiyor (taşınmış ya da silinmiş olabilir): %s: %w"), calismaDir, err)
	}
	if !info.IsDir() {
		return nil, nil, fmt.Errorf(dil.T("çalışma klasörü bir klasör değil: %s"), calismaDir)
	}
	// izlenenKlasor: izlenen bir dosyanın üst klasörleri; yok sayılsalar da
	// içlerine girilir.
	izlenenKlasor := map[string]bool{}
	for yol := range izlenen {
		for i := strings.LastIndex(yol, "/"); i > 0; i = strings.LastIndex(yol[:i], "/") {
			izlenenKlasor[yol[:i]] = true
		}
	}
	var y yokSayici
	var gez func(dizin, rel string, yokSayilan bool) error
	gez = func(dizin, rel string, yokSayilan bool) error {
		girdiler, err := os.ReadDir(dizin)
		if err != nil {
			if rel != "" && errors.Is(err, fs.ErrNotExist) {
				return nil // tarama sürerken silindi
			}
			return err
		}
		if !yokSayilan {
			y.klasorKurallariniOku(dizin, rel, girdiler)
		}
		for _, d := range girdiler {
			r := d.Name()
			if rel != "" {
				r = rel + "/" + r
			}
			if herZamanYokSayilir(r) {
				continue
			}
			tam := filepath.Join(dizin, d.Name())
			if d.IsDir() {
				ys := yokSayilan || y.eslesir(strings.Split(r, "/"), true)
				if ys && !izlenenKlasor[r] {
					continue
				}
				if err := gez(tam, r, ys); err != nil {
					return err
				}
				continue
			}
			if !d.Type().IsRegular() {
				continue
			}
			if (yokSayilan || y.eslesir(strings.Split(r, "/"), false)) && !izlenen[r] {
				continue
			}
			fi, ierr := d.Info()
			if ierr != nil {
				if errors.Is(ierr, fs.ErrNotExist) {
					continue // tarama sürerken silindi
				}
				return ierr
			}
			if fi.Size() > maxDosyaBoyutu {
				atlanan = append(atlanan, r)
				continue
			}
			dosyalar = append(dosyalar, taranan{rel: r, tam: tam, boyut: fi.Size(), zaman: fi.ModTime()})
		}
		return nil
	}
	return dosyalar, atlanan, gez(calismaDir, "", false)
}

// izlenenYollar, projenin izlenen yollarıdır: etkin dalın son kaydındaki
// dosyalar ile hazırlanmış (kayda alınacak) yollar, hazırlıkta silinmek üzere
// işaretlenenler hariç. Yok sayma kuralları bunlara uygulanmaz. dataDir boşsa
// (proje yoksa) ya da henüz kayıt yoksa nil döner.
func izlenenYollar(dataDir, projeID string) map[string]bool {
	if dataDir == "" {
		return nil
	}
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return nil
	}
	izlenen := map[string]bool{}
	if agac, err := headTreeOf(dataDir, projeID, p.Dallar[p.AktifDal]); err == nil && agac != "" {
		if girdiler, err := agacHaritala(dataDir, projeID, agac); err == nil {
			for yol := range girdiler {
				izlenen[yol] = true
			}
		}
	}
	for yol, h := range hazirlikOku(dataDir, projeID) {
		if h.Silindi {
			delete(izlenen, yol)
		} else {
			izlenen[yol] = true
		}
	}
	return izlenen
}
