/* 1000 encodes (and decodes) of TelemetryDto, json (cJSON) against the emi binary encoding: time, bytes on the
 * wire and heap allocations. Build with `make bench` (generates ./emi first). */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include "telemetry_dto.h"

#ifndef ITERATIONS
#define ITERATIONS 1000
#endif
#ifndef ROUNDS
#define ROUNDS 7    /* the best of ROUNDS measurements */
#endif
#ifndef REPEAT
#define REPEAT 200  /* each measurement runs the ITERATIONS loop REPEAT times (a clock ticks in microseconds on some
                     * hosts: 1000 binary encodes alone are shorter than a tick); the result is per ITERATIONS */
#endif

/* every cJSON allocation is counted: how many, how many bytes in all, and the most held at once (the peak, which is
 * the memory an encode or a decode needs) */
static size_t g_allocs, g_alloc_bytes, g_live, g_peak;
typedef union { size_t n; long double ld; void* p; long long ll; } AllocHeader; /* aligned for any value (c99 has no max_align_t) */
static void* counting_malloc(size_t n) {
    AllocHeader* h = (AllocHeader*) malloc(sizeof(AllocHeader) + n);
    if (!h) return NULL;
    h->n = n;
    g_allocs++; g_alloc_bytes += n; g_live += n;
    if (g_live > g_peak) g_peak = g_live;
    return h + 1;
}
static void counting_free(void* p) {
    if (!p) return;
    AllocHeader* h = (AllocHeader*) p - 1;
    g_live -= h->n;
    free(h);
}

static double now_ns(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (double) ts.tv_sec * 1e9 + (double) ts.tv_nsec;
}

static volatile size_t g_sink; /* keeps the loops from being optimized away */
/* every encoder writes its whole output and every decoder its whole struct into these (global, so the compiler
 * has to produce every byte and every field: none of it is dead) */
static uint8_t g_out[ITERATIONS][TelemetryDto_EMI_BINARY_MAX];
static TelemetryDto g_decoded[ITERATIONS];
/* ESCAPE(p): the compiler has to assume the memory at p is read right here, so every encode and every decode is
 * really done (an output overwritten by the next repeat would otherwise be dead and dropped). The same trick as
 * benchmark::DoNotOptimize; it costs nothing at run time. */
#if defined(__GNUC__) || defined(__clang__)
#define ESCAPE(p) __asm__ __volatile__("" : : "r"(p) : "memory")
#else
#define ESCAPE(p) ((void) (p))
#endif
/* the timed loops run REPEAT times over the items; each repeat starts at another item ((i + r) % ITERATIONS), so a
 * repeat never does the same work as the one before and can not be folded away */

static void fill(TelemetryDto* t, int i) {
    t->temperature = 21.5f + (float) (i % 7);
    t->humidity = 0.25 + i * 0.001;
    t->count = -7 * i;
    t->uptime = ((int64_t) 1 << 40) + i;
    t->offset = i;
    t->on = i & 1; t->heater = i & 2; t->fan = i & 4; t->door = i & 8; t->window = i & 16;
    t->alarm = i & 32; t->light = i & 64; t->pump = i & 128; t->valve = i & 256; t->eco = i & 512;
}

typedef struct { double ns; size_t allocs, alloc_bytes, wire, peak; } Result;

static void report(const char* what, Result r) {
    printf("%-15s %11.0f ns per %d %7.1f ns/op %8zu allocs %10zu bytes allocated %6zu peak heap bytes %4zu bytes on the wire\n",
           what, r.ns, ITERATIONS, r.ns / ITERATIONS, r.allocs, r.alloc_bytes, r.peak, r.wire);
}

/* With an argument (json-encode, binary-encode, json-decode, binary-decode, or setup for none) only that loop runs
 * and nothing is printed: for measuring one of them from outside, e.g. with /usr/bin/time -l (instructions, cycles,
 * peak memory) minus a run of setup. */
int main(int argc, char** argv) {
    const char* only = argc > 1 ? argv[1] : NULL;
#define RUN(name) (!only || strcmp(only, name) == 0)
    cJSON_Hooks hooks = {counting_malloc, counting_free};
    cJSON_InitHooks(&hooks);

    static TelemetryDto items[ITERATIONS];
    for (int i = 0; i < ITERATIONS; i++) { TelemetryDto_init(&items[i]); fill(&items[i], i); }

    /* the wire forms, made once, for the decoders */
    static char* json_text[ITERATIONS];
    static uint8_t bin[ITERATIONS][TelemetryDto_EMI_BINARY_MAX];
    size_t json_wire = 0;
    for (int i = 0; i < ITERATIONS; i++) {
        cJSON* j = TelemetryDto_to_json(&items[i]);
        json_text[i] = cJSON_PrintUnformatted(j);
        json_wire += strlen(json_text[i]);
        cJSON_Delete(j);
        TelemetryDto_to_binary(&items[i], bin[i], sizeof(bin[i]));
    }

    Result je = {1e30, 0, 0, json_wire / ITERATIONS, 0}, be = {1e30, 0, 0, TelemetryDto_EMI_BINARY_MAX, 0};
    Result jd = {1e30, 0, 0, json_wire / ITERATIONS, 0}, bd = {1e30, 0, 0, TelemetryDto_EMI_BINARY_MAX, 0};
    double t0, t1;
    for (int round = 0; round < ROUNDS; round++) {
        /* json encode: struct -> cJSON tree -> text */
        if (RUN("json-encode")) {
        g_allocs = g_alloc_bytes = 0; g_peak = g_live;
        t0 = now_ns();
        for (int r = 0; r < REPEAT; r++)
        for (int i = 0; i < ITERATIONS; i++) {
            cJSON* j = TelemetryDto_to_json(&items[(i + r) % ITERATIONS]);
            char* s = cJSON_PrintUnformatted(j);
            ESCAPE(s);
            cJSON_free(s);
            cJSON_Delete(j);
        }
        t1 = now_ns();
        if ((t1 - t0) / REPEAT < je.ns) { je.ns = (t1 - t0) / REPEAT; je.allocs = g_allocs / REPEAT; je.alloc_bytes = g_alloc_bytes / REPEAT; je.peak = g_peak - g_live; }
        }

        /* binary encode: struct -> bytes, into a buffer on the stack */
        if (RUN("binary-encode")) {
        g_allocs = g_alloc_bytes = 0; g_peak = g_live;
        t0 = now_ns();
        for (int r = 0; r < REPEAT; r++)
        for (int i = 0; i < ITERATIONS; i++) {
            g_sink += TelemetryDto_to_binary(&items[(i + r) % ITERATIONS], g_out[i], sizeof(g_out[i]));
            ESCAPE(g_out[i]);
        }
        t1 = now_ns();
        if ((t1 - t0) / REPEAT < be.ns) { be.ns = (t1 - t0) / REPEAT; be.allocs = g_allocs / REPEAT; be.alloc_bytes = g_alloc_bytes / REPEAT; be.peak = g_peak - g_live; }
        }

        /* json decode: text -> cJSON tree -> struct */
        if (RUN("json-decode")) {
        g_allocs = g_alloc_bytes = 0; g_peak = g_live;
        t0 = now_ns();
        for (int r = 0; r < REPEAT; r++)
        for (int i = 0; i < ITERATIONS; i++) {
            TelemetryDto_init(&g_decoded[i]);
            cJSON* j = cJSON_Parse(json_text[(i + r) % ITERATIONS]);
            TelemetryDto_from_json_into(&g_decoded[i], j);
            cJSON_Delete(j);
            ESCAPE(&g_decoded[i]);
        }
        t1 = now_ns();
        if ((t1 - t0) / REPEAT < jd.ns) { jd.ns = (t1 - t0) / REPEAT; jd.allocs = g_allocs / REPEAT; jd.alloc_bytes = g_alloc_bytes / REPEAT; jd.peak = g_peak - g_live; }
        }

        /* binary decode: bytes -> struct */
        if (RUN("binary-decode")) {
        g_allocs = g_alloc_bytes = 0; g_peak = g_live;
        t0 = now_ns();
        for (int r = 0; r < REPEAT; r++)
        for (int i = 0; i < ITERATIONS; i++) {
            TelemetryDto_init(&g_decoded[i]);
            g_sink += TelemetryDto_from_binary(&g_decoded[i], bin[(i + r) % ITERATIONS], sizeof(bin[0]));
            ESCAPE(&g_decoded[i]);
        }
        t1 = now_ns();
        if ((t1 - t0) / REPEAT < bd.ns) { bd.ns = (t1 - t0) / REPEAT; bd.allocs = g_allocs / REPEAT; bd.alloc_bytes = g_alloc_bytes / REPEAT; bd.peak = g_peak - g_live; }
        }
    }

    if (only) return 0;
    printf("%d x TelemetryDto (5 numbers, 10 bools); time: best of %d runs, each the mean of %d loops\n", ITERATIONS, ROUNDS, REPEAT);
    report("json encode", je);
    report("binary encode", be);
    report("json decode", jd);
    report("binary decode", bd);
    printf("encode: binary %.1fx faster, decode: %.1fx faster, wire: %zu vs %zu bytes\n", je.ns / be.ns, jd.ns / bd.ns,
           be.wire, je.wire);

    /* the same values either way */
    for (int i = 0; i < ITERATIONS; i++) {
        TelemetryDto a, b;
        TelemetryDto_init(&a); TelemetryDto_init(&b);
        cJSON* j = cJSON_Parse(json_text[i]);
        TelemetryDto_from_json_into(&a, j);
        cJSON_Delete(j);
        TelemetryDto_from_binary(&b, bin[i], sizeof(bin[i]));
        if (a.count != b.count || a.uptime != b.uptime || a.temperature != b.temperature || a.eco != b.eco || a.valve != b.valve) {
            printf("MISMATCH at %d\n", i);
            return 1;
        }
        cJSON_free(json_text[i]);
    }
    return 0;
}
