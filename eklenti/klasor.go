package eklenti

// klasor.go — projenin çalışma klasörünü kullanıcının seçtiği bir klasöre
// bağlamak. git'te deponun klasörü neyse DeltaX'te çalışma klasörü odur:
// dosyalar kendi editörünle, kendi klasöründe düzenlenir; DeltaX'in nesne
// deposu ve meta.json yine AND'ın veri klasöründe durur (kullanıcının
// klasörüne hiçbir DeltaX dosyası yazılmaz).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// klasorDegisimi, calismaKlasorunuDegistir'in yaptığını anlatır.
type klasorDegisimi struct {
	yazilan int  // yeni klasöre çıkarılan (son kayıttaki) dosya sayısı
	doluydu bool // yeni klasörde zaten dosya vardı; hiçbir şey yazılmadı
}

// ayniYol, iki yolun aynı klasörü gösterip göstermediğini söyler (Windows'ta
// büyük/küçük harf duyarsız).
func ayniYol(a, b string) bool {
	rel, err := filepath.Rel(a, b)
	return err == nil && rel == "."
}

// icinde, alt'ın ust'ün kendisi ya da onun içinde bir yol olup olmadığını söyler.
func icinde(ust, alt string) bool {
	rel, err := filepath.Rel(ust, alt)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// tumProjeler, bu düğümdeki bütün projelerdir (grup ayrımı yapmadan).
func tumProjeler(dataDir string) []Proje {
	girdiler, err := os.ReadDir(projelerDizini(dataDir))
	if err != nil {
		return nil
	}
	var out []Proje
	for _, g := range girdiler {
		if !g.IsDir() {
			continue
		}
		if p, err := projeOku(dataDir, g.Name()); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// calismaKlasoruDogrula, kullanıcının projeID için seçtiği klasörü denetler ve
// temizlenmiş tam yolunu döndürür. Klasörün var olması gerekmez. Reddedilenler:
// göreli yol, dosya, dosya sisteminin kökü, ev klasörünün kendisi, DeltaX'in
// veri klasörü (ya da onu içeren bir klasör) ve başka bir projenin klasörüyle
// iç içe geçen klasörler. Projenin kendi varsayılan klasörü her zaman geçerlidir.
func calismaKlasoruDogrula(dataDir, projeID, yol string) (string, error) {
	yol = strings.TrimSpace(yol)
	if yol == "" {
		return "", errors.New(dil.T("klasör yolu boş olamaz"))
	}
	if !filepath.IsAbs(yol) {
		return "", fmt.Errorf(dil.T("klasörün tam yolunu yaz (göreli yol olmaz): %s"), yol)
	}
	yol = filepath.Clean(yol)
	if ayniYol(yol, projeCalismaDizini(dataDir, projeID)) {
		return yol, nil
	}
	if filepath.Dir(yol) == yol {
		return "", errors.New(dil.T("sürücünün kökü proje klasörü olamaz; içinde bir klasör seç"))
	}
	if ev, err := os.UserHomeDir(); err == nil && ayniYol(ev, yol) {
		return "", errors.New(dil.T("ev klasörünün kendisi proje klasörü olamaz; içinde bir klasör seç"))
	}
	if kok := kokDizin(dataDir); icinde(kok, yol) || icinde(yol, kok) {
		return "", errors.New(dil.T("DeltaX'in kendi veri klasörü ya da onu içeren bir klasör proje klasörü olamaz"))
	}
	if info, err := os.Stat(yol); err == nil && !info.IsDir() {
		return "", fmt.Errorf(dil.T("bu yol bir dosya, klasör değil: %s"), yol)
	} else if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	for _, diger := range tumProjeler(dataDir) {
		if diger.ID == projeID || diger.CalismaYolu == "" {
			continue
		}
		if icinde(diger.CalismaYolu, yol) || icinde(yol, diger.CalismaYolu) {
			return "", fmt.Errorf(dil.T("bu klasör \"%s\" projesinin klasörüyle iç içe: %s"), safe(diger.Ad), diger.CalismaYolu)
		}
	}
	return yol, nil
}

// calismaKlasorunuDegistir, projenin çalışma klasörünü yeniYol'a bağlar (boşsa
// DeltaX'in kendi klasörüne geri döner) ve meta.json'a yazar.
//
// Yeni klasörde izlenecek dosya yoksa son kayıt oraya çıkarılır; varsa hiçbir
// şey yazılmaz ya da silinmez (var olan kodunu projeye almak için: bağla,
// Değişiklikler'de gör, kaydet). Eski klasöre dokunulmaz. Eski klasörde
// kaydedilmemiş değişiklik varsa — yeni klasöre taşınmayacakları için —
// bağlama yapılmaz; eski klasör artık yoksa (taşınmış/silinmiş) yapılır.
func calismaKlasorunuDegistir(dataDir string, p Proje, yeniYol string) (Proje, klasorDegisimi, error) {
	var sonuc klasorDegisimi
	birak, err := projeKilitle(dataDir, p.ID)
	if err != nil {
		return p, sonuc, err
	}
	defer birak()
	if p, err = projeOku(dataDir, p.ID); err != nil {
		return p, sonuc, err
	}
	hedef := projeCalismaDizini(dataDir, p.ID)
	if strings.TrimSpace(yeniYol) != "" {
		yol, err := calismaKlasoruDogrula(dataDir, p.ID, yeniYol)
		if err != nil {
			return p, sonuc, err
		}
		hedef = yol
	}
	eski := p.calismaDizini(dataDir)
	if ayniYol(eski, hedef) {
		return p, sonuc, errors.New(dil.T("proje zaten bu klasörde"))
	}
	headTree, err := headTreeOf(dataDir, p.ID, p.Dallar[p.AktifDal])
	if err != nil {
		return p, sonuc, err
	}
	if info, err := os.Stat(eski); err == nil && info.IsDir() {
		d, err := durumHesapla(dataDir, p.ID, eski, headTree)
		if err != nil {
			return p, sonuc, err
		}
		if !d.temizMi() {
			yollar := append(append(append([]string{}, d.Degisen...), d.Eklenen...), d.Silinen...)
			sort.Strings(yollar)
			return p, sonuc, errors.New(dil.F("önce bu dosyalardaki değişiklikleri kaydet ya da geri al: %s", yolListesi(yollar)))
		}
	}

	if err := os.MkdirAll(hedef, calismaDizinIzni); err != nil {
		return p, sonuc, err
	}
	dosyalar, atlanan, err := calismaTara(hedef)
	if err != nil {
		return p, sonuc, err
	}
	if len(dosyalar)+len(atlanan) > 0 {
		sonuc.doluydu = true
	} else if headTree != "" {
		if err := dalaGec(dataDir, p.ID, hedef, "", headTree); err != nil {
			return p, sonuc, err
		}
		agac, err := agacOku(dataDir, p.ID, headTree)
		if err != nil {
			return p, sonuc, err
		}
		sonuc.yazilan = len(agac.Girdiler)
	}

	p.CalismaYolu = hedef
	if ayniYol(hedef, projeCalismaDizini(dataDir, p.ID)) {
		p.CalismaYolu = ""
	}
	return p, sonuc, projeKaydet(dataDir, p)
}
