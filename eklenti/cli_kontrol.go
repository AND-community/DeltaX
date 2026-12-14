package eklenti

// cli_kontrol.go — komut satırında DeltaX Kontrolleri (bkz. kontrol.go):
//
//	deltax kontrol [--guven]             çalışma klasöründe çalıştırır (yayınlamaz)
//	deltax istek kontrol <no> [--guven]  isteğin ucunda çalıştırır; sonucu
//	                                     imzalayıp isteğe ekler
//
// Bir checks.json içeriği bu bilgisayarda ilk kez çalışmadan önce komutları
// yazılır ve --guven istenir. Kontrollerden biri kalırsa komut sıfırdan farklı
// kodla çıkar (betiklerde ve git kancalarında kullanılabilsin); Ctrl+C
// kontrolleri bütün alt süreçleriyle durdurur.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

var kontrolGuvenSecenekleri = []string{"--guven", "--trust"}

// cliKontrol: kontrol [--guven] — çalışma klasöründeki checks.json'u çalıştırır.
func cliKontrol(o *cliOturum, args []string) error {
	s, kalan, err := secenekleriAyir(args, nil, kontrolGuvenSecenekleri)
	if err != nil {
		return err
	}
	if len(kalan) != 0 {
		return kullanimHatasi{}
	}
	kok := o.p.calismaDizini(o.dataDir)
	d, varMi, err := klasordekiKontrolDosyasi(kok)
	if err != nil {
		return err
	}
	if !varMi {
		return errors.New(dil.T("bu projede .deltax/checks.json yok: kontrolleri tanımlamak için bu dosyayı ekle"))
	}
	if err := o.kontrolOnayi(d, s); err != nil {
		return err
	}
	ctx, dur := signal.NotifyContext(context.Background(), os.Interrupt)
	defer dur()
	r := kontrolRaporu{ozet: d.Ozet, ortam: kontrolOrtamAdi()}
	r.calismalar = kontrolleriCalistir(ctx, kok, d, o.kontrolBasladi(d))
	r.iptal = ctx.Err() != nil
	o.kontrolRaporuYaz(r)
	return kontrolSonucHatasi(r)
}

// cliIstekKontrol: istek kontrol <no> [--guven].
func (o *cliOturum) cliIstekKontrol(args []string) error {
	s, kalan, err := secenekleriAyir(args, nil, kontrolGuvenSecenekleri)
	if err != nil {
		return err
	}
	if len(kalan) != 1 {
		return kullanimHatasi{}
	}
	k, err := o.konuSec(olayIstek, kalan[0])
	if err != nil {
		return err
	}
	if k.Durum != durumAcik {
		return errors.New(dil.T("Kontroller yalnızca açık isteklerde çalışır."))
	}
	d, varMi, err := kayittakiKontrolDosyasi(o.dataDir, o.p.ID, k.Uc)
	switch {
	case err != nil && !varMi:
		return errors.New(dil.T("Bu isteğin kayıtları henüz bu bilgisayara gelmedi; isteği açan üyeden çek iste."))
	case !varMi:
		return errors.New(dil.T("Bu istekte .deltax/checks.json yok: kontrolleri tanımlamak için bu dosyayı ekle."))
	case err != nil:
		return err
	}
	if err := o.kontrolOnayi(d, s); err != nil {
		return err
	}
	ctx, dur := signal.NotifyContext(context.Background(), os.Interrupt)
	defer dur()
	o.yaz(dil.F("%s isteğinin %s kaydı geçici bir klasörde kontrol ediliyor…", o.boya(renkSari, konuNo(k.ID)), kisaHash(k.Uc)))
	r, err := kayitKontrolleriniCalistir(ctx, o.dataDir, o.p.ID, k.Uc, d, o.kontrolBasladi(d))
	if err != nil {
		return err
	}
	o.kontrolRaporuYaz(r)
	if r.iptal {
		return kontrolSonucHatasi(r)
	}
	h, err := o.konuyaEkle(k, kontrolOlayi(r))
	if err != nil {
		return fmt.Errorf(dil.T("Kontroller bitti ama sonuç isteğe eklenemedi: %s"), describeErr(err))
	}
	o.yaz(dil.T("İmzalı sonuç isteğe eklendi."))
	o.olayNotlari(h)
	return kontrolSonucHatasi(r)
}

// kontrolOnayi, checks.json bu bilgisayarda onaylı değilse komutlarını yazıp
// --guven ister; --guven verildiyse onayı hatırlar.
func (o *cliOturum) kontrolOnayi(d kontrolDosyasi, s map[string]string) error {
	if kontrolGuveniliMi(o.dataDir, o.p.ID, d.Ozet) {
		return nil
	}
	if _, ok := ilkVar(s, kontrolGuvenSecenekleri...); ok {
		return kontrolaGuven(o.dataDir, o.p.ID, d.Ozet)
	}
	o.yaz(o.boya(renkSari, dil.T("Bu checks.json bu bilgisayarda henüz onaylanmadı. Çalışacak komutlar:")))
	for _, t := range d.Kontroller {
		o.yaz(fmt.Sprintf("  • %s: %s (%s)", safe(t.Ad), safe(t.komutMetni()), kontrolSuresi(t.Sure.Milliseconds())))
	}
	return errors.New(dil.T("komutlar deponun kodunu bu bilgisayarda çalıştırır: inceledikten sonra --guven ile yeniden çalıştır"))
}

// kontrolBasladi, her kontrol başlarken adını ve komutunu yazar.
func (o *cliOturum) kontrolBasladi(d kontrolDosyasi) func(i int) {
	return func(i int) {
		t := d.Kontroller[i]
		o.yaz(o.boya(renkSoluk, fmt.Sprintf("▸ %s: %s", safe(t.Ad), safe(t.komutMetni()))))
	}
}

// kontrolRaporuYaz, kontrollerin sonuçlarını ve kalanların çıktısının sonunu
// yazar.
func (o *cliOturum) kontrolRaporuYaz(r kontrolRaporu) {
	o.yaz("")
	for _, c := range r.calismalar {
		isaret, renk := "✓", renkYesil
		if c.Sonuc != kontrolGecti {
			isaret, renk = "✗", renkKirmizi
		}
		bilgi := kontrolSonucAdi(c.Sonuc)
		if c.Sonuc == kontrolKaldi && c.cikis > 0 {
			bilgi += dil.F(" (çıkış %d)", c.cikis)
		}
		if c.Sonuc != kontrolIptal {
			bilgi += " · " + kontrolSuresi(c.SureMs)
		}
		o.yaz(o.boya(renk, isaret+" "+safe(c.Ad)) + o.boya(renkSoluk, " · "+bilgi))
		if c.Sonuc == kontrolKaldi || c.Sonuc == kontrolZamanAsimi {
			for _, s := range ciktiSonu(c.cikti, 20) {
				o.yaz(o.boya(renkSoluk, "    │ ") + safe(s))
			}
		}
	}
	if r.gecti() {
		o.yaz(o.boya(renkYesil, dil.T("Kontrollerin hepsi geçti.")))
	}
}

// kontrolSonucHatasi, rapor geçmediyse komutun döneceği hatadır.
func kontrolSonucHatasi(r kontrolRaporu) error {
	switch {
	case r.iptal:
		return errors.New(dil.T("kontroller durduruldu"))
	case r.gecti():
		return nil
	}
	c := kontrolKaydi{Sonuclar: kontrolOlayi(r).Kontroller}
	return fmt.Errorf(dil.T("kontroller kaldı: %s"), strings.Join(c.kalanlar(), ", "))
}
