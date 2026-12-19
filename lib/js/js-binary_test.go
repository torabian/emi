package js

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/torabian/emi/lib/core"
)

// The module of examples/binary-dto, shared with lib/c/c_binary_test.go and lib/golang/go-binary_test.go.
const binaryExampleYml = "../../examples/binary-dto/thermo.emi.yml"

func readBinaryExample(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(binaryExampleYml)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestJsBinaryGenerated: which classes get the encoding, the fetch option, and the no-binary tag.
func TestJsBinaryGenerated(t *testing.T) {
	yml := readBinaryExample(t)
	for _, tags := range []string{"typescript", ""} {
		files := jsFilesOf(t, tags, yml)
		ext := ".js"
		if tags == "typescript" {
			ext = ".ts"
		}
		for _, name := range []string{"DeviceDto", "LabelDto", "TelemetryDto", "ReportAction", "SetTargetAction"} {
			if !strings.Contains(files[name+ext], "toBinary()") || !strings.Contains(files[name+ext], "static fromBinary(") {
				t.Errorf("%q: %s has no binary methods", tags, name)
			}
		}
		tagged := files["TaggedDto"+ext]
		if strings.Count(tagged, "static fromBinary(") != 1 || !strings.Contains(tagged, "TaggedDto.Meta.readEmiBinary(r)") {
			t.Errorf("%q: only the meta object of TaggedDto (an array) has the encoding:\n%s", tags, tagged)
		}
		register := files["RegisterAction"+ext]
		if !strings.Contains(register, "init = withEmiBinary(init)") || !strings.Contains(register, "DeviceDto,\n") {
			t.Errorf("%q: RegisterAction.Fetch has no binary option:\n%s", tags, register)
		}
	}
	for name, src := range jsFilesOf(t, "typescript,no-binary", yml) {
		if strings.Contains(name, "emiBinary") || strings.Contains(name, "fetchx") {
			continue // the sdk files are the same with or without the tag
		}
		if strings.Contains(src, "toBinary") || strings.Contains(src, "withEmiBinary") {
			t.Errorf("no-binary: %s still has the binary encoding", name)
		}
	}
}

const jsBinaryVectors = `
import { DeviceDto } from "./DeviceDto.js";
import { TelemetryDto } from "./TelemetryDto.js";
import { EmiBinaryError } from "./sdk/common/emiBinary.js";
const hex = (b) => Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
const fail = (what) => { console.log("FAILED " + what); process.exit(1); };
const t = TelemetryDto.with({ temperature: 21.5, humidity: 0.25, count: -7, uptime: 2 ** 40, on: true, heater: false, fan: true, door: true, eco: true });
if (hex(t.toBinary()) !== "6d400000ac41000000000000d03ff9ffffff0000000000010000") fail("telemetry " + hex(t.toBinary()));
const tb = TelemetryDto.fromBinary(t.toBinary());
if (tb.offset !== undefined || tb.heater !== false || tb.uptime !== 2 ** 40 || tb.count !== -7) fail("telemetry back " + tb);
const d = DeviceDto.with({ id: 42, name: "boiler", online: true, reading: { value: 1.5, unit: "C" }, location: { lat: 52.2, lng: 21 }, battery: 80 });
const bytes = d.toBinary();
if (hex(bytes) !== "0e2a000000000000005000000006626f696c65720000c03f01439a99999999194a400000000000003540") fail("device " + hex(bytes));
const db = DeviceDto.fromBinary(bytes);
if (db.name !== "boiler" || db.note !== undefined || db.reading.unit !== "C" || db.location.lat !== 52.2 || !(db.reading instanceof DeviceDto.Reading)) fail("device back " + db);
for (let n = 0; n < bytes.length; n++) {
  try { DeviceDto.fromBinary(bytes.subarray(0, n)); fail("cut " + n); } catch (e) { if (!(e instanceof EmiBinaryError)) fail("cut " + n + ": " + e); }
}
const long = DeviceDto.with({ name: "żółw ".repeat(40), note: "", reading: {} });
const lb = DeviceDto.fromBinary(long.toBinary());
if (lb.name !== long.name || lb.note !== "" || lb.location !== undefined) fail("long " + lb);
console.log("ok");
`

// TestJsBinaryVectors runs the generated plain js (with the sdk) in node: the bytes the Go and C tests use.
func TestJsBinaryVectors(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	yml := readBinaryExample(t)
	module, err := core.StringToEmi(yml)
	if err != nil {
		t.Fatal(err)
	}
	files, err := JsModuleFullVirtualFiles(&module, core.MicroGenContext{Tags: "include-ext"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range files {
		full := filepath.Join(dir, f.Location, f.Name+f.Extension)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.ActualScript), 0644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"type":"module"}`), 0644)
	_ = os.WriteFile(filepath.Join(dir, "vectors.mjs"), []byte(jsBinaryVectors), 0644)
	cmd := exec.Command(node, "vectors.mjs")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "ok" {
		t.Fatalf("%v\n%s", err, out)
	}
}
