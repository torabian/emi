# Compiles docs/latex/*.tex (the Emi Compiler documentation) into
# docs/latex/main.pdf (light) and docs/latex/dark.pdf (dark). Requires
# tectonic on PATH (`brew install tectonic` or see
# https://tectonic-typesetting.github.io). Tectonic fetches any needed
# LaTeX packages on demand, so no separate TeX distribution or package
# install is required.
# Both palettes share one body (docs/latex/main-body.tex); main.tex and
# dark.tex are thin wrappers that pick light/dark before including it.
# Re-run after editing any file under docs/latex/sections/ or main-body.tex.
docs-pdf: docs-pdf-light docs-pdf-dark

# Light-palette PDF only.
docs-pdf-light:
	cd docs/latex && tectonic main.tex

# Dark-palette PDF only.
docs-pdf-dark:
	cd docs/latex && tectonic dark.tex

# Removes LaTeX build artifacts (keeps main.pdf / dark.pdf).
docs-pdf-clean:
	cd docs/latex && rm -f main.aux main.log main.out main.toc dark.aux dark.log dark.out dark.toc

# The json schemas editors autocomplete from, generated from the Go types (field features included).
spec:
	go run ./cmd/emi spec --output .vscode/
	go run ./cmd/emi spec --output ./playground/public/

build:
	make build-js-sdks && \
	make build-envelopes && \
	go build -ldflags "-s -w" -o ./emi ./cmd/emi && \
	make wasm && \
	make spec

win:
	go build -ldflags "-s -w" -o ./emi.exe ./cmd/emi

unix:
	go build -ldflags "-s -w" -o ./emi ./cmd/emi

build-js-sdks:
	cd ./examples/js-sdk-kit && npm run build && rm -rf ../../lib/js/ts-sdk && cp -R build ../../lib/js/ts-sdk && \
	cd - && \
	cp ./lib/js/index.go.txt ./lib/js/ts-sdk/index.go && \
	rm -rf ./lib/js/ts-sdk && cp -R ./examples/js-sdk-kit/src ./lib/js/ts-sdk && \
	rm -rf ./lib/js/js-sdk && cp -R ./examples/js-sdk-kit/build ./lib/js/js-sdk && \
	cp ./lib/js/index.go.txt ./lib/js/ts-sdk/index.go && \
	cp ./lib/js/index.go.txt ./lib/js/js-sdk/index.go

build-envelopes:
	cd ./examples/envelopes && npm run compile && npm run build && cd -  && \
	rm -rf ./lib/js/ts-envelopes && \
	rm -rf ./lib/js/js-envelopes && \
	cp -R ./examples/envelopes/src ./lib/js/ts-envelopes && \
	cp -R ./examples/envelopes/build ./lib/js/js-envelopes && \
	cp ./lib/js/index.go.txt ./lib/js/ts-envelopes/index.go && \
	rm -rf ./lib/js/ts-envelopes && cp -R ./examples/envelopes/src ./lib/js/ts-envelopes && \
	cp ./lib/js/index.go.txt ./lib/js/ts-envelopes/index.go && \
	cp ./lib/js/index.go.txt ./lib/js/js-envelopes/index.go

all:
	make build && make build-envelopes && make jstests && make sample && make nullabletest && make entitytest
sample:
	cd examples/js-test/reactclient && make && cd -

wasm:
	GOOS=js GOARCH=wasm go build -o ./playground/public/emi-compiler.wasm ./cmd/emi-wasm/main.go && \
	cp ./playground/public/emi-compiler.wasm  ./examples/emi-wasm-helper/emi-compiler.wasm

jstests:
	cd examples/js && npm i && npx vitest run
ci:
	make build;
	cd playground && npm run build && cd -;
	make sample;
	make jstests;

compile-github:
	rm -rf __webdir && \
	cp -R ./examples/emi-web/dist __webdir && touch __webdir/.nojekyll && \
	cp -R playground/dist __webdir/playground && \
	cp -R examples/in-browser-server/browser __webdir/in-browser-server


qpsamples:
	./emi qp dir --path examples/query-predict/queries-source --output examples/query-predict/output

win:
	go build -ldflags "-s -w" -o ./emi.exe ./cmd/emi
go:

	./emi.exe go --path ./examples/fullstack/definitions.emi.yml --output ./examples/fullstack/sdk --emigo github.com/torabian/emi/examples/fullstack/emigo

nullabletest:
	go test ./examples/nullable-test/...

entitytest:
	go test -v ./examples/emi-entity/...

entity-db-up:
	cd examples/emi-entity && docker-compose up -d --wait

entity-db-down:
	cd examples/emi-entity && docker-compose down -v

entity-migration-test-postgres:
	go test -tags integration -v ./examples/emi-entity/sdk/... -run 'TestAutoMigrate_Postgres|TestEntity1Entity'

entity-migration-test-mysql:
	go test -tags integration -v ./examples/emi-entity/sdk/... -run TestAutoMigrate_MySQL

entity-migration-test:
	make entity-db-up
	make entity-migration-test-postgres

collectiontest:
	go test -v ./tests/collection/... && go test -v ./tests/array/...


test_examples:
	cd examples/fullstack && make

check_swift:
	cd examples/allegro-sdk/swift && find . -type f -name "*.swift" -print0 | xargs -0 swiftc -typecheck