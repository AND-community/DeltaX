package eklenti

// sorun_kayit.go — kayıt mesajlarıyla sorun kapatma (GitHub'daki "fixes #12"):
// varsayılan dala giren bir kaydın mesajında "düzeltir #a1b2c3" ya da
// "fixes #a1b2c3" gibi bir ifade geçerse o sorun kapanır. Kapatma olayı
// kaydın hash'ini taşır; olayı katlayan her üye kaydın gerçekten o sorunu
// andığını kendi deposunda doğrular (bkz. konulariOku), bu yüzden böyle bir
// kapatmayı herhangi bir grup üyesi yapabilir.

import (
	"strings"
	"unicode"
)

// kapatmaSozcukleri, ardından gelen #no'ları kapatan sözcüklerdir (katla
// ile karşılaştırılır).
var kapatmaSozcukleri = map[string]bool{
	"düzelt": true, "düzeltir": true, "düzeltildi": true, "düzeltti": true,
	"kapat": true, "kapatır": true, "kapatıldı": true, "kapattı": true,
	"çöz": true, "çözer": true, "çözüldü": true, "çözdü": true,
	"fix": true, "fixes": true, "fixed": true,
	"close": true, "closes": true, "closed": true,
	"resolve": true, "resolves": true, "resolved": true,
}

func init() {
	for k := range kapatmaSozcukleri {
		kapatmaSozcukleri[katla(k)] = true
	}
}

// katla, sözcüğü küçük harfe çevirir ve ı/i farkını kaldırır: "KAPATIR",
// "kapatır" ve "kapatir" aynıdır, İngilizce sözcükler bozulmaz.
func katla(s string) string { return strings.ReplaceAll(strings.ToLower(s), "ı", "i") }

// kapatilanlar, bir kayıt mesajının kapattığı konu numaralarıdır (kimlik
// başları, küçük harf, "#" olmadan). "düzeltir #ab12, #cd34 ve #ef56" üçünü
// de kapatır.
func kapatilanlar(mesaj string) []string {
	kelimeler := strings.FieldsFunc(katla(mesaj), func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(",;:.()[]!?\"'", r)
	})
	var out []string
	etkin := false
	for _, k := range kelimeler {
		switch {
		case kapatmaSozcukleri[k]:
			etkin = true
		case etkin && strings.HasPrefix(k, "#") && len(k) >= 5 && len(k) <= 65 && hexMi(k[1:]):
			out = append(out, k[1:])
		case etkin && (k == "ve" || k == "and" || k == "&"):
		default:
			etkin = false
		}
	}
	return out
}

func hexMi(s string) bool {
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

// kaydinKapattigi, mesajın id kimlikli konuyu kapatıp kapatmadığıdır.
func kaydinKapattigi(mesaj, id string) bool {
	for _, onek := range kapatilanlar(mesaj) {
		if strings.HasPrefix(id, onek) {
			return true
		}
	}
	return false
}

// varsayilanDal, kayıtların sorun kapattığı daldır: "ana", yoksa etkin dal.
func varsayilanDal(p Proje) string {
	if _, ok := p.Dallar["ana"]; ok {
		return "ana"
	}
	return p.AktifDal
}

// sorunKapatmaSiniri, varsayılan dalda geriye doğru taranan en çok kayıttır.
const sorunKapatmaSiniri = 300

// sorunlariKayitlarlaKapat, varsayılan daldaki kayıtların kapattığı açık
// sorunları kapatır; kapatılan sorun sayısını döndürür. İmzalanamayan olaylar
// atlanır.
func sorunlariKayitlarlaKapat(dataDir, projeID string, g Grup, ben Uye) int {
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return 0
	}
	head := p.Dallar[varsayilanDal(p)]
	var acik []Konu
	for _, k := range konulariOku(dataDir, projeID, g) {
		if k.Tur == olaySorun && k.Durum == durumAcik {
			acik = append(acik, k)
		}
	}
	if head == "" || len(acik) == 0 {
		return 0
	}
	n := 0
	kapanan := map[string]bool{}
	gorulen := map[string]bool{}
	kuyruk := []string{head}
	for sayac := 0; len(kuyruk) > 0 && sayac < sorunKapatmaSiniri; {
		h := kuyruk[0]
		kuyruk = kuyruk[1:]
		if h == "" || gorulen[h] {
			continue
		}
		gorulen[h] = true
		sayac++
		c, err := commitOku(dataDir, projeID, h)
		if err != nil {
			continue
		}
		kuyruk = append(kuyruk, c.Ebeveynler...)
		for _, onek := range kapatilanlar(c.Mesaj) {
			var bulunan []Konu
			for _, k := range acik {
				if strings.HasPrefix(k.ID, onek) && !kapanan[k.ID] {
					bulunan = append(bulunan, k)
				}
			}
			if len(bulunan) != 1 {
				continue // bilinmeyen ya da birden çok konuya uyan numara
			}
			k := bulunan[0]
			if _, err := konuyaOlayEkle(dataDir, projeID, g, k, ben.PeerID, Olay{Tur: olayKapat, Kayit: h, Yazar: ben.Ad}); err == nil {
				kapanan[k.ID] = true
				n++
			}
		}
	}
	return n
}

// konuListesiMetni, konuları "#no başlık" biçiminde virgülle sıralar.
func konuListesiMetni(konular []Konu) string {
	var parca []string
	for _, k := range konular {
		parca = append(parca, konuNo(k.ID)+" "+k.Baslik)
	}
	return strings.Join(parca, ", ")
}

// kapatacagiSorunlar, kayıtların mesajlarında kapatılan açık sorunlardır
// (bir isteğin birleşince kapatacakları).
func kapatacagiSorunlar(konular []Konu, kayitlar []LogGirdisi) []Konu {
	var out []Konu
	eklenen := map[string]bool{}
	for _, c := range kayitlar {
		for _, onek := range kapatilanlar(c.Commit.Mesaj) {
			for _, k := range konular {
				if k.Tur == olaySorun && k.Durum == durumAcik && strings.HasPrefix(k.ID, onek) && !eklenen[k.ID] {
					eklenen[k.ID] = true
					out = append(out, k)
				}
			}
		}
	}
	return out
}
