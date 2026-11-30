package manager

import (
	"encoding/json"
	"nofx/config"
	"nofx/trader"
	"os"
	"path/filepath"
	"testing"
)

func TestFlatScanSwitchPersistence(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	path := filepath.Join(dir, "config.json")
	orig := []byte(`{"traders":[{"id":"a","prompt_strategy":"A"},{"id":"v","prompt_strategy":"V"}]}`)
	if err := os.WriteFile(path, orig, 0600); err != nil {
		t.Fatal(err)
	}
	load := func() *TraderManager {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var cfg config.Config
		if err = json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		tm := NewTraderManager(path)
		for _, tc := range cfg.Traders {
			at, err := trader.NewAutoTrader(trader.AutoTraderConfig{ID: tc.ID, InitialBalance: 1000, FlatScanEnabled: tc.EffectiveFlatScanEnabled()})
			if err != nil {
				t.Fatal(err)
			}
			tm.traders[tc.ID] = at
		}
		return tm
	}
	tm := load()
	check := func(a, v bool) {
		t.Helper()
		s, err := tm.GetRuntimeConfig("")
		if err != nil || s["a"].FlatScanEnabled != a || s["v"].FlatScanEnabled != v {
			t.Fatalf("flat_scan_enabled A=%v V=%v err=%v", s["a"].FlatScanEnabled, s["v"].FlatScanEnabled, err)
		}
	}
	check(false, true)
	set := func(id string, on bool) error {
		return tm.UpdateRuntimeConfig(id, trader.RuntimeConfigPatch{FlatScanEnabled: &on})
	}
	if err := set("a", true); err != nil {
		t.Fatal(err)
	}
	check(true, true)
	if err := set("v", false); err != nil {
		t.Fatal(err)
	}
	check(true, false)
	tm = load()
	check(true, false)
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if err := set("a", false); err == nil {
		t.Fatal("read-only config accepted")
	}
	check(true, false)
}
func TestLegacyFlatScanDefault(t *testing.T) {
	v := config.TraderConfig{PromptStrategy: "V", DisableStrategyVFlatScanFilter: true}
	if v.EffectiveFlatScanEnabled() {
		t.Fatal("lost legacy opt-out")
	}
	on := true
	v.FlatScanEnabled = &on
	if !v.EffectiveFlatScanEnabled() {
		t.Fatal("explicit switch failed to override legacy flag")
	}
}
