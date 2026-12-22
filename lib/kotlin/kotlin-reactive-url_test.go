package kotlin

import (
	"strings"
	"testing"

	"github.com/torabian/emi/lib/core"
)

// OkHttp's HttpUrl refuses ws:// and wss://: a reactive action built its url on a ws base and threw
// IllegalArgumentException at the first Create(). The url is now built on an http(s) base and gets its websocket scheme at the end.
func TestReactiveActionBuildsItsUrlOnAnHttpBase(t *testing.T) {
	m, err := core.StringToEmi(`
actions:
  - name: Echo
    method: reactive
    url: /echo
`)
	if err != nil {
		t.Fatal(err)
	}
	files, err := KotlinModuleFull(&m, core.MicroGenContext{})
	if err != nil {
		t.Fatal(err)
	}
	var script string
	for _, f := range files {
		if strings.Contains(f.ActualScript, "EmiWebSocketX") && strings.Contains(f.ActualScript, "fun Create(") {
			script = f.ActualScript
		}
	}
	if script == "" {
		t.Fatal("no reactive action was generated")
	}
	if strings.Contains(script, "\"ws://\" + base.removePrefix") {
		t.Error("the base url is turned into ws:// before HttpUrl parses it")
	}
	for _, want := range []string{"httpBaseUrl(effectiveContext).toHttpUrl()", `.replaceFirst("http", "ws")`, `base.startsWith("wss://") -> "https://"`} {
		if !strings.Contains(script, want) {
			t.Errorf("missing %q", want)
		}
	}
}
