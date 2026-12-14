package eklenti

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// farkiUygula, fark satırlarından eski ve yeni metni geri kurar.
func farkiUygula(satirlar []DiffSatiri) (eski, yeni []string) {
	for _, s := range satirlar {
		switch s.Tip {
		case ' ':
			eski, yeni = append(eski, s.Metin), append(yeni, s.Metin)
		case '-':
			eski = append(eski, s.Metin)
		case '+':
			yeni = append(yeni, s.Metin)
		}
	}
	return
}

// lcsUzunlugu, en uzun ortak alt dizinin uzunluğudur (küçük girdiler için
// karşılaştırma ölçütü).
func lcsUzunlugu(a, b []string) int {
	dp := make([][]int, len(a)+1)
	for i := range dp {
		dp[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	return dp[0][0]
}

func esitDizi(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestSatirDiff_EnKisaFark: rastgele girdilerde fark iki metni de doğru geri
// kurar ve en kısa farktır (ortak satır sayısı LCS'ye eşit).
func TestSatirDiff_EnKisaFark(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	harfler := []string{"a", "b", "c", "d", ""}
	for deneme := 0; deneme < 500; deneme++ {
		a := make([]string, r.Intn(30))
		b := make([]string, r.Intn(30))
		for i := range a {
			a[i] = harfler[r.Intn(len(harfler))]
		}
		for i := range b {
			b[i] = harfler[r.Intn(len(harfler))]
		}
		metin := func(s []string) []byte {
			if len(s) == 0 {
				return nil
			}
			return []byte(strings.Join(s, "\n") + "\n")
		}
		satirlar := satirDiff(metin(a), metin(b))
		eski, yeni := farkiUygula(satirlar)
		if !esitDizi(eski, a) || !esitDizi(yeni, b) {
			t.Fatalf("geri kurulamadı: a=%q b=%q fark=%v", a, b, satirlar)
		}
		ortak := 0
		for _, s := range satirlar {
			if s.Tip == ' ' {
				ortak++
			}
		}
		if lcs := lcsUzunlugu(a, b); ortak != lcs {
			t.Fatalf("en kısa fark değil: ortak %d, LCS %d (a=%q b=%q)", ortak, lcs, a, b)
		}
	}
}

// TestSatirDiff_BuyukDosya: 200 000 satırlık dosyada birkaç değişiklik hızlı
// ve doğru bulunur.
func TestSatirDiff_BuyukDosya(t *testing.T) {
	var eski, yeni strings.Builder
	for i := range 200000 {
		fmt.Fprintf(&eski, "satır %d\n", i)
		switch i {
		case 10, 100000, 199990:
			fmt.Fprintf(&yeni, "DEĞİŞTİ %d\n", i)
		default:
			fmt.Fprintf(&yeni, "satır %d\n", i)
		}
	}
	bas := time.Now()
	satirlar := satirDiff([]byte(eski.String()), []byte(yeni.String()))
	if sure := time.Since(bas); sure > 3*time.Second {
		t.Errorf("çok yavaş: %v", sure)
	}
	if e, s := diffSay(satirlar); e != 3 || s != 3 {
		t.Errorf("eklenen %d, silinen %d; 3 ve 3 beklenirdi", e, s)
	}
}

// TestSatirDiff_TamamenFarkli: her satırı farklı iki büyük dosyada fark
// (bütçe aşılsa bile) çabuk biter ve doğrudur.
func TestSatirDiff_TamamenFarkli(t *testing.T) {
	var eski, yeni strings.Builder
	for i := range 60000 {
		fmt.Fprintf(&eski, "eski %d\n", i)
		fmt.Fprintf(&yeni, "yeni %d\n", i)
	}
	bas := time.Now()
	satirlar := satirDiff([]byte(eski.String()), []byte(yeni.String()))
	if sure := time.Since(bas); sure > 5*time.Second {
		t.Errorf("çok yavaş: %v", sure)
	}
	e, y := farkiUygula(satirlar)
	if len(e) != 60000 || len(y) != 60000 || e[59999] != "eski 59999" || y[0] != "yeni 0" {
		t.Error("geri kurulamadı")
	}
}

func TestIkiliMi(t *testing.T) {
	if ikiliMi([]byte("düz metin\nsatır\n")) {
		t.Error("metin ikili sayıldı")
	}
	if !ikiliMi([]byte("PNG\x00\x01\x02")) {
		t.Error("NUL baytı olan içerik ikili sayılmalı")
	}
}

// TestDosyaFarki_Sinirlar: eski 2000 satır sınırı kalktı; ikili dosyanın
// satır farkı hesaplanmaz.
func TestDosyaFarki_Sinirlar(t *testing.T) {
	dataDir, projeID, calisma := yeniTestProjesi(t)
	var b strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&b, "%d\n", i)
	}
	yazDosya(t, calisma, "uzun.txt", b.String())
	yazDosya(t, calisma, "resim.bin", "\x00\x01\x02")
	agac, _, _, err := agacOlustur(dataDir, projeID, calisma)
	if err != nil {
		t.Fatal(err)
	}
	yazDosya(t, calisma, "uzun.txt", b.String()+"son\n")
	yazDosya(t, calisma, "resim.bin", "\x00\x01\x03")
	satirlar, err := dosyaFarkiHesapla(dataDir, projeID, calisma, agac, "uzun.txt")
	if err != nil {
		t.Fatalf("5000 satırlık dosyanın farkı hesaplanmalı: %v", err)
	}
	if e, s := diffSay(satirlar); e != 1 || s != 0 {
		t.Errorf("eklenen %d silinen %d", e, s)
	}
	if _, err := dosyaFarkiHesapla(dataDir, projeID, calisma, agac, "resim.bin"); !errors.Is(err, errIkiliDosya) {
		t.Errorf("ikili dosya için errIkiliDosya beklenirdi: %v", err)
	}
}
