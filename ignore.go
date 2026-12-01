package main

// ignore.go — çalışma klasöründe sürüm kontrolünün dışında tutulacak
// dosyalar (yok sayma) ve klasörün taranması.
//
// Kurallar kökteki üç dosyadan bu sırayla okunur; sonra gelen kural öncekini
// ezer:
//   - .gitignore     — klasör aynı zamanda bir git deposuysa aynı kurallar geçerli olsun diye
//   - .deltaxignore  — DeltaX'e özgü kurallar
//   - .projeagignore — eski adı; hâlâ okunur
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
	"strings"
	"time"

	"github.com/lucian95511/and/dil"
	"github.com/lucian95511/and/internal/dosya"
)

const (
	deltaxIgnoreDosyasi  = ".deltaxignore"
	projeAgIgnoreDosyasi = ".projeagignore"
)

// yokSayKuraliDosyalari, okunma sırasıyla kural dosyalarıdır.
var yokSayKuraliDosyalari = []string{".gitignore", deltaxIgnoreDosyasi, projeAgIgnoreDosyasi}

type yokSayKurali struct {
	parcalar    []string // "/" ile bölünmüş desen
	olumsuz     bool     // "!" ile başlıyor: yeniden dahil eder
	yalnizDizin bool     // sonda "/" vardı
	kokeBagli   bool     // desen eğik çizgi içeriyordu: tam yol olarak eşleşir
}

// yokSayici, bir çalışma klasörünün yok sayma kurallarıdır. Sıfır değeri
// yalnızca her zaman yok sayılanları (.git, geçici dosyalar) uygular.
type yokSayici struct {
	kurallar []yokSayKurali
}

// yokSayiciOku, calismaDir kökündeki kural dosyalarını okur. Olmayan ya da
// okunamayan dosya kuralsız sayılır.
func yokSayiciOku(calismaDir string) yokSayici {
	var satirlar []string
	for _, ad := range yokSayKuraliDosyalari {
		data, err := os.ReadFile(filepath.Join(calismaDir, ad))
		if err != nil {
			continue
		}
		satirlar = append(satirlar, strings.Split(string(data), "\n")...)
	}
	return yokSayiciKur(satirlar...)
}

// yokSayiciKur, kural satırlarından bir yokSayici kurar.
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
	if strings.HasSuffix(rel, dosya.GeciciEk) {
		return true
	}
	parcalar := strings.Split(rel, "/")
	for _, p := range parcalar {
		if p == ".git" {
			return true
		}
	}
	if len(y.kurallar) == 0 {
		return false
	}
	for i := 1; i < len(parcalar); i++ {
		if y.eslesir(parcalar[:i], true) {
			return true
		}
	}
	return y.eslesir(parcalar, dizin)
}

// eslesir, yola uyan son kuralın sonucunu verir: "!" ile başlayan kural
// yeniden dahil eder, diğerleri yok sayar. Hiçbiri uymazsa yok sayılmaz.
func (y yokSayici) eslesir(parcalar []string, dizin bool) bool {
	sonuc := false
	for _, k := range y.kurallar {
		if k.yalnizDizin && !dizin {
			continue
		}
		var uyar bool
		if k.kokeBagli {
			uyar = parcalarEslesir(k.parcalar, parcalar)
		} else {
			uyar = globEslesir(k.parcalar[0], parcalar[len(parcalar)-1])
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

// calismaTara, çalışma klasöründeki izlenecek dosyaları listeler. Yok sayılan
// klasörlere (ve .git'e) hiç girilmez; sembolik bağlantılar ve sıradan dosya
// olmayan girdiler izlenmez. maxDosyaBoyutu'ndan büyük dosyalar atlanan
// listesine yazılır.
func calismaTara(calismaDir string) (dosyalar []taranan, atlanan []string, err error) {
	info, err := os.Stat(calismaDir)
	if err != nil {
		return nil, nil, fmt.Errorf(dil.T("çalışma klasörüne erişilemiyor (taşınmış ya da silinmiş olabilir): %s: %w"), calismaDir, err)
	}
	if !info.IsDir() {
		return nil, nil, fmt.Errorf(dil.T("çalışma klasörü bir klasör değil: %s"), calismaDir)
	}
	y := yokSayiciOku(calismaDir)
	err = filepath.WalkDir(calismaDir, func(yol string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if yol == calismaDir {
			return nil
		}
		rel, rerr := filepath.Rel(calismaDir, yol)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if y.yokSayilsinMi(rel, true) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || y.yokSayilsinMi(rel, false) {
			return nil
		}
		fi, ierr := d.Info()
		if ierr != nil {
			if errors.Is(ierr, fs.ErrNotExist) {
				return nil // tarama sürerken silindi
			}
			return ierr
		}
		if fi.Size() > maxDosyaBoyutu {
			atlanan = append(atlanan, rel)
			return nil
		}
		dosyalar = append(dosyalar, taranan{rel: rel, tam: yol, boyut: fi.Size(), zaman: fi.ModTime()})
		return nil
	})
	return dosyalar, atlanan, err
}
