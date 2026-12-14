package eklenti

// istek.go — birleştirme istekleri (GitHub'daki pull request): bir dalın
// kayıtlarının başka bir dala alınması için açılan, incelenip onaylanan ve
// birleştirilen konular (bkz. olay.go). İsteğin ucu (Kayit) olayla birlikte
// paketlerde gider; inceleyen üye isteğin kayıtlarını, değişen dosyalarını ve
// farkını kendi deposunda görür. Bir isteğin ucu yerel hedef dala girince
// istek "birleşti" olur; isteği açanın kaynak dalı ilerleyince isteğin ucu
// güncellenir (istekleriEsle).

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// istekAc, kaynak dalın hedef dala birleştirilmesi için bir istek açar.
func istekAc(dataDir, projeID string, g Grup, baslik, metin, kaynak, hedef, yazar string) (string, error) {
	kaynak, hedef = strings.TrimSpace(kaynak), strings.TrimSpace(hedef)
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return "", err
	}
	if kaynak == hedef {
		return "", errors.New(dil.T("kaynak ve hedef dal aynı olamaz"))
	}
	for _, d := range []string{kaynak, hedef} {
		if _, ok := p.Dallar[d]; !ok {
			return "", fmt.Errorf(dil.T("bilinmeyen dal: %s"), d)
		}
	}
	uc := p.Dallar[kaynak]
	if uc == "" {
		return "", fmt.Errorf(dil.T("%s dalında henüz kayıt yok"), kaynak)
	}
	if hu := p.Dallar[hedef]; hu != "" && (hu == uc || atalariTopla(dataDir, projeID, hu)[uc]) {
		return "", fmt.Errorf(dil.T("%s dalının bütün kayıtları zaten %s dalında"), kaynak, hedef)
	}
	for _, k := range konulariOku(dataDir, projeID, g) {
		if k.Tur == olayIstek && k.Durum == durumAcik && k.KaynakDal == kaynak && k.HedefDal == hedef {
			return "", fmt.Errorf(dil.T("bu dallar için zaten açık bir istek var: %s"), konuNo(k.ID))
		}
	}
	return olayEkle(dataDir, projeID, Olay{Tur: olayIstek, Baslik: baslik, Metin: metin, KaynakDal: kaynak, HedefDal: hedef, Kayit: uc, Yazar: yazar})
}

// istekOzeti, bir isteğin incelemesi için gerekenlerdir.
type istekOzeti struct {
	taban    string             // birleşme tabanı (hedefle ortak ata; yoksa boş)
	kayitlar []LogGirdisi       // isteğin hedefte olmayan kayıtları (yeniden eskiye)
	dosyalar []DosyaDegisikligi // tabana göre değişen dosyalar
	eksik    bool               // isteğin ucu bu depoda yok (kayıtlar henüz gelmedi)
	// tabanBilinmiyor: istek, hedef dal ileri sarılarak birleşmiş ve dalın
	// birleşmeden önceki ucu bu bilgisayarda bilinmiyor (bkz. istek_taban.go);
	// kayıtlar ve dosyalar boştur ama istek dosya değiştirmemiş değildir.
	tabanBilinmiyor bool
	// kontrol: açık isteğin ucundaki .deltax/checks.json (bkz. kontrol.go).
	kontrol kontrolBilgisi
}

// kontrolBilgisi, bir kayıttaki checks.json'dur: varMi false ise dosya yok;
// hata dosya var ama okunamadı ya da geçersiz.
type kontrolBilgisi struct {
	varMi bool
	d     kontrolDosyasi
	hata  error
}

// tabanBilinmiyorMetni, özeti çıkarılamayan (ileri sarılarak birleşmiş)
// isteklerde kayıt ve dosya listesinin yerine gösterilir.
func tabanBilinmiyorMetni() string {
	return dil.T("Bu istek ileri sarılarak birleşti; hedef dalın birleşmeden önceki hâli bu bilgisayarda bilinmediği için değişiklikleri gösterilemiyor.")
}

// istekKayitSiniri, özetteki en çok kayıt sayısıdır.
const istekKayitSiniri = 250

// istekOzetiCikar, isteğin kayıtlarını ve değişen dosyalarını hedef dala göre
// hesaplar. Birleşmiş bir istekte hedef, dalın birleşmeden önceki ucudur
// (bkz. birlesmeOncesiHedef); birleşti olayının kaydı bu depoda yoksa (hedef
// dal henüz çekilmedi) hedef, yerel hedef dalın ucudur.
func istekOzetiCikar(dataDir, projeID string, p Proje, k Konu) istekOzeti {
	var o istekOzeti
	if k.Uc == "" || !nesneVarMi(dataDir, projeID, k.Uc) {
		o.eksik = true
		return o
	}
	if k.Durum == durumAcik {
		o.kontrol.d, o.kontrol.varMi, o.kontrol.hata = kayittakiKontrolDosyasi(dataDir, projeID, k.Uc)
	}
	hedefUc := p.Dallar[k.HedefDal]
	if k.Durum == durumBirlesti && k.BirlesenKayit != "" {
		ucAtalari := atalariTopla(dataDir, projeID, k.Uc)
		if icerirMi(dataDir, projeID, k.BirlesenKayit, k.Uc, ucAtalari) {
			once, ok := birlesmeOncesiHedef(dataDir, projeID, k.HedefDal, k.BirlesenKayit, k.Uc, ucAtalari)
			if !ok {
				o.tabanBilinmiyor = true
				return o
			}
			hedefUc = once
		}
	}
	o.taban = ortakAta(dataDir, projeID, hedefUc, k.Uc)
	// Hedefte olmayan kayıtlar (birleştirmelerin öbür kolları dahil).
	o.kayitlar = farkliKayitlar(dataDir, projeID, k.Uc, hedefUc, istekKayitSiniri)
	eski, _ := kayitAgacHaritasi(dataDir, projeID, o.taban)
	yeni, err := kayitAgacHaritasi(dataDir, projeID, k.Uc)
	if err == nil {
		o.dosyalar = agacFarki(eski, yeni)
	}
	return o
}

// kayitAgacHaritasi, bir kaydın ağacının yol haritasıdır (kayıt boşsa boş).
func kayitAgacHaritasi(dataDir, projeID, kayit string) (map[string]AgacGirdi, error) {
	if kayit == "" {
		return map[string]AgacGirdi{}, nil
	}
	c, err := commitOku(dataDir, projeID, kayit)
	if err != nil {
		return nil, err
	}
	return agacHaritala(dataDir, projeID, c.Agac)
}

// kayitlarArasiDosyaFarki, bir dosyanın eski kayıttan yeni kayda satır farkıdır.
func kayitlarArasiDosyaFarki(dataDir, projeID, eskiKayit, yeniKayit, yol string) ([]DiffSatiri, error) {
	eski, err := kayitAgacHaritasi(dataDir, projeID, eskiKayit)
	if err != nil {
		return nil, err
	}
	yeni, err := kayitAgacHaritasi(dataDir, projeID, yeniKayit)
	if err != nil {
		return nil, err
	}
	oku := func(m map[string]AgacGirdi) ([]byte, error) {
		g, ok := m[yol]
		if !ok {
			return nil, nil
		}
		if g.Boyut > maxDiffBoyutu {
			return nil, fmt.Errorf(dil.T("dosya çok büyük — satır bazlı fark atlandı: %s"), yol)
		}
		_, data, err := nesneOku(dataDir, projeID, g.Hash)
		return data, err
	}
	e, err := oku(eski)
	if err != nil {
		return nil, err
	}
	y, err := oku(yeni)
	if err != nil {
		return nil, err
	}
	return iceriklerinFarki(e, y, yol)
}

// istekBirlestir, açık bir isteği etkin dala (isteğin hedef dalı olmalı)
// yontem'le birleştirir (bkz. istek_yontem.go). Çakışma yoksa istek hemen
// "birleşti" olur; birleştirme kaydında çakışma varsa dosyalar çözülüp
// kaydedilince (bkz. istekleriEsle).
func istekBirlestir(dataDir, projeID string, g Grup, k Konu, ben Uye, yontem istekYontemi) (birlestirmeBilgisi, error) {
	var b birlestirmeBilgisi
	if k.Tur != olayIstek || k.Durum != durumAcik {
		return b, errors.New(dil.T("yalnızca açık bir istek birleştirilebilir"))
	}
	if err := konuOlayiDenetle(k, g, ben.PeerID, Olay{Tur: olayBirlesti, Kayit: k.Uc}); err != nil {
		return b, err
	}
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return b, err
	}
	if p.AktifDal != k.HedefDal {
		return b, fmt.Errorf(dil.T("önce isteğin hedef dalına geç: %s"), k.HedefDal)
	}
	if err := istekOnayEngeli(g, projeID, k); err != nil {
		return b, err
	}
	if !nesneVarMi(dataDir, projeID, k.Uc) {
		return b, errors.New(dil.T("isteğin kayıtları bu bilgisayarda yok — isteği açan üyeden çek iste"))
	}
	kaynakAdi := konuNo(k.ID) + " (" + k.KaynakDal + ")"
	switch yontem {
	case yontemSikistir:
		b, err = istekSikistir(dataDir, projeID, k, ben.Ad)
		if err != nil {
			return b, err
		}
		if !b.zatenGuncel {
			// Yazılamazsa (imza yok) istekleriEsle kaydı sonra tanır.
			_, _ = konuyaOlayEkle(dataDir, projeID, g, k, ben.PeerID, Olay{Tur: olayBirlesti, Kayit: b.yeniKayit, Yazar: ben.Ad})
		}
	case yontemIleri:
		b, err = birlestirIslemiSec(dataDir, projeID, k.Uc, ben.Ad, kaynakAdi, kipIleriSar)
	default:
		// GitHub'daki "Merge pull request" gibi, dal ileri sarılabilse de
		// birleştirme kaydı oluşur: ilk ebeveyni hedefin birleşmeden önceki
		// ucudur, isteğin değişiklikleri birleştikten sonra da her üyede
		// bulunur.
		b, err = birlestirIslemiSec(dataDir, projeID, k.Uc, ben.Ad, kaynakAdi, kipKayitli)
	}
	if err != nil || len(b.catismalar) > 0 {
		return b, err
	}
	istekleriEsle(dataDir, projeID, g, ben)
	return b, nil
}

// istekleriEsle, açık istekleri ve sorunları yerel dallarla eşler: ucu hedef
// dala girmiş istek "birleşti" olur; kendi açtığın isteğin kaynak dalı ileri
// gittiyse isteğin ucu yeni uca taşınır; varsayılan daldaki kayıtların
// kapattığı sorunlar kapanır (bkz. sorun_kayit.go). İmzalanamayan olaylar
// (ör. AND kapalıyken komut satırı) atlanır. Değişen konu sayısını döndürür.
func istekleriEsle(dataDir, projeID string, g Grup, ben Uye) int {
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return 0
	}
	n := 0
	for _, k := range konulariOku(dataDir, projeID, g) {
		if k.Tur != olayIstek || k.Durum != durumAcik || k.Uc == "" {
			continue
		}
		if hu := p.Dallar[k.HedefDal]; hu != "" && (hu == k.Uc || atalariTopla(dataDir, projeID, hu)[k.Uc]) {
			if _, err := konuyaOlayEkle(dataDir, projeID, g, k, ben.PeerID, Olay{Tur: olayBirlesti, Kayit: hu, Yazar: ben.Ad}); err == nil {
				n++
			}
			continue
		} else if s, ok := sikistirmaKaydiBul(dataDir, projeID, hu, k); ok {
			if _, err := konuyaOlayEkle(dataDir, projeID, g, k, ben.PeerID, Olay{Tur: olayBirlesti, Kayit: s, Yazar: ben.Ad}); err == nil {
				n++
			}
			continue
		}
		if k.YazarPeer != ben.PeerID || k.Imza != imzaGecerli {
			continue
		}
		if ku := p.Dallar[k.KaynakDal]; ku != "" && ku != k.Uc && atalariTopla(dataDir, projeID, ku)[k.Uc] {
			if _, err := konuyaOlayEkle(dataDir, projeID, g, k, ben.PeerID, Olay{Tur: olayGuncelle, Kayit: ku, Yazar: ben.Ad}); err == nil {
				n++
			}
		}
	}
	return n + sorunlariKayitlarlaKapat(dataDir, projeID, g, ben)
}

// olayKayitlari, olayların işaret ettiği kayıtlardır (isteklerin uçları,
// sürümlerin kayıtları):
// olaylar gönderilirken bu kayıtlar da gider.
func olayKayitlari(dataDir, projeID string, olaylar []string) []string {
	var out []string
	for _, h := range olaylar {
		o, err := olayOku(dataDir, projeID, h)
		if err != nil || (o.Tur != olayIstek && o.Tur != olayGuncelle && o.Tur != olaySurum && o.Tur != olayKapat) || !reHex64.MatchString(o.Kayit) {
			continue
		}
		if nesneVarMi(dataDir, projeID, o.Kayit) {
			out = append(out, o.Kayit)
		}
	}
	return out
}

// acikIstekUclari, açık isteklerin (yerelde bulunan) uçlarıdır.
func acikIstekUclari(dataDir, projeID string, g Grup) []string {
	var out []string
	for _, k := range konulariOku(dataDir, projeID, g) {
		if k.Tur == olayIstek && k.Durum == durumAcik && reHex64.MatchString(k.Uc) && nesneVarMi(dataDir, projeID, k.Uc) {
			out = append(out, k.Uc)
		}
	}
	return out
}

// uyeninBildikleri, bir üyede olduğu bilinen kayıtlardır: ondan gelen ve ona
// gönderilen uçlar ile onların ataları.
func uyeninBildikleri(dataDir string, p Proje, peer string) map[string]bool {
	bilinen := map[string]bool{}
	for _, uclar := range []map[string]string{p.Uzaklar, p.Gonderilen} {
		for anahtar, uc := range uclar {
			if strings.HasPrefix(anahtar, peer+"/") && uc != "" && !bilinen[uc] {
				for h := range atalariTopla(dataDir, p.ID, uc) {
					bilinen[h] = true
				}
			}
		}
	}
	return bilinen
}
