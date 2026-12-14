package eklenti

// imza_kurali.go — grubun imza kuralı: kurucu ya da bir yönetici bir grupta
// "yalnızca imzalı kayıtlar" kuralını açabilir. Kural üye listesi
// güncellemesiyle (davetPayload.ImzaZorunlu) üyelere yayılır. Kural açıkken:
//   - imzalanamayan kayıt oluşturulmaz (saklananlar paylaşılmadığı için muaf);
//   - uzak bir uç ya da istek birleştirilirken getirilen her kayıt bir grup
//     üyesince geçerli imzalanmış olmalıdır;
//   - imzasız ya da grup dışından sorun/istek/sürüm olayları yok sayılır ve
//     yazılmaz.

import (
	"errors"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// projeImzaZorunluMu, projenin grubunda imza kuralının açık olup olmadığıdır.
func projeImzaZorunluMu(dataDir, projeID string) bool {
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return false
	}
	g, err := grupOku(dataDir, p.GrupID)
	return err == nil && g.ImzaZorunlu
}

func imzasizKayitYasak() error {
	return errors.New(dil.T("bu grup yalnızca imzalı kayıt kabul ediyor ama kayıt imzalanamadı — AND açık olmalı; komut satırındaysan Ayarlar'da harici bağlantı da açık olmalı"))
}

// imzaKuraliDenetle, uzakUc'tan gelip yerelHead'de olmayan kayıtların kurala
// uyduğunu denetler (kural kapalıysa hep uyar).
func imzaKuraliDenetle(dataDir string, p Proje, uzakUc, yerelHead string) error {
	g, err := grupOku(dataDir, p.GrupID)
	if err != nil || !g.ImzaZorunlu {
		return nil
	}
	for _, k := range farkliKayitlar(dataDir, p.ID, uzakUc, yerelHead, 1<<30) {
		if kayitImzaDurumu(k.Commit) != imzaGecerli || !g.uyeMi(k.Commit.YazarPeer) {
			return fmt.Errorf(dil.T("%s kaydı imzasız ya da grup dışından — bu grup yalnızca üyelerin imzaladığı kayıtları kabul ediyor"), kisaHash(k.Hash))
		}
	}
	return nil
}

// imzaKuraliMetni, kuralın durumunun açıklamasıdır.
func imzaKuraliMetni(g Grup) string {
	if g.ImzaZorunlu {
		return dil.T("açık — yalnızca üyelerin imzaladığı kayıt ve olaylar kabul edilir")
	}
	return dil.T("kapalı — imzasız kayıtlar da kabul edilir")
}

// imzaKuraliniCevir, grup panelindeki s tuşudur: kuralı çevirir, kaydeder ve
// üyelere yayar.
func (m model) imzaKuraliniCevir() (model, tea.Cmd) {
	if m.aktifGrup == nil {
		return m, nil
	}
	g, err := imzaKuraliniDegistir(m.dataDir, *m.aktifGrup, m.kendiUye(), !m.aktifGrup.ImzaZorunlu)
	if err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	*m.aktifGrup = g
	m.notice, m.isErr = dil.F("İmza kuralı: %s", imzaKuraliMetni(g)), false
	return m, rosterYayinCmd(m.client, g, m.kendiUye())
}

// imzaKuraliniDegistir, grubun imza kuralını açar ya da kapatır (yalnızca
// kurucu ya da bir yönetici).
func imzaKuraliniDegistir(dataDir string, g Grup, ben Uye, ac bool) (Grup, error) {
	if !g.yetkiliMi(ben.PeerID) {
		return g, errors.New(dil.T("imza kuralını yalnızca grubun kurucusu ya da bir yönetici değiştirebilir"))
	}
	g.ImzaZorunlu = ac
	return g, grupKaydet(dataDir, g)
}
