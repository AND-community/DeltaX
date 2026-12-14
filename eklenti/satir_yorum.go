package eklenti

// satir_yorum.go — birleştirme isteklerinde satıra yorum (GitHub'daki
// inceleme yorumu): yorum olayı dosyayı, satırı ve isteğin o anki ucunu
// taşır. Dosya isteğin değiştirdiği (silmediği) dosyalardan olmalı; satır
// uçtaki dosyanın içinde kalmalıdır. Zaman çizelgesi satırı kayıttan alıntılar.

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// dosyaSatirlari, bir kayıttaki dosyanın satırlarıdır.
func dosyaSatirlari(dataDir, projeID, kayit, yol string) ([]string, error) {
	agac, err := kayitAgacHaritasi(dataDir, projeID, kayit)
	if err != nil {
		return nil, err
	}
	g, ok := agac[yol]
	if !ok {
		return nil, fmt.Errorf(dil.T("%s kaydında böyle bir dosya yok: %s"), kisaHash(kayit), yol)
	}
	metin, err := gezginDosyaOku(dataDir, projeID, g)
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(metin, "\n"), "\n"), nil
}

// satirAlintisi, kayıttaki dosyanın satırıdır (okunamazsa boş).
func satirAlintisi(dataDir, projeID, kayit, yol string, satir int) string {
	satirlar, err := dosyaSatirlari(dataDir, projeID, kayit, yol)
	if err != nil || satir < 1 || satir > len(satirlar) {
		return ""
	}
	return strings.TrimRight(satirlar[satir-1], "\r")
}

// istekSatirYorumu, isteğin değiştirdiği bir dosyanın satırına yorum yazar.
func istekSatirYorumu(dataDir, projeID string, g Grup, k Konu, yol string, satir int, metin string, ben Uye) (string, error) {
	if k.Tur != olayIstek {
		return "", errors.New(dil.T("satır yorumu yalnızca birleştirme isteklerinde yazılır"))
	}
	if strings.TrimSpace(metin) == "" {
		return "", errors.New(dil.T("yorum boş olamaz"))
	}
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return "", err
	}
	oz := istekOzetiCikar(dataDir, projeID, p, k)
	if oz.eksik {
		return "", errors.New(dil.T("isteğin kayıtları bu bilgisayarda yok — isteği açan üyeden çek iste"))
	}
	if oz.tabanBilinmiyor {
		return "", errors.New(tabanBilinmiyorMetni())
	}
	degisti := false
	for _, d := range oz.dosyalar {
		if d.Yol == yol && d.Tip != '-' {
			degisti = true
		}
	}
	if !degisti {
		return "", fmt.Errorf(dil.T("%s bu isteğin değiştirdiği dosyalardan değil"), yol)
	}
	satirlar, err := dosyaSatirlari(dataDir, projeID, k.Uc, yol)
	if err != nil {
		return "", err
	}
	if satir < 1 || satir > len(satirlar) {
		return "", fmt.Errorf(dil.T("satır 1 ile %d arasında olmalı"), len(satirlar))
	}
	return konuyaOlayEkle(dataDir, projeID, g, k, ben.PeerID, Olay{Tur: olayYorum, Metin: metin, Yol: yol, Satir: satir, Kayit: k.Uc, Yazar: ben.Ad})
}

// dosyaYorumlari, konunun bir dosyaya yazılmış satır yorumlarıdır.
func dosyaYorumlari(k Konu, yol string) []KonuGirdisi {
	var out []KonuGirdisi
	for _, e := range k.Gecmis {
		if e.Tur == olayYorum && e.Yol == yol {
			out = append(out, e)
		}
	}
	return out
}
