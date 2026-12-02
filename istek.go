package main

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
	"sort"
	"strings"

	"github.com/lucian95511/and/dil"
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
}

// istekKayitSiniri, özetteki en çok kayıt sayısıdır.
const istekKayitSiniri = 250

// istekOzetiCikar, isteğin kayıtlarını ve değişen dosyalarını hedef dala göre
// hesaplar. Birleşmiş bir istekte hedef, birleştirme kaydının ilk ebeveynidir.
func istekOzetiCikar(dataDir, projeID string, p Proje, k Konu) istekOzeti {
	var o istekOzeti
	if k.Uc == "" || !nesneVarMi(dataDir, projeID, k.Uc) {
		o.eksik = true
		return o
	}
	hedefUc := p.Dallar[k.HedefDal]
	if k.Durum == durumBirlesti && k.BirlesenKayit != "" {
		if c, err := commitOku(dataDir, projeID, k.BirlesenKayit); err == nil && len(c.Ebeveynler) > 1 {
			hedefUc = c.Ebeveynler[0]
		}
	}
	hedefte := atalariTopla(dataDir, projeID, hedefUc)
	o.taban = ortakAta(dataDir, projeID, hedefUc, k.Uc)
	// Hedefte olmayan kayıtlar (birleştirmelerin öbür kolları dahil).
	gorulen := map[string]bool{}
	kuyruk := []string{k.Uc}
	for len(kuyruk) > 0 && len(o.kayitlar) < istekKayitSiniri {
		h := kuyruk[0]
		kuyruk = kuyruk[1:]
		if h == "" || gorulen[h] || hedefte[h] {
			continue
		}
		gorulen[h] = true
		c, err := commitOku(dataDir, projeID, h)
		if err != nil {
			continue
		}
		o.kayitlar = append(o.kayitlar, LogGirdisi{Hash: h, Commit: c})
		kuyruk = append(kuyruk, c.Ebeveynler...)
	}
	sort.SliceStable(o.kayitlar, func(i, j int) bool { return o.kayitlar[i].Commit.TS.After(o.kayitlar[j].Commit.TS) })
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
// birleştirir. Çakışma yoksa istek hemen "birleşti" olur; çakışma varsa
// dosyalar çözülüp kaydedilince (bkz. istekleriEsle).
func istekBirlestir(dataDir, projeID string, g Grup, k Konu, ben Uye) (birlestirmeBilgisi, error) {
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
	if !nesneVarMi(dataDir, projeID, k.Uc) {
		return b, errors.New(dil.T("isteğin kayıtları bu bilgisayarda yok — isteği açan üyeden çek iste"))
	}
	b, err = birlestirIslemi(dataDir, projeID, k.Uc, ben.Ad, konuNo(k.ID)+" ("+k.KaynakDal+")")
	if err != nil || len(b.catismalar) > 0 {
		return b, err
	}
	istekleriEsle(dataDir, projeID, g, ben)
	return b, nil
}

// istekleriEsle, açık istekleri yerel dallarla eşler: ucu hedef dala girmiş
// istek "birleşti" olur; kendi açtığın isteğin kaynak dalı ileri gittiyse
// isteğin ucu yeni uca taşınır. İmzalanamayan olaylar (ör. AND kapalıyken
// komut satırı) atlanır. Değişen istek sayısını döndürür.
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
	return n
}

// olayKayitlari, olayların işaret ettiği kayıtlardır (isteklerin uçları):
// olaylar gönderilirken bu kayıtlar da gider.
func olayKayitlari(dataDir, projeID string, olaylar []string) []string {
	var out []string
	for _, h := range olaylar {
		o, err := olayOku(dataDir, projeID, h)
		if err != nil || (o.Tur != olayIstek && o.Tur != olayGuncelle) || !reHex64.MatchString(o.Kayit) {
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
