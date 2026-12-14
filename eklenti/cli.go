package eklenti

// cli.go — DeltaX'in komut satırı: git'e benzer komutlarla (deltax durum,
// deltax kaydet -m "…", deltax gunluk …) projenin klasöründen çalışılır. Aynı
// program AND'ın içinden eklenti olarak da açılır; argümanla (ya da AND
// dışında) çalıştırılınca komut satırı kipine geçer (bkz. main).
//
// Komut satırı AND'a bağlanmaz: kayıt, dal, birleştirme gibi yerel işlemler
// doğrudan AND'ın veri klasöründeki DeltaX deposunda yapılır. Gönderme ve
// çekme ağ gerektirdiği için AND'ın içinden yapılır. Arayüzle aynı anda
// çalışabilir: değiştiren her işlem projenin kilidini alır (bkz. depo.go).
//
// Grup üyelerinden gelen her metin (kayıt mesajı, yazar, dosya yolu ve içeriği,
// dal ve üye adları) terminale basılmadan önce safe ile temizlenir: kaçış
// dizileriyle terminali ele geçiremesinler.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/term"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
	"github.com/lucian95511/and/pluginapi"
)

// ─── Kimlik ─────────────────────────────────────────────────────────────────
//
// Komut satırı AND'a bağlanmadığı için kayıtların yazar adını eklentinin son
// açılışta kaydettiği kimlikten alır.

func kimlikYolu(dataDir string) string { return filepath.Join(kokDizin(dataDir), "kimlik.json") }

type kimlikKaydi struct {
	Ad     string `json:"ad"`
	PeerID string `json:"peer_id"`
}

// kimligiKaydet, AND'daki kimliği (ad, Peer ID) komut satırı için saklar.
func kimligiKaydet(dataDir string, u Uye) error {
	if err := os.MkdirAll(kokDizin(dataDir), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(kimlikKaydi{Ad: u.Ad, PeerID: u.PeerID})
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(kimlikYolu(dataDir), data, 0o600)
}

// kimligiOku, kimligiKaydet'in sakladığı kimliktir.
func kimligiOku(dataDir string) (Uye, error) {
	var k kimlikKaydi
	data, err := os.ReadFile(kimlikYolu(dataDir))
	if err == nil {
		err = json.Unmarshal(data, &k)
	}
	if err != nil || strings.TrimSpace(k.Ad) == "" {
		return Uye{}, errors.New(dil.T("kayıtların yazar adı bilinmiyor: DeltaX'i AND'da bir kez açınca adın kaydedilir"))
	}
	return Uye{Ad: k.Ad, PeerID: k.PeerID}, nil
}

// ─── Çalıştırma ─────────────────────────────────────────────────────────────

// cliOrtam, komut satırının çalıştığı ortamdır (testlerde elle kurulur).
type cliOrtam struct {
	dataDir string
	cwd     string
	cikti   io.Writer
	hata    io.Writer
	renk    bool // çıktı renkli bir terminale gidiyor
}

// cliOturum, bir komutun çalışırken kullandığı bilgilerdir.
type cliOturum struct {
	cliOrtam
	p Proje // cwd'nin bulunduğu proje (projesiz komutlarda boş)
	g Grup  // projenin grubu (bulunamazsa boş)

	suslemeler map[string][]string // kayıt → dal ve etiket adları (bkz. susleme)
	benPeer    string              // "bana atananlar" süzgeci için kullanıcının Peer ID'si
}

type cliKomutu struct {
	adlar    []string // ilki Türkçe ad, sonrakiler git'teki karşılıkları
	kullanim string   // addan sonra gelenler (dil.K)
	aciklama string   // dil.K
	projesiz bool     // bir projenin içinde çalıştırılması gerekmez
	calistir func(o *cliOturum, args []string) error
}

// kullanimHatasi, komutun yanlış kullanıldığını söyler; çıkış kodu 2'dir.
type kullanimHatasi struct{ mesaj string }

func (k kullanimHatasi) Error() string { return k.mesaj }

// errSessiz, komutun ne olduğunu zaten yazdığı bir başarısızlıktır (ör.
// birleştirme çakışması): yalnızca çıkış kodu 1 olur.
var errSessiz = errors.New("")

var cliKomutlari []cliKomutu

func init() {
	cliKomutlari = []cliKomutu{
		{adlar: []string{"durum", "status"}, aciklama: dil.K("çalışma klasöründeki kaydedilmemiş değişiklikleri gösterir"), calistir: cliDurum},
		{adlar: []string{"fark", "diff"}, kullanim: dil.K("[--hazir] [yol…]"), aciklama: dil.K("kaydedilmemiş değişikliklerin farkını gösterir; --hazir (--staged) kayda hazırlananlarınkini"), calistir: cliFark},
		{adlar: []string{"ekle", "add"}, kullanim: dil.K("<yol…>"), aciklama: dil.K("değişiklikleri kayda hazırlar: kaydet artık yalnız hazırlananları kaydeder"), calistir: cliEkle},
		{adlar: []string{"cikar", "unstage"}, kullanim: dil.K("<yol…>"), aciklama: dil.K("yolları hazırlıktan çıkarır (dosyalara dokunmaz)"), calistir: cliCikar},
		{adlar: []string{"izlemeyi-birak", "untrack"}, kullanim: dil.K("<yol…>"), aciklama: dil.K("kayıtlı dosyaları bir sonraki kayıtta depodan çıkarır, klasörde bırakır (git rm --cached); yok sayılan bir dosyayı izlemeyi böyle bırakırsın"), calistir: cliIzlemeyiBirak},
		{adlar: []string{"kaydet", "commit"}, kullanim: dil.K("-m <mesaj> [-a] [--duzelt [--zorla]]"), aciklama: dil.K("değişiklikleri (hazırlık varsa yalnız hazırlananları; -a hepsini) etkin dala yeni bir kayıt olarak ekler; --duzelt (--amend) son kaydı yeniden yapar"), calistir: cliKaydet},
		{adlar: []string{"gunluk", "log"}, kullanim: dil.K("[-n <sayı>] [--tek-satir] [--grafik [--hepsi]] [kayıt]"), aciklama: dil.K("kayıt geçmişini gösterir; --grafik (--graph) dalları çizer, --hepsi (--all) bütün dalları, etiketleri ve uzak uçları katar"), calistir: cliGunluk},
		{adlar: []string{"sakla", "stash"}, kullanim: dil.K("[-m <mesaj>] ya da liste, geri [n], uygula [n], sil [n]"), aciklama: dil.K("değişiklikleri saklayıp klasörü son kayda döndürür; geri (pop) saklananı geri getirip siler"), calistir: cliSakla},
		{adlar: []string{"satir-gecmisi", "blame"}, kullanim: dil.K("<yol> [kayıt]"), aciklama: dil.K("dosyanın her satırını son değiştiren kaydı gösterir"), calistir: cliSatirGecmisi},
		{adlar: []string{"goster", "show"}, kullanim: dil.K("[kayıt] ya da kayıt:yol"), aciklama: dil.K("bir kaydın ayrıntısını ve farkını gösterir; kayıt:yol bir dosyanın o kayıttaki içeriğini yazar"), calistir: cliGoster},
		{adlar: []string{"ara", "grep"}, kullanim: dil.K("<metin> [kayıt] [-b] [-E]"), aciklama: dil.K("kayıttaki dosyalarda metin arar (dosya adları dahil); -b büyük/küçük harfe duyarlı, -E düzenli ifade"), calistir: cliAra},
		{adlar: []string{"agac", "ls-tree"}, kullanim: dil.K("[kayıt] [yol]"), aciklama: dil.K("bir klasörün kayıttaki içeriğini ve her girdiyi son değiştiren kaydı gösterir"), calistir: cliAgac},
		{adlar: []string{"dal", "branch"}, kullanim: dil.K("[<ad> [kayıt]] [-d <ad>]"), aciklama: dil.K("dalları listeler, oluşturur ya da siler"), calistir: cliDal},
		{adlar: []string{"etiket", "tag"}, kullanim: dil.K("[<ad> [kayıt] [-m <mesaj>]] [-d <ad>]"), aciklama: dil.K("etiketleri listeler, bir kayda etiket koyar ya da siler"), calistir: cliEtiket},
		{adlar: []string{"sorun", "issue"}, kullanim: dil.K("[liste [--hepsi] [--etiket <e>] [--bana]] ya da ac <başlık> [-m <açıklama>], goster <no>, yorum <no> -m <metin>, etiket <no> [etiketler], ata <no> [üyeler], kapat <no> [-m <metin>], yeniden-ac <no>"), aciklama: dil.K("projenin sorun kayıtlarını (issue) listeler, açar, gösterir, yorumlar, kapatır"), calistir: cliSorun},
		{adlar: []string{"istek", "pr"}, kullanim: dil.K("[liste [--hepsi] [--etiket <e>] [--bana]] ya da ac <başlık> [--kaynak <dal>] [--hedef <dal>] [-m <açıklama>], goster <no>, fark <no>, yorum <no> [--dosya <yol> --satir <n>] -m <metin>, etiket <no> [etiketler], ata <no> [üyeler], onayla <no>, kontrol <no> [--guven], birlestir <no> [--sikistir] [--ileri], kapat <no>, yeniden-ac <no>"), aciklama: dil.K("birleştirme isteklerini (pull request) listeler, açar, gösterir, onaylar, kontrol eder, birleştirir"), calistir: cliIstek},
		{adlar: []string{"kontrol", "check"}, kullanim: dil.K("[--guven]"), aciklama: dil.K("deponun .deltax/checks.json kontrollerini (test, denetim) çalışma klasöründe çalıştırır"), calistir: cliKontrol},
		{adlar: []string{"surum", "release"}, kullanim: dil.K("[liste] ya da yayinla <etiket> [kayıt] [-t <başlık>] [-m <notlar>], goster <etiket>, arsiv <etiket> [-o <klasör>], sil <etiket>"), aciklama: dil.K("sürümleri (release) listeler, yayınlar, gösterir, kaynak kodunu .zip olarak yazar, siler"), calistir: cliSurum},
		{adlar: []string{"arsiv", "archive"}, kullanim: dil.K("[kayıt] [-o <klasör>]"), aciklama: dil.K("bir kaydın dosyalarını .zip arşivi olarak yazar"), calistir: cliArsiv},
		{adlar: []string{"etkinlik", "activity"}, aciklama: dil.K("katkıda bulunanları, son haftaların kayıtlarını ve son etkinliği gösterir"), calistir: cliEtkinlik},
		{adlar: []string{"gec", "switch", "checkout"}, kullanim: dil.K("[-c] <dal>"), aciklama: dil.K("başka bir dala geçer (-c: yeni dal açıp geçer)"), calistir: cliGec},
		{adlar: []string{"birlestir", "merge"}, kullanim: dil.K("<kaynak> ya da --iptal"), aciklama: dil.K("bir dalı, bir üyeden gelen ucu (üye/dal) ya da bir kaydı etkin dala birleştirir; --iptal (--abort) bekleyen birleştirmeden vazgeçer"), calistir: cliBirlestir},
		{adlar: []string{"uygula", "cherry-pick"}, kullanim: dil.K("<kayıt> ya da --iptal"), aciklama: dil.K("başka bir daldaki bir kaydın değişikliğini etkin dala yeni bir kayıt olarak uygular"), calistir: cliUygula},
		{adlar: []string{"tersine-cevir", "revert"}, kullanim: dil.K("<kayıt> ya da --iptal"), aciklama: dil.K("bir kaydın değişikliğini geri alan yeni bir kayıt oluşturur"), calistir: cliTersineCevir},
		{adlar: []string{"geri-al", "restore"}, kullanim: dil.K("[--uzak] [--hazirliktan] <yol…>"), aciklama: dil.K("dosyaları son kayıttaki hâline döndürür; --uzak (--theirs) birleştirmede uzaktaki sürümü seçer; --hazirliktan (--staged) yalnızca hazırlıktan çıkarır"), calistir: cliGeriAl},
		{adlar: []string{"uzaklar", "remotes"}, aciklama: dil.K("üyelerden gelen uçları ve yeni kayıt sayılarını gösterir"), calistir: cliUzaklar},
		{adlar: []string{"sikistir", "gc"}, aciklama: dil.K("depodaki sıkıştırılmamış (eski) nesneleri sıkıştırır"), calistir: cliSikistir},
		{adlar: []string{"dogrula", "fsck"}, aciklama: dil.K("deponun bütünlüğünü denetler: bozuk ya da eksik nesneleri bulur"), calistir: cliDogrula},
		{adlar: []string{"and-ice-aktar", "import-and"}, kullanim: dil.K("<klasör>"), aciklama: dil.K("mevcut bir Git deposunun tüm geçmişini, dallarını ve etiketlerini bu DeltaX projesine aktarır"), calistir: cliAndIceAktar},
		{adlar: []string{"and-disa-aktar", "export-and"}, kullanim: dil.K("<klasör> [--ciplak]"), aciklama: dil.K("bu DeltaX projesinin tüm geçmişini, dallarını ve etiketlerini yeni bir Git deposuna dışa aktarır"), calistir: cliAndDisaAktar},
		{adlar: []string{"and-uzak", "and-remote"}, kullanim: dil.K("[adres] ya da kur [klasör]"), aciklama: dil.K("bu projenin and:// uzak adresini gösterir ya da git-remote-and köprüsünü kurar"), projesiz: true, calistir: cliAndUzak},
		{adlar: []string{"projeler", "projects"}, aciklama: dil.K("bu bilgisayardaki DeltaX projelerini ve klasörlerini listeler"), projesiz: true, calistir: cliProjeler},
		{adlar: []string{"katalog", "explore"}, kullanim: dil.K("[arama…] [--yildizli] [--sirala etkinlik/yildiz/ad]"), aciklama: dil.K("herkese açık depoların bu bilgisayardaki kataloğunda arar (konu:x yalnızca konularda)"), projesiz: true, calistir: cliKatalog},
		{adlar: []string{"yardim", "help"}, kullanim: dil.K("[komut]"), aciklama: dil.K("bu yardımı gösterir"), projesiz: true, calistir: cliYardim},
	}
}

func komutBul(ad string) *cliKomutu {
	for i := range cliKomutlari {
		for _, a := range cliKomutlari[i].adlar {
			if a == ad {
				return &cliKomutlari[i]
			}
		}
	}
	return nil
}

// cliMain, programın komut satırı kipidir; çıkış kodunu döndürür.
func cliMain(args []string) int {
	dataDir := pluginapi.DataDir()
	if dataDir == "" {
		if base, err := os.UserConfigDir(); err == nil {
			dataDir = filepath.Join(base, "and") // AND'ın kendi veri klasörü (bkz. cmd/and)
		}
	}
	dil.Baslat(dataDir)
	cihazKayitlari(dataDir) // uzak uçlardaki kendi cihaz adları
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "deltax:", err)
		return 1
	}
	renk := false
	if term.IsTerminal(int(os.Stdout.Fd())) {
		geriAl, renkVar := konsoluHazirla()
		defer geriAl()
		renk = renkVar && os.Getenv("NO_COLOR") == ""
	}
	// Kayıtlar, AND açıksa ve Ayarlar'da harici bağlantı açıksa AND kimliğiyle
	// imzalanır; değilse imzasız kalır (bkz. imza.go, cliKaydet).
	if k, err := kimligiOku(dataDir); err == nil && k.PeerID != "" {
		hc := pluginapi.NewHariciClient(dataDir)
		kayitImzalayicisi = tekDenemeli(k.PeerID, func(veri []byte) ([]byte, string, error) {
			y, err := hc.SignFor(eklentiAdi, veri)
			return y.Imza, y.PeerID, err
		})
	}
	return cliCalistir(args, cliOrtam{dataDir: dataDir, cwd: cwd, cikti: os.Stdout, hata: os.Stderr, renk: renk})
}

// cliCalistir, args'taki komutu çalıştırır: 0 başarı, 1 hata, 2 yanlış kullanım.
func cliCalistir(args []string, o cliOrtam) int {
	for len(args) >= 2 && args[0] == "-C" {
		yol := args[1]
		if !filepath.IsAbs(yol) {
			yol = filepath.Join(o.cwd, yol)
		}
		o.cwd, args = filepath.Clean(yol), args[2:]
	}
	if len(args) == 0 {
		_ = cliYardim(&cliOturum{cliOrtam: o}, nil)
		return 2
	}
	k := komutBul(args[0])
	if k == nil {
		fmt.Fprintln(o.hata, "deltax: "+dil.F("bilinmeyen komut: %s (komutlar için: deltax yardim)", args[0]))
		return 2
	}
	ot := &cliOturum{cliOrtam: o}
	if !k.projesiz {
		p, err := cliProjeBul(o)
		if err != nil {
			fmt.Fprintln(o.hata, "deltax: "+safe(err.Error()))
			return 1
		}
		ot.p = p
		ot.g, _ = grupOku(o.dataDir, p.GrupID)
	}
	err := k.calistir(ot, args[1:])
	var kh kullanimHatasi
	switch {
	case err == nil:
		return 0
	case errors.As(err, &kh):
		if kh.mesaj != "" {
			fmt.Fprintln(o.hata, "deltax: "+safe(kh.mesaj))
		}
		fmt.Fprintln(o.hata, dil.T("kullanım:")+" deltax "+k.adlar[0]+bosluklu(dil.T(k.kullanim)))
		return 2
	case errors.Is(err, errSessiz):
		return 1
	default:
		fmt.Fprintln(o.hata, "deltax: "+safe(err.Error()))
		return 1
	}
}

func bosluklu(s string) string {
	if s == "" {
		return ""
	}
	return " " + s
}

// cliProjeBul, cwd'nin (ya da üst klasörlerinden birinin) çalışma klasörü
// olduğu projeyi bulur — git'in .git'i yukarı doğru araması gibi.
func cliProjeBul(o cliOrtam) (Proje, error) {
	projeler := tumProjeler(o.dataDir)
	for d := o.cwd; ; d = filepath.Dir(d) {
		for _, p := range projeler {
			if ayniYol(p.calismaDizini(o.dataDir), d) {
				return p, nil
			}
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	return Proje{}, fmt.Errorf(dil.T("bu klasör bir DeltaX projesi değil (ya da onun içinde değil): %s — projeyi AND'da DeltaX'ten bu klasöre bağla ya da 'deltax projeler' ile projeleri listele"), o.cwd)
}

// ─── Seçenekler ─────────────────────────────────────────────────────────────

// secenekleriAyir, args'tan "-x değer", "-x=değer" ve "--uzun" biçimindeki
// seçenekleri ayırır. degerli, değer alan seçeneklerdir; bayraklar, değersiz
// olanlar. Bilinmeyen seçenek kullanım hatasıdır. "--" sonrası hep argümandır.
func secenekleriAyir(args []string, degerli, bayraklar []string) (map[string]string, []string, error) {
	secilen := map[string]string{}
	var kalan []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			kalan = append(kalan, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			kalan = append(kalan, a)
			continue
		}
		ad, deger, esitli := strings.Cut(a, "=")
		switch {
		case icinde_(degerli, ad):
			if !esitli {
				if i+1 >= len(args) {
					return nil, nil, kullanimHatasi{dil.F("%s bir değer ister", ad)}
				}
				i++
				deger = args[i]
			}
			secilen[ad] = deger
		case icinde_(bayraklar, ad) && !esitli:
			secilen[ad] = "1"
		default:
			return nil, nil, kullanimHatasi{dil.F("bilinmeyen seçenek: %s", a)}
		}
	}
	return secilen, kalan, nil
}

func icinde_(liste []string, s string) bool {
	for _, x := range liste {
		if x == s {
			return true
		}
	}
	return false
}

// ilkVar, seçeneklerden ilk verilenin değeridir (eş anlamlı adlar için).
func ilkVar(s map[string]string, adlar ...string) (string, bool) {
	for _, a := range adlar {
		if v, ok := s[a]; ok {
			return v, true
		}
	}
	return "", false
}

// ─── Kayıt gösterimleri ─────────────────────────────────────────────────────

// kayitCoz, bir kayıt gösterimini kaydın tam hash'ine çevirir: HEAD (ya da
// @), dal adı, "üye/dal" (bir üyeden gelen uç), en az 4 karakterlik hash
// öneki; sonuna ~N (N kuşak önceki ilk ebeveyn) ve ^ (ilk ebeveyn), ^2
// (ikinci ebeveyn) eklenebilir.
func kayitCoz(dataDir string, p Proje, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	taban, ekler := ref, ""
	if i := strings.IndexAny(ref, "~^"); i >= 0 {
		taban, ekler = ref[:i], ref[i:]
	}
	var hash string
	switch {
	case taban == "" || taban == "HEAD" || taban == "@":
		hash = p.Dallar[p.AktifDal]
		if hash == "" {
			return "", fmt.Errorf(dil.T("%s dalında henüz kayıt yok"), p.AktifDal)
		}
	default:
		if h, ok := p.Dallar[taban]; ok {
			if h == "" {
				return "", fmt.Errorf(dil.T("%s dalında henüz kayıt yok"), taban)
			}
			hash = h
			break
		}
		if e, ok := p.Etiketler[taban]; ok {
			hash = e.Kayit
			break
		}
		if strings.Contains(taban, "/") {
			g, _ := grupOku(dataDir, p.GrupID)
			h, err := uzakCoz(p, g, taban)
			if err != nil {
				return "", err
			}
			hash = h
			break
		}
		h, err := kayitOnekiCoz(dataDir, p.ID, taban)
		if err != nil {
			return "", err
		}
		hash = h
	}
	for ekler != "" {
		isaret := ekler[0]
		ekler = ekler[1:]
		n := 0
		for n < len(ekler) && ekler[n] >= '0' && ekler[n] <= '9' {
			n++
		}
		sayi := 1
		if n > 0 {
			sayi, _ = strconv.Atoi(ekler[:n])
			ekler = ekler[n:]
		}
		adim, ebeveyn := sayi, 0
		if isaret == '^' {
			adim, ebeveyn = 1, sayi-1
		}
		for ; adim > 0; adim-- {
			c, err := commitOku(dataDir, p.ID, hash)
			if err != nil {
				return "", err
			}
			if ebeveyn >= len(c.Ebeveynler) {
				return "", fmt.Errorf(dil.T("böyle bir önceki kayıt yok: %s"), ref)
			}
			hash = c.Ebeveynler[ebeveyn]
		}
	}
	return hash, nil
}

// kayitOnekiCoz, bir hash önekini tek bir kayda çevirir.
func kayitOnekiCoz(dataDir, projeID, onek string) (string, error) {
	onek = strings.ToLower(onek)
	if len(onek) < 4 || strings.Trim(onek, "0123456789abcdef") != "" {
		return "", fmt.Errorf(dil.T("bilinmeyen kayıt ya da dal: %s"), onek)
	}
	girdiler, _ := os.ReadDir(filepath.Join(projeNesneDizini(dataDir, projeID), onek[:2]))
	var bulunan []string
	for _, g := range girdiler {
		h := onek[:2] + g.Name()
		if !strings.HasPrefix(h, onek) || !reHex64.MatchString(h) {
			continue
		}
		if tip, _, err := nesneOku(dataDir, projeID, h); err == nil && tip == 'C' {
			bulunan = append(bulunan, h)
		}
	}
	switch len(bulunan) {
	case 0:
		return "", fmt.Errorf(dil.T("bilinmeyen kayıt ya da dal: %s"), onek)
	case 1:
		return bulunan[0], nil
	}
	return "", fmt.Errorf(dil.T("%s birden çok kayda uyuyor; daha uzun yaz"), onek)
}

// uzakCoz, "üye/dal" biçimindeki adı (üye adı ya da Peer ID'nin başı) bir
// üyeden gelen uca çevirir.
func uzakCoz(p Proje, g Grup, ad string) (string, error) {
	uye, dal, _ := strings.Cut(ad, "/")
	var bulunan []string
	for anahtar, h := range p.Uzaklar {
		peer, d, _ := strings.Cut(anahtar, "/")
		if d != dal {
			continue
		}
		if strings.EqualFold(uyeAdiBul(g, peer), uye) || (len(uye) >= 6 && strings.HasPrefix(peer, uye)) {
			bulunan = append(bulunan, h)
		}
	}
	switch len(bulunan) {
	case 0:
		return "", fmt.Errorf(dil.T("böyle bir uzak uç yok: %s (bkz. deltax uzaklar)"), ad)
	case 1:
		return bulunan[0], nil
	}
	return "", fmt.Errorf(dil.T("%s birden çok üyeye uyuyor; Peer ID'nin başını yaz"), ad)
}

// uyeAdiBul, grubun üye listesinden peer'in adını, yoksa Peer ID'nin başını verir.
func uyeAdiBul(g Grup, peer string) string {
	if peer == uzakKaynak {
		return dil.T("Kaynak")
	}
	if ad, ok := uzakCihazAdi(peer); ok {
		return ad
	}
	for _, u := range g.Uyeler {
		if u.PeerID == peer && u.Ad != "" {
			return u.Ad
		}
	}
	return kisaPeer(peer)
}

// ─── Yazım yardımcıları ─────────────────────────────────────────────────────

const (
	renkKirmizi = "\x1b[31m"
	renkYesil   = "\x1b[32m"
	renkSari    = "\x1b[33m"
	renkMavi    = "\x1b[36m"
	renkKalin   = "\x1b[1m"
	renkSoluk   = "\x1b[2m"
	renkSifir   = "\x1b[0m"
)

func (o *cliOturum) boya(renk, s string) string {
	if !o.renk || s == "" {
		return s
	}
	return renk + s + renkSifir
}

func (o *cliOturum) yaz(s string) { fmt.Fprintln(o.cikti, s) }

// projeYolu, kullanıcının cwd'ye göre yazdığı bir yolu projenin köküne göre
// "/"-ayrılmış yola çevirir.
func (o *cliOturum) projeYolu(arg string) (string, error) {
	calisma := o.p.calismaDizini(o.dataDir)
	tam := arg
	if !filepath.IsAbs(tam) {
		tam = filepath.Join(o.cwd, arg)
	}
	rel, err := filepath.Rel(calisma, tam)
	if err != nil || !icinde(calisma, tam) {
		return "", fmt.Errorf(dil.T("yol projenin dışında: %s"), arg)
	}
	return filepath.ToSlash(rel), nil
}

// birlesikFarkYaz, farkı git'in birleşik (unified) biçiminde yazar: 3 satır
// bağlamla parçalar, "@@ -a,b +c,d @@" başlıkları. Değişiklik yoksa hiçbir
// şey yazmaz.
func birlesikFarkYaz(w io.Writer, eskiAd, yeniAd string, satirlar []DiffSatiri, renk bool) {
	boya := func(r, s string) string {
		if !renk {
			return s
		}
		return r + s + renkSifir
	}
	var degisen []int
	for i, s := range satirlar {
		if s.Tip != ' ' {
			degisen = append(degisen, i)
		}
	}
	if len(degisen) == 0 {
		return
	}
	fmt.Fprintln(w, boya(renkKalin, "--- "+safe(eskiAd)))
	fmt.Fprintln(w, boya(renkKalin, "+++ "+safe(yeniAd)))
	type aralik struct{ bas, son int }
	var araliklar []aralik
	for _, i := range degisen {
		bas, son := max(0, i-diffBaglam), min(len(satirlar)-1, i+diffBaglam)
		if n := len(araliklar); n > 0 && bas <= araliklar[n-1].son+1 {
			araliklar[n-1].son = son
			continue
		}
		araliklar = append(araliklar, aralik{bas, son})
	}
	eskiOnce, yeniOnce, j := 0, 0, 0
	for _, a := range araliklar {
		for ; j < a.bas; j++ {
			if satirlar[j].Tip != '+' {
				eskiOnce++
			}
			if satirlar[j].Tip != '-' {
				yeniOnce++
			}
		}
		eskiN, yeniN := 0, 0
		for k := a.bas; k <= a.son; k++ {
			if satirlar[k].Tip != '+' {
				eskiN++
			}
			if satirlar[k].Tip != '-' {
				yeniN++
			}
		}
		fmt.Fprintln(w, boya(renkMavi, fmt.Sprintf("@@ -%s +%s @@", hunkAraligi(eskiOnce, eskiN), hunkAraligi(yeniOnce, yeniN))))
		for k := a.bas; k <= a.son; k++ {
			s := satirlar[k]
			switch s.Tip {
			case '+':
				fmt.Fprintln(w, boya(renkYesil, "+"+safe(s.Metin)))
			case '-':
				fmt.Fprintln(w, boya(renkKirmizi, "-"+safe(s.Metin)))
			default:
				fmt.Fprintln(w, " "+safe(s.Metin))
			}
		}
	}
}

// hunkAraligi, git'in aralık yazımıdır: tek satırsa yalnızca başlangıç, boşsa
// "önceki,0".
func hunkAraligi(once, n int) string {
	switch n {
	case 0:
		return fmt.Sprintf("%d,0", once)
	case 1:
		return strconv.Itoa(once + 1)
	}
	return fmt.Sprintf("%d,%d", once+1, n)
}

// ─── Komutlar ───────────────────────────────────────────────────────────────

func cliDurum(o *cliOturum, args []string) error {
	if len(args) > 0 {
		return kullanimHatasi{}
	}
	p := o.p
	head := p.Dallar[p.AktifDal]
	baslik := dil.F("Dal: %s", safe(p.AktifDal))
	if head == "" {
		baslik += " — " + dil.T("henüz kayıt yok")
	} else if c, err := commitOku(o.dataDir, p.ID, head); err == nil {
		baslik += " — " + o.boya(renkSari, kisaHash(head)) + " " + safe(ilkSatir(c.Mesaj))
	}
	o.yaz(baslik)
	calisma := p.calismaDizini(o.dataDir)
	if is, bekliyor := bekleyenIslemOku(o.dataDir, p.ID); bekliyor {
		o.yaz(o.boya(renkKirmizi, dil.F("Bekleyen %s: çakışmaları çözüp 'deltax kaydet' ile tamamla ya da --iptal ile vazgeç.", islemAdi(is.Tur))))
		kalan := isaretliDosyalar(calisma, is.Catismalar)
		for _, c := range is.Catismalar {
			durum := dil.T("çözüldü")
			if icinde_(kalan, c) {
				durum = dil.T("işaretler duruyor")
			}
			o.yaz("  " + o.boya(renkKirmizi, "! "+safe(c)) + "  " + o.boya(renkSoluk, "("+durum+")"))
		}
	}
	headAgac, err := headTreeOf(o.dataDir, p.ID, head)
	if err != nil {
		return err
	}
	d, err := durumHesapla(o.dataDir, p.ID, calisma, headAgac)
	if err != nil {
		return err
	}
	hazir := hazirlikOku(o.dataDir, p.ID)
	if d.temizMi() && len(hazir) == 0 {
		o.yaz(dil.T("Çalışma klasörü temiz."))
		return nil
	}
	liste := func(dd []DosyaDegisikligi) {
		for _, x := range dd {
			renk := map[byte]string{'~': renkSari, '+': renkYesil, '-': renkKirmizi}[x.Tip]
			o.yaz("  " + o.boya(renk, string(x.Tip)+" "+safe(x.Yol)))
		}
	}
	if len(hazir) == 0 {
		o.yaz(dil.T("Kaydedilmemiş değişiklikler:"))
		liste(degisiklikListesi(d))
		return nil
	}
	hz, hzDegil := hazirlikDurumu(d, hazir, calisma)
	o.yaz(o.boya(renkYesil, dil.T("Kayda hazır (deltax kaydet yalnız bunları kaydeder):")))
	liste(hz)
	if len(hzDegil) > 0 {
		o.yaz(dil.T("Kayda hazır değil:"))
		liste(hzDegil)
	}
	return nil
}

func cliFark(o *cliOturum, args []string) error {
	s, args, err := secenekleriAyir(args, nil, []string{"--hazir", "--staged", "--cached"})
	if err != nil {
		return err
	}
	p := o.p
	calisma := p.calismaDizini(o.dataDir)
	headAgac, err := headTreeOf(o.dataDir, p.ID, p.Dallar[p.AktifDal])
	if err != nil {
		return err
	}
	secili := map[string]bool{}
	for _, a := range args {
		yol, err := o.projeYolu(a)
		if err != nil {
			return err
		}
		secili[yol] = true
	}
	secilir := func(yol string) bool { return len(secili) == 0 || secili[yol] || secilenAltinda(secili, yol) }
	yazFark := func(yol string, tip byte, satirlar []DiffSatiri, err error) {
		if err != nil {
			o.yaz(o.boya(renkSoluk, dil.F("%s: fark gösterilmiyor (%s)", safe(yol), safe(describeErr(err)))))
			return
		}
		eski, yeni := "a/"+yol, "b/"+yol
		if tip == '+' {
			eski = "/dev/null"
		} else if tip == '-' {
			yeni = "/dev/null"
		}
		birlesikFarkYaz(o.cikti, eski, yeni, satirlar, o.renk)
	}
	if _, hazirlik := ilkVar(s, "--hazir", "--staged", "--cached"); hazirlik {
		// Hazırlanan içerik ile son kayıt arasındaki fark.
		head, err := agacHaritala(o.dataDir, p.ID, headAgac)
		if err != nil {
			return err
		}
		hazir := hazirlikOku(o.dataDir, p.ID)
		yollar := make([]string, 0, len(hazir))
		for yol := range hazir {
			yollar = append(yollar, yol)
		}
		sort.Strings(yollar)
		for _, yol := range yollar {
			if !secilir(yol) {
				continue
			}
			var eskiVeri, yeniVeri []byte
			tip := byte('~')
			if g, ok := head[yol]; ok {
				_, eskiVeri, _ = nesneOku(o.dataDir, p.ID, g.Hash)
			} else {
				tip = '+'
			}
			if h := hazir[yol]; h.Silindi {
				tip = '-'
			} else {
				_, yeniVeri, _ = nesneOku(o.dataDir, p.ID, h.Hash)
			}
			satirlar, err := iceriklerinFarki(eskiVeri, yeniVeri, yol)
			yazFark(yol, tip, satirlar, err)
		}
		return nil
	}
	d, err := durumHesapla(o.dataDir, p.ID, calisma, headAgac)
	if err != nil {
		return err
	}
	for _, dd := range degisiklikListesi(d) {
		if !secilir(dd.Yol) {
			continue
		}
		satirlar, err := dosyaFarkiHesapla(o.dataDir, p.ID, calisma, headAgac, dd.Yol)
		yazFark(dd.Yol, dd.Tip, satirlar, err)
	}
	return nil
}

// secilenAltinda, yolun seçilen klasörlerden birinin içinde olup olmadığıdır.
func secilenAltinda(secili map[string]bool, yol string) bool {
	for s := range secili {
		if s == "." || strings.HasPrefix(yol, strings.TrimSuffix(s, "/")+"/") {
			return true
		}
	}
	return false
}

func cliKaydet(o *cliOturum, args []string) error {
	s, kalan, err := secenekleriAyir(args, []string{"-m", "--mesaj", "--message"}, []string{"--duzelt", "--amend", "--zorla", "--force", "-a", "--hepsi", "--all"})
	if err != nil {
		return err
	}
	mesaj, _ := ilkVar(s, "-m", "--mesaj", "--message")
	_, duzelt := ilkVar(s, "--duzelt", "--amend")
	_, zorla := ilkVar(s, "--zorla", "--force")
	_, birlesmeVar := bekleyenIslemOku(o.dataDir, o.p.ID)
	if len(kalan) > 0 || (strings.TrimSpace(mesaj) == "" && !birlesmeVar && !duzelt) {
		return kullanimHatasi{dil.T("kayıt mesajı gerekli (-m \"…\")")}
	}
	yazar, err := kimligiOku(o.dataDir)
	if err != nil {
		return err
	}
	var k kayitBilgisi
	if duzelt {
		k, err = kayitDuzelt(o.dataDir, o.p.ID, yazar.Ad, strings.TrimSpace(mesaj), zorla)
	} else {
		_, hepsi := ilkVar(s, "-a", "--hepsi", "--all")
		k, err = kayitOlusturSec(o.dataDir, o.p.ID, yazar.Ad, strings.TrimSpace(mesaj), hepsi)
	}
	if err != nil {
		return err
	}
	p, _ := projeOku(o.dataDir, o.p.ID)
	c, dd, _ := kayitDegisiklikleri(o.dataDir, p.ID, k.hash)
	o.yaz(fmt.Sprintf("[%s %s] %s", safe(p.AktifDal), o.boya(renkSari, kisaHash(k.hash)), safe(ilkSatir(c.Mesaj))))
	o.yaz(" " + dil.F("%d dosya değişti", len(dd)))
	if k.atlanan > 0 {
		o.yaz(o.boya(renkSari, dil.F("uyarı: %d çok büyük dosya kayda alınmadı", k.atlanan)))
	}
	if sonImzaHatasi != nil {
		o.yaz(o.boya(renkSoluk, dil.T("not: kayıt imzasız — imza için AND açık ve Ayarlar'da harici bağlantı açık olmalı")))
	}
	o.istekleriIlerlet()
	return nil
}

func cliGunluk(o *cliOturum, args []string) error {
	s, kalan, err := secenekleriAyir(args, []string{"-n"}, []string{"--tek-satir", "--oneline", "--grafik", "--graph", "--hepsi", "--all"})
	if err != nil {
		return err
	}
	if len(kalan) > 1 {
		return kullanimHatasi{}
	}
	sinir := 1 << 30
	if v, ok := s["-n"]; ok {
		if sinir, err = strconv.Atoi(v); err != nil || sinir < 1 {
			return kullanimHatasi{dil.F("geçersiz sayı: %s", v)}
		}
	}
	if _, grafik := ilkVar(s, "--grafik", "--graph"); grafik {
		_, hepsi := ilkVar(s, "--hepsi", "--all")
		return o.grafikYaz(kalan, hepsi, sinir)
	}
	ref := ""
	if len(kalan) == 1 {
		ref = kalan[0]
	} else if o.p.Dallar[o.p.AktifDal] == "" {
		o.yaz(dil.F("%s dalında henüz kayıt yok", o.p.AktifDal))
		return nil
	}
	bas, err := kayitCoz(o.dataDir, o.p, ref)
	if err != nil {
		return err
	}
	_, tekSatir := ilkVar(s, "--tek-satir", "--oneline")
	for i, g := range gunlukAl(o.dataDir, o.p.ID, bas, sinir) {
		if tekSatir {
			o.yaz(o.boya(renkSari, kisaHash(g.Hash)) + o.susleme(g.Hash) + " " + safe(ilkSatir(g.Commit.Mesaj)))
			continue
		}
		if i > 0 {
			o.yaz("")
		}
		o.kayitBasligiYaz(g.Hash, g.Commit)
	}
	return nil
}

// kayitBasligiYaz, bir kaydın git log'daki gibi uzun başlığını yazar.
func (o *cliOturum) kayitBasligiYaz(hash string, c Commit) {
	o.yaz(o.boya(renkSari, dil.T("kayıt")+" "+hash) + o.susleme(hash))
	if len(c.Ebeveynler) > 1 {
		var kisalar []string
		for _, e := range c.Ebeveynler {
			kisalar = append(kisalar, kisaHash(e))
		}
		o.yaz(dil.T("Birleştirme:") + " " + strings.Join(kisalar, " "))
	}
	o.yaz(dil.T("Yazar:") + " " + safe(c.Yazar))
	aciklama, d := imzaAciklamasi(o.g, c)
	renk := map[imzaDurumu]string{imzaGecerli: renkYesil, imzaGecersiz: renkKirmizi, imzaYok: renkSoluk}[d]
	o.yaz(dil.T("İmza:") + " " + o.boya(renk, safe(aciklama)))
	o.yaz(dil.T("Tarih:") + " " + c.TS.Local().Format("2006-01-02 15:04:05 -0700"))
	o.yaz("")
	for _, satir := range strings.Split(strings.TrimRight(c.Mesaj, "\n"), "\n") {
		o.yaz("    " + safe(satir))
	}
}

func cliGoster(o *cliOturum, args []string) error {
	if len(args) > 1 {
		return kullanimHatasi{}
	}
	ref := ""
	if len(args) == 1 {
		ref = args[0]
	}
	if strings.Contains(ref, ":") {
		return cliDosyaGoster(o, ref)
	}
	hash, err := kayitCoz(o.dataDir, o.p, ref)
	if err != nil {
		return err
	}
	c, dd, err := kayitDegisiklikleri(o.dataDir, o.p.ID, hash)
	if err != nil {
		return err
	}
	o.kayitBasligiYaz(hash, c)
	o.yaz("")
	for _, d := range dd {
		satirlar, err := kayitDosyaFarki(o.dataDir, o.p.ID, hash, d.Yol)
		if err != nil {
			o.yaz(o.boya(renkSoluk, dil.F("%s: fark gösterilmiyor (%s)", safe(d.Yol), safe(describeErr(err)))))
			continue
		}
		eski, yeni := "a/"+d.Yol, "b/"+d.Yol
		if d.Tip == '+' {
			eski = "/dev/null"
		} else if d.Tip == '-' {
			yeni = "/dev/null"
		}
		birlesikFarkYaz(o.cikti, eski, yeni, satirlar, o.renk)
	}
	return nil
}

func cliDal(o *cliOturum, args []string) error {
	s, kalan, err := secenekleriAyir(args, []string{"-d", "--sil", "--delete"}, nil)
	if err != nil {
		return err
	}
	if ad, ok := ilkVar(s, "-d", "--sil", "--delete"); ok {
		if len(kalan) > 0 {
			return kullanimHatasi{}
		}
		if err := dalSilIslemi(o.dataDir, o.p.ID, ad); err != nil {
			return err
		}
		o.yaz(dil.F("%s dalı silindi (kayıtları geçmişte durur).", ad))
		return nil
	}
	switch len(kalan) {
	case 0:
		p := o.p
		for _, ad := range dalAnahtarlari(p.Dallar) {
			isaret := "  "
			if ad == p.AktifDal {
				isaret = "* "
			}
			satir := isaret + safe(ad)
			if h := p.Dallar[ad]; h != "" {
				if c, err := commitOku(o.dataDir, p.ID, h); err == nil {
					satir += "  " + o.boya(renkSari, kisaHash(h)) + " " + safe(ilkSatir(c.Mesaj))
				}
			}
			if ad == p.AktifDal {
				satir = o.boya(renkYesil, isaret+safe(ad)) + strings.TrimPrefix(satir, isaret+safe(ad))
			}
			if k, ok := o.g.dalKurali(p.ID, ad); ok {
				satir += "  " + o.boya(renkSari, "["+dil.T("korumalı")+": "+dalKuraliMetni(k)+"]")
			}
			o.yaz(satir)
		}
		return nil
	case 1, 2:
		kaynak := ""
		if len(kalan) == 2 {
			if kaynak, err = kayitCoz(o.dataDir, o.p, kalan[1]); err != nil {
				return err
			}
		}
		if err := dalOlusturIslemi(o.dataDir, o.p.ID, kalan[0], kaynak); err != nil {
			return err
		}
		o.yaz(dil.F("%s dalı oluşturuldu.", kalan[0]))
		return nil
	}
	return kullanimHatasi{}
}

func cliGec(o *cliOturum, args []string) error {
	s, kalan, err := secenekleriAyir(args, nil, []string{"-c", "-b"})
	if err != nil {
		return err
	}
	if len(kalan) != 1 {
		return kullanimHatasi{}
	}
	dal := kalan[0]
	if _, yeni := ilkVar(s, "-c", "-b"); yeni {
		if err := dalOlusturIslemi(o.dataDir, o.p.ID, dal, ""); err != nil {
			return err
		}
		o.yaz(dil.F("%s dalı oluşturuldu.", dal))
		if o.p.Dallar[o.p.AktifDal] == "" {
			// Hiç kaydı olmayan daldan yeni dala geçişte çalışma klasörü
			// değişmez; yalnızca etkin dal değişir.
			_, err := projeyiDegistir(o.dataDir, o.p.ID, func(p *Proje) error { p.AktifDal = dal; return nil })
			if err == nil {
				o.yaz(dil.F("%s dalına geçildi.", dal))
			}
			return err
		}
	}
	engeller, err := dalaGecIslemi(o.dataDir, o.p.ID, dal)
	if err != nil {
		return err
	}
	if len(engeller) > 0 {
		return errors.New(dil.F("Dal değiştirilmedi — bu dosyalardaki kaydedilmemiş değişiklikler kaybolurdu: %s", strings.Join(engeller, ", ")))
	}
	o.yaz(dil.F("%s dalına geçildi.", dal))
	return nil
}

func cliBirlestir(o *cliOturum, args []string) error {
	s, kalan, err := secenekleriAyir(args, nil, []string{"--iptal", "--abort"})
	if err != nil {
		return err
	}
	if _, iptal := ilkVar(s, "--iptal", "--abort"); iptal {
		if len(kalan) > 0 {
			return kullanimHatasi{}
		}
		return cliIslemiIptalEt(o)
	}
	if len(kalan) != 1 {
		return kullanimHatasi{}
	}
	kaynak := kalan[0]
	hash, err := kayitCoz(o.dataDir, o.p, kaynak)
	if err != nil {
		return err
	}
	yazar, err := kimligiOku(o.dataDir)
	if err != nil {
		return err
	}
	b, err := birlestirIslemi(o.dataDir, o.p.ID, hash, yazar.Ad, kaynak)
	if err != nil {
		return err
	}
	switch {
	case len(b.catismalar) > 0:
		return o.catismalariYaz(b.catismalar, "birlestir")
	case b.zatenGuncel:
		o.yaz(dil.T("Zaten güncel: birleştirilecek yeni kayıt yok."))
	case b.ileriSarma:
		o.yaz(dil.T("Dal ileri sarıldı: ") + o.boya(renkSari, kisaHash(b.yeniKayit)))
	default:
		o.yaz(dil.T("Birleştirme tamamlandı: ") + o.boya(renkSari, kisaHash(b.yeniKayit)))
	}
	o.istekleriIlerlet()
	return nil
}

func cliGeriAl(o *cliOturum, args []string) error {
	s, kalan, err := secenekleriAyir(args, nil, []string{"--uzak", "--theirs", "--yerel", "--ours", "--hazirliktan", "--staged"})
	if err != nil {
		return err
	}
	if len(kalan) == 0 {
		return kullanimHatasi{}
	}
	if _, hazirliktan := ilkVar(s, "--hazirliktan", "--staged"); hazirliktan {
		return cliCikar(o, kalan)
	}
	_, uzaktan := ilkVar(s, "--uzak", "--theirs")
	p := o.p
	headAgac, err := headTreeOf(o.dataDir, p.ID, p.Dallar[p.AktifDal])
	if err != nil {
		return err
	}
	for _, a := range kalan {
		yol, err := o.projeYolu(a)
		if err != nil {
			return err
		}
		if uzaktan {
			if err := uzaktakiniAl(o.dataDir, p.ID, yol); err != nil {
				return err
			}
			o.yaz(dil.F("%s için uzaktaki sürüm alındı.", safe(yol)))
			continue
		}
		if err := degisikligiGeriAl(o.dataDir, p.ID, p.calismaDizini(o.dataDir), headAgac, yol); err != nil {
			return err
		}
		o.yaz(dil.F("%s son kayıttaki hâline döndü.", safe(yol)))
	}
	return nil
}

func cliUzaklar(o *cliOturum, args []string) error {
	if len(args) > 0 {
		return kullanimHatasi{}
	}
	p := o.p
	if len(p.Uzaklar) == 0 {
		o.yaz(dil.T("Üyelerden henüz bir uç gelmedi; AND'da DeltaX'ten çek isteyebilirsin."))
		return nil
	}
	yerel := atalariTopla(o.dataDir, p.ID, p.Dallar[p.AktifDal])
	anahtarlar := make([]string, 0, len(p.Uzaklar))
	for k := range p.Uzaklar {
		anahtarlar = append(anahtarlar, k)
	}
	sort.Strings(anahtarlar)
	for _, k := range anahtarlar {
		peer, dal, _ := strings.Cut(k, "/")
		h := p.Uzaklar[k]
		durum := dil.T("güncel")
		if n := yeniKayitSay(o.dataDir, p.ID, yerel, h); n > 0 {
			durum = o.boya(renkYesil, dil.F("%d yeni kayıt", n))
		}
		o.yaz(fmt.Sprintf("  %s/%s  %s  %s", safe(uyeAdiBul(o.g, peer)), safe(dal), o.boya(renkSari, kisaHash(h)), durum))
	}
	return nil
}

func cliProjeler(o *cliOturum, args []string) error {
	if len(args) > 0 {
		return kullanimHatasi{}
	}
	projeler := tumProjeler(o.dataDir)
	if len(projeler) == 0 {
		o.yaz(dil.T("Bu bilgisayarda henüz DeltaX projesi yok; AND'da DeltaX'ten bir grup ve proje oluştur."))
		return nil
	}
	sort.Slice(projeler, func(i, j int) bool { return projeler[i].Ad < projeler[j].Ad })
	for _, p := range projeler {
		grup := "?"
		if g, err := grupOku(o.dataDir, p.GrupID); err == nil {
			grup = safe(g.Ad)
		}
		o.yaz(fmt.Sprintf("%s  %s  ⎇ %s", o.boya(renkKalin, safe(p.Ad)), o.boya(renkSoluk, "("+grup+")"), safe(p.AktifDal)))
		o.yaz("    " + p.calismaDizini(o.dataDir))
	}
	return nil
}

func cliYardim(o *cliOturum, args []string) error {
	if len(args) == 1 {
		if k := komutBul(args[0]); k != nil {
			o.yaz(dil.T("kullanım:") + " deltax " + k.adlar[0] + bosluklu(dil.T(k.kullanim)))
			o.yaz("  " + dil.T(k.aciklama))
			if len(k.adlar) > 1 {
				o.yaz("  " + dil.T("diğer adları:") + " " + strings.Join(k.adlar[1:], ", "))
			}
			return nil
		}
		return kullanimHatasi{dil.F("bilinmeyen komut: %s (komutlar için: deltax yardim)", args[0])}
	}
	o.yaz(dil.T("DeltaX — AND gruplarının sürüm kontrolü. Projenin klasöründe (ya da alt klasörlerinde) çalıştır."))
	o.yaz("")
	o.yaz(dil.T("kullanım:") + " deltax [-C <" + dil.T("klasör") + ">] <" + dil.T("komut") + "> [" + dil.T("argümanlar") + "]")
	o.yaz("")
	for _, k := range cliKomutlari {
		ad := k.adlar[0]
		if len(k.adlar) > 1 {
			ad += " (" + strings.Join(k.adlar[1:], ", ") + ")"
		}
		o.yaz("  " + o.boya(renkKalin, ad) + bosluklu(dil.T(k.kullanim)))
		o.yaz("      " + dil.T(k.aciklama))
	}
	o.yaz("")
	o.yaz(dil.T("Kayıt gösterimleri: HEAD, dal adı, üye/dal, hash'in başı; sonuna ~N (N kayıt önce) ya da ^ eklenebilir."))
	o.yaz(dil.T("Göndermek ve çekmek için AND'da DeltaX'i aç."))
	return nil
}

// cliIslemiIptalEt, bekleyen işlemi (birleştirme, uygulama, tersine çevirme) bırakır.
func cliIslemiIptalEt(o *cliOturum) error {
	if err := islemiIptalEt(o.dataDir, o.p.ID); err != nil {
		return err
	}
	o.yaz(dil.T("İşlem iptal edildi; dosyalar son kayıttaki hâline döndü."))
	return nil
}

// catismalariYaz, çakışan dosyaları ve nasıl devam edileceğini yazar.
func (o *cliOturum) catismalariYaz(catismalar []string, komut string) error {
	for _, c := range catismalar {
		o.yaz(o.boya(renkKirmizi, dil.F("çakışma: %s", safe(c))))
	}
	o.yaz(dil.T("Çakışan dosyaları düzenleyip işaretleri kaldır, sonra 'deltax kaydet' ile tamamla."))
	o.yaz(dil.F("Bir dosyada karşı taraftaki sürümü seçmek için: deltax geri-al --uzak <yol>; vazgeçmek için: deltax %s --iptal", komut))
	return errSessiz
}

// kayitSatiriYaz, yeni bir kaydı git'teki gibi "[dal hash] mesaj" olarak yazar.
func (o *cliOturum) kayitSatiriYaz(hash string) {
	p, _ := projeOku(o.dataDir, o.p.ID)
	c, dd, _ := kayitDegisiklikleri(o.dataDir, p.ID, hash)
	o.yaz(fmt.Sprintf("[%s %s] %s", safe(p.AktifDal), o.boya(renkSari, kisaHash(hash)), safe(ilkSatir(c.Mesaj))))
	o.yaz(" " + dil.F("%d dosya değişti", len(dd)))
}

func cliUygula(o *cliOturum, args []string) error { return cliKayitUygula(o, args, false, "uygula") }
func cliTersineCevir(o *cliOturum, args []string) error {
	return cliKayitUygula(o, args, true, "tersine-cevir")
}

// cliKayitUygula, bir kaydı etkin dala uygular (cherry-pick) ya da tersine
// çevirir (revert).
func cliKayitUygula(o *cliOturum, args []string, tersine bool, komut string) error {
	s, kalan, err := secenekleriAyir(args, nil, []string{"--iptal", "--abort"})
	if err != nil {
		return err
	}
	if _, iptal := ilkVar(s, "--iptal", "--abort"); iptal {
		if len(kalan) > 0 {
			return kullanimHatasi{}
		}
		return cliIslemiIptalEt(o)
	}
	if len(kalan) != 1 {
		return kullanimHatasi{}
	}
	hash, err := kayitCoz(o.dataDir, o.p, kalan[0])
	if err != nil {
		return err
	}
	yazar, err := kimligiOku(o.dataDir)
	if err != nil {
		return err
	}
	b, err := kayitUygulaIslemi(o.dataDir, o.p.ID, hash, yazar.Ad, tersine)
	if err != nil {
		return err
	}
	if len(b.catismalar) > 0 {
		return o.catismalariYaz(b.catismalar, komut)
	}
	o.kayitSatiriYaz(b.yeniKayit)
	return nil
}

// susleme, kaydın yanında gösterilecek dal ve etiket adlarıdır: " (⎇ ana, etiket: v1)".
func (o *cliOturum) susleme(hash string) string {
	if o.suslemeler == nil {
		o.suslemeler = kayitSuslemeleri(o.p)
	}
	adlar := o.suslemeler[hash]
	if len(adlar) == 0 {
		return ""
	}
	return " " + o.boya(renkMavi, "("+safe(strings.Join(adlar, ", "))+")")
}

func cliEtiket(o *cliOturum, args []string) error {
	s, kalan, err := secenekleriAyir(args, []string{"-d", "--sil", "--delete", "-m", "--mesaj", "--message"}, nil)
	if err != nil {
		return err
	}
	if ad, ok := ilkVar(s, "-d", "--sil", "--delete"); ok {
		if len(kalan) > 0 {
			return kullanimHatasi{}
		}
		if err := etiketSilIslemi(o.dataDir, o.p.ID, ad); err != nil {
			return err
		}
		o.yaz(dil.F("%s etiketi silindi.", safe(ad)))
		return nil
	}
	switch len(kalan) {
	case 0:
		if len(o.p.Etiketler) == 0 {
			o.yaz(dil.T("Henüz etiket yok."))
			return nil
		}
		for _, ad := range etiketAdlari(o.p.Etiketler) {
			e := o.p.Etiketler[ad]
			aciklama := e.Mesaj
			if aciklama == "" {
				if c, err := commitOku(o.dataDir, o.p.ID, e.Kayit); err == nil {
					aciklama = c.Mesaj
				}
			}
			o.yaz(fmt.Sprintf("%s  %s  %s", o.boya(renkKalin, safe(ad)), o.boya(renkSari, kisaHash(e.Kayit)), safe(ilkSatir(aciklama))))
		}
		return nil
	case 1, 2:
		ref := ""
		if len(kalan) == 2 {
			ref = kalan[1]
		}
		hash, err := kayitCoz(o.dataDir, o.p, ref)
		if err != nil {
			return err
		}
		yazar := ""
		if u, err := kimligiOku(o.dataDir); err == nil {
			yazar = u.Ad
		}
		mesaj, _ := ilkVar(s, "-m", "--mesaj", "--message")
		if err := etiketOlusturIslemi(o.dataDir, o.p.ID, kalan[0], hash, yazar, mesaj); err != nil {
			return err
		}
		o.yaz(dil.F("%s etiketi %s kaydına kondu.", safe(kalan[0]), kisaHash(hash)))
		return nil
	}
	return kullanimHatasi{}
}

func cliEkle(o *cliOturum, args []string) error {
	if len(args) == 0 {
		return kullanimHatasi{}
	}
	yollar, err := o.projeYollari(args)
	if err != nil {
		return err
	}
	hazirlanan, err := hazirla(o.dataDir, o.p.ID, yollar)
	if err != nil {
		return err
	}
	for _, y := range hazirlanan {
		o.yaz(dil.F("kayda hazır: %s", safe(y)))
	}
	return nil
}

func cliCikar(o *cliOturum, args []string) error {
	if len(args) == 0 {
		return kullanimHatasi{}
	}
	yollar, err := o.projeYollari(args)
	if err != nil {
		return err
	}
	cikan, err := hazirliktanCikar(o.dataDir, o.p.ID, yollar)
	if err != nil {
		return err
	}
	if len(cikan) == 0 {
		o.yaz(dil.T("Bu yollarda kayda hazırlanmış bir şey yok."))
	}
	for _, y := range cikan {
		o.yaz(dil.F("hazırlıktan çıkarıldı: %s", safe(y)))
	}
	return nil
}

func cliIzlemeyiBirak(o *cliOturum, args []string) error {
	if len(args) == 0 {
		return kullanimHatasi{}
	}
	yollar, err := o.projeYollari(args)
	if err != nil {
		return err
	}
	birakilan, err := izlemeyiBirak(o.dataDir, o.p.ID, yollar)
	if err != nil {
		return err
	}
	for _, y := range birakilan {
		o.yaz(dil.F("izlenmeyecek: %s", safe(y)))
	}
	o.yaz(dil.T("Dosyalar klasörde kalır; bir sonraki kayıtla depodan çıkarlar."))
	return nil
}

func (o *cliOturum) projeYollari(args []string) ([]string, error) {
	out := make([]string, 0, len(args))
	for _, a := range args {
		y, err := o.projeYolu(a)
		if err != nil {
			return nil, err
		}
		out = append(out, y)
	}
	return out, nil
}

// grafikYaz, günlüğü şeritli grafik olarak yazar (git log --graph --oneline).
func (o *cliOturum) grafikYaz(refler []string, hepsi bool, sinir int) error {
	var baslar []string
	for _, ref := range refler {
		h, err := kayitCoz(o.dataDir, o.p, ref)
		if err != nil {
			return err
		}
		baslar = append(baslar, h)
	}
	if hepsi {
		for _, ad := range dalAnahtarlari(o.p.Dallar) {
			baslar = append(baslar, o.p.Dallar[ad])
		}
		for _, ad := range etiketAdlari(o.p.Etiketler) {
			baslar = append(baslar, o.p.Etiketler[ad].Kayit)
		}
		for _, h := range o.p.Uzaklar {
			baslar = append(baslar, h)
		}
	} else if len(baslar) == 0 {
		h, err := kayitCoz(o.dataDir, o.p, "")
		if err != nil {
			return err
		}
		baslar = append(baslar, h)
	}
	for _, g := range gunlukGrafigi(o.dataDir, o.p, baslar, sinir) {
		if g.hash == "" {
			o.yaz(o.boya(renkMavi, g.cizgi))
			continue
		}
		o.yaz(strings.Replace(g.cizgi, "*", o.boya(renkSari, "*"), 1) + " " + o.boya(renkSari, kisaHash(g.hash)) + o.susleme(g.hash) + " " + safe(ilkSatir(g.commit.Mesaj)))
	}
	return nil
}

// cliSakla: deltax sakla [-m mesaj] | liste | geri [n] | uygula [n] | sil [n].
func cliSakla(o *cliOturum, args []string) error {
	alt := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		alt, args = args[0], args[1:]
	}
	sira := func() (int, error) {
		if len(args) == 0 {
			return 0, nil
		}
		if len(args) > 1 {
			return 0, kullanimHatasi{}
		}
		n, err := strconv.Atoi(args[0])
		if err != nil {
			return 0, kullanimHatasi{dil.F("geçersiz sayı: %s", args[0])}
		}
		return n, nil
	}
	switch alt {
	case "", "push", "kaydet":
		s, kalan, err := secenekleriAyir(args, []string{"-m", "--mesaj", "--message"}, nil)
		if err != nil {
			return err
		}
		if len(kalan) > 0 {
			return kullanimHatasi{}
		}
		yazar := ""
		if u, err := kimligiOku(o.dataDir); err == nil {
			yazar = u.Ad
		}
		mesaj, _ := ilkVar(s, "-m", "--mesaj", "--message")
		sk, err := sakla(o.dataDir, o.p.ID, yazar, mesaj)
		if err != nil {
			return err
		}
		o.yaz(dil.F("Değişiklikler saklandı: %s", safe(sk.Mesaj)))
		return nil
	case "liste", "list":
		liste := saklananlariOku(o.dataDir, o.p.ID)
		if len(liste) == 0 {
			o.yaz(dil.T("Saklanan değişiklik yok."))
		}
		for i, sk := range liste {
			o.yaz(fmt.Sprintf("%s  ⎇ %s  %s  %s", o.boya(renkSari, strconv.Itoa(i)), safe(sk.Dal), safe(ilkSatir(sk.Mesaj)),
				o.boya(renkSoluk, sk.TS.Local().Format("2006-01-02 15:04"))))
		}
		return nil
	case "geri", "pop", "uygula", "apply":
		n, err := sira()
		if err != nil {
			return err
		}
		sil := alt == "geri" || alt == "pop"
		b, err := saklananiGeriGetir(o.dataDir, o.p.ID, n, sil)
		if err != nil {
			return err
		}
		if len(b.catismalar) > 0 {
			for _, c := range b.catismalar {
				o.yaz(o.boya(renkKirmizi, dil.F("çakışma: %s", safe(c))))
			}
			o.yaz(dil.T("Çakışan dosyaları düzenle; saklanan silinmedi (silmek için: deltax sakla sil)."))
			return errSessiz
		}
		if sil {
			o.yaz(dil.T("Saklanan değişiklikler geri getirildi ve listeden silindi."))
		} else {
			o.yaz(dil.T("Saklanan değişiklikler uygulandı; listede duruyor."))
		}
		return nil
	case "sil", "drop":
		n, err := sira()
		if err != nil {
			return err
		}
		if err := saklananiSil(o.dataDir, o.p.ID, n); err != nil {
			return err
		}
		o.yaz(dil.F("%d numaralı saklanan silindi.", n))
		return nil
	}
	return kullanimHatasi{dil.F("bilinmeyen seçenek: %s", alt)}
}

// cliSatirGecmisi: her satırın başına onu son değiştiren kaydı, yazarı ve
// tarihi yazar (git blame).
func cliSatirGecmisi(o *cliOturum, args []string) error {
	if len(args) < 1 || len(args) > 2 {
		return kullanimHatasi{}
	}
	yol, err := o.projeYolu(args[0])
	if err != nil {
		return err
	}
	ref := ""
	if len(args) == 2 {
		ref = args[1]
	}
	hash, err := kayitCoz(o.dataDir, o.p, ref)
	if err != nil {
		return err
	}
	satirlar, err := satirGecmisi(o.dataDir, o.p.ID, hash, yol)
	if err != nil {
		return err
	}
	genislik := 0
	for _, s := range satirlar {
		genislik = max(genislik, len([]rune(safe(s.Commit.Yazar))))
	}
	for i, s := range satirlar {
		yazar := safe(s.Commit.Yazar)
		yazar += strings.Repeat(" ", genislik-len([]rune(yazar)))
		o.yaz(fmt.Sprintf("%s %s %s %4d) %s", o.boya(renkSari, kisaHash(s.Kayit)), "("+yazar, s.Commit.TS.Local().Format("2006-01-02"), i+1, safe(s.Metin)))
	}
	return nil
}

func cliSikistir(o *cliOturum, args []string) error {
	if len(args) > 0 {
		return kullanimHatasi{}
	}
	sonuc, err := nesneleriSikistir(o.dataDir, o.p.ID)
	if err != nil {
		return err
	}
	if sonuc.sikistirilan == 0 {
		o.yaz(dil.F("%d nesne zaten sıkıştırılmış ya da sıkışmıyor.", sonuc.toplam))
		return nil
	}
	o.yaz(dil.F("%d nesneden %d tanesi sıkıştırıldı; %s yer kazanıldı.", sonuc.toplam, sonuc.sikistirilan, boyutYaz(sonuc.kazanc)))
	return nil
}

func cliDogrula(o *cliOturum, args []string) error {
	if len(args) > 0 {
		return kullanimHatasi{}
	}
	sonuc, err := depoyuDogrula(o.dataDir, o.p.ID)
	if err != nil {
		return err
	}
	if len(sonuc.sorunlar) == 0 {
		o.yaz(o.boya(renkYesil, dil.F("Depo sağlam: %d nesne denetlendi.", sonuc.nesne)))
		return nil
	}
	for _, sorun := range sonuc.sorunlar {
		o.yaz(o.boya(renkKirmizi, safe(sorun)))
	}
	o.yaz(dil.F("%d sorun bulundu; eksik nesneler bir üyeden yeniden çekilerek tamamlanabilir.", len(sonuc.sorunlar)))
	return errSessiz
}

func cliAndIceAktar(o *cliOturum, args []string) error {
	if len(args) != 1 {
		return kullanimHatasi{}
	}
	kaynak := args[0]
	if !filepath.IsAbs(kaynak) {
		kaynak = filepath.Join(o.cwd, kaynak)
	}
	ozet, err := andIceAktar(o.dataDir, o.p.ID, kaynak)
	if err != nil {
		return err
	}
	o.yaz(o.boya(renkYesil, dil.F("Git geçmişi DeltaX'e aktarıldı: %d kayıt, %d dal, %d etiket (etkin dal: %s).", ozet.KayitSayisi, ozet.DalSayisi, ozet.EtiketSayisi, safe(ozet.AktifDal))))
	return nil
}

func cliAndDisaAktar(o *cliOturum, args []string) error {
	sec, kalan, err := secenekleriAyir(args, nil, []string{"--ciplak", "--bare"})
	if err != nil {
		return err
	}
	if len(kalan) != 1 {
		return kullanimHatasi{}
	}
	hedef := kalan[0]
	if !filepath.IsAbs(hedef) {
		hedef = filepath.Join(o.cwd, hedef)
	}
	_, ciplak := ilkVar(sec, "--ciplak", "--bare")
	ozet, err := andDisaAktar(o.dataDir, o.p.ID, hedef, ciplak)
	if err != nil {
		return err
	}
	o.yaz(o.boya(renkYesil, dil.F("DeltaX projesi Git deposuna dışa aktarıldı (%s): %d kayıt, %d dal, %d etiket.", safe(hedef), ozet.KayitSayisi, ozet.DalSayisi, ozet.EtiketSayisi)))
	return nil
}

func cliAndUzak(o *cliOturum, args []string) error {
	alt := "adres"
	if len(args) > 0 {
		alt = args[0]
	}
	switch alt {
	case "adres", "url":
		if len(args) > 1 {
			return kullanimHatasi{}
		}
		p, err := cliProjeBul(o.cliOrtam)
		if err != nil {
			return err
		}
		g, _ := grupOku(o.dataDir, p.GrupID)
		adres := andProjeURL(g, p)
		o.yaz(o.boya(renkSari, safe(adres)))
		o.yaz(dil.F("Klonlamak için: git clone %s", safe(adres)))
		return nil
	case "kur", "install":
		if len(args) > 2 {
			return kullanimHatasi{}
		}
		hedefDir := ""
		if len(args) == 2 {
			hedefDir = args[1]
			if !filepath.IsAbs(hedefDir) {
				hedefDir = filepath.Join(o.cwd, hedefDir)
			}
		}
		yol, err := gitRemoteAndKur(hedefDir)
		if err != nil {
			return err
		}
		o.yaz(o.boya(renkYesil, dil.F("git-remote-and köprüsü kuruldu: %s", safe(yol))))
		o.yaz(dil.T("Bu klasör PATH içindeyse 'git clone and://<grup>/<proje>' doğrudan çalışır."))
		return nil
	default:
		return kullanimHatasi{}
	}
}
