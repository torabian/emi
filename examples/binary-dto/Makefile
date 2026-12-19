# Generates the C and Go code from thermo.emi.yml and runs the json vs binary benchmark of the C side.
# Needs `emi` on PATH, or: make bench EMI="go run ../../cmd/emi"
.PHONY: gen bench clean
EMI ?= emi
CFLAGS ?= -O2

gen:
	$(EMI) c  --path ./thermo.emi.yml --output ./c
	$(EMI) go --path ./thermo.emi.yml --output ./go

bench: gen
	$(CC) -std=c99 -D_POSIX_C_SOURCE=200809L $(CFLAGS) -Wall -Wextra -I c bench.c c/cjson/cJSON.c -lm -o bench
	./bench

clean:
	rm -rf c go bench
