package golang

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/torabian/emi/lib/core"
)

// The module of examples/binary-dto (shared with lib/c/c_binary_test.go).
const binaryTestModulePath = "../../examples/binary-dto/thermo.emi.yml"

func readBinaryTestModule(t *testing.T) (string, *core.Emi) {
	t.Helper()
	content, err := os.ReadFile(binaryTestModulePath)
	if err != nil {
		t.Fatal(err)
	}
	module, err := core.StringToEmi(string(content))
	if err != nil {
		t.Fatal(err)
	}
	return string(content), &module
}

// binaryGeneratedTest runs against the generated package: the exact bytes (shared with lib/c/c_binary_test.go),
// gin and net/http negotiation, and the generated client.
const binaryGeneratedTest = `package external

import (
	"bytes"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/torabian/emi/emigo"
)

// the same message the C test decodes (telemetryMessage in lib/c/c_binary_test.go): both targets agree on the bytes
const telemetryHex = "6d400000ac41000000000000d03ff9ffffff0000000000010000"

func sample() TelemetryDto {
	return TelemetryDto{
		Temperature: 21.5,
		Humidity:    emigo.NullableOf(0.25),
		Count:       -7,
		Uptime:      1 << 40,
		On:          true,
		Heater:      emigo.NullableOf(false),
		Fan:         true,
		Door:        true,
		Eco:         true,
	}
}

func TestTelemetryBytes(t *testing.T) {
	b, err := sample().MarshalEmiBinary()
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(b) != telemetryHex {
		t.Fatalf("bytes %x, want %s", b, telemetryHex)
	}
	var back TelemetryDto
	if err := back.UnmarshalEmiBinary(b); err != nil {
		t.Fatal(err)
	}
	want := sample()
	if back.Json() != want.Json() {
		t.Fatalf("round trip:\n%s\n%s", back.Json(), want.Json())
	}
	if back.Offset.IsSet() {
		t.Fatal("offset had no value, it must come back unset")
	}
	for n := 0; n < len(b); n++ {
		if err := back.UnmarshalEmiBinary(b[:n]); err == nil {
			t.Fatalf("a cut message of %d bytes was taken", n)
		}
	}
	if err := back.UnmarshalEmiBinary(append(b, 0)); err == nil {
		t.Fatal("a longer message was taken")
	}
}

// the same message the C test decodes (deviceMessage in lib/c/c_binary_test.go): strings and objects
const deviceHex = "0e2a000000000000005000000006626f696c65720000c03f01439a99999999194a400000000000003540"

func device() DeviceDto {
	return DeviceDto{
		Id:       42,
		Name:     "boiler",
		Online:   true,
		Reading:  DeviceDtoReading{Value: 1.5, Unit: "C"},
		Location: emigo.NullableOf(DeviceDtoLocation{Lat: 52.2, Lng: 21}),
		Battery:  emigo.NullableOf(80),
	}
}

func TestDeviceBytes(t *testing.T) {
	b, _ := device().MarshalEmiBinary()
	if hex.EncodeToString(b) != deviceHex {
		t.Fatalf("bytes %x, want %s", b, deviceHex)
	}
	var back DeviceDto
	if err := back.UnmarshalEmiBinary(b); err != nil {
		t.Fatal(err)
	}
	want := device()
	if back.Json() != want.Json() || back.Note.IsSet() {
		t.Fatalf("round trip:\n%s\n%s", back.Json(), want.Json())
	}
	for n := 0; n < len(b); n++ {
		if err := back.UnmarshalEmiBinary(b[:n]); err == nil {
			t.Fatalf("a cut message of %d bytes was taken", n)
		}
	}
	if err := back.UnmarshalEmiBinary(append(b, 0)); err == nil {
		t.Fatal("a longer message was taken")
	}

	// a set note, no location, a long (2 byte varint) unicode name
	d := device()
	d.Note = emigo.NullableOf("")
	d.Location.Reset()
	d.Name = strings.Repeat("żółw ", 40)
	b, _ = d.MarshalEmiBinary()
	var back2 DeviceDto
	if err := back2.UnmarshalEmiBinary(b); err != nil {
		t.Fatal(err)
	}
	if back2.Json() != d.Json() || !back2.Note.IsSet() || back2.Location.IsSet() {
		t.Fatalf("round trip:\n%s\n%s", back2.Json(), d.Json())
	}

	// LabelDto (a string and an object) has the encoding now; TaggedDto (an array) not, its meta object has
	var _ emigo.EmiBinaryMarshaler = LabelDto{}
	var _ emigo.EmiBinaryMarshaler = TaggedDtoMeta{}
	if _, ok := any(TaggedDto{}).(emigo.EmiBinaryMarshaler); ok {
		t.Fatal("TaggedDto has an array, it can not have the binary encoding")
	}
}

func TestRegisterBinary(t *testing.T) {
	mux := http.NewServeMux()
	RegisterActionHttp(mux, func(c RegisterActionRequest) (*RegisterActionResponse, error) {
		out := c.Body
		out.Name = c.Body.Name + "!"
		return (&RegisterActionResponse{}).WithIdeal(out), nil
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	h := http.Header{}
	h.Set("Content-Type", emigo.EmiBinaryContentType)
	h.Set("Accept", emigo.EmiBinaryContentType)
	res, err := RegisterActionCall(RegisterActionRequest{Body: device(), Headers: h}, &emigo.APIClient{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	got, ok := res.Payload.(DeviceDto)
	if !ok || got.Name != "boiler!" || got.Reading.Unit != "C" || got.Location.OrDefault(DeviceDtoLocation{}).Lat != 52.2 {
		t.Fatalf("client payload %#v", res.Payload)
	}
}

func TestGinBinary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetTargetActionGin(r, func(c SetTargetActionRequest) (*SetTargetActionResponse, error) {
		out := sample()
		out.Temperature = c.Body.Target
		out.Heater = c.Body.Boost
		return (&SetTargetActionResponse{}).WithIdeal(out), nil
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	body, _ := SetTargetActionReq{Target: 19.5, Boost: emigo.NullableOf(true)}.MarshalEmiBinary()
	req, _ := http.NewRequest("POST", srv.URL+"/target/a", bytes.NewReader(body))
	req.Header.Set("Content-Type", emigo.EmiBinaryContentType)
	req.Header.Set("Accept", emigo.EmiBinaryContentType)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != emigo.EmiBinaryContentType {
		t.Fatalf("status %d type %q body %q", resp.StatusCode, resp.Header.Get("Content-Type"), raw)
	}
	var got TelemetryDto
	if err := got.UnmarshalEmiBinary(raw); err != nil {
		t.Fatal(err)
	}
	if got.Temperature != 19.5 || !got.Heater.OrDefault(false) {
		t.Fatalf("got %s", got.Json())
	}

	// json in, json out still
	req, _ = http.NewRequest("POST", srv.URL+"/target/a", bytes.NewReader([]byte(` + "`" + `{"target":3}` + "`" + `)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = http.DefaultClient.Do(req)
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !bytes.Contains(raw, []byte(` + "`" + `"temperature":3` + "`" + `)) {
		t.Fatalf("json: %d %s", resp.StatusCode, raw)
	}

	// a damaged binary body is a 400
	req, _ = http.NewRequest("POST", srv.URL+"/target/a", bytes.NewReader([]byte{1, 2}))
	req.Header.Set("Content-Type", emigo.EmiBinaryContentType)
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("damaged body: %d", resp.StatusCode)
	}

	// the generated client: binary body by Content-Type, binary answer by Accept
	h := http.Header{}
	h.Set("Content-Type", emigo.EmiBinaryContentType)
	h.Set("Accept", emigo.EmiBinaryContentType)
	res, err := SetTargetActionCall(SetTargetActionRequest{
		Body:    SetTargetActionReq{Target: 7.25},
		Params:  SetTargetActionPathParameter{Zone: "a"},
		Headers: h,
	}, &emigo.APIClient{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := res.Payload.(TelemetryDto)
	if !ok || typed.Temperature != 7.25 || typed.Heater.IsSet() {
		t.Fatalf("client payload %#v", res.Payload)
	}
}

func TestBinaryUnsupported(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/tagged", func(c *gin.Context) {
		var body TaggedDto
		if err := emigo.BindGinRequestBody(c, &body); err != nil {
			emigo.RenderGinError(c, err)
			return
		}
		c.Status(204)
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/tagged", bytes.NewReader([]byte{0}))
	req.Header.Set("Content-Type", emigo.EmiBinaryContentType)
	r.ServeHTTP(w, req)
	if w.Code != 415 {
		t.Fatalf("tagged has an array: want 415, got %d %s", w.Code, w.Body.String())
	}
}

func TestNetHttpBinary(t *testing.T) {
	mux := http.NewServeMux()
	ReportActionHttp(mux, func(c ReportActionRequest) (*ReportActionResponse, error) {
		return (&ReportActionResponse{}).WithIdeal(ReportActionRes{Accepted: c.Body.On, Next: emigo.NullableOf(c.Body.Uptime + 1)}), nil
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	body, _ := sample().MarshalEmiBinary()
	req, _ := http.NewRequest("POST", srv.URL+"/report", bytes.NewReader(body))
	req.Header.Set("Content-Type", emigo.EmiBinaryContentType)
	req.Header.Set("Accept", "application/x-emi-binary, application/json;q=0.5")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var got ReportActionRes
	if err := got.UnmarshalEmiBinary(raw); err != nil {
		t.Fatalf("%v (%d %q)", err, resp.StatusCode, raw)
	}
	if !got.Accepted || got.Next.OrDefault(0) != 1<<40+1 {
		t.Fatalf("got %s", got.Json())
	}
}
`

// TestBinaryGenerated generates the module of examples/binary-dto into a folder of this go module (so emigo resolves to this
// checkout), and runs binaryGeneratedTest against it with go test.
func TestBinaryGenerated(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test on generated code")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go toolchain")
	}
	content, module := readBinaryTestModule(t)
	ctx := core.MicroGenContext{Content: content, Flags: map[string]string{}, Path: "thermo.emi.yml"}
	files, err := GoModuleFull(module, ctx)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("../..", "zz-binary-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	for _, f := range files {
		full := filepath.Join(dir, f.Location, f.Name+f.Extension)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.ActualScript), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "binary_test.go"), []byte(binaryGeneratedTest), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(goBin, "test", "-count=1", ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated binary test failed:\n%s", out)
	}
}

// TestBinaryNoBinaryTag: no-binary leaves the methods out, and dtos with an array never get them.
func TestBinaryNoBinaryTag(t *testing.T) {
	content, module := readBinaryTestModule(t)
	for _, tags := range []string{"", "no-binary"} {
		files, err := GoModuleFull(module, core.MicroGenContext{Content: content, Flags: map[string]string{}, Tags: tags})
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			has := strings.Contains(f.ActualScript, "func (x TelemetryDto) AppendEmiBinary")
			if f.Name == "TelemetryDto" && has == (tags == "no-binary") {
				t.Errorf("tags %q: TelemetryDto binary methods present=%v", tags, has)
			}
			if f.Name == "TaggedDto" && strings.Contains(f.ActualScript, "func (x TaggedDto) AppendEmiBinary") {
				t.Error("TaggedDto has an array, it can not have the binary encoding")
			}
			if f.Name == "DeviceDto" && strings.Contains(f.ActualScript, "func (x DeviceDto) AppendEmiBinary") == (tags == "no-binary") {
				t.Errorf("tags %q: DeviceDto binary methods wrong", tags)
			}
		}
	}
}
