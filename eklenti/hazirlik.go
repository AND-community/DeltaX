package eklenti

// hazirlik.go — seçerek kaydetme (git'in index'i, dosya düzeyinde). Hiçbir
// şey hazırlanmamışsa kayıt eskisi gibi bütün çalışma klasörünü alır. Bir
// dosya hazırlanınca (deltax ekle; Değişiklikler'de boşluk) o anki içeriği
// nesne deposuna yazılır ve HAZIRLIK.json'a girer; kayıt artık son kaydın
// ağacına yalnızca hazırlananları uygular, diğer değişiklikler klasörde
// bekler. Hazırlık varken dal değiştirme, birleştirme ve kayıt uygulama
// yapılmaz (hazırlık son kayda göredir, eskimesin).

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

// hazirGirdi, kayda hazırlanmış bir yoldur: içeriği (Hash, Boyut) ya da
// silindiği.
type hazirGirdi struct {
	Hash    string `json:"hash,omitempty"`
	Boyut   int64  `json:"boyut,omitempty"`
	Silindi bool   `json:"silindi,omitempty"`
}

func hazirlikYolu(dataDir, projeID string) string {
	return filepath.Join(projeKokDizini(dataDir, projeID), "HAZIRLIK.json")
}

// hazirlikOku, kayda hazırlanmış yollardır (yoksa boş).
func hazirlikOku(dataDir, projeID string) map[string]hazirGirdi {
	m := map[string]hazirGirdi{}
	if data, err := os.ReadFile(hazirlikYolu(dataDir, projeID)); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	for yol := range m {
		if !gecerliGoreliYol(yol) {
			delete(m, yol)
		}
	}
	return m
}

func hazirlikYaz(dataDir, projeID string, m map[string]hazirGirdi) error {
	if len(m) == 0 {
		hazirlikBosalt(dataDir, projeID)
		return nil
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(hazirlikYolu(dataDir, projeID), data, 0o600)
}

func hazirlikBosalt(dataDir, projeID string) { _ = os.Remove(hazirlikYolu(dataDir, projeID)) }

var errHazirlikVar = errors.New(dil.K("kayda hazırlanmış dosyalar var: önce kaydet ya da hazırlıktan çıkar"))

// hazirlikEngeli, hazırlık varken başlatılamayan işlemler için hatadır.
func hazirlikEngeli(dataDir, projeID string) error {
	if len(hazirlikOku(dataDir, projeID)) > 0 {
		return hataCevir(errHazirlikVar)
	}
	return nil
}

// yolSecilir, değişen bir yolun verilen yollardan biriyle (kendisi, içinde
// bulunduğu klasör ya da "." = hepsi) eşleşip eşleşmediğidir.
func yolSecilir(secilen []string, yol string) bool {
	for _, s := range secilen {
		s = strings.Trim(filepath.ToSlash(filepath.Clean(s)), "/")
		if s == "." || s == "" || s == yol || strings.HasPrefix(yol, s+"/") {
			return true
		}
	}
	return false
}

// hazirla, verilen yollardaki (klasörse içindeki) değişiklikleri kayda
// hazırlar ve hazırlanan yolları döndürür.
func hazirla(dataDir, projeID string, yollar []string) ([]string, error) {
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return nil, err
	}
	defer birak()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return nil, err
	}
	calisma := p.calismaDizini(dataDir)
	headAgac, err := headTreeOf(dataDir, projeID, p.Dallar[p.AktifDal])
	if err != nil {
		return nil, err
	}
	d, err := durumHesapla(dataDir, projeID, calisma, headAgac)
	if err != nil {
		return nil, err
	}
	m := hazirlikOku(dataDir, projeID)
	var hazirlanan []string
	for _, dd := range degisiklikListesi(d) {
		if !yolSecilir(yollar, dd.Yol) {
			continue
		}
		if dd.Tip == '-' {
			m[dd.Yol] = hazirGirdi{Silindi: true}
		} else {
			data, err := os.ReadFile(filepath.Join(calisma, filepath.FromSlash(dd.Yol)))
			if err != nil {
				return nil, err
			}
			h, err := nesneYaz(dataDir, projeID, 'B', data)
			if err != nil {
				return nil, err
			}
			m[dd.Yol] = hazirGirdi{Hash: h, Boyut: int64(len(data))}
		}
		hazirlanan = append(hazirlanan, dd.Yol)
	}
	if len(hazirlanan) == 0 {
		return nil, fmt.Errorf(dil.T("bu yollarda kaydedilmemiş değişiklik yok: %s"), strings.Join(yollar, ", "))
	}
	sort.Strings(hazirlanan)
	return hazirlanan, hazirlikYaz(dataDir, projeID, m)
}

// hazirliktanCikar, verilen yolları hazırlıktan çıkarır (dosyalara dokunmaz).
func hazirliktanCikar(dataDir, projeID string, yollar []string) ([]string, error) {
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return nil, err
	}
	defer birak()
	m := hazirlikOku(dataDir, projeID)
	var cikan []string
	for yol := range m {
		if yolSecilir(yollar, yol) {
			delete(m, yol)
			cikan = append(cikan, yol)
		}
	}
	sort.Strings(cikan)
	return cikan, hazirlikYaz(dataDir, projeID, m)
}

// izlemeyiBirak, verilen yollardaki (klasörse içindeki) kayıtlı dosyaları bir
// sonraki kayıtta depodan çıkarmak üzere hazırlar; dosyalar klasörde kalır
// (git rm --cached). Yok sayma kuralına uyan kayıtlı bir dosya ancak böyle
// izlenmez olur (bkz. izlenenYollar).
func izlemeyiBirak(dataDir, projeID string, yollar []string) ([]string, error) {
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return nil, err
	}
	defer birak()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return nil, err
	}
	headAgac, err := headTreeOf(dataDir, projeID, p.Dallar[p.AktifDal])
	if err != nil {
		return nil, err
	}
	girdiler, err := agacHaritala(dataDir, projeID, headAgac)
	if err != nil {
		return nil, err
	}
	m := hazirlikOku(dataDir, projeID)
	var birakilan []string
	for yol := range girdiler {
		if yolSecilir(yollar, yol) && !m[yol].Silindi {
			m[yol] = hazirGirdi{Silindi: true}
			birakilan = append(birakilan, yol)
		}
	}
	if len(birakilan) == 0 {
		return nil, fmt.Errorf(dil.T("bu yollarda izlenen (kayıtlı) dosya yok: %s"), strings.Join(yollar, ", "))
	}
	sort.Strings(birakilan)
	return birakilan, hazirlikYaz(dataDir, projeID, m)
}

// hazirlikAgaci, son kaydın ağacına hazırlanan değişiklikleri uygulayıp yeni
// ağacı yazar.
func hazirlikAgaci(dataDir, projeID, headAgac string, m map[string]hazirGirdi) (string, error) {
	girdiler, err := agacHaritala(dataDir, projeID, headAgac)
	if err != nil {
		return "", err
	}
	for yol, h := range m {
		if h.Silindi {
			delete(girdiler, yol)
			continue
		}
		girdiler[yol] = AgacGirdi{Yol: yol, Hash: h.Hash, Boyut: h.Boyut}
	}
	return agacYaz(dataDir, projeID, girdiler)
}

// hazirlikDurumu, Değişiklikler'in iki bölümüdür: hazırlanmış değişiklikler
// (son kayda göre) ve hazırlanmamış olanlar (hazırlanan içeriğe göre hâlâ
// farklı olan ya da hiç hazırlanmamış yollar).
func hazirlikDurumu(d DurumSonucu, m map[string]hazirGirdi, calisma string) (hazir, hazirDegil []DosyaDegisikligi) {
	degisen := map[string]byte{}
	for _, dd := range degisiklikListesi(d) {
		degisen[dd.Yol] = dd.Tip
	}
	for yol, h := range m {
		tip := byte('~')
		switch {
		case h.Silindi:
			tip = '-'
		case degisen[yol] == '+':
			tip = '+'
		}
		hazir = append(hazir, DosyaDegisikligi{Yol: yol, Tip: tip})
	}
	sort.Slice(hazir, func(i, j int) bool { return hazir[i].Yol < hazir[j].Yol })
	for _, dd := range degisiklikListesi(d) {
		h, var_ := m[dd.Yol]
		if var_ {
			if h.Silindi && dd.Tip == '-' {
				continue
			}
			if data, err := os.ReadFile(filepath.Join(calisma, filepath.FromSlash(dd.Yol))); err == nil && blobHash(data) == h.Hash {
				continue
			}
		}
		hazirDegil = append(hazirDegil, dd)
	}
	return hazir, hazirDegil
}

// kaydedilecekAgac, yeni bir kaydın ağacıdır: hazırlık varsa (ve hepsi
// istenmediyse) son kaydın ağacına hazırlananlar uygulanır; yoksa çalışma
// klasörünün anlık görüntüsü alınır. atlanan, çok büyük olduğu için kayda
// alınmayan dosya sayısıdır.
func kaydedilecekAgac(dataDir, projeID, calisma, headAgac string, hepsi bool) (agac string, atlanan int, err error) {
	if m := hazirlikOku(dataDir, projeID); len(m) > 0 && !hepsi {
		agac, err = hazirlikAgaci(dataDir, projeID, headAgac, m)
		return agac, 0, err
	}
	agac, _, buyukler, err := agacOlustur(dataDir, projeID, calisma)
	return agac, len(buyukler), err
}
