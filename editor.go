package main

// editor.go — çalışma klasöründeki dosyaları AND'ın dışına çıkmadan
// listeleme/oluşturma/düzenleme/silme. Buradaki işlemler yalnızca çalışma
// klasörünü etkiler; sürüm kontrolüne (nesne deposu) hiç dokunmaz — bir
// dosyayı düzenlemek ancak "Kaydet (Commit)" ile bir kayda dönüşür.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/lucian95511/and/dil"
	"github.com/lucian95511/and/internal/dosya"
)

const maxDuzenlenebilirBoyut = 2 * 1024 * 1024 // 2 MB — daha büyüğü yerleşik düzenleyiciyle (terminal ya da masaüstü) açılmaz

// gecerliGoreliYol, kullanıcının elle yazdığı bir dosya yolunun çalışma
// klasörünün dışına (ör. "../../etc/passwd" gibi) çıkmadığını doğrular.
func gecerliGoreliYol(rel string) bool {
	if strings.TrimSpace(rel) == "" {
		return false
	}
	temiz := filepath.ToSlash(filepath.Clean(rel))
	if temiz == "." || temiz == ".." || strings.HasPrefix(temiz, "../") {
		return false
	}
	// filepath.IsAbs yalnızca derlendiği platformun mutlak yol biçimini
	// tanır (Windows'ta "/x" göreli sayılır); kullanıcı girdisi her iki
	// biçimde de gelebileceğinden ikisini de reddet.
	if filepath.IsAbs(temiz) || strings.HasPrefix(temiz, "/") {
		return false
	}
	return true
}

// dosyaListesiOku, çalışma klasöründeki izlenen ve izlenebilecek dosyaları
// listeler; yok sayılanlar (.git, node_modules …) listede yer almaz.
func dosyaListesiOku(calismaDir string) ([]string, error) {
	dosyalar, atlanan, err := calismaTara(calismaDir)
	if err != nil {
		return nil, err
	}
	liste := make([]string, 0, len(dosyalar)+len(atlanan))
	for _, d := range dosyalar {
		liste = append(liste, d.rel)
	}
	liste = append(liste, atlanan...)
	sort.Strings(liste)
	return liste, nil
}

func dosyaIcerigiOku(calismaDir, rel string) (string, error) {
	if !gecerliGoreliYol(rel) {
		return "", errors.New(dil.T("geçersiz dosya yolu"))
	}
	full := filepath.Join(calismaDir, filepath.FromSlash(rel))
	info, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	if info.Size() > maxDuzenlenebilirBoyut {
		return "", fmt.Errorf(dil.T("dosya çok büyük (%.1f MB) — yerleşik düzenleyiciyle açılamaz, harici bir editör kullan"), float64(info.Size())/(1<<20))
	}
	data, err := os.ReadFile(full)
	return string(data), err
}

func dosyaIcerigiYaz(calismaDir, rel, icerik string) error {
	if !gecerliGoreliYol(rel) {
		return errors.New(dil.T("geçersiz dosya yolu"))
	}
	full := filepath.Join(calismaDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), calismaDizinIzni); err != nil {
		return err
	}
	return dosya.AtomikYaz(full, []byte(icerik), calismaDosyaIzni)
}

func dosyaSil(calismaDir, rel string) error {
	if !gecerliGoreliYol(rel) {
		return errors.New(dil.T("geçersiz dosya yolu"))
	}
	return os.Remove(filepath.Join(calismaDir, filepath.FromSlash(rel)))
}
