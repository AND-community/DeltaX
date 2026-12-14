package eklenti

// export.go — bir projenin tüm geçmişini (nesneler/ + calisma/ + meta.json)
// tek bir .zip arşivine paketler. Bu tamamen yerel bir işlemdir, hiçbir
// ağ trafiği üretmez — yedekleme ya da grup dışına paylaşım içindir.

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

// projeDisaAktar, projenin kök dizinini (meta.json, nesneler/, calisma/)
// hedefKlasor altında "<proje adı>-<zaman>.zip" adlı bir arşive yazar ve
// oluşan dosyanın tam yolunu döndürür.
func projeDisaAktar(dataDir, projeID, projeAd, hedefKlasor string) (string, error) {
	kok := projeKokDizini(dataDir, projeID)
	if _, err := os.Stat(kok); err != nil {
		return "", fmt.Errorf(dil.T("proje bulunamadı: %w"), err)
	}
	if strings.TrimSpace(hedefKlasor) == "" {
		return "", errors.New(dil.T("hedef klasör boş olamaz"))
	}
	if err := os.MkdirAll(hedefKlasor, 0o700); err != nil {
		return "", err
	}

	hedefDosya := filepath.Join(hedefKlasor, fmt.Sprintf("%s-%s.zip", dosyaAdiTemizle(projeAd), time.Now().Format("20060102-150405")))
	f, err := os.Create(hedefDosya)
	if err != nil {
		return "", err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	ekle := func(ad, yol string) error {
		w, err := zw.Create(ad)
		if err != nil {
			return err
		}
		src, err := os.Open(yol)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(w, src)
		return err
	}
	// Nesneler ve meta.json projenin kök klasöründen; çalışma klasörü —
	// kullanıcının kendi klasörü de olabilir — taramayla (yok sayılanlar ve
	// .git olmadan) calisma/ altına.
	varsayilanCalisma := projeCalismaDizini(dataDir, projeID)
	werr := filepath.WalkDir(kok, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == varsayilanCalisma {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == dosya.KilitDosyasi {
			return nil // işlem kilidi; arşive girmez (bkz. projeKilitle)
		}
		rel, err := filepath.Rel(kok, path)
		if err != nil {
			return err
		}
		return ekle(filepath.ToSlash(rel), path)
	})
	if werr == nil {
		calisma := varsayilanCalisma
		if p, err := projeOku(dataDir, projeID); err == nil {
			calisma = p.calismaDizini(dataDir)
		}
		if _, err := os.Stat(calisma); err == nil {
			dosyalar, _, err := calismaTara(calisma)
			werr = err
			for _, d := range dosyalar {
				if werr != nil {
					break
				}
				werr = ekle("calisma/"+d.rel, d.tam)
			}
		}
	}
	if werr != nil {
		zw.Close() //nolint:errcheck
		os.Remove(hedefDosya)
		return "", werr
	}
	if err := zw.Close(); err != nil {
		os.Remove(hedefDosya)
		return "", err
	}
	return hedefDosya, nil
}

// dosyaAdiTemizle, proje adını dosya sistemlerinde sorun çıkarabilecek
// karakterlerden arındırır.
func dosyaAdiTemizle(ad string) string {
	var b strings.Builder
	for _, r := range ad {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	sonuc := strings.TrimSpace(b.String())
	if sonuc == "" {
		return "proje"
	}
	return sonuc
}

// varsayilanDisaAktarKlasoru, kullanıcının ev dizinini (varsa Desktop
// alt klasörünü) öneri olarak döndürür.
func varsayilanDisaAktarKlasoru() string {
	ev, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	if info, err := os.Stat(filepath.Join(ev, "Desktop")); err == nil && info.IsDir() {
		return filepath.Join(ev, "Desktop")
	}
	return ev
}
