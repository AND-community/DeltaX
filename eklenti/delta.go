package eklenti

// delta.go — ikili delta: bir nesnenin, alıcıda zaten olan bir taban nesneye
// göre "tabandan kopyala" ve "yeni bayt ekle" komutlarıyla kodlanması. Paket
// aktarımında değişen bir dosya, karşı tarafın bildiği eski sürümüne göre
// gönderilir (bkz. paket_delta.go).
//
// Biçim: uvarint(taban boyutu) uvarint(hedef boyutu) ve ardından komutlar:
//
//	1 uvarint(konum) uvarint(uzunluk)   tabanın [konum, konum+uzunluk) aralığını kopyala
//	2 uvarint(uzunluk) bayt…            bu baytları ekle

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
)

const (
	deltaKopyala byte = 1
	deltaEkle    byte = 2
)

// deltaAdayi, bir blok özetinin tabanda tutulan en çok konum sayısıdır;
// tekrarlı veride eşleştirmeyi doğrusal tutar.
const deltaAdayi = 4

// errDeltaBozuk kullanıcıya gösterilmez: bozuk delta, hash'i tutmayan bir
// paket girdisi gibi atlanır.
var errDeltaBozuk = errors.New("bozuk delta")

// deltaBlogu, tabanın bölündüğü blok boyutudur: en az 16 bayt, büyük
// tabanlarda dizin bir milyon bloğu aşmasın diye büyür.
func deltaBlogu(n int) int {
	b := 16
	for n/b > 1<<20 {
		b *= 2
	}
	return b
}

// deltaCarpani, kayan özetin (Rabin-Karp) çarpanıdır.
const deltaCarpani = 0x01000193

func deltaOzeti(b []byte) uint32 {
	var h uint32
	for _, c := range b {
		h = h*deltaCarpani + uint32(c)
	}
	return h
}

// deltaOlustur, tabandan hedefi kuran deltadır. Eşleşme yoksa delta hedefin
// kendisini (tek bir ekleme komutu) taşır; işe yarayıp yaramadığına çağıran
// boyuta bakarak karar verir.
func deltaOlustur(taban, hedef []byte) []byte {
	out := binary.AppendUvarint(nil, uint64(len(taban)))
	out = binary.AppendUvarint(out, uint64(len(hedef)))
	ekle := func(b []byte) {
		if len(b) > 0 {
			out = append(out, deltaEkle)
			out = binary.AppendUvarint(out, uint64(len(b)))
			out = append(out, b...)
		}
	}
	B := deltaBlogu(len(taban))
	if len(taban) < B || len(hedef) < B || len(taban) > math.MaxInt32 {
		ekle(hedef)
		return out
	}
	dizin := make(map[uint32][]int32, len(taban)/B)
	for i := 0; i+B <= len(taban); i += B {
		h := deltaOzeti(taban[i : i+B])
		if len(dizin[h]) < deltaAdayi {
			dizin[h] = append(dizin[h], int32(i))
		}
	}
	// ust, çarpanın B-1. kuvvetidir: kayan özetten çıkan baytın ağırlığı.
	ust := uint32(1)
	for range B - 1 {
		ust *= deltaCarpani
	}
	bas := 0 // henüz yazılmamış ekleme baytlarının başı
	i := 0
	h := deltaOzeti(hedef[:B])
	for i+B <= len(hedef) {
		enIyi, enUzun, geri := -1, 0, 0
		for _, a := range dizin[h] {
			k := int(a)
			if !bytes.Equal(taban[k:k+B], hedef[i:i+B]) {
				continue
			}
			n := B
			for k+n < len(taban) && i+n < len(hedef) && taban[k+n] == hedef[i+n] {
				n++
			}
			g := 0
			for g < i-bas && k-g > 0 && taban[k-g-1] == hedef[i-g-1] {
				g++
			}
			if n+g > enUzun {
				enIyi, enUzun, geri = k, n+g, g
			}
		}
		if enIyi >= 0 {
			ekle(hedef[bas : i-geri])
			out = append(out, deltaKopyala)
			out = binary.AppendUvarint(out, uint64(enIyi-geri))
			out = binary.AppendUvarint(out, uint64(enUzun))
			i += enUzun - geri
			bas = i
			if i+B <= len(hedef) {
				h = deltaOzeti(hedef[i : i+B])
			}
			continue
		}
		if i+B < len(hedef) {
			h = (h-uint32(hedef[i])*ust)*deltaCarpani + uint32(hedef[i+B])
		}
		i++
	}
	ekle(hedef[bas:])
	return out
}

// deltaUygula, deltayı tabana uygular. Taban boyutu tutmayan, sınır dışına
// kopyalayan, bildirdiğinden farklı (ya da maxDosyaBoyutu'ndan büyük) çıktı
// üreten deltalar reddedilir.
func deltaUygula(taban, delta []byte) ([]byte, error) {
	oku := func() (uint64, bool) {
		x, n := binary.Uvarint(delta)
		if n <= 0 {
			return 0, false
		}
		delta = delta[n:]
		return x, true
	}
	tb, ok := oku()
	if !ok || tb != uint64(len(taban)) {
		return nil, errDeltaBozuk
	}
	hb, ok := oku()
	if !ok || hb > maxDosyaBoyutu+1 {
		return nil, errDeltaBozuk
	}
	out := make([]byte, 0, hb)
	for len(delta) > 0 {
		op := delta[0]
		delta = delta[1:]
		switch op {
		case deltaKopyala:
			konum, ok1 := oku()
			uzunluk, ok2 := oku()
			if !ok1 || !ok2 || konum > uint64(len(taban)) || uzunluk > uint64(len(taban))-konum || uzunluk > hb-uint64(len(out)) {
				return nil, errDeltaBozuk
			}
			out = append(out, taban[konum:konum+uzunluk]...)
		case deltaEkle:
			uzunluk, ok := oku()
			if !ok || uzunluk > uint64(len(delta)) || uzunluk > hb-uint64(len(out)) {
				return nil, errDeltaBozuk
			}
			out = append(out, delta[:uzunluk]...)
			delta = delta[uzunluk:]
		default:
			return nil, errDeltaBozuk
		}
	}
	if uint64(len(out)) != hb {
		return nil, errDeltaBozuk
	}
	return out, nil
}
