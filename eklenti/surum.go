package eklenti

// surum.go — sürümler (GitHub'daki release): bir etikete bağlı başlık ve
// sürüm notları, önceki sürümden bu yana kayıtlar ve kaynak kodu arşivi
// (.zip). Sürüm, sorunlar gibi imzalı bir olaydır (bkz. olay.go) ve
// paketlerle grup üyelerine gider: yalnızca grup üyelerinin geçerli imzalı
// olayları sayılır; bir sürümü yayınlayan ya da grubun kurucusu/bir yönetici
// düzenleyebilir (aynı etikete yeni olay) ya da silebilir.

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// Sürüm olayları.
const (
	olaySurum    = "surum"     // sürüm yayınlar ya da düzenler (Etiket, Kayit, Baslik, Metin: notlar)
	olaySurumSil = "surum_sil" // sürümü kaldırır (etiket kalır)
)

func surumOlayiMi(tur string) bool { return tur == olaySurum || tur == olaySurumSil }

// Surum, bir etiketin sürüm bilgisidir.
type Surum struct {
	Etiket     string
	Kayit      string
	Baslik     string
	Notlar     string
	Yazar      string // ilk yayınlayan
	YazarPeer  string
	Imza       imzaDurumu
	TS         time.Time // ilk yayın
	Guncelleme time.Time // son düzenleme
	KayitTS    time.Time // kaydın zamanı (sıralama için; kayıt yoksa TS)
}

// surumleriOku, sürümleri olaylarından kurar: kaydı en yeni olan önce.
func surumleriOku(dataDir, projeID string, g Grup) []Surum {
	type kayitli struct {
		hash string
		o    Olay
	}
	var olaylar []kayitli
	for _, h := range olayDizini(dataDir, projeID) {
		o, err := olayOku(dataDir, projeID, h)
		if err != nil || !surumOlayiMi(o.Tur) {
			continue
		}
		// Yalnızca grup üyelerinin geçerli imzalı olayları sayılır.
		if olayImzaDurumu(o) != imzaGecerli || !g.uyeMi(o.YazarPeer) {
			continue
		}
		olaylar = append(olaylar, kayitli{h, o})
	}
	sort.Slice(olaylar, func(i, j int) bool {
		if !olaylar[i].o.TS.Equal(olaylar[j].o.TS) {
			return olaylar[i].o.TS.Before(olaylar[j].o.TS)
		}
		return olaylar[i].hash < olaylar[j].hash
	})
	surumler := map[string]*Surum{}
	for _, k := range olaylar {
		o := k.o
		s := surumler[o.Etiket]
		if s != nil && s.YazarPeer != o.YazarPeer && !g.yetkiliMi(o.YazarPeer) {
			continue
		}
		if o.Tur == olaySurumSil {
			delete(surumler, o.Etiket)
			continue
		}
		if s == nil {
			s = &Surum{Etiket: o.Etiket, Yazar: o.Yazar, YazarPeer: o.YazarPeer, TS: o.TS, Imza: imzaGecerli}
			surumler[o.Etiket] = s
		}
		s.Kayit, s.Baslik, s.Notlar, s.Guncelleme = o.Kayit, o.Baslik, o.Metin, o.TS
	}
	out := make([]Surum, 0, len(surumler))
	for _, s := range surumler {
		s.KayitTS = s.TS
		if c, err := commitOku(dataDir, projeID, s.Kayit); err == nil {
			s.KayitTS = c.TS
		}
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].KayitTS.Equal(out[j].KayitTS) {
			return out[i].KayitTS.After(out[j].KayitTS)
		}
		return out[i].Etiket > out[j].Etiket
	})
	return out
}

// surumBul, etiketi verilen sürümü bulur.
func surumBul(surumler []Surum, etiket string) (Surum, error) {
	for _, s := range surumler {
		if s.Etiket == etiket {
			return s, nil
		}
	}
	return Surum{}, fmt.Errorf(dil.T("bu etiketin sürümü yok: %s"), etiket)
}

// oncekiSurum, kaydın atası olan sürümlerin en yenisidir (etiket hariç).
func oncekiSurum(dataDir, projeID string, surumler []Surum, kayit, etiket string) (Surum, bool) {
	atalar := atalariTopla(dataDir, projeID, kayit)
	var bulunan Surum
	var var_ bool
	for _, s := range surumler {
		if s.Etiket == etiket || s.Kayit == kayit || !atalar[s.Kayit] {
			continue
		}
		if !var_ || s.KayitTS.After(bulunan.KayitTS) {
			bulunan, var_ = s, true
		}
	}
	return bulunan, var_
}

// farkliKayitlar, uc'tan ulaşılıp haric'ten ulaşılamayan kayıtlardır
// (yeniden eskiye, en çok sinir kadar).
func farkliKayitlar(dataDir, projeID, uc, haric string, sinir int) []LogGirdisi {
	disarida := atalariTopla(dataDir, projeID, haric)
	var out []LogGirdisi
	gorulen := map[string]bool{}
	kuyruk := []string{uc}
	for len(kuyruk) > 0 && len(out) < sinir {
		h := kuyruk[0]
		kuyruk = kuyruk[1:]
		if h == "" || gorulen[h] || disarida[h] {
			continue
		}
		gorulen[h] = true
		c, err := commitOku(dataDir, projeID, h)
		if err != nil {
			continue
		}
		out = append(out, LogGirdisi{Hash: h, Commit: c})
		kuyruk = append(kuyruk, c.Ebeveynler...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Commit.TS.After(out[j].Commit.TS) })
	return out
}

// surumKayitSiniri, bir sürümün değişiklik listesindeki en çok kayıttır.
const surumKayitSiniri = 500

// surumDegisiklikleri, sürümün önceki sürümden bu yana kayıtlarıdır.
func surumDegisiklikleri(dataDir, projeID string, surumler []Surum, s Surum) (onceki Surum, oncekiVar bool, kayitlar []LogGirdisi) {
	onceki, oncekiVar = oncekiSurum(dataDir, projeID, surumler, s.Kayit, s.Etiket)
	return onceki, oncekiVar, farkliKayitlar(dataDir, projeID, s.Kayit, onceki.Kayit, surumKayitSiniri)
}

// surumNotlariOlustur, sürüm notlarını önceki sürümden bu yana kayıtların
// mesajlarından oluşturur.
func surumNotlariOlustur(dataDir, projeID string, surumler []Surum, kayit, etiket string) string {
	onceki, oncekiVar, kayitlar := surumDegisiklikleri(dataDir, projeID, surumler, Surum{Etiket: etiket, Kayit: kayit})
	var b strings.Builder
	if oncekiVar {
		b.WriteString(dil.F("%s sürümünden bu yana:", onceki.Etiket) + "\n\n")
	}
	for _, k := range kayitlar {
		if len(k.Commit.Ebeveynler) > 1 {
			continue // birleştirme kayıtları listeyi kalabalıklaştırır
		}
		b.WriteString("- " + ilkSatir(k.Commit.Mesaj) + " (" + kisaHash(k.Hash) + ", " + k.Commit.Yazar + ")\n")
	}
	return strings.TrimSpace(b.String())
}

// surumYayinla, etikete bir sürüm yayınlar ya da sürümü düzenler. Etiket
// yoksa ref'teki (boş: etkin dalın son kaydı) kayda konur; varsa ref
// verilmişse aynı kaydı göstermelidir. Başlık boşsa etiket adı, notlar
// boşsa önceki sürümden bu yana kayıtlar kullanılır.
func surumYayinla(dataDir, projeID string, g Grup, etiket, ref, baslik, notlar string, ben Uye) (Surum, error) {
	etiket = strings.TrimSpace(etiket)
	if err := etiketAdiDenetle(etiket); err != nil {
		return Surum{}, err
	}
	if !g.uyeMi(ben.PeerID) {
		return Surum{}, errors.New(dil.T("bunu yalnızca grup üyeleri yapabilir"))
	}
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return Surum{}, err
	}
	surumler := surumleriOku(dataDir, projeID, g)
	if s, err := surumBul(surumler, etiket); err == nil && s.YazarPeer != ben.PeerID && !g.yetkiliMi(ben.PeerID) {
		return Surum{}, errors.New(dil.T("bu sürümü yalnızca yayınlayan, grubun kurucusu ya da bir yönetici düzenleyebilir"))
	}
	var kayit string
	e, etiketVar := p.Etiketler[etiket]
	switch {
	case etiketVar:
		kayit = e.Kayit
		if strings.TrimSpace(ref) != "" {
			if h, err := kayitCoz(dataDir, p, ref); err != nil {
				return Surum{}, err
			} else if h != kayit {
				return Surum{}, fmt.Errorf(dil.T("%s etiketi başka bir kayıtta (%s)"), etiket, kisaHash(kayit))
			}
		}
	default:
		if _, dal := p.Dallar[etiket]; dal {
			return Surum{}, fmt.Errorf(dil.T("bu adda bir dal var: %s"), etiket)
		}
		if kayit, err = kayitCoz(dataDir, p, ref); err != nil {
			return Surum{}, err
		}
	}
	if strings.TrimSpace(baslik) == "" {
		baslik = etiket
	}
	if strings.TrimSpace(notlar) == "" {
		notlar = surumNotlariOlustur(dataDir, projeID, surumler, kayit, etiket)
	}
	if len(notlar) > maxMetin {
		notlar = notlar[:maxMetin]
	}
	if _, err := olayEkle(dataDir, projeID, Olay{Tur: olaySurum, Etiket: etiket, Kayit: kayit, Baslik: baslik, Metin: notlar, Yazar: ben.Ad}); err != nil {
		return Surum{}, err
	}
	if !etiketVar {
		// Olay yazıldıktan sonra: imzalanamayan sürüm etiket bırakmasın.
		_ = etiketOlusturIslemi(dataDir, projeID, etiket, kayit, ben.Ad, baslik)
	}
	return surumBul(surumleriOku(dataDir, projeID, g), etiket)
}

// surumSil, sürümü kaldırır (etiket ve kayıt kalır).
func surumSil(dataDir, projeID string, g Grup, etiket string, ben Uye) error {
	s, err := surumBul(surumleriOku(dataDir, projeID, g), etiket)
	if err != nil {
		return err
	}
	if s.YazarPeer != ben.PeerID && !g.yetkiliMi(ben.PeerID) {
		return errors.New(dil.T("bu sürümü yalnızca yayınlayan, grubun kurucusu ya da bir yönetici silebilir"))
	}
	_, err = olayEkle(dataDir, projeID, Olay{Tur: olaySurumSil, Etiket: etiket, Yazar: ben.Ad})
	return err
}

// kaynakArsivi, kaydın dosyalarını hedefKlasor altında "<ad>.zip" olarak
// yazar (dosyalar arşivde "<ad>/" altındadır) ve dosyanın yolunu döndürür.
func kaynakArsivi(dataDir, projeID, kayit, ad, hedefKlasor string) (string, error) {
	if strings.TrimSpace(hedefKlasor) == "" {
		return "", errors.New(dil.T("hedef klasör boş olamaz"))
	}
	c, err := commitOku(dataDir, projeID, kayit)
	if err != nil {
		return "", err
	}
	agac, err := agacHaritala(dataDir, projeID, c.Agac)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(hedefKlasor, 0o700); err != nil {
		return "", err
	}
	ad = dosyaAdiTemizle(ad)
	hedef := filepath.Join(hedefKlasor, ad+".zip")
	gecici, err := os.CreateTemp(hedefKlasor, ".deltax-arsiv-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(gecici.Name()) //nolint:errcheck
	zw := zip.NewWriter(gecici)
	yollar := make([]string, 0, len(agac))
	for yol := range agac {
		yollar = append(yollar, yol)
	}
	sort.Strings(yollar)
	yaz := func() error {
		for _, yol := range yollar {
			_, data, err := nesneOku(dataDir, projeID, agac[yol].Hash)
			if err != nil {
				return err
			}
			w, err := zw.CreateHeader(&zip.FileHeader{Name: ad + "/" + yol, Method: zip.Deflate, Modified: c.TS})
			if err != nil {
				return err
			}
			if _, err := w.Write(data); err != nil {
				return err
			}
		}
		return zw.Close()
	}
	if err := yaz(); err != nil {
		gecici.Close() //nolint:errcheck
		return "", err
	}
	if err := gecici.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(gecici.Name(), hedef); err != nil {
		return "", err
	}
	return hedef, nil
}

// surumArsivAdi, bir sürümün arşivinin adıdır: "<proje>-<etiket>".
func surumArsivAdi(projeAd, etiket string) string {
	return dosyaAdiTemizle(projeAd) + "-" + dosyaAdiTemizle(etiket)
}
