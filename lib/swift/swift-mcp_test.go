package swift

import (
	"strings"
	"testing"

	"github.com/torabian/emi/lib/core"
)

const mcpTestModule = `
name: demo
actions:
  - name: listThings
    description: Lists things.
    intent: true
    in:
      fields:
        - { name: limit, type: "int?" }
intents:
  - name: removeThing
    title: Remove a thing
    description: 'A "thing" \(not interpolated)'
    recovery: Call listThings.
    annotations: { destructiveHint: true }
    in:
      fields:
        - { name: id, type: string }
    out:
      fields:
        - { name: ok, type: bool }
  - name: now
`

func TestSwiftMcpRegistry(t *testing.T) {
	files, err := SwiftPrimaryAction.Run(core.MicroGenContext{Content: mcpTestModule, Tags: "mcp-only"})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("mcp-only is the registry and the runtime, got %v files", len(files))
	}
	out := map[string]string{}
	for _, file := range files {
		out[file.Name] = file.ActualScript
	}
	if out["EmiMcp"] == "" {
		t.Fatal("the runtime is missing")
	}
	for _, wanted := range []string{
		"enum DemoMcp",
		`name: "listThings"`,
		`name: "removeThing"`,
		`description: "A \"thing\" \\(not interpolated)"`,
		`\"required\":[\"id\"]`,
		`destructive: true`,
		`recovery: "Call listThings."`,
		`inputSchema: "{\"properties\":{},\"type\":\"object\"}"`,
		`outputSchema: nil`,
		`outputSchema: "{`,
	} {
		if !strings.Contains(out["DemoMcp"], wanted) {
			t.Errorf("the registry has no %q:\n%v", wanted, out["DemoMcp"])
		}
	}
}

func TestSwiftCliAndMcpOnly(t *testing.T) {
	files, err := SwiftPrimaryAction.Run(core.MicroGenContext{Content: mcpTestModule, Tags: "cli-only,mcp-only"})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 {
		t.Fatalf("both registries with their runtimes, got %v files", len(files))
	}
}
