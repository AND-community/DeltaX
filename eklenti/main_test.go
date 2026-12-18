package eklenti

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/lucian95511/and/pluginapi"
	"github.com/lucian95511/and/ui"
)

func TestUygulaTemaRenkleriUygular(t *testing.T) {
	uygulaTema(pluginapi.ThemeReq{Accent: "205", SelBG: "162", SelFG: "255", Muted: "182"})
	t.Cleanup(func() { uygulaTema(pluginapi.ThemeReq{}) })

	if got := ui.S.Title.GetForeground(); got != lipgloss.Color("205") {
		t.Errorf("başlık rengi = %v, beklenen 205", got)
	}
	if got := ui.S.Selected.GetBackground(); got != lipgloss.Color("162") {
		t.Errorf("seçim zemini = %v, beklenen 162", got)
	}
	if got := stDim.GetForeground(); got != lipgloss.Color("182") {
		t.Errorf("stDim ön plan rengi = %v, beklenen 182", got)
	}
}

// TestUygulaTemaBosAlanlarVarsayilanaDuser: boş tema, DeltaX'e özgü değil
// AND'ın ortak varsayılan temasına (ui) düşmeli — eklentiler artık
// kendi ayrı paletlerini taşımıyor.
func TestUygulaTemaBosAlanlarVarsayilanaDuser(t *testing.T) {
	uygulaTema(pluginapi.ThemeReq{})

	d := ui.DefaultTheme()
	if got := ui.S.Title.GetForeground(); got != lipgloss.Color(d.Accent) {
		t.Errorf("boş temada varsayılan accent (%s) bekleniyordu, %v geldi", d.Accent, got)
	}
	if got := ui.S.Selected.GetBackground(); got != lipgloss.Color(d.SelBG) {
		t.Errorf("boş temada varsayılan selBG (%s) bekleniyordu, %v geldi", d.SelBG, got)
	}
}

func TestManifest_PluginJSONUyumlu(t *testing.T) {
	veri, err := os.ReadFile("../plugin.json")
	if err != nil {
		t.Fatalf("plugin.json okunamadı: %v", err)
	}
	var pj pluginapi.Manifest
	if err := json.Unmarshal(veri, &pj); err != nil {
		t.Fatalf("plugin.json ayrıştırılamadı: %v", err)
	}
	if pj.Name != Manifest.Name || pj.Label != Manifest.Label || pj.Version != Manifest.Version ||
		pj.Category != Manifest.Category || pj.UI != Manifest.UI || pj.WebUI != Manifest.WebUI ||
		pj.ScheduleSeconds != Manifest.ScheduleSeconds || !slices.Equal(pj.Permissions, Manifest.Permissions) {
		t.Fatalf("Manifest plugin.json ile uyuşmuyor:\nManifest=%+v\nplugin.json=%+v", Manifest, pj)
	}
}
