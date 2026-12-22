package c

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/torabian/emi/lib/core"
)

// The module of examples/binary-dto: TelemetryDto (numbers and bools), DeviceDto and LabelDto (strings and
// objects), TaggedDto (an array: no binary encoding, its nested meta object has one) and actions using them.
const binaryExampleYml = "../../examples/binary-dto/thermo.emi.yml"

// generateC writes the C files of the yml at path, generated with tags, into a new temp dir.
func generateC(t *testing.T, path, tags string) (dir string, generated map[string]string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	module, err := core.StringToEmi(string(content))
	if err != nil {
		t.Fatal(err)
	}
	files, err := CModuleFullVirtualFiles(&module, core.MicroGenContext{Content: string(content), Flags: map[string]string{}, Tags: tags})
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	generated = map[string]string{}
	for _, f := range files {
		full := filepath.Join(dir, f.Location, f.Name+f.Extension)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.ActualScript), 0644); err != nil {
			t.Fatal(err)
		}
		generated[f.Name+f.Extension] = f.ActualScript
	}
	return dir, generated
}

func compileC(t *testing.T, dir, main string, extra ...string) string {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler available")
	}
	if err := os.WriteFile(filepath.Join(dir, "main.c"), []byte(main), 0644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "prog")
	args := append([]string{"-std=c99", "-D_POSIX_C_SOURCE=200809L", "-D_DARWIN_C_SOURCE", "-Wall", "-Wextra", "-g",
		"-I", dir, filepath.Join(dir, "main.c"), filepath.Join(dir, "cjson", "cJSON.c"), "-o", bin}, extra...)
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("generated C failed to compile:\n%s", out)
	}
	return bin
}

// A TelemetryDto message as the Go target writes it (see lib/golang/go-binary_test.go for the same bytes of the
// smaller dto): temperature 21.5, humidity 0.25, count -7, uptime 1<<40, offset without a value, on, heater set to
// false, fan, door, eco; pump and valve without a value.
func telemetryMessage() []byte {
	// bits: humidity has 0, offset has 1, on 2, heater has 3, heater 4, fan 5, door 6, window 7, alarm 8, light 9,
	// pump has 10, pump 11, valve has 12, valve 13, eco 14
	bits := uint16(1<<0 | 1<<2 | 1<<3 | 1<<5 | 1<<6 | 1<<14)
	b := []byte{byte(bits), byte(bits >> 8)}
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(21.5))
	b = binary.LittleEndian.AppendUint64(b, math.Float64bits(0.25))
	count := int32(-7)
	b = binary.LittleEndian.AppendUint32(b, uint32(count))
	b = binary.LittleEndian.AppendUint64(b, 1<<40)
	return b
}

// The DeviceDto message the Go target writes (deviceHex in lib/golang/go-binary_test.go): id 42, name "boiler", no
// note, online, reading {1.5, "C"}, location {52.2, 21}, battery 80.
const deviceMessageHex = "0e2a000000000000005000000006626f696c65720000c03f01439a99999999194a400000000000003540"

func cBytes(b []byte) string {
	parts := make([]string, len(b))
	for i, c := range b {
		parts[i] = "0x" + hex.EncodeToString([]byte{c})
	}
	return strings.Join(parts, ", ")
}

const binaryCodecMain = `
#include <stdio.h>
#include <string.h>
#include "telemetry_dto.h"
#include "label_dto.h"
#include "device_dto.h"
#include "tagged_dto.h"

#define CHECK(cond) do { if (!(cond)) { printf("FAILED line %d: %s\n", __LINE__, #cond); return 1; } } while (0)

#ifdef TaggedDto_EMI_BINARY
#error "TaggedDto has an array, it can not have the binary encoding"
#endif
#ifndef TaggedDtoMeta_EMI_BINARY
#error "the meta object of TaggedDto is made of numbers, it has the binary encoding"
#endif
#if !defined(LabelDto_EMI_BINARY) || defined(LabelDto_EMI_BINARY_MAX) || !defined(LabelDtoPos_EMI_BINARY_MAX)
#error "LabelDto (a string and an object) has the encoding with no max size, its pos object has a max size"
#endif

static const uint8_t from_go[] = { MESSAGE };
static const uint8_t device_from_go[] = { DEVICE };

static int device(void) {
    DeviceDto d;
    DeviceDto_init(&d);
    CHECK(DeviceDto_from_binary(&d, device_from_go, sizeof(device_from_go)) == sizeof(device_from_go));
    CHECK(d.id == 42 && strcmp(d.name, "boiler") == 0 && d.note == NULL && d.online && d.battery == 80);
    CHECK(d.reading && d.reading->value == 1.5f && strcmp(d.reading->unit, "C") == 0);
    CHECK(d.location && d.location->lat == 52.2 && d.location->lng == 21.0);
    for (size_t n = 0; n < sizeof(device_from_go); n++) {
        DeviceDto cut;
        DeviceDto_init(&cut);
        CHECK(DeviceDto_from_binary(&cut, device_from_go, n) == 0);
        DeviceDto_free_fields(&cut);
    }
    /* C writes the same bytes */
    uint8_t buf[128];
    CHECK(DeviceDto_binary_size(&d) == sizeof(device_from_go));
    CHECK(DeviceDto_to_binary(&d, buf, sizeof(device_from_go) - 1) == 0);
    CHECK(DeviceDto_to_binary(&d, buf, sizeof(buf)) == sizeof(device_from_go));
    CHECK(memcmp(buf, device_from_go, sizeof(device_from_go)) == 0);

    /* a note, no location, a NULL reading (written as a zeroed one) and a name over 127 bytes (a 2 byte length) */
    d.note = strdup("");
    DeviceDtoLocation_free(d.location); d.location = NULL;
    DeviceDtoReading_free(d.reading); d.reading = NULL;
    free(d.name); d.name = (char*) malloc(201); memset(d.name, 'x', 200); d.name[200] = 0;
    size_t n = DeviceDto_to_binary(&d, buf, sizeof(buf));
    CHECK(n == 0);
    uint8_t big[512];
    n = DeviceDto_to_binary(&d, big, sizeof(big));
    CHECK(n == DeviceDto_binary_size(&d) && n > 200);
    DeviceDto back;
    DeviceDto_init(&back);
    CHECK(DeviceDto_from_binary(&back, big, n) == n);
    CHECK(strlen(back.name) == 200 && back.note && back.note[0] == 0 && back.location == NULL);
    CHECK(back.reading && back.reading->value == 0 && strcmp(back.reading->unit, "") == 0);
    DeviceDto_free_fields(&back);
    DeviceDto_free_fields(&d);
    return 0;
}

int main(void) {
    TelemetryDto t;
    TelemetryDto_init(&t);
    /* a message of another sender: nullable numbers without a value take no bytes */
    CHECK(TelemetryDto_from_binary(&t, from_go, sizeof(from_go)) == sizeof(from_go));
    CHECK(t.temperature == 21.5f && t.humidity == 0.25 && t.count == -7 && t.uptime == ((int64_t) 1 << 40));
    CHECK(t.offset == 0 && t.on && !t.heater && t.fan && t.door && !t.window && !t.alarm && !t.light);
    CHECK(!t.pump && !t.valve && t.eco);
    for (size_t n = 0; n < sizeof(from_go); n++) {
        TelemetryDto cut;
        TelemetryDto_init(&cut);
        CHECK(TelemetryDto_from_binary(&cut, from_go, n) == 0);
    }

    /* C writes every field (it has no null numbers): always the max size, and it reads back the same */
    uint8_t buf[TelemetryDto_EMI_BINARY_MAX];
    CHECK(TelemetryDto_to_binary(&t, buf, sizeof(buf) - 1) == 0);
    t.offset = -3; t.pump = true;
    CHECK(TelemetryDto_to_binary(&t, buf, sizeof(buf)) == TelemetryDto_EMI_BINARY_MAX);
    TelemetryDto back;
    TelemetryDto_init(&back);
    CHECK(TelemetryDto_from_binary(&back, buf, sizeof(buf)) == sizeof(buf));
    CHECK(back.offset == -3 && back.pump && !back.valve && back.eco && back.uptime == t.uptime && back.humidity == t.humidity && back.count == -7);
    printf("max %d bytes\n", TelemetryDto_EMI_BINARY_MAX);
    return device();
}
`

func TestCBinaryCodec(t *testing.T) {
	dir, generated := generateC(t, binaryExampleYml, "")
	msg := telemetryMessage()
	main := strings.Replace(binaryCodecMain, "MESSAGE", cBytes(msg), 1)
	device, _ := hex.DecodeString(deviceMessageHex)
	main = strings.Replace(main, "DEVICE", cBytes(device), 1)
	bin := compileC(t, dir, main, "-Werror", "-fsanitize=address,undefined", "-fno-sanitize-recover=undefined", "-lm")
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// 2 bit bytes + float32 + float64 + int + int64 + int32
	if !strings.Contains(string(out), "max 30 bytes") {
		t.Errorf("unexpected max size: %s", out)
	}

	for name, src := range generated {
		if name == "tagged_dto.h" && strings.Contains(src, "TaggedDto_to_binary") {
			t.Errorf("TaggedDto must not have binary functions")
		}
	}
	_, generated = generateC(t, binaryExampleYml, "no-binary")
	for name, src := range generated {
		if strings.HasSuffix(name, ".h") && strings.Contains(src, "_to_binary") {
			t.Errorf("no-binary: %s still has binary functions", name)
		}
	}
}

const binaryServerMain = `
#include <stdio.h>
#include "report_action.h"
#include "set_target_action.h"
#include "register_action.h"

static DeviceDto* on_register(const RegisterActionCall* c, int* status) {
    (void) status;
    DeviceDto* d = DeviceDto_new();
    d->id = c->body->id + 1;
    free(d->name);
    d->name = (char*) malloc(strlen(c->body->name) + 2);
    sprintf(d->name, "%s!", c->body->name);
    d->online = c->body->online;
    free(d->reading->unit);
    d->reading->unit = strdup(c->body->reading->unit);
    d->reading->value = c->body->reading->value;
    if (c->body->location) { d->location = DeviceDtoLocation_new(); *d->location = *c->body->location; }
    return d;
}
static ReportActionResponse* on_report(const ReportActionCall* c, int* status) {
    (void) status;
    ReportActionResponse* r = ReportActionResponse_new();
    r->accepted = c->body->on && c->body->temperature == 21.5f;
    r->next = c->body->uptime + 1;
    return r;
}
static TelemetryDto* on_target(const SetTargetActionCall* c, int* status) {
    (void) status;
    TelemetryDto* t = TelemetryDto_new();
    t->temperature = c->body->target;
    t->heater = c->body->boost;
    t->count = (int32_t) strlen(c->path->zone);
    return t;
}
int main(int argc, char** argv) {
    (void) argc;
    struct mg_mgr mgr; mg_mgr_init(&mgr);
    EmiHttpdRouter router; emihttpd_router_init(&router, &mgr);
    report_action_register(&router, on_report, NULL);
    set_target_action_register(&router, on_target, NULL);
    register_action_register(&router, on_register, NULL);
    if (!emihttpd_listen(&router, argv[1])) return 1;
    printf("ready\n"); fflush(stdout);
    for (;;) mg_mgr_poll(&mgr, 20);
}
`

const binaryClientMain = `
#include <stdio.h>
#include "report_action.h"
#include "set_target_action.h"
#include "register_action.h"

int main(int argc, char** argv) {
    (void) argc;
    FetchxContext ctx = {0};
    ctx.base_url = argv[1];

    TelemetryDto t;
    TelemetryDto_init(&t);
    t.temperature = 21.5f; t.on = true; t.uptime = 41;
    FetchxResponse resp;
    ReportActionResponse* r = report_action_binary(&ctx, &t, &resp);
    printf("report binary=%d accepted=%d next=%lld\n", resp.is_binary, r ? r->accepted : -1, r ? (long long) r->next : -1LL);
    ReportActionResponse_free(r);
    FetchxResponse_free(&resp);

    SetTargetActionPathParameters path;
    SetTargetActionPathParameters_init(&path);
    free(path.zone);
    path.zone = strdup("kitchen");
    SetTargetActionRequest req;
    SetTargetActionRequest_init(&req);
    req.target = 19.25f; req.boost = true;
    TelemetryDto* out = set_target_action_binary(&ctx, &path, &req, &resp);
    printf("target binary=%d temperature=%.2f heater=%d count=%d\n", resp.is_binary, out ? out->temperature : -1.0, out ? out->heater : -1, out ? out->count : -1);
    TelemetryDto_free(out);
    FetchxResponse_free(&resp);

    /* the json function still talks json to the same server */
    out = set_target_action(&ctx, &path, &req, &resp);
    printf("json binary=%d temperature=%.2f\n", resp.is_binary, out ? out->temperature : -1.0);
    TelemetryDto_free(out);
    FetchxResponse_free(&resp);
    SetTargetActionPathParameters_free_fields(&path);

    DeviceDto d;
    DeviceDto_init(&d);
    d.id = 9; free(d.name); d.name = strdup("pompa ciepła"); d.online = true;
    d.reading->value = 2.5f; free(d.reading->unit); d.reading->unit = strdup("kW");
    DeviceDto* got = register_action_binary(&ctx, &d, &resp);
    printf("register binary=%d id=%lld name=%s unit=%s value=%.1f location=%d note=%d\n", resp.is_binary,
        got ? (long long) got->id : -1LL, got ? got->name : "-", got ? got->reading->unit : "-",
        got ? got->reading->value : -1.0, got ? got->location != NULL : -1, got ? got->note != NULL : -1);
    DeviceDto_free(got);
    FetchxResponse_free(&resp);
    DeviceDto_free_fields(&d);
    return 0;
}
`

// TestCBinaryMongoose serves the actions with --tags mongoose-server and talks to them binary and json: from Go
// with raw requests, and from the generated C client (its _binary functions, over libcurl).
func TestCBinaryMongoose(t *testing.T) {
	mg := os.Getenv("MONGOOSE_DIR")
	if mg == "" {
		t.Skip("set MONGOOSE_DIR to a directory with mongoose.c/mongoose.h to run")
	}
	dir, _ := generateC(t, binaryExampleYml, string(MongooseServer))
	srv := compileC(t, dir, binaryServerMain, "-I", mg, filepath.Join(mg, "mongoose.c"), "-lm", "-lpthread")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	cmd := exec.Command(srv, "http://"+addr)
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	lines := bufio.NewScanner(stdout)
	for lines.Scan() && lines.Text() != "ready" {
	}
	go func() {
		for lines.Scan() {
		}
	}()

	do := func(path string, body []byte, contentType, accept string) (int, []byte, string) {
		req, _ := http.NewRequest("POST", "http://"+addr+path, bytes.NewReader(body))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b, resp.Header.Get("Content-Type")
	}

	// binary in, binary out: accepted (bit 0 of 1 bit byte; next has a value: bit 1), next = uptime + 1
	code, body, ctype := do("/report", telemetryMessage(), core.EmiBinaryContentType, core.EmiBinaryContentType)
	want := append([]byte{0x03}, binary.LittleEndian.AppendUint64(nil, 1<<40+1)...)
	if code != 200 || ctype != core.EmiBinaryContentType || !bytes.Equal(body, want) {
		t.Errorf("binary report: %d %q %x, want %x", code, ctype, body, want)
	}
	// binary in, json out
	code, body, ctype = do("/report", telemetryMessage(), core.EmiBinaryContentType, "")
	if code != 200 || ctype != "application/json" || !strings.Contains(string(body), `"accepted":true`) {
		t.Errorf("binary in, json out: %d %q %s", code, ctype, body)
	}
	// json in, binary out
	code, body, _ = do("/report", []byte(`{"temperature":21.5,"on":true,"uptime":5}`), "application/json", core.EmiBinaryContentType)
	if code != 200 || !bytes.Equal(body, append([]byte{0x03}, binary.LittleEndian.AppendUint64(nil, 6)...)) {
		t.Errorf("json in, binary out: %d %x", code, body)
	}
	// a message cut short is refused
	if code, _, _ = do("/report", telemetryMessage()[:5], core.EmiBinaryContentType, ""); code != 400 {
		t.Errorf("a cut message: %d", code)
	}

	// strings and objects: the shared device message in, binary out (id+1, name+"!", no battery: C writes 0)
	device, _ := hex.DecodeString(deviceMessageHex)
	code, body, ctype = do("/devices", device, core.EmiBinaryContentType, core.EmiBinaryContentType)
	if code != 200 || ctype != core.EmiBinaryContentType || !bytes.Contains(body, []byte("\x07boiler!")) {
		t.Errorf("binary register: %d %q %x", code, ctype, body)
	}
	if code, _, _ = do("/devices", device[:len(device)-3], core.EmiBinaryContentType, ""); code != 400 {
		t.Errorf("a cut device message: %d", code)
	}

	cdir, _ := generateC(t, binaryExampleYml, "")
	client := compileC(t, cdir, binaryClientMain, "-lcurl", "-lm")
	out, err := exec.Command(client, "http://"+addr).CombinedOutput()
	if err != nil {
		t.Fatalf("client: %v\n%s", err, out)
	}
	for _, line := range []string{
		"report binary=1 accepted=1 next=42",
		"target binary=1 temperature=19.25 heater=1 count=7",
		"json binary=0 temperature=19.25",
		"register binary=1 id=10 name=pompa ciepła! unit=kW value=2.5 location=0 note=0",
	} {
		if !strings.Contains(string(out), line) {
			t.Errorf("client output misses %q:\n%s", line, out)
		}
	}
}

// TestCBinaryBenchmark runs examples/binary-dto/bench.c: 1000 encodes and decodes of TelemetryDto, json against
// binary (go test -v -run TestCBinaryBenchmark ./lib/c to see the numbers).
func TestCBinaryBenchmark(t *testing.T) {
	if testing.Short() {
		t.Skip("benchmark")
	}
	dir, _ := generateC(t, binaryExampleYml, "")
	main, err := os.ReadFile("../../examples/binary-dto/bench.c")
	if err != nil {
		t.Fatal(err)
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler available")
	}
	if err := os.WriteFile(filepath.Join(dir, "bench.c"), main, 0644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "bench")
	if out, err := exec.Command(cc, "-std=c99", "-D_POSIX_C_SOURCE=200809L", "-O2", "-Wall", "-Wextra", "-Werror", "-I", dir,
		filepath.Join(dir, "bench.c"), filepath.Join(dir, "cjson", "cJSON.c"), "-lm", "-o", bin).CombinedOutput(); err != nil {
		t.Fatalf("bench failed to compile:\n%s", out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Logf("\n%s", out)
}
