package eklenti

// istek_yontem.go — bir birleştirme isteğinin hedef dala nasıl gireceği
// (GitHub'daki birleştirme seçenekleri):
//
//   - birleştirme kaydı (varsayılan): isteğin bütün kayıtları hedefe bir
//     birleştirme kaydıyla girer;
//   - sıkıştırma (squash): isteğin değişiklikleri hedefe tek bir kayıt olarak
//     girer, isteğin kayıtları hedefin geçmişine girmez;
//   - ileri sarma (fast-forward): hedef dal isteğin ucuna taşınır, yeni kayıt
//     oluşmaz; yalnızca hedefte isteğin kaynağında olmayan kayıt yoksa.
//
// Sıkıştırılmış istek, ucu hedefe girmediği için kendiliğinden "birleşti"
// sayılmaz: birleştiren üye birleşti olayını sıkıştırma kaydıyla yazar; olay
// yazılamadıysa (ör. imza yoksa) ya da başka bir üye kaydı önce çektiyse
// istekleriEsle kaydı mesajındaki istek numarasından ve ağacından tanır.
// Sıkıştırma kaydı korunan dala da girebilir (bkz. sikistirmaKaydiMi): ağacı
// hedefle onaylı isteğin ucunun birleşimidir.
//
// Çakışan bir istek yalnızca birleştirme kaydıyla birleşir (çakışmalar
// hedef dalda çözülür); sıkıştırmada ve ileri sarmada çakışma, isteğin
// kaynak dalında çözülür (hedef dalı kaynak dala birleştirip isteği güncelle).

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// istekYontemi, isteğin birleştirilme yoludur.
type istekYontemi string

const (
	yontemKayit    istekYontemi = "birlestir"
	yontemSikistir istekYontemi = "sikistir"
	yontemIleri    istekYontemi = "ileri"
)

// istekYontemleri, seçim listelerindeki sıradır.
var istekYontemleri = []istekYontemi{yontemKayit, yontemSikistir, yontemIleri}

// istekYontemiAyristir, komut satırının ve sayfanın yöntem adını çözer; boş
// ad birleştirme kaydıdır.
func istekYontemiAyristir(s string) (istekYontemi, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "birlestir", "merge":
		return yontemKayit, nil
	case "sikistir", "squash":
		return yontemSikistir, nil
	case "ileri", "ff", "ff-only", "fast-forward":
		return yontemIleri, nil
	}
	return "", fmt.Errorf(dil.T("bilinmeyen birleştirme yöntemi: %s"), s)
}

// adi, yöntemin seçim listelerindeki adıdır.
func (y istekYontemi) adi() string {
	switch y {
	case yontemSikistir:
		return dil.T("Sıkıştırarak birleştir")
	case yontemIleri:
		return dil.T("İleri sar")
	}
	return dil.T("Birleştirme kaydı oluştur")
}

// aciklamasi, yöntemin ne yaptığıdır.
func (y istekYontemi) aciklamasi() string {
	switch y {
	case yontemSikistir:
		return dil.T("İsteğin değişiklikleri hedefe tek bir kayıt olarak girer; isteğin kayıtları hedefin geçmişine girmez.")
	case yontemIleri:
		return dil.T("Hedef dal isteğin ucuna taşınır, yeni kayıt oluşmaz. Hedefte isteğin kaynağında olmayan kayıt varsa olmaz.")
	}
	return dil.T("İsteğin bütün kayıtları hedefe bir birleştirme kaydıyla girer. Çakışmalar hedef dalda çözülebilir.")
}

// istekIleriSarilirMi, isteğin hedef dalının isteğin ucuna ileri
// sarılabildiğidir: hedef boştur ya da ucu isteğin ucunun atasıdır.
func istekIleriSarilirMi(dataDir string, p Proje, k Konu) bool {
	hu := p.Dallar[k.HedefDal]
	return k.Uc != "" && (hu == "" || ortakAta(dataDir, p.ID, hu, k.Uc) == hu)
}

// sikistirmaMesaji, sıkıştırma kaydının mesajıdır (GitHub'daki gibi):
// isteğin başlığı ve numarası, altında isteğin kayıtlarının mesajları
// (eskiden yeniye; ilk satır "* " ile, gövde girintili). Kayıtların
// mesajlarındaki "düzeltir #a1b2" gibi ifadeler böylece hedefe taşınır.
func sikistirmaMesaji(dataDir, projeID string, k Konu, hedefUc string) string {
	var b strings.Builder
	baslik := strings.TrimSpace(ilkSatir(k.Baslik))
	if baslik == "" {
		baslik = k.KaynakDal
	}
	b.WriteString(baslik + " (" + konuNo(k.ID) + ")")
	kayitlar := farkliKayitlar(dataDir, projeID, k.Uc, hedefUc, istekKayitSiniri)
	if len(kayitlar) > 0 {
		b.WriteString("\n")
	}
	for i := len(kayitlar) - 1; i >= 0; i-- {
		satirlar := strings.Split(strings.TrimSpace(strings.ReplaceAll(kayitlar[i].Commit.Mesaj, "\r\n", "\n")), "\n")
		b.WriteString("\n* " + strings.TrimSpace(satirlar[0]))
		for _, s := range satirlar[1:] {
			if s = strings.TrimRight(s, " \t"); s != "" {
				b.WriteString("\n  " + s)
			} else {
				b.WriteString("\n")
			}
		}
	}
	return b.String()
}

// istekSikistir, isteği etkin dala sıkıştırarak birleştirir: etkin dalın
// ucuna, ağacı onunla isteğin ucunun birleşimi olan tek ebeveynli bir kayıt
// ekler. Çakışma varsa hiçbir şey değişmez.
func istekSikistir(dataDir, projeID string, k Konu, yazar string) (birlestirmeBilgisi, error) {
	var b birlestirmeBilgisi
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return b, err
	}
	defer birak()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return b, err
	}
	if is, bekliyor := bekleyenIslemOku(dataDir, projeID); bekliyor {
		return b, errIslemVar(is)
	}
	if err := hazirlikEngeli(dataDir, projeID); err != nil {
		return b, err
	}
	calisma := p.calismaDizini(dataDir)
	yerelHead := p.Dallar[p.AktifDal]
	yerelAgac, err := headTreeOf(dataDir, projeID, yerelHead)
	if err != nil {
		return b, err
	}
	uzakCommit, err := commitOku(dataDir, projeID, k.Uc)
	if err != nil {
		return b, fmt.Errorf(dil.T("uzak commit bulunamadı — önce Gönder/Çek ile nesneleri al: %w"), err)
	}
	temel := ortakAta(dataDir, projeID, yerelHead, k.Uc)
	if yerelHead != "" && temel == k.Uc {
		b.zatenGuncel, b.yeniKayit = true, yerelHead
		return b, nil
	}
	temelAgac, err := headTreeOf(dataDir, projeID, temel)
	if err != nil {
		return b, err
	}
	sonuc, catisma, err := agacSafBirlestir(dataDir, projeID, temelAgac, yerelAgac, uzakCommit.Agac)
	if err != nil {
		return b, err
	}
	if catisma {
		return b, fmt.Errorf(dil.T("%s sıkıştırılarak birleştirilemez: hedefle çakışıyor — hedef dalı kaynak dala birleştirip çakışmaları orada çöz ya da birleştirme kaydıyla birleştir"), konuNo(k.ID))
	}
	yeniAgac, err := agacYaz(dataDir, projeID, sonuc)
	if err != nil {
		return b, err
	}
	if yeniAgac == yerelAgac {
		return b, fmt.Errorf(dil.T("%s: isteğin değişiklikleri zaten %s dalında"), konuNo(k.ID), p.AktifDal)
	}
	engeller, err := dalGecisEngelleri(dataDir, projeID, calisma, yerelAgac, yeniAgac)
	if err != nil {
		return b, err
	}
	if len(engeller) > 0 {
		return b, errors.New(dil.F("önce bu dosyalardaki değişiklikleri kaydet: %s", yolListesi(engeller)))
	}
	var ebeveynler []string
	if yerelHead != "" {
		ebeveynler = []string{yerelHead}
	}
	hash, err := commitOlustur(dataDir, projeID, yeniAgac, ebeveynler, yazar, sikistirmaMesaji(dataDir, projeID, k, yerelHead))
	if err != nil {
		return b, err
	}
	if g, _, korumali := projeDalKurali(dataDir, p, p.AktifDal); korumali {
		if err := dalKorumaDenetle(dataDir, p, g, p.AktifDal, yerelHead, hash); err != nil {
			return b, err
		}
	}
	if err := dalaGec(dataDir, projeID, calisma, yerelAgac, yeniAgac); err != nil {
		return b, err
	}
	p.Dallar[p.AktifDal] = hash
	b.yeniKayit = hash
	return b, projeKaydet(dataDir, p)
}

// sikistirmaAramaSiniri, istekleriEsle'nin bir hedef dalda sıkıştırma kaydı
// ararken ilk ebeveynler boyunca gezdiği en çok kayıttır.
const sikistirmaAramaSiniri = 32

// sikistirmaKaydiBul, hedef dalın son kayıtlarında isteğin sıkıştırma
// kaydını arar: mesajında isteğin numarası geçen ve ağacı isteğin ucuyla
// ebeveyninin birleşimi olan kayıt.
func sikistirmaKaydiBul(dataDir, projeID, hedefUc string, k Konu) (string, bool) {
	no := konuNo(k.ID)
	c := hedefUc
	for i := 0; c != "" && i < sikistirmaAramaSiniri; i++ {
		commit, err := commitOku(dataDir, projeID, c)
		if err != nil {
			return "", false
		}
		if strings.Contains(ilkSatir(commit.Mesaj), no) && sikistirmaKaydiMi(dataDir, projeID, commit, k.Uc) {
			return c, true
		}
		if len(commit.Ebeveynler) == 0 {
			break
		}
		c = commit.Ebeveynler[0]
	}
	return "", false
}
