package eklenti

// fark.go — satır farkı: Myers'ın O(ND) algoritması, doğrusal bellekle
// (ortadaki yılanı iki uçtan arayıp böl-ve-yönet; GNU diff'in compareseq'i
// gibi). Satırlar önce tamsayılara çevrilir, ortak baş ve son ayıklanır.
// Toplam iş bir bütçeyle sınırlıdır: bütçe biterse kalan bölge "tamamı
// silindi, tamamı eklendi" sayılır — fark yine doğrudur, yalnızca en kısa
// olmayabilir. Böylece tamamen farklı iki büyük dosya da çabuk biter.

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// farkButcesi, bir farkın en çok kaç köşegen adımı süreceğidir.
const farkButcesi = 20_000_000

var errIkiliDosya = errors.New(dil.K("ikili dosya — satır farkı gösterilmez"))

// ikiliMi, içeriğin metin değil ikili (binary) olup olmadığını git'in
// yöntemiyle tahmin eder: ilk 8000 baytta NUL varsa ikilidir.
func ikiliMi(data []byte) bool {
	if len(data) > 8000 {
		data = data[:8000]
	}
	return bytes.IndexByte(data, 0) >= 0
}

// iceriklerinFarki, bir dosyanın iki sürümünün satır farkıdır. İkili
// dosyada errIkiliDosya, aşırı uzun dosyada hata döner.
func iceriklerinFarki(eski, yeni []byte, yol string) ([]DiffSatiri, error) {
	if ikiliMi(eski) || ikiliMi(yeni) {
		return nil, hataCevir(errIkiliDosya)
	}
	if satirSayisi(eski) > maxDiffSatir || satirSayisi(yeni) > maxDiffSatir {
		return nil, fmt.Errorf(dil.T("dosya çok fazla satır içeriyor — satır bazlı fark atlandı: %s"), yol)
	}
	return satirDiff(eski, yeni), nil
}

// farkIsaretle, a'dan b'ye en kısa (bütçe içinde) düzenlemeyi bulur:
// silinen[i], a[i]'nin; eklenen[j], b[j]'nin değiştiğini söyler.
func farkIsaretle(a, b []string) (silinen, eklenen []bool) {
	kimlik := make(map[string]int, len(a)+len(b))
	sayilar := func(s []string) []int {
		out := make([]int, len(s))
		for i, satir := range s {
			k, ok := kimlik[satir]
			if !ok {
				k = len(kimlik)
				kimlik[satir] = k
			}
			out[i] = k
		}
		return out
	}
	f := &farkci{a: sayilar(a), b: sayilar(b), butce: farkButcesi}
	f.silinen = make([]bool, len(a))
	f.eklenen = make([]bool, len(b))
	n := len(a) + len(b) + 3
	f.ileri = make([]int, n)
	f.geri = make([]int, n)
	f.kaydir = len(b) + 1
	f.karsilastir(0, len(a), 0, len(b))
	return f.silinen, f.eklenen
}

type farkci struct {
	a, b             []int
	silinen, eklenen []bool
	ileri, geri      []int // köşegen başına en ileri/geri x (dizin: k + kaydir)
	kaydir           int
	butce            int
}

// karsilastir, a[x0:x1] ile b[y0:y1]'i karşılaştırıp değişenleri işaretler.
func (f *farkci) karsilastir(x0, x1, y0, y1 int) {
	for x0 < x1 && y0 < y1 && f.a[x0] == f.b[y0] {
		x0, y0 = x0+1, y0+1
	}
	for x1 > x0 && y1 > y0 && f.a[x1-1] == f.b[y1-1] {
		x1, y1 = x1-1, y1-1
	}
	switch {
	case x0 == x1:
		for ; y0 < y1; y0++ {
			f.eklenen[y0] = true
		}
		return
	case y0 == y1:
		for ; x0 < x1; x0++ {
			f.silinen[x0] = true
		}
		return
	}
	xo, yo, ok := f.ortaYilan(x0, x1, y0, y1)
	if !ok {
		for x := x0; x < x1; x++ {
			f.silinen[x] = true
		}
		for y := y0; y < y1; y++ {
			f.eklenen[y] = true
		}
		return
	}
	f.karsilastir(x0, xo, y0, yo)
	f.karsilastir(xo, x1, yo, y1)
}

// ortaYilan, en kısa düzenleme yolunun ortasındaki bir noktayı bulur: ileri
// ve geri aramalar aynı köşegende buluşana kadar her iki uçtan bir adım
// genişler. Bütçe biterse ok=false döner.
func (f *farkci) ortaYilan(x0, x1, y0, y1 int) (int, int, bool) {
	ileri, geri, k0 := f.ileri, f.geri, f.kaydir
	kmin, kmax := x0-y1, x1-y0
	imid, gmid := x0-y0, x1-y1
	imin, imax, gmin, gmax := imid, imid, gmid, gmid
	tek := (imid-gmid)&1 != 0
	ileri[imid+k0] = x0
	geri[gmid+k0] = x1
	const sonsuz = int(^uint(0) >> 1)
	for {
		if imin > kmin {
			imin--
			ileri[imin-1+k0] = -1
		} else {
			imin++
		}
		if imax < kmax {
			imax++
			ileri[imax+1+k0] = -1
		} else {
			imax--
		}
		for k := imax; k >= imin; k -= 2 {
			f.butce--
			alt, ust := ileri[k-1+k0], ileri[k+1+k0]
			x := ust
			if alt >= ust {
				x = alt + 1
			}
			y := x - k
			for x < x1 && y < y1 && f.a[x] == f.b[y] {
				x, y = x+1, y+1
			}
			ileri[k+k0] = x
			if tek && gmin <= k && k <= gmax && geri[k+k0] <= x {
				return x, y, true
			}
		}
		if gmin > kmin {
			gmin--
			geri[gmin-1+k0] = sonsuz
		} else {
			gmin++
		}
		if gmax < kmax {
			gmax++
			geri[gmax+1+k0] = sonsuz
		} else {
			gmax--
		}
		for k := gmax; k >= gmin; k -= 2 {
			f.butce--
			alt, ust := geri[k-1+k0], geri[k+1+k0]
			x := ust - 1
			if alt < ust {
				x = alt
			}
			y := x - k
			for x > x0 && y > y0 && f.a[x-1] == f.b[y-1] {
				x, y = x-1, y-1
			}
			geri[k+k0] = x
			if !tek && imin <= k && k <= imax && x <= ileri[k+k0] {
				return x, y, true
			}
		}
		if f.butce < 0 {
			return 0, 0, false
		}
	}
}

// farkSatirlari, işaretlerden fark satırlarını kurar: değişen her bölümde
// önce silinenler, sonra eklenenler.
func farkSatirlari(a, b []string, silinen, eklenen []bool) []DiffSatiri {
	out := make([]DiffSatiri, 0, max(len(a), len(b)))
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && silinen[i]:
			out = append(out, DiffSatiri{'-', a[i]})
			i++
		case j < len(b) && eklenen[j]:
			out = append(out, DiffSatiri{'+', b[j]})
			j++
		default:
			out = append(out, DiffSatiri{' ', a[i]})
			i, j = i+1, j+1
		}
	}
	return out
}
