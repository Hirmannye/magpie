package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/provider"
)

// TestBiliDshOwnLaneReused (#11706): DSH can carry bili's plugin itself,
// and that plugin's proxy registers its port in bili's port-zone.json under
// lane "dsh". Switching billion-context on for dsh reuses that instance and
// its port for the /bili/ prefix instead of starting a second bili start on
// 8787, and the keep-alive tick leaves DSH's lane alone. Switched off, the
// baseURL is the gateway again and magpie runs no bili start of its own.
func TestBiliDshOwnLaneReused(t *testing.T) {
	h := sandbox(t)
	newFakeBili(t, h)
	holdCLI(t, h, "dsh")
	if err := provider.Save(provider.Provider{ID: "deepseek", Name: "DeepSeek", Chat: "https://api.deepseek.com/v1", Key: "k", Models: []string{"pro"}}); err != nil {
		t.Fatal(err)
	}
	web := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	gw := gateway.URL() + "/v1"
	write(t, web, "# mine\n- id: llm-pi-ai\n  name: \"@deepseek-ai/dsh-llm-pi-ai\"\n  config:\n    providers:\n      magpie:\n        displayName: Magpie\n        apiKeyEnv: MAGPIE_GATEWAY_KEY\n        api: openai-completions\n        baseURL: "+gw+"\n        models:\n          - id: deepseek/pro\n            name: pro\n- id: agent-default-model\n  config:\n    provider: magpie\n    model: deepseek/pro\n")

	const lane = "http://127.0.0.1:18789"
	write(t, filepath.Join(h, ".local", "state", "billion-context", "port-zone.json"), `{"lanes":{"dsh":18789}}`)

	served, stopped := 0, 0
	wasServe, wasStop, wasAt := biliServe, biliStop, biliAnswersAt
	biliServe = func(string) error { served++; return nil }
	biliStop = func() { stopped++ }
	biliAnswersAt = func(origin string) bool { return origin == lane }
	t.Cleanup(func() {
		biliServe, biliStop, biliAnswersAt = wasServe, wasStop, wasAt
		forgetBiliLanes()
	})
	forgetBiliLanes()

	if on, ok := biliOnFor(t)["dsh"]; !ok || on {
		t.Fatalf("dsh offered %v, on %v", ok, on)
	}
	if _, err := SetBili("dsh", true); err != nil {
		t.Fatal(err)
	}
	lanePrefix := lane + "/bili/"
	if cfg := read(t, web); !strings.Contains(cfg, "baseURL: "+lanePrefix+gw+"\n") || served != 0 {
		t.Fatalf("served %d, config:\n%s", served, cfg)
	}
	if !biliOnFor(t)["dsh"] {
		t.Fatal("dsh isn't shown on")
	}
	keepBiliServe(context.Background())
	if served != 0 {
		t.Fatalf("keepBiliServe ran magpie's bili start %d times beside DSH's own lane", served)
	}
	if _, err := SetBili("dsh", false); err != nil {
		t.Fatal(err)
	}
	if cfg := read(t, web); !strings.Contains(cfg, "baseURL: "+gw+"\n") || stopped != 1 || biliOnFor(t)["dsh"] || served != 0 {
		t.Fatalf("stopped %d, served %d, config:\n%s", stopped, served, cfg)
	}
}
