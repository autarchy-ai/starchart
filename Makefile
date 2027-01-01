.DEFAULT_GOAL := help
.PHONY: help tools hygiene lint security test race mutation shard-exclusions fuzz regression arch base-tree metrics impact views prose config ci-check

# The targets write to .cache. A tracked symbolic link there can move a write out of the checkout.
ifneq ($(shell git ls-files -- ':(icase).cache'),)
$(error Git must not track files in .cache)
endif

MISE ?= mise
GO = $(MISE) exec -- go
GOLANGCI = .cache/bin/golangci-lint
RAESVET = .cache/bin/raesvet
GOVULNCHECK = .cache/bin/govulncheck
COVERAGE = .cache/bin/go-test-coverage
REGRESSIONTEST = .cache/bin/regressiontest
GREMLINS = .cache/bin/gremlins

# The doc-tools release gives the STE checks, the DocTools Vale style and the documentation skill.
# Change the version and the SHA-256 of the release archive together. The release SHA256SUMS file
# gives the SHA-256.
DOC_TOOLS_VERSION = 0.1.0
DOC_TOOLS_SHA256 = 125104c0cc535698d1cc9bba3e57883bdf9d87db6da346ff583967c4ce42de6c
DOC_TOOLS = .cache/doc-tools/$(DOC_TOOLS_VERSION)
DOC_TOOLS_URL = https://github.com/OpenRAE/doc-tools/releases/download/v$(DOC_TOOLS_VERSION)/doc-tools-$(DOC_TOOLS_VERSION).tar.gz

# For a local check, give the changed files in PROSE_PATHS.
ifeq ($(origin PROSE_PATHS),undefined)
PROSE_INPUT = git ls-files -z -- '*.md' ':(glob,exclude)**/testdata/**' | xargs -0
endif

help:
	@echo 'Checks: make lint, make security, make test, make race, make mutation, make fuzz, make regression, make arch, make metrics, make prose, make config, make hygiene'
	@echo 'Reports for a review: make impact, make views'
	@echo 'All checks, as CI runs them for a pull request to dev: make ci-check'
	@echo 'The pull request from dev to main also runs: make race mutation'

tools:
	$(MISE) install
	$(MISE) exec -- uv sync --locked --no-build

# File hygiene, workflow lint, workflow security and secret detection.
hygiene:
	$(MISE) exec -- uv run --locked --no-build pre-commit run --all-files

# The tools module pins the Go tools, so the checker module never depends on them.
$(GOLANGCI): tools/go.mod tools/go.sum
	$(GO) build -modfile tools/go.mod -o $@ github.com/golangci/golangci-lint/v2/cmd/golangci-lint

$(RAESVET): tools/go.mod tools/go.sum
	$(GO) build -modfile tools/go.mod -o $@ github.com/OpenRAE/rae/implementations/tooling/go/cmd/raesvet

$(GOVULNCHECK): tools/go.mod tools/go.sum
	$(GO) build -modfile tools/go.mod -o $@ golang.org/x/vuln/cmd/govulncheck

$(COVERAGE): tools/go.mod tools/go.sum
	$(GO) build -modfile tools/go.mod -o $@ github.com/vladopajic/go-test-coverage/v2

$(REGRESSIONTEST): tools/go.mod tools/go.sum
	$(GO) build -modfile tools/go.mod -o $@ github.com/OpenRAE/rae/implementations/tooling/go/cmd/regressiontest

$(GREMLINS): tools/go.mod tools/go.sum
	$(GO) build -modfile tools/go.mod -o $@ github.com/OpenRAE/go-rae-gremlins/cmd/gremlins

# The lint gate: golangci-lint, go vet, the OpenRÆ raesvet analyzers, and tidy and fix checks.
lint: $(GOLANGCI) $(RAESVET)
	$(GO) mod tidy -diff
	cd tools && $(GO) mod tidy -diff
	$(GOLANGCI) run ./...
	$(GO) vet ./...
	$(GO) vet -vettool=$(CURDIR)/$(RAESVET) ./...
	$(GO) fix -diff ./...

# The dependency gate: module verification, known vulnerabilities and the license scan, which
# fails on restricted, forbidden and unknown licenses. The tools module never ships.
# With an older go command first in PATH, govulncheck rejects the selected standard library.
# Thus the go command that go.mod selects goes first. See https://go.dev/issue/68495.
# That command obeys GOROOT, so GOROOT names the same installation.
security: $(GOVULNCHECK)
	$(GO) mod verify
	$(GO) mod download
	$(MISE) exec -- trivy fs --scanners license --severity UNKNOWN,HIGH,CRITICAL --exit-code 1 --quiet \
		--skip-dirs tools --skip-dirs .venv --skip-dirs .cache --skip-files uv.lock .
	root="$$($(GO) env GOROOT)" && GOROOT="$$root" PATH="$$root/bin:$$PATH" $(GOVULNCHECK) ./...

# The tests, with shuffled order and at least 90% coverage for each package.
test: $(COVERAGE)
	mkdir -p .cache
	$(GO) test -shuffle=on -covermode=atomic -coverprofile=.cache/coverage.out ./...
	$(COVERAGE) --config .testcoverage.yml

# The tests with the race detector. CI runs them only for the pull request from dev to main.
race:
	$(GO) test -race -shuffle=on ./...

# Mutation testing fails when the test efficacy or the mutant coverage is below 90%.
# CI runs it only for the pull request from dev to main and for a manual run.
# The default memory budget of 1 GiB permits only one test run at a time.
mutation: $(GREMLINS)
	others="$$($(MAKE) --silent shard-exclusions)" && $(MISE) exec -- $(CURDIR)/$(GREMLINS) unleash \
		--threshold-efficacy 90 --threshold-mcover 90 --output-statuses lct --memory-budget 12G $${others:+--exclude-files "$$others"}

# One regular expression for the files that a different mutation job tests. The position of a file in the list
# selects its job, so the jobs together test each file one time. By default, one job tests all files.
export SHARD ?= 0
export SHARDS ?= 1
shard-exclusions:
	@git ls-files -- '*.go' ':(exclude)*_test.go' | awk '(NR - 1) % ENVIRON["SHARDS"] != ENVIRON["SHARD"] { printf "%s%s", (n++ ? "|" : "^("), $$0 } END { if (n) print ")$$" }'

# Each fuzz target of the parsers runs for a short time. A failing input lands in testdata/fuzz,
# and the fix commits it as a regression seed.
fuzz:
	$(GO) test -run='^$$' -fuzz='^FuzzParseSystem$$' -fuzztime=15s ./internal/model
	$(GO) test -run='^$$' -fuzz='^FuzzParseImportReport$$' -fuzztime=15s ./internal/model
	$(GO) test -run='^$$' -fuzz='^FuzzParseBinding$$' -fuzztime=15s ./internal/model
	$(GO) test -run='^$$' -fuzz='^FuzzParseScope$$' -fuzztime=15s ./internal/model
	$(GO) test -run='^$$' -fuzz='^FuzzParseContract$$' -fuzztime=15s ./internal/model
	$(GO) test -run='^$$' -fuzz='^FuzzParseSelector$$' -fuzztime=15s ./internal/code
	$(GO) test -run='^$$' -fuzz='^FuzzParseView$$' -fuzztime=15s ./cmd/starchart
	$(GO) test -run='^$$' -fuzz='^FuzzSplitGoFlags$$' -fuzztime=15s ./internal/code
	$(GO) test -run='^$$' -fuzz='^FuzzParseComponentBase$$' -fuzztime=15s ./internal/code
	$(GO) test -run='^$$' -fuzz='^FuzzParseSnapshot$$' -fuzztime=15s ./internal/code
	$(GO) test -run='^$$' -fuzz='^FuzzParseChangedFiles$$' -fuzztime=15s ./internal/code
	$(GO) test -run='^$$' -fuzz='^FuzzParseAPI$$' -fuzztime=15s ./internal/code
	$(GO) test -run='^$$' -fuzz='^FuzzParseInspect$$' -fuzztime=15s ./cmd/starchart
	$(GO) test -run='^$$' -fuzz='^FuzzParseInspectSelector$$' -fuzztime=15s ./cmd/starchart
	$(GO) test -run='^$$' -fuzz='^FuzzParseDecisions$$' -fuzztime=15s ./internal/model
	$(GO) test -run='^$$' -fuzz='^FuzzParse$$' -fuzztime=15s ./internal/model
	$(GO) test -run='^$$' -fuzz='^FuzzParseFrontMatter$$' -fuzztime=15s ./internal/record
	$(GO) test -run='^$$' -fuzz='^FuzzParseReservations$$' -fuzztime=15s ./internal/record

# BASE_REV is the git revision of the base, for example origin/dev or a commit.
# Each new TestRegression test in a *_regression_test.go file must fail on the base revision.
regression: $(REGRESSIONTEST)
	$(MISE) exec -- $(CURDIR)/$(REGRESSIONTEST) -base "$${BASE_REV:-origin/dev}"

# The checker checks its own model, records and code. With a base revision, a structural change
# of the model needs a new design record. The number of each new record is its issue number.
# Only records 0001 to 0007 use reservation tags, so the list contains no other tag.
# The fetch makes the local design/NNNN tags the same as the tags in origin.
arch:
	@mkdir -p .cache
	git fetch --quiet --prune origin '+refs/tags/design/*:refs/tags/design/*'
	git for-each-ref --format='%(refname)%09%(objecttype)%09%(contents:subject)' 'refs/tags/design/000[1-7]' > .cache/reservations.txt
	@if [ -n "$$BASE_REV" ] && git cat-file -e "$$BASE_REV:architecture/model.yaml" 2>/dev/null; then \
		git show "$$BASE_REV:architecture/model.yaml" > .cache/base-model.yaml; \
		git ls-tree --name-only "$$BASE_REV" architecture/designs/ > .cache/base-designs.txt; \
		$(GO) run ./cmd/starchart -reservations .cache/reservations.txt -base-model .cache/base-model.yaml -base-designs .cache/base-designs.txt; \
	else $(GO) run ./cmd/starchart -reservations .cache/reservations.txt; fi

# The reports use one build target, because Starchart compares only reports of equal builds.
# go run builds Starchart for the host, and env gives the build target to Starchart only.
REPORT_BUILD = GOOS=linux GOARCH=amd64 CGO_ENABLED=0
STARCHART = $(GO) run -exec 'env $(REPORT_BUILD)' ./cmd/starchart
STARCHART_AT = $(GO) run -exec "env -C .cache/trees/$(1) $(REPORT_BUILD)" ./cmd/starchart
# The files of one commit, without a change to the Git worktrees.
EXTRACT = mkdir -p .cache/trees/$(1) && git archive --output .cache/trees/$(1).tar $(1) && tar -xf .cache/trees/$(1).tar -C .cache/trees/$(1)

# The base is the merge base of HEAD and BASE_REV.
base-tree:
	mkdir -p .cache
	git merge-base --end-of-options HEAD "$${BASE_REV:-origin/dev}" > .cache/base-id
	@base=$$(cat .cache/base-id) && $(call EXTRACT,$$base)

# The changes of the component dependencies since the base. This target sets no limit.
# Only an incompatible base, for example after a change of the module path, gives the current
# report without a comparison. All other errors fail.
metrics: base-tree
	@base=$$(cat .cache/base-id) && $(call STARCHART_AT,$$base) inspect -components -json > .cache/base-components.json
	@$(STARCHART) inspect -components -base .cache/base-components.json 2> .cache/metrics-errors.txt || { \
		cat .cache/metrics-errors.txt >&2; \
		grep -q 'base report is incompatible' .cache/metrics-errors.txt && $(STARCHART) inspect -components; }

# The owners, importers, candidate tests and declaration uses of the commits since the base.
impact: base-tree
	@base=$$(cat .cache/base-id) && head=$$(git rev-parse HEAD) || exit 1; \
	if [ "$$base" = "$$head" ]; then echo 'The branch has no commit after the merge base.' >&2; exit 1; fi; \
	$(call EXTRACT,$$head) \
		&& $(call STARCHART_AT,$$base) inspect -snapshot "$$base" -model architecture/model.yaml > .cache/base-snapshot.json \
		&& $(call STARCHART_AT,$$head) inspect -snapshot "$$head" -model architecture/model.yaml > .cache/head-snapshot.json \
		&& git diff --name-only -z --no-renames "$$base" "$$head" > .cache/changes \
		&& $(STARCHART) inspect -impact -base .cache/base-snapshot.json -head .cache/head-snapshot.json \
			-revisions "$$base:$$head" -changes .cache/changes

# Local views of the model with the imports of one build. They can become stale, so Git ignores them.
views:
	mkdir -p .cache
	$(STARCHART) view -observed > .cache/architecture.html
	$(STARCHART) view -observed -format json > .cache/architecture.json

# The download stops before extraction when the SHA-256 is not the recorded value.
# The ste-cli installer of the package verifies the ste-cli archive in the same way.
$(DOC_TOOLS)/.verified:
	rm -rf $(DOC_TOOLS) $(DOC_TOOLS).tar.gz
	mkdir -p $(DOC_TOOLS)
	curl --proto '=https' --fail --silent --show-error --location -o $(DOC_TOOLS).tar.gz $(DOC_TOOLS_URL)
	echo '$(DOC_TOOLS_SHA256)  $(DOC_TOOLS).tar.gz' | sha256sum -c -
	tar -xzf $(DOC_TOOLS).tar.gz -C $(DOC_TOOLS) --strip-components=1
	bash $(DOC_TOOLS)/tools/install-ste.sh
	rm -rf styles/DocTools
	cp -R $(DOC_TOOLS)/vale/DocTools styles/DocTools
	touch $@

# The documentation follows ASD-STE100. Vale applies the STE and DocTools styles, and
# ste-cli applies the doc-tools STE rules.
prose: private SHELL := /bin/bash
prose: private .SHELLFLAGS := -o pipefail -c
prose: $(DOC_TOOLS)/.verified
	$(PROSE_INPUT) $(MISE) exec -- vale -- $(PROSE_PATHS)
	$(PROSE_INPUT) bash $(DOC_TOOLS)/tools/ste-lint.sh -- $(PROSE_PATHS)

# The configuration check and the tests of the repository scripts.
config:
	mkdir -p .cache
	$(MISE) exec -- uv run --locked --no-build python scripts/check_config.py
	$(MISE) exec -- uv run --locked --no-build coverage run --source=scripts,producers -m unittest discover -s tests
	$(MISE) exec -- uv run --locked --no-build coverage xml -o .cache/python-coverage.xml

ci-check: lint security test fuzz regression arch metrics prose config
