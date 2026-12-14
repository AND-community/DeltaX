package eklenti

// sakla.go — saklama (git stash), satır geçmişi (git blame) ve günlük
// grafiği (git log --graph).

import (
	"container/heap"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
)

// ─── Saklama ────────────────────────────────────────────────────────────────
//
// Saklanan, çalışma klasörünün o anki hâlinin (izlenmeyen yeni dosyalar dahil,
// yok sayılanlar hariç) bir kayıt nesnesi olarak saklanmasıdır; ebeveyni
// saklandığı andaki son kayıttır. Hiçbir dala bağlı değildir; listesi
// SAKLANANLAR.json'da, en yenisi başta durur. Geri getirme, saklananın
// değişikliğini şimdiki son kayda üç yönlü birleştirmeyle uygular: çakışma
// olursa işaretler yazılır ve saklanan silinmez.

// Saklanan, saklanmış bir çalışma klasörü durumudur.
type Saklanan struct {
	Kayit string    `json:"kayit"`
	Dal   string    `json:"dal"`
	Mesaj string    `json:"mesaj"`
	TS    time.Time `json:"ts"`
}

func saklananlarYolu(dataDir, projeID string) string {
	return filepath.Join(projeKokDizini(dataDir, projeID), "SAKLANANLAR.json")
}

// saklananlariOku, saklananlardır (en yenisi başta).
func saklananlariOku(dataDir, projeID string) []Saklanan {
	var liste []Saklanan
	if data, err := os.ReadFile(saklananlarYolu(dataDir, projeID)); err == nil {
		_ = json.Unmarshal(data, &liste)
	}
	return liste
}

func saklananlariYaz(dataDir, projeID string, liste []Saklanan) error {
	if len(liste) == 0 {
		err := os.Remove(saklananlarYolu(dataDir, projeID))
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	data, err := json.MarshalIndent(liste, "", "  ")
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(saklananlarYolu(dataDir, projeID), data, 0o600)
}

var errSaklanacakYok = errors.New(dil.K("saklanacak değişiklik yok"))

// sakla, çalışma klasöründeki değişiklikleri saklar ve klasörü son kayda
// döndürür.
func sakla(dataDir, projeID, yazar, mesaj string) (Saklanan, error) {
	var s Saklanan
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return s, err
	}
	defer birak()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return s, err
	}
	if is, bekliyor := bekleyenIslemOku(dataDir, projeID); bekliyor {
		return s, errIslemVar(is)
	}
	if err := hazirlikEngeli(dataDir, projeID); err != nil {
		return s, err
	}
	head := p.Dallar[p.AktifDal]
	if head == "" {
		return s, errors.New(dil.T("henüz kayıt yok: saklamak için önce bir kayıt oluştur"))
	}
	headCommit, err := commitOku(dataDir, projeID, head)
	if err != nil {
		return s, err
	}
	calisma := p.calismaDizini(dataDir)
	agac, _, _, err := agacOlustur(dataDir, projeID, calisma)
	if err != nil {
		return s, err
	}
	if agac == headCommit.Agac {
		return s, hataCevir(errSaklanacakYok)
	}
	if strings.TrimSpace(mesaj) == "" {
		mesaj = dil.F("%s üzerinde: %s", p.AktifDal, ilkSatir(headCommit.Mesaj))
	}
	hash, err := commitOlusturKural(dataDir, projeID, agac, []string{head}, yazar, mesaj, false)
	if err != nil {
		return s, err
	}
	s = Saklanan{Kayit: hash, Dal: p.AktifDal, Mesaj: mesaj, TS: time.Now().UTC()}
	if err := saklananlariYaz(dataDir, projeID, append([]Saklanan{s}, saklananlariOku(dataDir, projeID)...)); err != nil {
		return s, err
	}
	return s, dalaGec(dataDir, projeID, calisma, agac, headCommit.Agac)
}

func saklananSec(liste []Saklanan, idx int) (Saklanan, error) {
	if idx < 0 || idx >= len(liste) {
		return Saklanan{}, fmt.Errorf(dil.T("böyle bir saklanan yok: %d"), idx)
	}
	return liste[idx], nil
}

// saklananiGeriGetir, idx'inci saklananın değişikliklerini çalışma klasörüne
// uygular; sil ise ve çakışma yoksa saklananı listeden siler (git stash pop;
// sil=false: git stash apply).
func saklananiGeriGetir(dataDir, projeID string, idx int, sil bool) (birlestirmeBilgisi, error) {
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
	liste := saklananlariOku(dataDir, projeID)
	s, err := saklananSec(liste, idx)
	if err != nil {
		return b, err
	}
	c, err := commitOku(dataDir, projeID, s.Kayit)
	if err != nil {
		return b, err
	}
	temelAgac := ""
	if len(c.Ebeveynler) > 0 {
		if temelAgac, err = headTreeOf(dataDir, projeID, c.Ebeveynler[0]); err != nil {
			return b, err
		}
	}
	headAgac, err := headTreeOf(dataDir, projeID, p.Dallar[p.AktifDal])
	if err != nil {
		return b, err
	}
	calisma := p.calismaDizini(dataDir)
	engeller, err := dalGecisEngelleri(dataDir, projeID, calisma, headAgac, c.Agac)
	if err != nil {
		return b, err
	}
	if len(engeller) > 0 {
		return b, errors.New(dil.F("önce bu dosyalardaki değişiklikleri kaydet: %s", yolListesi(engeller)))
	}
	_, catismalar, err := birlestirmeUygula(dataDir, projeID, calisma, temelAgac, headAgac, c.Agac, p.AktifDal, dil.T("saklanan"))
	if err != nil {
		return b, err
	}
	b.catismalar = catismalar
	if len(catismalar) == 0 && sil {
		return b, saklananlariYaz(dataDir, projeID, append(liste[:idx:idx], liste[idx+1:]...))
	}
	return b, nil
}

// saklananiSil, idx'inci saklananı listeden siler (git stash drop).
func saklananiSil(dataDir, projeID string, idx int) error {
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return err
	}
	defer birak()
	liste := saklananlariOku(dataDir, projeID)
	if _, err := saklananSec(liste, idx); err != nil {
		return err
	}
	return saklananlariYaz(dataDir, projeID, append(liste[:idx:idx], liste[idx+1:]...))
}

// ─── Satır geçmişi ──────────────────────────────────────────────────────────

// satirSahibi, bir dosya satırını son değiştiren kayıttır.
type satirSahibi struct {
	Kayit  string
	Commit Commit
	Metin  string
}

// satirGecmisi, head kaydındaki yol dosyasının her satırını onu son
// değiştiren kayda bağlar (git blame). Bütün ebeveynler izlenir: bir satır,
// onu değişmeden taşıyan ilk ebeveyne geçer; hiçbirinde olmayan satırı o
// kayıt değiştirmiştir. Böylece birleştirmeyle gelen satır, onu yazan daldaki
// kayda bağlanır.
func satirGecmisi(dataDir, projeID, head, yol string) ([]satirSahibi, error) {
	commitler := map[string]Commit{}
	commitAl := func(h string) (Commit, error) {
		if c, ok := commitler[h]; ok {
			return c, nil
		}
		c, err := commitOku(dataDir, projeID, h)
		if err == nil {
			commitler[h] = c
		}
		return c, err
	}
	icerikler := map[string][]string{}
	icerik := func(h string) ([]string, bool, error) {
		if s, ok := icerikler[h]; ok {
			return s, s != nil, nil
		}
		c, err := commitAl(h)
		if err != nil {
			return nil, false, err
		}
		agac, err := agacHaritala(dataDir, projeID, c.Agac)
		if err != nil {
			return nil, false, err
		}
		g, ok := agac[yol]
		if !ok {
			icerikler[h] = nil
			return nil, false, nil
		}
		_, data, err := nesneOku(dataDir, projeID, g.Hash)
		if err != nil {
			return nil, false, err
		}
		if ikiliMi(data) {
			return nil, false, hataCevir(errIkiliDosya)
		}
		s := satirlar(data)
		if s == nil {
			s = []string{}
		}
		icerikler[h] = s
		return s, true, nil
	}
	son, var_, err := icerik(head)
	if err != nil {
		return nil, err
	}
	if !var_ {
		return nil, fmt.Errorf(dil.T("%s bu kayıtta yok"), yol)
	}
	sahip := make([]string, len(son))
	// bekleyen: kayıt → o kaydın her satırının taşıdığı son sürüm satırları.
	bekleyen := map[string][][]int{}
	ilk := make([][]int, len(son))
	for i := range ilk {
		ilk[i] = []int{i}
	}
	bekleyen[head] = ilk
	if _, err := commitAl(head); err != nil {
		return nil, err
	}
	y := &kayitYigini{hashler: []string{head}, zaman: map[string]time.Time{head: commitler[head].TS}}
	for y.Len() > 0 {
		cur := heap.Pop(y).(string)
		takip := bekleyen[cur]
		delete(bekleyen, cur)
		curSatirlar, _, err := icerik(cur)
		if err != nil {
			return nil, err
		}
		c := commitler[cur]
		// Her satır, onu değişmeden taşıyan ilk ebeveyne geçer; hiçbirinde
		// olmayan satırı bu kayıt değiştirmiştir.
		for _, e := range c.Ebeveynler {
			eb, ebVar, err := icerik(e)
			if err != nil {
				return nil, err
			}
			if !ebVar {
				continue
			}
			silinen, eklenen := farkIsaretle(eb, curSatirlar)
			var aktarilan [][]int
			for i, j := 0, 0; i < len(eb) || j < len(curSatirlar); {
				switch {
				case i < len(eb) && silinen[i]:
					i++
				case j < len(curSatirlar) && eklenen[j]:
					j++
				default:
					if len(takip[j]) > 0 {
						if aktarilan == nil {
							aktarilan = bekleyen[e]
							if aktarilan == nil {
								aktarilan = make([][]int, len(eb))
							}
						}
						aktarilan[i] = append(aktarilan[i], takip[j]...)
						takip[j] = nil
					}
					i, j = i+1, j+1
				}
			}
			if aktarilan != nil {
				if _, sirada := bekleyen[e]; !sirada {
					y.zaman[e] = commitler[e].TS
					heap.Push(y, e)
				}
				bekleyen[e] = aktarilan
			}
		}
		for _, sonSatirlar := range takip {
			for _, k := range sonSatirlar {
				if sahip[k] == "" {
					sahip[k] = cur
				}
			}
		}
	}
	out := make([]satirSahibi, len(son))
	for i, metin := range son {
		out[i] = satirSahibi{Kayit: sahip[i], Commit: commitler[sahip[i]], Metin: metin}
	}
	return out, nil
}

// ─── Günlük grafiği ─────────────────────────────────────────────────────────

// grafikSatiri, grafiğin bir satırıdır: bir kayıt (hash dolu) ya da yalnızca
// şeritlerin dallandığını/birleştiğini gösteren bir bağlantı satırı.
type grafikSatiri struct {
	cizgi  string
	hash   string
	commit Commit
}

// kayitYigini, zamanı en yeni olan kaydı önce veren öncelik kuyruğudur.
type kayitYigini struct {
	hashler []string
	zaman   map[string]time.Time
}

func (y *kayitYigini) Len() int { return len(y.hashler) }
func (y *kayitYigini) Less(i, j int) bool {
	return y.zaman[y.hashler[i]].After(y.zaman[y.hashler[j]])
}
func (y *kayitYigini) Swap(i, j int) { y.hashler[i], y.hashler[j] = y.hashler[j], y.hashler[i] }
func (y *kayitYigini) Push(x any)    { y.hashler = append(y.hashler, x.(string)) }
func (y *kayitYigini) Pop() any {
	n := len(y.hashler)
	h := y.hashler[n-1]
	y.hashler = y.hashler[:n-1]
	return h
}

// gunlukGrafigi, baslar'dan ulaşılabilen kayıtları git log --graph gibi
// çizer: her kayıt ebeveynlerinden önce gelir (aynı anda hazır olanlardan
// en yenisi önce); her dal bir şerittir, "|\" dallanmayı, "|/" birleşmeyi
// gösterir. En çok sinir kayıt çizilir.
func gunlukGrafigi(dataDir string, p Proje, baslar []string, sinir int) []grafikSatiri {
	commitler := map[string]Commit{}
	cocukSayisi := map[string]int{}
	kuyruk := append([]string{}, baslar...)
	for len(kuyruk) > 0 && len(commitler) < 20000 {
		h := kuyruk[0]
		kuyruk = kuyruk[1:]
		if _, gorulen := commitler[h]; gorulen || h == "" {
			continue
		}
		c, err := commitOku(dataDir, p.ID, h)
		if err != nil {
			continue
		}
		commitler[h] = c
		for _, e := range c.Ebeveynler {
			cocukSayisi[e]++
			kuyruk = append(kuyruk, e)
		}
	}
	y := &kayitYigini{zaman: map[string]time.Time{}}
	for h, c := range commitler {
		y.zaman[h] = c.TS
		if cocukSayisi[h] == 0 {
			y.hashler = append(y.hashler, h)
		}
	}
	heap.Init(y)

	var out []grafikSatiri
	var serit []string // şerit → beklenen kayıt ("" boş)
	bul := func(h string) int {
		for i, s := range serit {
			if s == h {
				return i
			}
		}
		return -1
	}
	// cizgi, şeritleri çizer: şerit k, 2k'ıncı sütundadır; araları boşluktur.
	cizgi := func(isaretler map[int]byte) string {
		b := make([]byte, 2*len(serit))
		for i := range b {
			b[i] = ' '
		}
		for k, s := range serit {
			if s != "" {
				b[2*k] = '|'
			}
		}
		for i, c := range isaretler {
			if i >= 0 && i < len(b) {
				b[i] = c
			}
		}
		return strings.TrimRight(string(b), " ")
	}
	cizilen := 0
	for y.Len() > 0 && cizilen < sinir {
		h := heap.Pop(y).(string)
		c := commitler[h]
		col := bul(h)
		if col < 0 {
			col = bul("")
			if col < 0 {
				serit = append(serit, "")
				col = len(serit) - 1
			}
			serit[col] = h
		}
		out = append(out, grafikSatiri{cizgi: cizgi(map[int]byte{2 * col: '*'}), hash: h, commit: c})
		cizilen++
		for _, e := range c.Ebeveynler {
			if cocukSayisi[e]--; cocukSayisi[e] == 0 {
				if _, var_ := commitler[e]; var_ {
					heap.Push(y, e)
				}
			}
		}
		if len(c.Ebeveynler) == 0 {
			serit[col] = ""
		} else if j := bul(c.Ebeveynler[0]); j >= 0 && j != col {
			// Bu şerit, ilk ebeveyni zaten bekleyen şeride katılır.
			serit[col] = ""
			isaret := byte('/')
			if j > col {
				isaret = '\\'
			}
			out = append(out, grafikSatiri{cizgi: cizgi(map[int]byte{2*col - 1: isaret})})
		} else {
			serit[col] = c.Ebeveynler[0]
		}
		for i, e := range c.Ebeveynler {
			if i == 0 || bul(e) >= 0 {
				continue
			}
			// Bağlantı satırı yeni şerit eklenmeden çizilir: "|\" (git gibi).
			baglanti := cizgi(map[int]byte{2*len(serit) - 1: '\\'})
			serit = append(serit, e)
			out = append(out, grafikSatiri{cizgi: baglanti})
		}
		for len(serit) > 0 && serit[len(serit)-1] == "" {
			serit = serit[:len(serit)-1]
		}
	}
	return out
}
