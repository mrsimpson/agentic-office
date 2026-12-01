# Build and test entry points. See README.md.
GO ?= go
BIN := $(abspath bin)
VERSION ?= $(shell git describe --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/mrsimpson/agentic-office/client/cli.Version=$(VERSION) -X github.com/mrsimpson/agentic-office/hub/health.Version=$(VERSION)

# whisper.cpp for the ears (cgo). The office binary links it statically.
WHISPER_DIR := $(abspath third_party/whisper.cpp)
WHISPER_BUILD := $(WHISPER_DIR)/build_go
# The paths go to cgo only. As C_INCLUDE_PATH, CMake would take ggml/include for a built-in path of
# the compiler and drop it from the Objective-C files of the Metal backend on macOS.
# On macOS, the Go bindings also link the Metal and BLAS backends, which CMake builds in their own
# directories. On Linux these directories do not exist; that does no harm.
export CGO_CFLAGS := -O2 -g -I$(WHISPER_DIR)/include -I$(WHISPER_DIR)/ggml/include
export CGO_LDFLAGS := -O2 -g -L$(WHISPER_BUILD)/src -L$(WHISPER_BUILD)/ggml/src -L$(WHISPER_BUILD)/ggml/src/ggml-metal -L$(WHISPER_BUILD)/ggml/src/ggml-blas

# Models of the ears: a multilingual Whisper model, the Silero VAD model and the speaker model.
MODEL_DIR ?= $(or $(XDG_DATA_HOME),$(HOME)/.local/share)/agentic-office/models

.PHONY: all build build-fake build-fakerelease arch test contract e2e e2e-all e2e-vet performance ui-dev ui-preview ui-theme-db ui-css docs docs-serve demo-video demo-video-publish lint generate check-generated whisper models clean
all: build

build:
	$(GO) build ./...
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/office-hub ./hub
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/office ./client

# office-fakewhisper is "office" with a stand-in for Whisper, for the end-to-end tests only (build
# tag fakewhisper): it returns the sentences of the text file in OFFICE_FAKE_TRANSCRIPT. The binary
# office has no such hook.
build-fake:
	$(GO) build -tags fakewhisper -ldflags "$(LDFLAGS)" -o $(BIN)/office-fakewhisper ./client

# office-fakerelease is "office" with its own release key and a release address from the
# environment, for the contract tests of "office update" only (build tag fakerelease). The binary
# office has a fixed repository and a fixed key list.
build-fakerelease:
	$(GO) build -tags fakerelease -ldflags "$(LDFLAGS)" -o $(BIN)/office-fakerelease ./client

# Architecture test: the code follows the building blocks and interfaces of docs/architecture/
# (concept-module-boundaries). Needs Node.js for the arc42 CLI.
arch:
	npx -y @doctc/arc42@0.38.0 --dir docs/architecture validate --strict
	$(GO) test -count=1 ./tests/architecture/...

# Contract tests: black-box tests per building block against real processes. make test runs
# them together with the architecture test. The contract tests of the in-process interfaces of the
# archive and of the tenant themes lie in their own trees (hub/archive, hub/tenant), because a test
# under tests/ may not open the archive or an in-process interface.
test: arch contract

contract: build build-fakerelease
	$(GO) vet ./...
	$(GO) vet -tags fakerelease ./client/...
	OFFICE_BIN_DIR=$(BIN) $(GO) test -count=1 ./tests/contract/... ./hub/archive/... ./hub/tenant/...

# End-to-end tests: real processes across several building blocks. make e2e is the quick run for
# local work: it skips the tests that wait in real time on purpose (go test -short). make e2e-all
# runs every end-to-end test; the CI uses it. RUN selects tests by name, slow ones included, for
# example make e2e RUN=TestEarsPause.
E2E_FLAGS = -tags e2e -count=1 -v
e2e: build build-fake e2e-vet
	OFFICE_BIN_DIR=$(BIN) $(GO) test $(E2E_FLAGS) $(if $(RUN),-run '$(RUN)',-short) ./tests/e2e/...

e2e-all: build build-fake e2e-vet
	OFFICE_BIN_DIR=$(BIN) $(GO) test $(E2E_FLAGS) $(if $(RUN),-run '$(RUN)') ./tests/e2e/...

e2e-vet:
	$(GO) vet -tags e2e ./tests/e2e/...
	$(GO) vet -tags e2e,performance ./tests/e2e/...
	$(GO) vet -tags fakewhisper ./client/ears/...

# Performance tests: the quality scenarios with their timing criteria and their full lengths (30
# minutes of speech, a network drop of 60 s). Build tags e2e and performance. Run them on the
# reference host; the end-to-end tests never fail on timing. -parallel 1 runs the parallel tests one
# at a time, so that they do not disturb each other's timing.
QS_SPEECH_DURATION ?= 30m
QS_DROP_DURATION ?= 60s
performance: build
	{ OFFICE_BIN_DIR=$(BIN) QS_SPEECH_DURATION=$(QS_SPEECH_DURATION) QS_DROP_DURATION=$(QS_DROP_DURATION) \
		$(GO) test -tags e2e,performance -count=1 -v -parallel 1 -timeout 90m -run '^TestQuality' ./tests/e2e/... 2>&1; \
		echo $$? > $(BIN)/performance.exit; } | tee $(BIN)/performance.log
	@echo "== quality scenarios (also in $(BIN)/performance.log)"; grep '^QS ' $(BIN)/performance.log; exit $$(cat $(BIN)/performance.exit)

# The preview of the stage and the portal pages with fixture data (office-hub preview). It needs no
# hub and no login. make ui-dev serves it on http://127.0.0.1:8099/ and reads the templates and the
# style sheets from this checkout, so a change shows after a reload. make ui-preview writes the same
# pages as HTML files to $(BIN)/ui-preview and fails when a page does not render; the CI does this.

ui-dev:
	$(GO) run -ldflags "$(LDFLAGS)" ./hub preview -src .

ui-preview: build
	rm -rf $(BIN)/ui-preview
	$(BIN)/office-hub preview -src . -out $(BIN)/ui-preview

# The DB theme as a theme bundle folder for "office tenant-theme set" (scripts/ui-css/theme-bundle.js).
# Optional, for local use. DB_THEME_SRC is a node_modules folder with the decrypted fonts of the DB
# theme. The output $(BIN)/ui-theme-db holds DB design assets (the DB Designs License: for DB use
# only): never commit or publish it. The tokens come from the pinned @db-ux/db-theme in
# scripts/ui-css/db, which is installed here without its install scripts.
ui-theme-db:
	@test -n "$(DB_THEME_SRC)" || { \
		echo "DB_THEME_SRC is not set. Set it to a node_modules folder with the decrypted DB fonts, for example:" >&2; \
		echo "  make ui-theme-db DB_THEME_SRC=/path/to/a-db-project/node_modules" >&2; \
		echo "See scripts/ui-css/README.md, section 'DB theme bundle'." >&2; exit 2; }
	cd scripts/ui-css/db && npm ci --ignore-scripts --no-audit --no-fund
	DB_THEME_SRC="$(DB_THEME_SRC)" node scripts/ui-css/theme-bundle.js

# The base style sheet of the stage and the portal (DB UX Design System version 3, dec-ui-base). The
# tool in scripts/ui-css (Node.js, development time only) picks the components, drops the fonts,
# adds our theme and writes base.css and third-party-notices.txt into hub/stage/web/embed and
# hub/portal/web/embed. The output is committed, so building the hub needs no Node.js. Run it after
# a change of the pinned packages, of the component list or of theme.css, and commit the result.
ui-css:
	cd scripts/ui-css && npm ci --no-audit --no-fund
	cd scripts/ui-css && node build.js

# The docsite (docs/site/, Starlight): the tutorial, the how-to guides, the command reference, the background pages, the developer pages and
# the architecture. make docs builds it into docs/site/dist/. The command reference comes from the
# help of the programs, so make docs builds them first (needs whisper.cpp). Needs Node.js.
# make docs-serve builds the site and serves it on http://localhost:4321/agentic-office/.
export ASTRO_TELEMETRY_DISABLED := 1

docs: build
	cd docs/site && npm ci --no-audit --no-fund
	cd docs/site && OFFICE_BIN_DIR=$(BIN) npm run build

docs-serve: docs
	cd docs/site && npm run preview

# The product demo videos (scripts/demo-video, Node.js, development time only): the shoot plays a
# screenplay against a real hub on this computer and films it, the render cuts the film. The voices
# come from WAV files and the stand-in for Whisper, so it needs office-fakewhisper. FILM selects
# one film, for example make demo-video FILM=archivist. The films land in $(BIN)/demo-video, each as
# a video file and as a web page. A smaller copy of each video and a still picture of it go to
# docs/site/media, for the start page of the docsite. The pictures are committed. The videos are
# not: make demo-video-publish uploads them to the release "demo-videos", from where the build of
# the docsite fetches them. It needs the GitHub CLI with write access.
# Needs Node.js, ffmpeg and the browser of Playwright (see scripts/demo-video/README.md).
FILMS := office archivist guest
demo-video: build build-fake
	cd scripts/demo-video && PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 npm ci --no-audit --no-fund
	cd scripts/demo-video && for film in $(or $(FILM),$(FILMS)); do \
		OFFICE_BIN_DIR=$(BIN) node shoot.js $$film && OFFICE_BIN_DIR=$(BIN) node render.js $$film && \
		OFFICE_BIN_DIR=$(BIN) node render.js $$film --web && \
		OFFICE_BIN_DIR=$(BIN) node render.js $$film --site || exit 1; \
	done

demo-video-publish:
	scripts/demo-video/publish.sh

lint:
	buf lint

# Regenerates core/api from proto/. Needs buf, protoc-gen-go and protoc-gen-connect-go (v2).
generate:
	buf lint
	buf generate

# Fails when the committed generated code differs from what the contracts produce.
check-generated: generate
	git diff --exit-code -- '*.pb.go' '*.connect.go'
	test -z "$$(git status --porcelain -- '*.pb.go' '*.connect.go')"

# The whisper.cpp commit we build and test with. Change it on purpose, never by a fresh clone.
WHISPER_REF ?= 727d3e7666485e12450746b523bfb4e7f057cc5e

# ON builds whisper.cpp for the CPU of this computer (fastest, for local work). OFF builds a
# portable binary (x86-64 with AVX2, or the ARMv8 baseline) that runs on other computers too; the
# CI, the release binaries and the container images use OFF. A binary built with ON can stop
# with SIGILL on another CPU.
WHISPER_NATIVE ?= ON

third_party/whisper.cpp:
	git init -q $@
	git -C $@ fetch -q --depth 1 https://github.com/ggml-org/whisper.cpp.git $(WHISPER_REF)
	git -C $@ checkout -q FETCH_HEAD

# Builds the static libraries. A checkout at another commit than WHISPER_REF (for example from an
# older clone) is moved to WHISPER_REF and built from scratch. A symbolic link to your own clone
# is left as it is, with a warning.
whisper: third_party/whisper.cpp
	@head=$$(git -C $(WHISPER_DIR) rev-parse HEAD 2>/dev/null); \
	if [ "$$head" != "$(WHISPER_REF)" ]; then \
	  if [ -L third_party/whisper.cpp ]; then \
	    echo "warning: third_party/whisper.cpp is a link to a clone at $$head, not at $(WHISPER_REF)"; \
	  else \
	    echo "whisper.cpp is at $$head; moving it to $(WHISPER_REF) and building from scratch"; \
	    git -C $(WHISPER_DIR) fetch -q --depth 1 https://github.com/ggml-org/whisper.cpp.git $(WHISPER_REF) && \
	    git -C $(WHISPER_DIR) checkout -q --force FETCH_HEAD && \
	    rm -rf $(WHISPER_BUILD); \
	  fi; \
	fi
	@# CMake keeps the CPU options of the last build in its cache, so a change of WHISPER_NATIVE
	@# needs a new build directory.
	@if [ -d $(WHISPER_BUILD) ] && [ ! -f $(WHISPER_BUILD)/.native-$(WHISPER_NATIVE) ]; then \
	  echo "WHISPER_NATIVE changed to $(WHISPER_NATIVE); building whisper.cpp from scratch"; \
	  rm -rf $(WHISPER_BUILD); \
	fi
	cmake -S $(WHISPER_DIR) -B $(WHISPER_BUILD) -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=$(WHISPER_NATIVE)
	touch $(WHISPER_BUILD)/.native-$(WHISPER_NATIVE)
	cmake --build $(WHISPER_BUILD) -j --target whisper

# Downloads the models into MODEL_DIR (from Hugging Face), if they are not there yet: Whisper small
# and the VAD model with the scripts of whisper.cpp, the speaker model of the voice print with
# the office itself (it knows the source and the checksum; the end-to-end tests never download).
# MODEL_DIR must be <data dir>/agentic-office/models. Needs whisper.cpp built (make whisper).
models: third_party/whisper.cpp build
	mkdir -p $(MODEL_DIR)
	test -f $(MODEL_DIR)/ggml-small.bin || sh $(WHISPER_DIR)/models/download-ggml-model.sh small $(MODEL_DIR)
	test -f $(MODEL_DIR)/ggml-silero-v6.2.0.bin || sh $(WHISPER_DIR)/models/download-vad-model.sh silero-v6.2.0 $(MODEL_DIR)
	XDG_DATA_HOME=$(abspath $(MODEL_DIR)/../..) $(BIN)/office models download speaker-wespeaker-resnet34

clean:
	rm -rf $(BIN)
