package eklenti

// isleyiciler.go — Update, gelen her mesaj türünü kendi işleyicisine
// yönlendirir; işleyiciler aşağıda aynı sırayla durur. Bir türün
// işleyicisi yoksa mesaj açık ekrandaki giriş kutusuna iletilir.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/pluginapi"
	"github.com/lucian95511/and/ui"
)

// Update, mesajı işler; ardından bir ekrana yeni girildiyse o ekranın
// özetini tazeler: proje paneline her girişte üst kart (son kayıt, durum,
// uzak uçlar) yeniden hesaplanır, ana menüye ve grup paneline dönüşte
// sayılar ve son kayıtlar güncellenir. Böylece her alt ekranın dönüş yolu
// bunu ayrı ayrı hatırlamak zorunda kalmaz.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	sonuc, cmd := m.ekranGuncelle(msg)
	if y, ok := sonuc.(model); ok && y.arayuzKipi {
		return y.webIlet(cmd)
	}
	return sonuc, cmd
}

// ekranGuncelle, mesajı işler ve yeni girilen ekranın özetini tazeler (bkz.
// Update).
func (m model) ekranGuncelle(msg tea.Msg) (tea.Model, tea.Cmd) {
	onceki, oncekiProje, oncekiUc := m.ekran, "", ""
	if m.aktifProje != nil { // işaretçi: guncelle onu yerinde değiştirir
		oncekiProje, oncekiUc = m.aktifProje.ID, m.aktifProje.Dallar[m.aktifProje.AktifDal]
	}
	sonuc, cmd := m.guncelle(msg)
	yeni, ok := sonuc.(model)
	if ok && yeni.aktifProje != nil && yeni.aktifProje.ID == oncekiProje && yeni.aktifProje.Dallar[yeni.aktifProje.AktifDal] != oncekiUc {
		yeni.duyuru.hemen() // birleştirme, geri alma, düzeltme…
	}
	if !ok || yeni.ekran == onceki {
		return sonuc, cmd
	}
	switch yeni.ekran {
	case ekProjePaneli:
		if yeni.aktifProje != nil {
			yeni = yeni.projeyiTazele().konulariYukle().surumleriYukle()
			ozet := projeOzetiCmd(yeni.dataDir, *yeni.aktifProje, yeni.calismaDir())
			if yeni.arayuzKipi && !yeni.pending && !yeni.isErr {
				// Arayüzde proje paneli ayrı bir ekran değildir: son sekme açılır.
				s, scmd := yeni.sekmeyiAc(yeni.sonSekme)
				return s, tea.Batch(cmd, ozet, scmd)
			}
			return yeni, tea.Batch(cmd, ozet)
		}
	case ekGrupPaneli:
		yeni.projeSonKayit = sonKayitlari(yeni.dataDir, yeni.projeler)
		yeni = yeni.projeYenileriHesapla()
		if yeni.aktifGrup != nil {
			if esitleCmd, _ := yeni.grupProjeleriniEsitleCmd(*yeni.aktifGrup, false); esitleCmd != nil {
				return yeni, tea.Batch(cmd, esitleCmd)
			}
		}
	case ekAnaMenu:
		yeni.gruplar = gruplariListele(yeni.dataDir)
		return yeni, tea.Batch(cmd, sonKayitlarCmd(yeni.dataDir))
	}
	return yeni, cmd
}

func (m model) guncelle(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case projeOzetiSonucu:
		return m.projeOzetiGeldi(msg)
	case kayitSonucu:
		return m.kayitGeldi(msg)
	case geriAlSonucu:
		return m.geriAlindi(msg)
	case sonKayitlarSonucu:
		m.sonKayitlar = msg.kayitlar
		return m, nil
	case tea.WindowSizeMsg:
		return m.boyutDegisti(msg)
	case spinner.TickMsg:
		return m.spinnerTik(msg)
	case dmGecmisMsg:
		return m.dmGecmisiGeldi(msg)
	case dmUyariciMsg:
		return m.dmUyariciGeldi(msg)
	case dmPollResultMsg:
		return m.dmlerGeldi(msg)
	case filePollResultMsg:
		return m.dosyalarGeldi(msg)
	case consentPollResultMsg:
		return m.dosyaOnayiIstendi(msg)
	case peersResultMsg:
		return m.eslerGeldi(msg)
	case katalogKatildiMsg:
		return m.katalogKatildi(msg)
	case katalogPollMsg:
		return m.katalogPollGeldi(msg)
	case katalogGonderildiMsg:
		return m.katalogGonderildi(msg)
	case katalogTikMsg:
		return m.katalogTik(msg)
	case katalogKaydedildiMsg:
		return m, nil
	case cihazTikZamaniMsg:
		return m.cihazTikZamani(msg)
	case cihazTikSonucu:
		return m.cihazTikGeldi(msg)
	case cihazPollMsg:
		return m.cihazPollGeldi(msg)
	case acikDepoSonucu:
		return m.acikDepoSonucuGeldi(msg)
	case acikDepolarMsg:
		return m.acikDepolarYayinlandi(msg)
	case klonSunulduMsg:
		return m.klonSunuldu(msg)
	case klonZamanAsimiMsg:
		return m.klonZamanAsimi(msg)
	case klonAlindiMsg:
		return m.klonAlindi(msg)
	case saSunulduMsg:
		return m.saSunuldu(msg)
	case saYuklendiMsg:
		return m.saYuklendi(msg)
	case saAlindiMsg:
		return m.saAlindi(msg)
	case aynaSonucu:
		return m.aynaSonucuGeldi(msg)
	case yildizSonucu:
		return m.yildizSonucuGeldi(msg)
	case kontrolIlerlemesi:
		return m.kontrolIlerledi(msg)
	case kontrolBitti:
		return m.kontrolSonucuGeldi(msg)
	case basitSonuc:
		return m.basitSonucGeldi(msg)
	case grupOlusturSonucu:
		return m.grupOlusturuldu(msg)
	case kabulSonucu:
		return m.davetKabulEdildi(msg)
	case projeOlusturSonucu:
		return m.projeOlusturuldu(msg)
	case klasorDegistirSonucu:
		return m.klasorDegisti(msg)
	case cakismaSonucu:
		return m.cakismaYazildi(msg)
	case birlesmeIslemSonucu:
		return m.birlesmeIslemiBitti(msg)
	case uygulamaSonucu:
		return m.uygulamaBitti(msg)
	case hazirlikSonucu:
		return m.hazirlikBitti(msg)
	case saklamaSonucu:
		return m.saklamaBitti(msg)
	case durumSonucu:
		return m.durumGeldi(msg)
	case commitSonucu:
		return m.commitBitti(msg)
	case gunlukSonucu:
		return m.gunlukGeldi(msg)
	case dalDegistirSonucu:
		return m.dalDegisti(msg)
	case diffSonucu:
		return m.diffGeldi(msg)
	case pushSonucu:
		return m.pushBitti(msg)
	case olayYayimSonucu:
		return m.olaylarYayildi(msg)
	case istekBirlestiSonucu:
		return m.istekBirlesti(msg)
	case gezginSonSonucu:
		return m.gezginSonGeldi(msg)
	case etkinlikSonucu:
		return m.etkinlikGeldi(msg)
	case aramaSonucuMsg:
		return m.aramaGeldi(msg)
	case birlestirSonucu:
		return m.birlestirmeBitti(msg)
	case otomatikCekSonucu:
		return m.otomatikCekSonucuGeldi(msg)
	case otomatikPushSonucu:
		return m.otomatikPushBitti(msg)
	case onaySuresiDolduMsg:
		return m.onaySuresiDoldu(msg), nil
	case grupCikKapatSonucu:
		return m.gruptanCikildi(msg)
	case dosyaListesiSonucu:
		return m.dosyaListesiGeldi(msg)
	case dosyaAcSonucu:
		return m.dosyaAcildi(msg)
	case dosyaKaydetSonucu:
		return m.dosyaKaydedildi(msg)
	case dosyaSilSonucu:
		return m.dosyaSilindi(msg)
	case disaAktarSonucu:
		return m.disaAktarildi(msg)
	case tea.KeyMsg:
		return m.tusaBasildi(msg)
	case arayuz.Merhaba:
		return m.merhabaGeldi(msg)
	case webUIKurulduMsg:
		return m.webUIKuruldu(msg)
	case arayuz.WebMesaj:
		return m.webMesajGeldi(msg.Veri)
	case arayuz.Olay:
		return m.olayIsle(msg)
	case arayuz.Gorunurluk:
		return m, nil
	}
	return m.girdiyeIlet(msg)
}

func (m model) boyutDegisti(msg tea.WindowSizeMsg) (tea.Model, tea.Cmd) {
	m.w, m.h = msg.Width, msg.Height
	// Ekranlar tam ekran çerçevede (bkz. View): kenarlık ve dolgu düşülür;
	// başlık, fark özeti, bildirim ve kısayol satırı için de yer bırakılır.
	cw, ch := ui.ContentWidth(msg.Width), max(ui.ContentHeight(msg.Height)-9, 3)
	m.diffVP.Width = cw
	m.diffVP.Height = ch
	m.dosyaDuzenleTA.SetWidth(cw)
	m.dosyaDuzenleTA.SetHeight(ch)
	return m, nil
}

func (m model) spinnerTik(msg spinner.TickMsg) (tea.Model, tea.Cmd) {
	if !m.pending {
		return m, nil // işlem bitti — tik zincirini burada durdur, boşuna dönmeye devam etmesin
	}
	var cmd tea.Cmd
	m.spinner, cmd = m.spinner.Update(msg)
	return m, cmd
}

// dmlerGeldi, geçmişi olmayan eski bir AND'da canlı gelen DM'leri işler
// (bkz. dmGecmisiGeldi).
func (m model) dmlerGeldi(msg dmPollResultMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m, dmPollCmdAfter(m.client)
	}
	var cmds []tea.Cmd
	for _, dm := range msg.msgs {
		if z, ok := zarfCoz(dm.Text); ok {
			var cmd tea.Cmd
			m, cmd = m.zarfIsle(z, dm.VerifiedPeerID, time.Now())
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}
	cmds = append(cmds, dmPollCmd(m.client))
	return m, tea.Batch(cmds...)
}

func (m model) dosyalarGeldi(msg filePollResultMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m, filePollCmdAfter(m.client)
	}
	var bildirimler []tea.Cmd
	for _, fm := range msg.msgs {
		if yeni, cmd, ok := m.saDosyaGeldi(fm); ok {
			m = yeni
			if cmd != nil {
				bildirimler = append(bildirimler, cmd)
			}
			continue
		}
		if strings.HasPrefix(filepath.Base(fm.Filename), acikPaketOneki) {
			var cmd tea.Cmd
			if m, cmd = m.acikPaketiGeldi(fm); cmd != nil {
				bildirimler = append(bildirimler, cmd)
			}
			continue
		}
		if !strings.HasPrefix(filepath.Base(fm.Filename), "projeag-") {
			continue
		}
		grupID, projeID, manifest, sayisi, err := pushPaketiIsle(m.dataDir, fm.SavePath, fm.From)
		_ = os.Remove(fm.SavePath)
		m.cekme.bitti(projeID, fm.From)
		if err != nil {
			m = m.bildirGuncelle(dil.T("Paket işlenemedi: ")+describeErr(err), true)
			continue
		}
		_, _ = projeyiDegistir(m.dataDir, projeID, func(p *Proje) error {
			uzakUcuKaydet(m.dataDir, p, fm.From, manifest)
			return nil
		})
		otomatikGuncellendi := false
		otomatikProjeAd := ""
		if p, perr := projeOku(m.dataDir, projeID); perr == nil && manifest.Dal == p.AktifDal && reHex64.MatchString(manifest.HeadHash) && p.Dallar[p.AktifDal] != manifest.HeadHash {
			if b, berr := birlestirIslemiSec(m.dataDir, projeID, manifest.HeadHash, m.identity.Name, m.uyeAdi(fm.From), kipIleriSar); berr == nil && b.ileriSarma {
				otomatikGuncellendi = true
				otomatikProjeAd = p.Ad
				m.agdanGeleniDuyurma(grupID, projeID)
			}
		}
		var yansitCmd tea.Cmd
		m, yansitCmd = m.gelenVeriyiYansit(grupID, projeID)
		if yansitCmd != nil {
			bildirimler = append(bildirimler, yansitCmd)
		}
		if otomatikGuncellendi {
			m = m.bildirGuncelle(dil.F("\"%s\" projesinin kayıtları alındı (%s).", safe(otomatikProjeAd), safe(manifest.Dal)), false)
		} else if manifest.AlinanOlay < sayisi {
			m = m.bildirGuncelle(dil.F("%d yeni nesne alındı (%s) — Uzak Dallar'dan birleştirebilirsin.", sayisi, safe(manifest.Dal)), false)
		}
		if manifest.AlinanOlay > 0 {
			var bcmd tea.Cmd
			m, bcmd, _ = m.olayBildir(projeID, manifest.AlinanOlaylar)
			if bcmd != nil {
				bildirimler = append(bildirimler, bcmd)
			}
		}
	}
	m, cekCmd := m.cekmeyiIlerlet()
	if cekCmd != nil {
		bildirimler = append(bildirimler, cekCmd)
	}
	return m, tea.Batch(append(bildirimler, filePollCmd(m.client))...)
}

// agdanGeleniDuyurma, bir üyeden alınıp dala geçirilen kaydı çevrimiçi
// üyelere duyurulmuş sayar: kaydı oluşturan onlara zaten duyurdu; alan herkes
// yeniden duyursaydı her kayıt grupta üye sayısının karesi kadar mesaj olurdu.
func (m model) agdanGeleniDuyurma(grupID, projeID string) {
	g, gerr := grupOku(m.dataDir, grupID)
	p, perr := projeOku(m.dataDir, projeID)
	if gerr != nil || perr != nil {
		return
	}
	for _, peer := range m.cevrimiciUyeler(g) {
		m.duyuru.duyuruldu(grupID, peer, duyuruOzeti(p))
	}
}

const (
	// onayGecerliligi: AND, yanıtlanmayan bir dosya isteğini bu süre sonunda
	// kendisi reddeder; soru da o zaman kapanır.
	onayGecerliligi = 30 * time.Second
	// maxOnayKuyrugu, sırada bekleyen soru sayısıdır.
	maxOnayKuyrugu = 16
)

// bekleyenOnay, kullanıcıya sorulmayı bekleyen dosyadır.
type bekleyenOnay struct {
	istek pluginapi.FileConsentReq
	son   time.Time
}

type onaySuresiDolduMsg struct{ transferID string }

// dosyaOnayiIstendi, gelen dosya isteklerini yanıtlar ya da kullanıcıya sorar.
// Soru açıkken de yoklama sürer: aksi halde kullanıcı başında değilken gelen
// tek bir yabancı dosya, grup üyelerinin bütün paketlerini bekletirdi.
func (m model) dosyaOnayiIstendi(msg consentPollResultMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m, consentPollCmdAfter(m.client)
	}
	cmds := []tea.Cmd{consentPollCmd(m.client)}
	for _, req := range msg.reqs {
		var cmd tea.Cmd
		m, cmd = m.dosyaOnayi(req)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m model) dosyaOnayi(req pluginapi.FileConsentReq) (model, tea.Cmd) {
	if cmd, ok := m.saDosyaOnayi(req); ok {
		// Şifreli ayna dosyaları sorulmaz: yalnızca beklenen gönderenden.
		return m, cmd
	}
	if strings.HasPrefix(filepath.Base(req.Filename), acikPaketOneki) {
		// Açık depo paketi yalnızca bekleyen bir klona gelir: sorulmaz,
		// beklenmiyorsa reddedilir.
		return m.acikPaketOnayi(req)
	}
	if strings.HasPrefix(req.Filename, "projeag-") && paketGonderenGuvenilirMi(m.dataDir, req.Filename, req.SenderID) {
		if _, projeID, ok := paketAyristir(req.Filename); ok {
			m.cekme.basladi(projeID, req.SenderID, simdi())
		}
		return m, onayCmd(m.client, req.TransferID, true)
	}
	if len(m.onayKuyrugu) >= maxOnayKuyrugu {
		return m, nil // yanıtlanmayan isteği AND reddeder
	}
	m.onayKuyrugu = append(slices.Clone(m.onayKuyrugu), bekleyenOnay{req, time.Now().Add(onayGecerliligi)})
	if m.pendingConsent == nil {
		m = m.sonrakiOnay()
	}
	return m, tea.Tick(onayGecerliligi, func(time.Time) tea.Msg { return onaySuresiDolduMsg{req.TransferID} })
}

// sonrakiOnay, açık soruyu kapatıp sıradakini sorar; yoksa önceki ekrana döner.
func (m model) sonrakiOnay() model {
	m.pendingConsent = nil
	for len(m.onayKuyrugu) > 0 {
		s := m.onayKuyrugu[0]
		m.onayKuyrugu = m.onayKuyrugu[1:]
		if time.Now().After(s.son) {
			continue
		}
		m.pendingConsent = &s.istek
		if m.ekran != ekDosyaOnay {
			m.onayOnceki, m.ekran = m.ekran, ekDosyaOnay
		}
		return m
	}
	if m.ekran == ekDosyaOnay {
		m.ekran = m.onayOnceki
	}
	return m
}

// onaySuresiDoldu, süresi içinde yanıtlanmayan soruyu kapatır.
func (m model) onaySuresiDoldu(msg onaySuresiDolduMsg) model {
	if m.pendingConsent == nil || m.pendingConsent.TransferID != msg.transferID {
		return m // yanıtlandı; sıradaysa sırası gelince elenir
	}
	m = m.bildirGuncelle(dil.F("Yanıtlanmadığı için reddedildi: %s", safe(m.pendingConsent.Filename)), false)
	return m.sonrakiOnay()
}

// eslerGeldi, çevrimiçi eşleri yeniler ve sonraki yoklamayı başlatır.
func (m model) eslerGeldi(msg peersResultMsg) (tea.Model, tea.Cmd) {
	yokla := peersPollCmdAfter(m.client)
	if msg.err != nil {
		return m, yokla
	}
	m, cmd := m.esleriIsle(msg.peers)
	if cmd == nil {
		return m, yokla
	}
	return m, tea.Batch(cmd, yokla)
}

// esleriIsle, çevrimiçi eşleri kaydeder; yeni bağlanan üyelere projeleri
// duyurur, bekleyen çekmeleri ilerletir (bkz. otomatik.go).
func (m model) esleriIsle(esler []pluginapi.PeerInfo) (model, tea.Cmd) {
	cevrimici, yeniler := make(map[string]bool, len(esler)), map[string]bool{}
	for _, p := range esler {
		cevrimici[p.PeerID] = true
		if !m.cevrimici[p.PeerID] && p.PeerID != m.identity.PeerID {
			yeniler[p.PeerID] = true
		}
	}
	m.cevrimici, m.esler = cevrimici, esler
	var cmds []tea.Cmd
	if duzenli := m.duyuru.turZamani(); duzenli || len(yeniler) > 0 {
		cmds = append(cmds, m.duyuruTuruCmd(yeniler, duzenli))
	}
	m, cekCmd := m.cekmeyiIlerlet()
	if cekCmd != nil {
		cmds = append(cmds, cekCmd)
	}
	if len(cmds) == 0 {
		return m, nil
	}
	return m, tea.Batch(cmds...)
}

func (m model) basitSonucGeldi(msg basitSonuc) (tea.Model, tea.Cmd) {
	switch msg.islem {
	case "davet", "pull_iste":
		// Ötekiler (dosya onayı, üye listesi) arka plandadır: kullanıcının
		// süren işlemini bitmiş göstermesin.
		m.pending = false
	}
	switch msg.islem {
	case "davet":
		if msg.err != nil {
			m.notice, m.isErr = dil.T("Davet gönderilemedi: ")+describeErr(msg.err), true
		} else {
			m.notice, m.isErr = dil.T("Davet gönderildi. Kişi çevrimdışıysa AND daveti bekletir, bağlandığında iletir."), false
		}
	case "pull_iste":
		if msg.err != nil {
			m.notice, m.isErr = dil.T("Çek isteği gönderilemedi: ")+describeErr(msg.err), true
		} else {
			m.notice, m.isErr = dil.T("Çek isteği gönderildi — karşı taraf çevrimiçiyse kısa süre içinde değişiklikler gelecek."), false
		}
	case "roster":
		if msg.err != nil {
			m.notice, m.isErr = dil.T("Üye listesi güncellemesi bazı üyelere ulaşmadı."), true
		}
	}
	return m, nil
}

func (m model) grupOlusturuldu(msg grupOlusturSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Grup oluşturulamadı: ")+describeErr(msg.err), true
		return m, nil
	}
	m.notice, m.isErr = dil.F("\"%s\" grubu oluşturuldu.", msg.grup.Ad), false
	m.gruplar = gruplariListele(m.dataDir)
	m.ekran = ekGrupListesi
	return m, m.cihazHemenEsitle(false)
}

func (m model) davetKabulEdildi(msg kabulSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		m.notice, m.isErr = dil.T("İşlem hatası: ")+describeErr(msg.err), true
		return m, nil
	}
	if msg.grup.ID != "" {
		m.notice, m.isErr = dil.F("\"%s\" grubuna katıldın.", msg.grup.Ad), false
		var cmd tea.Cmd
		m, cmd = m.gelenVeriyiYansit(msg.grup.ID, "")
		return m, tea.Batch(cmd, m.cihazHemenEsitle(false))
	}
	m.notice, m.isErr = dil.T("Davet reddedildi."), false
	return m, nil
}

func (m model) projeOlusturuldu(msg projeOlusturSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Proje oluşturulamadı: ")+describeErr(msg.err), true
		return m, nil
	}
	m.notice, m.isErr = dil.F("\"%s\" projesi oluşturuldu.", msg.proje.Ad), false
	if msg.proje.CalismaYolu != "" {
		m.notice = dil.F("\"%s\" projesi %s klasöründe oluşturuldu.", msg.proje.Ad, msg.proje.CalismaYolu)
	}
	m.ekran = ekGrupPaneli
	if m.aktifGrup != nil {
		var cmd tea.Cmd
		m, cmd = m.gelenVeriyiYansit(m.aktifGrup.ID, "")
		return m, tea.Batch(cmd, m.projeDuyuruCmd(*m.aktifGrup, msg.proje), m.cihazHemenEsitle(false))
	}
	return m, m.cihazHemenEsitle(false)
}

// gelenVeriyiYansit, ağdan, aynadan veya diğer cihazdan gelen değişiklikleri
// bellekteki grup/proje listelerine, etkin projeye ve Web UI damgasına yansıtır.
func (m model) gelenVeriyiYansit(grupID, projeID string) (model, tea.Cmd) {
	m.gruplar = gruplariListele(m.dataDir)
	if grupID != "" && m.aktifGrup != nil && m.aktifGrup.ID == grupID {
		if g, err := grupOku(m.dataDir, grupID); err == nil {
			*m.aktifGrup = g
		}
		m.projeler = projeleriListele(m.dataDir, grupID)
		m.projeSonKayit = sonKayitlari(m.dataDir, m.projeler)
		if m.ekran == ekGrupPaneli {
			m = m.projeYenileriHesapla()
		}
	}
	var cmd tea.Cmd
	if projeID != "" && m.aktifProje != nil && m.aktifProje.ID == projeID {
		m = m.projeyiTazele()
		m = m.konulariYukle()
		m = m.surumleriYukle().acikOgeyiGorulduSay()
		if m.ekran == ekUzakDallar {
			m.uzakAnahtarlari = uzakAnahtarlariSirali(m.aktifProje.Uzaklar)
		}
		if m.ekran == ekProjePaneli || (m.ozet != nil && m.ozet.projeID == projeID) {
			cmd = projeOzetiCmd(m.dataDir, *m.aktifProje, m.calismaDir())
		}
	}
	m.webVeriRev++
	return m, cmd
}

func (m model) klasorDegisti(msg klasorDegistirSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Çalışma klasörü değiştirilemedi: ")+describeErr(msg.err), true
		return m, nil
	}
	*m.aktifProje = msg.proje
	yol := m.calismaDir()
	switch {
	case msg.proje.CalismaYolu == "":
		m.notice = dil.T("Proje DeltaX'in kendi klasörüne döndü: ") + yol
	case msg.degisim.doluydu:
		m.notice = dil.F("Proje artık %s klasöründe. Oradaki dosyalar Değişiklikler'de görünür; kaydedince projeye girer.", yol)
	case msg.degisim.yazilan > 0:
		m.notice = dil.F("Proje artık %s klasöründe; son kayıttaki %d dosya oraya çıkarıldı.", yol, msg.degisim.yazilan)
	default:
		m.notice = dil.F("Proje artık %s klasöründe.", yol)
	}
	m.isErr = false
	m.ekran = ekProjePaneli
	return m, nil
}

func (m model) durumGeldi(msg durumSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Durum hesaplanamadı: ")+describeErr(msg.err), true
		m.ekran = ekProjePaneli
		return m, nil
	}
	m.durum = msg.durum
	m.durumProje = msg.projeID
	m.birlesme = msg.birlesme
	m.hazir = msg.hazir
	m.saklanan = msg.saklanan
	if m.birlesme.var_ && strings.TrimSpace(m.commitMsgIn.Value()) == "" {
		// Birleştirmeyi tamamlayan kaydın mesajı önerilir (masaüstündeki
		// kayıt kutusu da bu değeri gösterir).
		m.commitMsgIn.SetValue(m.birlesme.mesaj)
	}
	if n := len(degisiklikListesi(m.durum)); m.durumIdx >= n {
		m.durumIdx = max0(n - 1)
	}
	m.ekran = ekDurum
	m.webVeriRev++
	return m, nil
}

func (m model) saklamaBitti(msg saklamaSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	switch {
	case msg.err != nil:
		m.notice, m.isErr = describeErr(msg.err), true
	case len(msg.catismalar) > 0:
		m.notice, m.isErr = dil.F("%d dosyada çakışma var: düzenle; saklanan silinmedi.", len(msg.catismalar)), true
	case msg.geri:
		m.notice, m.isErr = dil.T("Saklanan değişiklikler geri getirildi ve listeden silindi."), false
	default:
		m.notice, m.isErr = dil.T("Değişiklikler saklandı; klasör son kayda döndü (p ile geri getir)."), false
	}
	p := m.aktifProje
	return m, durumCmd(m.dataDir, p.ID, m.calismaDir(), p.Dallar[p.AktifDal])
}

func (m model) hazirlikBitti(msg hazirlikSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	switch {
	case msg.err != nil:
		m.notice, m.isErr = describeErr(msg.err), true
	case msg.cikar:
		m.notice, m.isErr = dil.F("hazırlıktan çıkarıldı: %s", safe(msg.yol)), false
	default:
		m.notice, m.isErr = dil.F("kayda hazır: %s", safe(msg.yol)), false
	}
	p := m.aktifProje
	return m, durumCmd(m.dataDir, p.ID, m.calismaDir(), p.Dallar[p.AktifDal])
}

func (m model) uygulamaBitti(msg uygulamaSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Tersine çevrilemedi: ")+describeErr(msg.err), true
		return m, nil
	}
	m = m.projeyiTazele()
	m.ekran = ekProjePaneli
	if n := len(msg.bilgi.catismalar); n > 0 {
		m.notice, m.isErr = dil.F("%d dosyada çakışma var — Değişiklikler'de düzenleyip kaydet ya da iptal et.", n), true
		return m, nil
	}
	m.notice, m.isErr = dil.T("Tersine çeviren kayıt oluşturuldu: ")+kisaHash(msg.bilgi.yeniKayit), false
	return m, nil
}

func (m model) birlesmeIslemiBitti(msg birlesmeIslemSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	switch {
	case msg.err != nil:
		m.notice, m.isErr = describeErr(msg.err), true
	case msg.iptal:
		m.notice, m.isErr = dil.T("İşlem iptal edildi; dosyalar son kayıttaki hâline döndü."), false
		m.commitMsgIn.SetValue("")
	default:
		m.notice, m.isErr = dil.F("%s için uzaktaki sürüm alındı.", safe(msg.yol)), false
	}
	p := m.aktifProje
	return m, durumCmd(m.dataDir, p.ID, m.calismaDir(), p.Dallar[p.AktifDal])
}

// degisiklikListesi, Değişiklikler ekranının satırlarıdır: önce değişen,
// sonra eklenen, sonra silinen dosyalar.
func degisiklikListesi(d DurumSonucu) []DosyaDegisikligi {
	var out []DosyaDegisikligi
	for _, y := range d.Degisen {
		out = append(out, DosyaDegisikligi{y, '~'})
	}
	for _, y := range d.Eklenen {
		out = append(out, DosyaDegisikligi{y, '+'})
	}
	for _, y := range d.Silinen {
		out = append(out, DosyaDegisikligi{y, '-'})
	}
	return out
}

func (m model) projeOzetiGeldi(msg projeOzetiSonucu) (tea.Model, tea.Cmd) {
	if m.aktifProje == nil || msg.ozet.projeID != m.aktifProje.ID {
		return m, nil
	}
	if p := m.aktifProje; msg.ozet.bas != p.Dallar[p.AktifDal] {
		// Hesaplanırken dalın ucu değişti (kayıt, dal değişimi, çekme): bu
		// özet eskidir; yenisinden sonra gelip onu ezmesin, yeniden hesaplansın.
		return m, projeOzetiCmd(m.dataDir, *p, m.calismaDir())
	}
	oz := msg.ozet
	m.ozet = &oz
	return m, nil
}

func (m model) kayitGeldi(msg kayitSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Kayıt okunamadı: ")+describeErr(msg.err), true
		return m, nil
	}
	m.kayit = msg.detay
	if m.aktifProje != nil {
		m.kayit.etkinDalda = etkinDaldaMi(m.dataDir, *m.aktifProje, m.kayit.hash)
	}
	m.notice = ""
	m.ekran = ekKayit
	return m, nil
}

func (m model) geriAlindi(msg geriAlSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	m.ekran = ekDurum
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Geri alınamadı: ")+describeErr(msg.err), true
	} else {
		m.notice, m.isErr = dil.F("%s son kayıttaki hâline döndü.", msg.yol), false
	}
	p := m.aktifProje
	return m, durumCmd(m.dataDir, p.ID, m.calismaDir(), p.Dallar[p.AktifDal])
}

func (m model) commitBitti(msg commitSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Kayıt oluşturulamadı: ")+describeErr(msg.err), true
		return m, nil
	}
	m = m.projeyiTazele()
	if msg.atlanan > 0 {
		m.notice = dil.F("Kayıt oluşturuldu: %s (%d büyük dosya atlandı)", kisaHash(msg.hash), msg.atlanan)
	} else {
		m.notice = dil.T("Kayıt oluşturuldu: ") + kisaHash(msg.hash)
	}
	m.isErr = false
	m.commitMsgIn.SetValue("")
	m.ekran = ekProjePaneli
	y, cmd := m.istekleriIlerlet()
	var duyuruCmd tea.Cmd
	if y.aktifGrup != nil && y.aktifProje != nil {
		duyuruCmd = y.projeyiDuyurCmd(*y.aktifGrup, *y.aktifProje)
	}
	return y, tea.Batch(cmd, duyuruCmd, y.cihazHemenEsitle(false))
}

func (m model) gunlukGeldi(msg gunlukSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	m.gunluk = msg.girdiler
	m.gunlukIdx = 0
	m.gunlukAramaAktif = false
	m.gunlukAramaIn.SetValue("")
	m.gunlukAramaIn.Blur()
	m.ekran = ekGunluk
	return m, nil
}

func (m model) dalDegisti(msg dalDegistirSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Dal değiştirilemedi: ")+describeErr(msg.err), true
		return m, nil
	}
	if len(msg.engeller) > 0 {
		m.notice, m.isErr = dil.F("Dal değiştirilmedi — bu dosyalardaki kaydedilmemiş değişiklikler kaybolurdu: %s", yolListesi(msg.engeller)), true
		return m, nil
	}
	m = m.projeyiTazele()
	m.notice, m.isErr = dil.T("Dal değiştirildi: ")+msg.dal, false
	m.ekran = ekProjePaneli
	return m, nil
}

func (m model) diffGeldi(msg diffSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		m.notice, m.isErr = describeErr(msg.err), true
		return m, nil
	}
	m.diffSatirlar = msg.satirlar
	m.diffEklenen, m.diffSilinen = diffSay(msg.satirlar)
	m.diffVP.SetContent(diffMetni(msg.satirlar))
	m.diffVP.GotoTop()
	m.notice = ""
	m.ekran = ekDiff
	return m, nil
}

func (m model) pushBitti(msg pushSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		m.notice, m.isErr = safe(msg.hedefAd)+dil.T(": gönderilemedi — ")+describeErr(msg.err), true
	} else {
		m.notice, m.isErr = dil.F("%s kullanıcısına %d nesne gönderildi.", safe(msg.hedefAd), msg.nesneSayisi), false
		if m.aktifProje != nil {
			p, err := projeOku(m.dataDir, m.aktifProje.ID)
			if err == nil {
				*m.aktifProje = p
			}
		}
	}
	return m, nil
}

func (m model) birlestirmeBitti(msg birlestirSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if !m.projeSonucuGuncelMi(msg.projeID) {
		return m, nil
	}
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Birleştirme hatası: ")+describeErr(msg.err), true
		return m, nil
	}
	m = m.projeyiTazele()
	b := msg.bilgi
	m.ekran = ekProjePaneli
	switch {
	case len(b.catismalar) > 0:
		m.sonCatismalar = b.catismalar
		m.notice = dil.F("%d dosyada çakışma var — dosyaları elle düzenleyip Kaydet'e bas.", len(b.catismalar))
		m.isErr = true
	case b.zatenGuncel:
		m.notice, m.isErr = dil.T("Zaten güncel: birleştirilecek yeni kayıt yok."), false
	case b.ileriSarma:
		m.notice, m.isErr = dil.T("Dal ileri sarıldı: ")+kisaHash(b.yeniKayit), false
	default:
		m.notice, m.isErr = dil.T("Birleştirme tamamlandı: ")+kisaHash(b.yeniKayit), false
	}
	y, cmd := m.istekleriIlerlet()
	return y, cmd
}

func (m model) gruptanCikildi(msg grupCikKapatSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		m.notice, m.isErr = dil.T("İşlem başarısız: ")+describeErr(msg.err), true
		return m, nil
	}
	m.aktifGrup = nil
	m.aktifProje = nil
	m.gruplar = gruplariListele(m.dataDir)
	if m.grupIdx >= len(m.gruplar) {
		m.grupIdx = max0(len(m.gruplar) - 1)
	}
	m.ekran = ekGrupListesi
	if msg.kapatildi {
		m.notice = dil.T("Grup kapatıldı.")
	} else {
		m.notice = dil.T("Gruptan çıkıldı.")
	}
	if msg.agHatasi != nil {
		m.notice += dil.T(" (uyarı: ") + describeErr(msg.agHatasi) + ")"
	}
	m.isErr = false
	return m, nil
}

func (m model) dosyaListesiGeldi(msg dosyaListesiSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Dosya listesi alınamadı: ")+describeErr(msg.err), true
		return m, nil
	}
	m.dosyaListesi = msg.liste
	if m.dosyaIdx >= len(m.dosyaListesi) {
		m.dosyaIdx = max0(len(m.dosyaListesi) - 1)
	}
	m.dosyaSilOnayi = ""
	if m.ekran != ekDosyaDuzenle {
		// Yeni dosya oluşturulup düzenleyici açıldıysa liste yenilemesi
		// düzenleyiciyi kapatmaz.
		m.ekran = ekDosyaListesi
	}
	return m, nil
}

func (m model) dosyaAcildi(msg dosyaAcSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Dosya açılamadı: ")+describeErr(msg.err), true
		return m, nil
	}
	// Büyük dosyayı dosyaAcCmd zaten reddeder (maxDuzenlenebilirBoyut).
	metin, bicim, err := duzenlemeyeHazirla(msg.icerik, !m.arayuzKipi)
	if err != nil {
		m.notice, m.isErr = dil.T("Dosya açılamadı: ")+describeErr(err), true
		return m, nil
	}
	m.dosyaDuzenleBicim = bicim
	if m.arayuzKipi {
		m.dosyaDuzenleYol, m.duzenleyiciIcerik = msg.rel, metin
		m.ekran = ekDosyaDuzenle
		return m, nil
	}
	m.dosyaDuzenleYol = msg.rel
	m.dosyaDuzenleTA.SetValue(metin)
	m.dosyaDuzenleTA.Focus()
	m.ekran = ekDosyaDuzenle
	return m, nil
}

func (m model) dosyaKaydedildi(msg dosyaKaydetSonucu) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Kaydedilemedi: ")+describeErr(msg.err), true
		return m, nil
	}
	m.notice, m.isErr = dil.T("Kaydedildi: ")+m.dosyaDuzenleYol, false
	return m, nil
}

func (m model) dosyaSilindi(msg dosyaSilSonucu) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Silinemedi: ")+describeErr(msg.err), true
		return m, nil
	}
	m.notice, m.isErr = dil.T("Silindi: ")+msg.rel, false
	return m, dosyaListesiCmd(m.calismaDir())
}

func (m model) disaAktarildi(msg disaAktarSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	if msg.err != nil {
		m.notice, m.isErr = dil.T("Dışa aktarılamadı: ")+describeErr(msg.err), true
		return m, nil
	}
	m.notice, m.isErr = dil.T("Dışa aktarıldı: ")+msg.yol, false
	m.ekran = ekProjePaneli
	return m, nil
}

func (m model) tusaBasildi(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.ekran == ekYardim {
		m.ekran = m.yardimGeriEkran
		return m, nil
	}
	if msg.String() == "?" && len(m.kisayollarIcin(m.ekran)) > 0 {
		m.yardimGeriEkran = m.ekran
		m.ekran = ekYardim
		return m, nil
	}
	return m.handleKey(msg)
}

// girdiyeIlet, mesajı açık ekrandaki giriş kutusuna ya da görünüme iletir
// (imleç yanıp sönmesi, yazılan karakterler, kaydırma).
func (m model) girdiyeIlet(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.ekran {
	case ekGrupOlustur:
		m.grupAdIn, cmd = m.grupAdIn.Update(msg)
	case ekGrupListesi:
		if m.grupAramaAktif {
			m.grupAramaIn, cmd = m.grupAramaIn.Update(msg)
		}
	case ekUyeDavet:
		m.uyeDavetIn, cmd = m.uyeDavetIn.Update(msg)
	case ekProjeOlustur:
		if m.projeOdak == 1 {
			m.klasorIn, cmd = m.klasorIn.Update(msg)
		} else {
			m.projeAdIn, cmd = m.projeAdIn.Update(msg)
		}
	case ekKlasorDegistir:
		m.klasorIn, cmd = m.klasorIn.Update(msg)
	case ekEtiketOlustur:
		m.etiketIn, cmd = m.etiketIn.Update(msg)
	case ekSorunOlustur:
		if m.sorun.odak == 1 {
			m.sorun.metinIn, cmd = m.sorun.metinIn.Update(msg)
		} else {
			m.sorun.baslikIn, cmd = m.sorun.baslikIn.Update(msg)
		}
	case ekSorunYorum:
		m.sorun.yorumIn, cmd = m.sorun.yorumIn.Update(msg)
	case ekIstekOlustur:
		return m.istekGirdisineIlet(msg)
	case ekGezginRef:
		m.gezgin.refIn, cmd = m.gezgin.refIn.Update(msg)
	case ekGezginAra:
		m.arama.in, cmd = m.arama.in.Update(msg)
	case ekIstekSatirYorum:
		return m.satirGirdisineIlet(msg)
	case ekKonuEtiket:
		m.sorun.etiketlerIn, cmd = m.sorun.etiketlerIn.Update(msg)
	case ekGrafik:
		m.diffVP, cmd = m.diffVP.Update(msg)
	case ekSurumOlustur:
		return m.surumGirdisineIlet(msg)
	case ekGezginDosya:
		m.diffVP, cmd = m.diffVP.Update(msg)
	case ekCommitMesaj:
		m.commitMsgIn, cmd = m.commitMsgIn.Update(msg)
	case ekYeniDal:
		m.yeniDalIn, cmd = m.yeniDalIn.Update(msg)
	case ekGunluk:
		if m.gunlukAramaAktif {
			m.gunlukAramaIn, cmd = m.gunlukAramaIn.Update(msg)
		}
	case ekDiff:
		m.diffVP, cmd = m.diffVP.Update(msg)
	case ekYeniDosya:
		m.yeniDosyaIn, cmd = m.yeniDosyaIn.Update(msg)
	case ekDosyaDuzenle:
		m.dosyaDuzenleTA, cmd = m.dosyaDuzenleTA.Update(msg)
	case ekDisaAktar:
		m.disaAktarIn, cmd = m.disaAktarIn.Update(msg)
	}
	return m, cmd
}
