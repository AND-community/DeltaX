package eklenti

// yildiz.go — açık depoları yıldızlama ve fork'lar: kullanıcının imzalı
// yıldız kaydı (katalogYildiz), Keşfet'te y tuşu ve masaüstü düğmesi,
// "yıldızladıkların" süzgeci; bir deponun fork'ları ve bir fork'tan
// kaynağına geçiş.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// yildizKaydi, a deposunun yıldızlanmasının (acik) ya da yıldızının
// kaldırılmasının imzalı kaydıdır. Sırası, katalogdaki önceki yıldız
// kaydından büyüktür: eski bir kayıt yenisinin yerine geçemez.
func yildizKaydi(kat *katalog, ben string, a DepoAdresi, acik bool) (imzaliKayit, error) {
	var onceki uint64
	if g, ok := kat.girdi(katalogYildiz, ben, a); ok {
		onceki = g.K.Sira
	}
	return katalogKaydiImzala(KatalogKaydi{Tur: katalogYildiz, Sahip: a.Sahip, Depo: a.Depo,
		Sira: yeniSira(onceki), Zaman: simdi().UTC(), Silindi: !acik})
}

// yildizSonucu, yıldızın imzalanmasının sonucudur.
type yildizSonucu struct {
	ad   string
	acik bool
	h    imzaliKayit
	err  error
}

// yildizDegistir, deponun yıldızını tersine çevirir. Kayıt katalog kanalı
// kapalıyken de saklanır; kanal açılınca kendi kayıtlarıyla birlikte yayılır.
func (m model) yildizDegistir(a DepoAdresi) (tea.Model, tea.Cmd) {
	if m.kat == nil || m.pending {
		return m, nil
	}
	o, ok := m.kat.depoOzeti(a)
	if !ok {
		return m, nil
	}
	kat, ben, acik, ad := m.kat, m.identity.PeerID, !o.Yildizladim, o.K.Ad
	m.pending = true
	return m, pendingCmd(m, func() tea.Msg {
		h, err := yildizKaydi(kat, ben, a, acik)
		return yildizSonucu{ad: ad, acik: acik, h: h, err: err}
	})
}

func (m model) yildizSonucuGeldi(msg yildizSonucu) (tea.Model, tea.Cmd) {
	m.pending = false
	err := msg.err
	if err == nil {
		err = m.katalogaYayinla(msg.h)
	}
	if err != nil {
		m.notice, m.isErr = dil.T("Yıldız kaydedilemedi: ")+describeErr(err), true
		return m, nil
	}
	if msg.acik {
		m.notice = dil.F("\"%s\" yıldızlandı.", safe(msg.ad))
	} else {
		m.notice = dil.F("\"%s\" deposunun yıldızı kaldırıldı.", safe(msg.ad))
	}
	m.isErr = false
	if m.kesfet.yildizli {
		// Süzgeçte yıldızı kalkan depo listeden düşer: seçim taşmasın.
		m.kesfet.idx = min(m.kesfet.idx, max0(len(m.kesfetListesi())-1))
	}
	return m, m.katalogKuyrukCmd()
}

// yildizEtiketi, yıldız düğmesinin ve ipucunun adıdır.
func yildizEtiketi(yildizladim bool) string {
	if yildizladim {
		return dil.T("Yıldızı kaldır")
	}
	return dil.T("Yıldızla")
}

// forklari, a deposundan çatallanıp yayınlanmış depolardır (son etkinliğe göre).
func (k *katalog) forklari(a DepoAdresi) []katalogDepoOzeti {
	var out []katalogDepoOzeti
	for _, o := range k.depolar("", siralaEtkinlik) {
		if o.K.Kaynak != nil && *o.K.Kaynak == a {
			out = append(out, o)
		}
	}
	return out
}

// forkSatiri, ayrıntıdaki fork'ların kısa listesidir: en çok üçü, kalanı sayıyla.
func (m model) forkSatiri(forklar []katalogDepoOzeti) string {
	var parcalar []string
	for _, f := range forklar[:min(len(forklar), 3)] {
		parcalar = append(parcalar, safe(f.K.Ad)+" · "+m.sahipEtiketi(f.K))
	}
	s := strings.Join(parcalar, ", ")
	if len(forklar) > 3 {
		s += " " + dil.F("(+%d)", len(forklar)-3)
	}
	return s
}

// kaynagaGit, seçili fork'un kaynağının ayrıntısını açar; kaynak katalogda
// yoksa nedenini söyler.
func (m model) kaynagaGit() model {
	o, ok := m.kesfetSecili()
	if !ok || o.K.Kaynak == nil {
		return m
	}
	if _, ok := m.kat.depoOzeti(*o.K.Kaynak); !ok {
		m.notice, m.isErr = dil.T("Kaynak depo katalogda yok: sahibi gizlemiş ya da henüz gelmemiş olabilir."), true
		return m
	}
	m.kesfet.secili, m.notice, m.isErr, m.ekran = *o.K.Kaynak, "", false, ekKesfetDepo
	return m
}
