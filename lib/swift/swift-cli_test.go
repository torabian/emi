package swift

import (
	"strings"
	"testing"

	"github.com/torabian/emi/lib/core"
)

const cliTestModule = `
name: demo
dtos:
  - name: shared
    fields:
      - { name: id, type: int }
actions:
  - name: drawRect
    description: 'A "box" \(not interpolated)'
    in:
      fields:
        - { name: x, type: float64 }
        - { name: tabIndex, type: "int?" }
        - { name: ids, type: slice, primitive: int }
    out:
      fields:
        - { name: ok, type: bool }
  - name: exportPDFFile
    cliShort: pdf
  - name: byDto
    in: { dto: sharedDto }
`

func compileCliTestModule(t *testing.T, tags string) map[string]string {
	t.Helper()
	files, err := SwiftPrimaryAction.Run(core.MicroGenContext{Content: cliTestModule, Tags: tags})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, file := range files {
		out[file.Name] = file.ActualScript
	}
	return out
}

func TestSwiftCliRegistry(t *testing.T) {
	files := compileCliTestModule(t, "cli,no-client,no-sdk")
	if files["EmiCli"] == "" {
		t.Fatal("the cli runtime is missing")
	}
	registry := files["DemoCli"]
	for _, wanted := range []string{
		"enum DemoCli",
		`cliName: "draw-rect"`,
		`cliName: "export-pdf-file"`,
		`shortName: "pdf"`,
		`description: "A \"box\" \\(not interpolated)"`,
		`flag: "tab-index", type: .int, required: false`,
		`type: .ints, required: true`,
		"EmiCliCommand.codable(DrawRectActionReq.self)",
		"EmiCliCommand.codable(SharedDto.self)",
	} {
		if !strings.Contains(registry, wanted) {
			t.Errorf("the registry has no %q:\n%v", wanted, registry)
		}
	}
	for name, script := range files {
		if name != "EmiCli" && strings.Contains(script, "URLSession") {
			t.Errorf("no-client: %v has a client", name)
		}
	}
	if _, found := files["ExportPDFFileAction"]; found {
		t.Error("an action without types needs no file with no-client")
	}
}

func TestSwiftWithoutCliTags(t *testing.T) {
	files := compileCliTestModule(t, "")
	if _, found := files["DemoCli"]; found {
		t.Error("the registry is only for the cli tag")
	}
	if !strings.Contains(files["DrawRectAction"], "URLSession") {
		t.Error("the client belongs to the default output")
	}
}

func TestSwiftCliOnly(t *testing.T) {
	files := compileCliTestModule(t, "cli-only")
	if len(files) != 2 || files["EmiCli"] == "" {
		t.Fatalf("cli-only is the registry and the runtime, got %v files", len(files))
	}
	if strings.Contains(files["DemoCli"], ".codable(") {
		t.Error("there are no types to read into")
	}
}
