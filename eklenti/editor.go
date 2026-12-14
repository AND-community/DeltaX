package eklenti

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
	"unicode"
	"unicode/utf8"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

const maxDuzenlenebilirBoyut = 2 * 1024 * 1024 // 2 MB — daha büyüğü yerleşik düzenleyiciyle (terminal ya da masaüstü) açılmaz

// Yerleşik düzenleyiciler dosyanın baytlarını olduğu gibi taşımaz: terminaldeki
// textarea sekmeyi dört boşluğa çevirir, "\r\n"yi iki satır sonu sayar,
// denetim karakterlerini atar ve en çok terminalSatirSiniri satır alır;
// masaüstünde AND metni pluginui.Safe'ten geçirir ("\r" ve yön işaretleri
// düşer, geçersiz UTF-8 U+FFFD olur). Bu yüzden dosya düzenleyiciye bir
// gösterime çevrilerek konur, kaydederken geri çevrilir (duzenlemeBicimi);
// gidiş-dönüşte bozulacak dosyalar (ikili, karışık satır sonlu…) hiç açılmaz.

// sekmeIsareti, terminal düzenleyicisinde sekme karakterinin gösterimidir:
// textarea sekmeyi tutamaz, kaydederken işaret yeniden sekme olur.
const sekmeIsareti = '⇥'

// terminalSatirSiniri, terminal düzenleyicisinin (bubbles textarea) aldığı en
// çok satır sayısıdır; fazlasını sessizce keser.
const terminalSatirSiniri = 10000

// duzenlemeBicimi, düzenleyicideki metnin dosyaya nasıl geri çevrileceğidir.
type duzenlemeBicimi struct {
	crlf     bool // dosyanın satır sonları "\r\n"
	terminal bool // sekmeler sekmeIsareti ile gösterilir
}

// yonIsaretiMi, AND'ın masaüstüne giden metinden attığı yön denetim
// karakterleridir (bkz. pluginui.Safe).
func yonIsaretiMi(r rune) bool {
	return r == 0x061c || r == 0x200e || r == 0x200f || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// duzenlemeyeHazirla, dosyanın içeriğini yerleşik düzenleyicide gösterilecek
// metne çevirir: "\r\n" "\n" olur, terminalde sekmeler sekmeIsareti olur.
// Gidiş-dönüşte birebir korunamayacak dosyalar için hata döner.
func duzenlemeyeHazirla(icerik string, terminal bool) (string, duzenlemeBicimi, error) {
	b := duzenlemeBicimi{terminal: terminal}
	acilamaz := func(neden string) (string, duzenlemeBicimi, error) {
		return "", b, fmt.Errorf(dil.T("bu dosya yerleşik düzenleyicide güvenle açılamaz (%s); kendi düzenleyicinle aç"), neden)
	}
	if !utf8.ValidString(icerik) {
		return acilamaz(dil.T("ikili dosya ya da UTF-8 olmayan metin"))
	}
	for _, r := range icerik {
		if r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		if unicode.IsControl(r) || (!terminal && yonIsaretiMi(r)) {
			return acilamaz(dil.T("özel denetim karakterleri içeriyor"))
		}
		if terminal && r == sekmeIsareti {
			return acilamaz(dil.F("terminal düzenleyicisi sekmeleri %s ile gösterir ve dosyada bu işaret var", string(sekmeIsareti)))
		}
	}
	crlf := strings.Count(icerik, "\r\n")
	if strings.Count(icerik, "\r") != crlf || (crlf > 0 && strings.Count(icerik, "\n") != crlf) {
		return acilamaz(dil.T("satır sonları karışık (CRLF, LF ya da yalnız CR)"))
	}
	b.crlf = crlf > 0
	metin := strings.ReplaceAll(icerik, "\r\n", "\n")
	if terminal {
		if n := strings.Count(metin, "\n") + 1; n > terminalSatirSiniri {
			return acilamaz(dil.F("terminal düzenleyicisi en çok %d satır açar", terminalSatirSiniri))
		}
		metin = strings.ReplaceAll(metin, "\t", string(sekmeIsareti))
	}
	return metin, b, nil
}

// geriCevir, düzenleyicideki metni dosyaya yazılacak hâline çevirir.
func (b duzenlemeBicimi) geriCevir(metin string) string {
	metin = strings.ReplaceAll(metin, "\r\n", "\n")
	if b.terminal {
		metin = strings.ReplaceAll(metin, string(sekmeIsareti), "\t")
	}
	if b.crlf {
		metin = strings.ReplaceAll(metin, "\n", "\r\n")
	}
	return metin
}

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
