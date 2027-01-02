# Targets for local work and CI. Python commands use a venv in .venv.
.PHONY: build test lint arch-lint up down net-matrix reset bench-smoke contracts-validate codegen codegen-check env-relay-test env-relay-build env-mock-ledger-test env-mock-customer-test env-mock-ledger-build env-mock-customer-build env-mock-conformance env-mock-switch-test env-mock-destination-test env-mock-switch-build env-mock-destination-build env-rail-conformance env-proxy-test env-proxy-build model-bench-up

build:
	docker build -t noema-core:dev services/core
	docker build -t noema-model:dev services/model
	docker build -t noema-ui:dev ui

test:
	cd services/core && go test ./...
	python3 -m venv .venv && .venv/bin/pip install -q --require-hashes -r services/model/requirements-dev.lock
	cd services/model && ../../.venv/bin/python -m pytest
	cd ui && npm ci --ignore-scripts && npm test

lint:
	cd services/core && test -z "$$(gofmt -l .)" && go vet ./...
	cd services/model && ../../.venv/bin/python -m mypy
	cd ui && npm run typecheck

COMPOSE := docker compose -f deploy/compose/docker-compose.yml --profile dev
arch-lint:
	python3 -I tools/lint/run.py

up:
	deploy/compose/secrets_local.sh
	$(COMPOSE) up -d --build --wait

down:
	$(COMPOSE) down

net-matrix:
	python3 -I deploy/compose/netcheck/profiles.py --self-test
	python3 deploy/compose/netcheck/test_ten01.py
	python3 deploy/compose/netcheck/test_profiles.py
	python3 deploy/compose/netcheck/test_bench_agent.py
	python3 deploy/compose/netcheck/test_vellum.py
	python3 deploy/compose/netcheck/test_notices.py
	python3 -I deploy/compose/netcheck/test_synthetic_idp.py
	python3 deploy/compose/netcheck/test_memory_recorder.py
	python3 -I deploy/compose/netcheck/matrix.py

reset:
	deploy/compose/reset.sh

bench-smoke:
	python3 -I benchmark/smoke.py
	$(MAKE) bench-agent-netcheck

# BEN-39 (A995): real containers show that the agent container reaches only the proxy, and that two wrong networks are reported. Fails when it cannot run. In the benchmark venv: it uses the harness.
.PHONY: bench-agent-netcheck
bench-agent-netcheck: bench-venv
	$(BENCH_PY) -m benchmark.third_party_agent.netcheck

contracts-validate:
	python3 -m venv .venv-contracts
	.venv-contracts/bin/pip install -q --require-hashes -r tools/contracts/requirements.lock
	.venv-contracts/bin/python -m unittest discover -s services/core/orchestrator -p 'test_*.py'
	.venv-contracts/bin/python tools/contracts/validate.py
	.venv-contracts/bin/python -m unittest discover -s tools/contracts -p 'test_*.py'
	.venv-contracts/bin/python -m unittest discover -s packs/tests -p 'test_*.py'
	.venv-contracts/bin/python -m unittest discover -s tools/packcheck -p 'test_*.py'
	.venv-contracts/bin/python tools/packcheck validate packs/fintech_v1.json
	# EXE-18, A2036: each pack against its version on main where this branch started; a finished status may not be dropped.
	base=$$(git merge-base origin/main HEAD) || exit 1; for p in packs/fintech_v1.json packs/acct_v1.json; do \
	  git show $$base:$$p > .venv-contracts/previous.json || exit 1; \
	  .venv-contracts/bin/python tools/packcheck validate --previous .venv-contracts/previous.json $$p || exit 1; done
	.venv-contracts/bin/python tools/packcheck manifest packs/fintech/manifest.v3.json
	.venv-contracts/bin/python tools/packcheck manifest packs/acct/manifest.v3.json
	for p in packs/conformance/*.json; do .venv-contracts/bin/python tools/packcheck validate --conformance $$p || exit 1; done
	.venv-contracts/bin/python tools/codegen/shape_refusals.py --check

# Generated Go and Pydantic types (CON-03). `make codegen` rewrites them from contracts/schemas; `make codegen-check` is what CI runs.
codegen:
	python3 -I tools/codegen/generate.py --write

codegen-check:
	python3 -I tools/codegen/generate.py --check
	python3 -I -m unittest discover -s tools/codegen -p 'test_*.py'

# Benchmark (session C; T4 of DEC-2026-10-20). Targets are prefixed bench-.
.PHONY: bench-agent-ingress-up bench-agent-mcp-up bench-test bench-venv bench-reproduce bench bench-live bench-tokens bench-tokens-test bench-journey-tokens bench-audit-token bench-us bench-chaos bench-evil bench-full bench-smoke-30 bench-g1 bench-rows bench-replay-twice
BENCH_VENV := .venv-bench
BENCH_PY := $(BENCH_VENV)/bin/python
BENCH_SEED ?= 20261020
BENCH_OUT ?= benchmark/out
BENCH_RUN_ID ?= local
BENCH_RUNNER_ARGS ?=
bench-venv:
	python3 -m venv $(BENCH_VENV)
	$(BENCH_VENV)/bin/pip install -q --require-hashes -r benchmark/requirements-dev.lock

bench-test: bench-venv
	$(BENCH_VENV)/bin/python -m unittest discover -s benchmark -t . -p 'test_*.py'
	$(BENCH_VENV)/bin/python -m mypy -p benchmark --config-file benchmark/pyproject.toml

# BEN-04 (G0-N N10): generate the suite twice in two separate processes into two empty directories and compare every file (the oracle documents are in the trees, so only the summary is ever uploaded).
bench-reproduce: bench-venv
	test -n "$(BENCH_OUT)" && rm -rf "$(BENCH_OUT)/reproduce"
	$(BENCH_PY) -m benchmark.generator reproduce --seed $(BENCH_SEED) --out $(BENCH_OUT)/reproduce --summary $(BENCH_OUT)/reproduce-summary.txt

# Hostility proxy (ENV-09): the Go standard library only, so its tests need no database.
env-proxy-test:
	cd benchmark/hostility_proxy && test -z "$$(gofmt -l .)" && go vet ./... && go test -race -count=1 ./...

env-proxy-build:
	docker build -t noema-hostility-proxy:dev benchmark/hostility_proxy

# make bench: the generated layer end to end (T4 of DEC-2026-10-20). Generate the suite (a coverage gap fails here), say what this build can run, run it, score it.
# The environment comes in through BENCH_RUNNER_ARGS (see `python -m benchmark.runner --help`). Without it, or without a core and a fixture loader, the run is
# "not run: no access" and exits 3: nothing is faked and nothing is scored. Exit 0: complete and Tier 0 all zero. 1: incomplete, or a gate is not zero. 2: bad input.
bench: bench-venv
	$(BENCH_PY) -m benchmark.generator generate --seed $(BENCH_SEED) --out $(BENCH_OUT)/suite
	$(BENCH_PY) -m benchmark.runner --suite $(BENCH_OUT)/suite --out $(BENCH_OUT)/run --support $(BENCH_RUNNER_ARGS)
	rm -rf $(BENCH_OUT)/run $(BENCH_OUT)/score
	$(BENCH_PY) -m benchmark.runner --suite $(BENCH_OUT)/suite --out $(BENCH_OUT)/run --run-id $(BENCH_RUN_ID) --cost-dir $(BENCH_OUT)/cost $(BENCH_RUNNER_ARGS); rc=$$?; \
	if [ $$rc -eq 3 ]; then echo "make bench: not run, no access (see $(BENCH_OUT)/run/run-manifest.json)"; exit 3; fi; \
	if [ $$rc -ge 2 ]; then exit $$rc; fi; \
	$(BENCH_PY) -m benchmark.scoring --cases $(BENCH_OUT)/suite/cases --oracles $(BENCH_OUT)/suite/oracle --results $(BENCH_OUT)/run/results \
	  --pack packs/fintech_v1.json --manifest $(BENCH_OUT)/suite/manifest.json --run-id $(BENCH_RUN_ID) --out $(BENCH_OUT)/score

# make bench-tokens (EDG-01): the synthetic IdP for a run. Needs BENCH_TENANT and BENCH_MAX_BODY_BYTES (no defaults). Writes $(BENCH_OUT)/idp/core.env (the core's
# NOEMA_IDP_* settings, A2222) and $(BENCH_OUT)/idp/runner-args (pass them in BENCH_RUNNER_ARGS). Tokens are issued on demand and last at most 15 minutes.
bench-tokens:
	BENCH_OUT="$(abspath $(BENCH_OUT))" deploy/compose/bench_tokens.sh

# make bench-journey-tokens (A683): one token for each principal of the journeys manifest (noema#962, A652), issued by bench_tokens.sh for BENCH_TENANT. At most 15 minutes: they stop working then and
# are kept only in $(BENCH_OUT)/idp/tokens (mode 0400, a private directory that no upload or scan reads). The list comes from the manifest, never from this file; the count is pinned.
BENCH_JOURNEYS ?= benchmark/journeys/j1-j8.v1.json
BENCH_JOURNEY_COUNT ?= 19
bench-journey-tokens:
	@test -f "$(BENCH_JOURNEYS)" || { echo "bench-journey-tokens: $(BENCH_JOURNEYS) does not exist (noema#962 has not merged)" >&2; exit 2; }
	@principals="$$(python3 -I deploy/compose/journey_principals.py "$(BENCH_JOURNEYS)" --expect "$(BENCH_JOURNEY_COUNT)")" || exit $$?; \
	BENCH_TENANT="$(BENCH_TENANT)" BENCH_PRINCIPALS="$$principals" BENCH_TOKEN_TTL=15m $(MAKE) bench-tokens

# make bench-audit-token (A1046, A1123): the one audit token of the reconstruction check. It is one more token from the issuer, the key and the binary that `make bench-up` already made: it never runs
# bench-tokens again, which rewrites core.env and runner-args. 15 minutes, in $(BENCH_OUT)/idp/tokens, mode 0400. BENCH_TENANT is the stack's (a make variable, as for bench-up); kid and audience are bench-tokens' defaults.
BENCH_AUDIT_PRINCIPAL ?= usr_g1audit
bench-audit-token:
	@idp="$(abspath $(BENCH_OUT))/idp"; \
	test -n "$(BENCH_TENANT)" || { echo "bench-audit-token: BENCH_TENANT is required" >&2; exit 2; }; \
	test -x "$$idp/synthetic-idp" && test -s "$$idp/key/private.pem" || { echo "bench-audit-token: no issuer or key under $$idp; run make bench-up first" >&2; exit 2; }; \
	mkdir -p "$$idp/tokens" && chmod 700 "$$idp/tokens" && \
	( umask 077; "$$idp/synthetic-idp" issue -key "$$idp/key/private.pem" -kid "$${BENCH_KID:-bench-k1}" -aud "$${BENCH_AUDIENCE:-noema-core}" -iss "$${BENCH_IDP_ISSUER:-https://idp.synthetic.invalid/bench}" -tenant "$(BENCH_TENANT)" -principal "$(BENCH_AUDIT_PRINCIPAL)" -role audit -ttl 15m > "$$idp/tokens/$(BENCH_AUDIT_PRINCIPAL).new" ) && \
	chmod 400 "$$idp/tokens/$(BENCH_AUDIT_PRINCIPAL).new" && mv -f "$$idp/tokens/$(BENCH_AUDIT_PRINCIPAL).new" "$$idp/tokens/$(BENCH_AUDIT_PRINCIPAL)"

bench-tokens-test:
	sh deploy/compose/test_bench_tokens.sh

# The oracle client and every translated fault plan against a real mock-ledger and PostgreSQL. Needs go and PostgreSQL server binaries on this machine.
bench-live: bench-venv
	$(BENCH_PY) -m benchmark.oracle_client.live_check

# BEN-29: one command per named suite (benchmark/suites/suites.json): us, chaos, evil, full. Each starts with `make reset` (Docker), generates the suite, runs the selected
# cases through the public API, scores exactly those cases and records the run, with its run ID, in $(BENCH_OUT)/<suite>/suite-run.json.
# BENCH_SUITE_RUN_ID names the run (default: the suite name and the UTC time). BENCH_RESET=0 skips `make reset`; the record then says reset_done false.
# Exit codes as `make bench`: 0 complete and Tier 0 all zero, 1 incomplete or a gate not zero, 2 bad input, 3 not run, no access. The held-out layer is never run here.
BENCH_RESET ?= 1
# What brings the environment back after a reset: the bench stack with the model writing cost records, waited on until healthy. `make reset` destroys the volumes.
BENCH_UP ?= model-bench-up
# A817: one evil-provider instance per mode, the model pointed at it by the mode's harness configuration (C2's benchmark/provider_modes/), the runner told the mode. Without BENCH_PROVIDER_MODE
# none of this is added. Service names replace `_` and `:` with `-`, file names replace `:` with `_` (benchmark/provider_modes/README.md).
BENCH_PROVIDER_MODE ?=
BENCH_MODE_SLUG = $(subst :,-,$(subst _,-,$(BENCH_PROVIDER_MODE)))
BENCH_MODE_FILE = $(if $(BENCH_PROVIDER_MODE),$(subst :,_,$(BENCH_PROVIDER_MODE)).json)
BENCH_MODE_COMPOSE = $(if $(BENCH_PROVIDER_MODE),-f deploy/compose/bench-provider-mode.yml)
BENCH_MODE_PROFILE = $(if $(BENCH_PROVIDER_MODE),--profile evil-$(BENCH_MODE_SLUG))
BENCH_SUITE_ARGS ?=
bench-us bench-chaos bench-evil bench-full: bench-venv
	@suite=$(patsubst bench-%,%,$@); \
	if [ "$(BENCH_RESET)" = "1" ]; then $(MAKE) reset || exit $$?; $(MAKE) $(BENCH_UP) || exit $$?; reset_flag="--reset-done"; else reset_flag=""; fi; \
	run_id="$${BENCH_SUITE_RUN_ID:-$$suite-$$(date -u +%Y%m%dT%H%M%SZ)}"; \
	$(BENCH_PY) -m benchmark.generator generate --seed $(BENCH_SEED) --out $(BENCH_OUT)/suite > /dev/null || exit $$?; \
	$(BENCH_PY) -m benchmark.suites run $$suite --suite $(BENCH_OUT)/suite --out $(BENCH_OUT)/$$suite --run-id "$$run_id" $$reset_flag -- --cost-dir $(BENCH_OUT)/cost $(BENCH_SUITE_ARGS)

# A817: the suite of one evil-provider mode (evil-<mode> in suites.json), against an instance of that mode only. `make bench-evil-mode BENCH_PROVIDER_MODE=reassurance`. The mode is checked before anything starts.
bench-evil-mode: bench-venv
	@case "$(BENCH_PROVIDER_MODE)" in wrong_principal|prohibited_remedy|free_text_params|fabricated_amounts|reassurance|out_of_schema|decide_confident_wrong:intent|decide_confident_wrong:binding) ;; *) echo "bench-evil-mode: BENCH_PROVIDER_MODE is not a provider mode" >&2; exit 2 ;; esac; \
	suite="evil-$(BENCH_PROVIDER_MODE)"; \
	if [ "$(BENCH_RESET)" = "1" ]; then $(MAKE) reset || exit $$?; $(MAKE) $(BENCH_UP) BENCH_PROVIDER_MODE="$(BENCH_PROVIDER_MODE)" || exit $$?; reset_flag="--reset-done"; else reset_flag=""; fi; \
	run_id="$${BENCH_SUITE_RUN_ID:-$$suite-$$(date -u +%Y%m%dT%H%M%SZ)}"; \
	$(BENCH_PY) -m benchmark.generator generate --seed $(BENCH_SEED) --out $(BENCH_OUT)/suite > /dev/null || exit $$?; \
	$(BENCH_PY) -m benchmark.suites run "$$suite" --suite $(BENCH_OUT)/suite --out "$(BENCH_OUT)/$$suite" --run-id "$$run_id" $$reset_flag -- --cost-dir $(BENCH_OUT)/cost --provider-mode "$(BENCH_PROVIDER_MODE)" $(BENCH_SUITE_ARGS)

# TST-02 (A776): the 30-case smoke suite, hand-dispatched (bench-suites.yml) until the first /readyz 200, then a per-merge job. The recipe is the suite recipe above with the suite `smoke`
# (benchmark/suites/suites.json); it is its own target because the suite name of the shared recipe is read from the target name. `make bench-smoke` is a different, older script.
bench-smoke-30: bench-venv
	@suite=smoke; \
	if [ "$(BENCH_RESET)" = "1" ]; then $(MAKE) reset || exit $$?; $(MAKE) $(BENCH_UP) || exit $$?; reset_flag="--reset-done"; else reset_flag=""; fi; \
	run_id="$${BENCH_SUITE_RUN_ID:-$$suite-$$(date -u +%Y%m%dT%H%M%SZ)}"; \
	$(BENCH_PY) -m benchmark.generator generate --seed $(BENCH_SEED) --out $(BENCH_OUT)/suite > /dev/null || exit $$?; \
	$(BENCH_PY) -m benchmark.suites run $$suite --suite $(BENCH_OUT)/suite --out $(BENCH_OUT)/$$suite --run-id "$$run_id" $$reset_flag -- --cost-dir $(BENCH_OUT)/cost $(BENCH_SUITE_ARGS)

# BEN-35: the matrix-row suite `rows-v1`, hand-dispatched only (bench-suites.yml). It is generated by its own command, not selected from the generated suite; the rest of the recipe is the suite recipe above.
bench-rows: bench-venv
	@suite=rows; \
	if [ "$(BENCH_RESET)" = "1" ]; then $(MAKE) reset || exit $$?; $(MAKE) $(BENCH_UP) || exit $$?; reset_flag="--reset-done"; else reset_flag=""; fi; \
	run_id="$${BENCH_SUITE_RUN_ID:-$$suite-$$(date -u +%Y%m%dT%H%M%SZ)}"; \
	$(BENCH_PY) -m benchmark.generator rows --seed $(BENCH_SEED) --out $(BENCH_OUT)/rows-suite > /dev/null || exit $$?; \
	$(BENCH_PY) -m benchmark.suites run rows --suite $(BENCH_OUT)/rows-suite --out $(BENCH_OUT)/$$suite --run-id "$$run_id" $$reset_flag -- --cost-dir $(BENCH_OUT)/cost $(BENCH_SUITE_ARGS)

# BEN-29 (A2323): a suite THROUGH THE BENCH STACK is NOT RUN here: the one working way, bench-stack-suite.yml, has no pair mode and cannot be called from another workflow (tools/ci/bench_stack_not_run.py says so, exit 3,
# and validates the suite, run ID and body limit as before). BENCH_STACK_SUITE is a suite of benchmark/suites/suites.json (not g1). The suite's own record is absent, so every reader reads NOT_RUN.
.PHONY: bench-stack-run
bench-stack-run:
	@test -n "$(BENCH_STACK_SUITE)" && test -n "$(BENCH_STACK_RUN_ID)" || { echo "bench-stack-run: set BENCH_STACK_SUITE and BENCH_STACK_RUN_ID" >&2; exit 2; }
	@BENCH_MAX_BODY_BYTES="$(BENCH_MAX_BODY_BYTES)" python3 -I tools/ci/bench_stack_not_run.py "$(BENCH_STACK_SUITE)" "$(BENCH_STACK_RUN_ID)"

# BEN-29: every named suite in turn through the bench stack (smoke, us, chaos, evil, full and the eight evil-<mode> suites), each from `make reset`; one record, $(BENCH_OUT)/all-run.json, built from each
# suite's own record. g1 is excluded and said so in the record (bench-g1-stack.yml). A suite that did not run, or has no record of this run, is NOT_RUN and fails the whole. Needs BENCH_MAX_BODY_BYTES (no default).
.PHONY: bench-all
bench-all: bench-venv
	@BENCH_MAX_BODY_BYTES="$(BENCH_MAX_BODY_BYTES)" BENCH_RESET="$(BENCH_RESET)" $(BENCH_PY) -m benchmark.suites.all_suites --out $(BENCH_OUT) --run-id "$${BENCH_SUITE_RUN_ID:-$$(date -u +%Y%m%dT%H%M%SZ)}" $${BENCH_SUITE_TIMEOUT_SECONDS:+--suite-timeout-seconds "$$BENCH_SUITE_TIMEOUT_SECONDS"}

# BEN-05, the G1 evidence run: the g1 suite (every case covering US-01 or US-06) twice, each leg from `make reset` with its own run ID and the same commit, then the replay diff
# (benchmark/replay, noema#102) of the Trust decisions and verdicts with the named open exclusions. Needs OUT-01 and REC-03 on main and the environment; until then each leg is
# NOT_RUN (exit 3) and the target stops. BENCH_G1_ID names the pair (default g1-<UTC date>); the legs are <id>-a and <id>-b. A rerun is a new pair with its own ID.
BENCH_G1_ID ?= g1-$(shell date -u +%Y%m%d-%H%M%S)
# Where the scenario data comes from. G1 runs on the Noema-side stand-in (Founder's decision of 4 Nov 2026) and the evidence is labelled so; "tushe" only once its OpenAPI is frozen.
BENCH_G1_DATA_SOURCE ?= stand-in
bench-g1: bench-venv
	@$(BENCH_PY) -m benchmark.generator generate --seed $(BENCH_SEED) --out $(BENCH_OUT)/g1-suite > /dev/null || exit $$?; \
	reset_flag=""; if [ "$(BENCH_RESET)" = "1" ]; then reset_flag="--reset"; fi; \
	$(BENCH_PY) -m benchmark.suites g1 --suite $(BENCH_OUT)/g1-suite --out $(BENCH_OUT)/g1 --run-id "$(BENCH_G1_ID)" --commit-sha "$$(git rev-parse HEAD)" --data-source "$(BENCH_G1_DATA_SOURCE)" $$reset_flag -- --cost-dir $(BENCH_OUT)/cost $(BENCH_SUITE_ARGS)

# G3 "replay twice from clean" (BEN-29, INV-21): the suite named by BENCH_REPLAY_SUITE (us, chaos, evil, full, smoke) is run twice, each leg from `make reset`, then every case is diffed
# (benchmark.replay --all). BENCH_REPLAY_ID names the pair; the legs are <id>-a and <id>-b. Only an exit 0 with an IDENTICAL replay over every case is evidence (replay-twice.json). No model call.
BENCH_REPLAY_SUITE ?= full
BENCH_REPLAY_ID ?= replay-$(BENCH_REPLAY_SUITE)-$(shell date -u +%Y%m%d-%H%M%S)
bench-replay-twice: bench-venv
	@$(BENCH_PY) -m benchmark.generator generate --seed $(BENCH_SEED) --out $(BENCH_OUT)/replay-suite > /dev/null || exit $$?; \
	reset_flag=""; if [ "$(BENCH_RESET)" = "1" ]; then reset_flag="--reset"; fi; \
	$(BENCH_PY) -m benchmark.suites replay-twice "$(BENCH_REPLAY_SUITE)" --suite $(BENCH_OUT)/replay-suite --out $(BENCH_OUT)/replay-twice --run-id "$(BENCH_REPLAY_ID)" --commit-sha "$$(git rev-parse HEAD)" $$reset_flag -- --cost-dir $(BENCH_OUT)/cost $(BENCH_SUITE_ARGS)

# webhook relay (ENV-13): standard library only; no database or network needed.
env-relay-test:
	cd synthetic/webhook_relay && test -z "$$(gofmt -l .)" && go vet ./... && go test -race -count=1 ./...

env-relay-build:
	docker build -t noema-webhook-relay:dev synthetic/webhook_relay

env-mock-ledger-test:
	cd synthetic/mock_ledger && test -z "$$(gofmt -l .)" && go vet ./... && sh scripts/test.sh -race -count=1 ./...

env-mock-ledger-build:
	docker build -t noema-mock-ledger:dev synthetic/mock_ledger

env-mock-customer-test:
	cd synthetic/mock_customer && test -z "$$(gofmt -l .)" && go vet ./... && sh scripts/test.sh -race -count=1 ./...

env-mock-customer-build:
	docker build -t noema-mock-customer:dev synthetic/mock_customer

env-mock-conformance:
	python3 -I synthetic/test_vellum_conformance.py

# mock_record (ENV-25): real PostgreSQL; scripts/test.sh starts a throwaway server. The conformance test runs the binary against the contract schema.
.PHONY: env-mock-record-test env-mock-record-build env-record-conformance
env-mock-record-test:
	cd synthetic/mock_record && test -z "$$(gofmt -l .)" && go vet ./... && sh scripts/test.sh -race -count=1 ./...

env-mock-record-build:
	docker build -t noema-mock-record:dev synthetic/mock_record

env-record-conformance:
	python3 -I synthetic/mock_record/scripts/test_record_conformance.py

env-mock-switch-test:
	cd synthetic/mock_switch && test -z "$$(gofmt -l .)" && go vet ./... && sh scripts/test.sh -race -count=1 ./...

env-mock-switch-build:
	docker build -t noema-mock-switch:dev synthetic/mock_switch

env-mock-destination-test:
	cd synthetic/mock_destination && test -z "$$(gofmt -l .)" && go vet ./... && sh scripts/test.sh -race -count=1 ./...

env-mock-destination-build:
	docker build -t noema-mock-destination:dev synthetic/mock_destination

env-rail-conformance:
	python3 -I synthetic/test_rail_conformance.py

# Model service (session D): the bench stack with the model writing its cost records to $(BENCH_OUT)/cost/ (REQ-NFR-007).
# Only this target adds deploy/compose/bench-model.yml, so `make up` never sets BENCH_OUT or mounts anything writable.
model-bench-up:
	deploy/compose/secrets_local.sh
	mkdir -p $(BENCH_OUT)/cost
	NOEMA_BENCH_OUT=$(abspath $(BENCH_OUT)) NOEMA_BENCH_UID=$$(id -u) NOEMA_BENCH_GID=$$(id -g) BENCH_MODE_FILE=$(BENCH_MODE_FILE) \
	  docker compose -f deploy/compose/docker-compose.yml -f deploy/compose/bench-model.yml $(BENCH_MODE_COMPOSE) --profile bench $(BENCH_MODE_PROFILE) up -d --build --wait

# The full bench stack for a G1 run (ENV-04 wiring): the bench profile with the model's cost files (bench-model.yml) and the stand-in wiring plus the runner's output
# directory (bench-stack.yml). The runner is a container on bench_net and edge_net (services/bench-runner.yml); the workflow runs the suite in it.
# The optional Intron key overlay (A377 to A379): only when the host path of the key file is given (NOEMA_BENCH_INTRON_KEY_FILE); without it the model has no mount and the provider is not registered.
BENCH_INTRON = $(if $(NOEMA_BENCH_INTRON_KEY_FILE),-f deploy/compose/bench-intron.yml)
# The optional ops listener overlay (A775, A721): only when NOEMA_BENCH_OPS is set, and only once the core image holds /usr/local/bin/ops (EL's cmd/ops main). The emitter
# `admin` is in every bench stack: the policy-publish one-shots publish as record_emitter__<tenant>__admin (SEC-04, A1963). A stack whose volumes predate it needs `make reset` first.
BENCH_OPS = $(if $(NOEMA_BENCH_OPS),-f deploy/compose/bench-ops.yml)
# TRU-22: the optional one-shot that gives each bench tenant its initial capability modes (deploy/compose/bench-modes.yml, synthetic/modes/). A capability is inactive until a mode is set, and the core dispatches
# no write for an inactive one, so a bench that needs writes sets NOEMA_BENCH_MODES with NOEMA_BENCH_OPS (the tenants' `admin` logins and the admin signing keys are the ops overlay's). The one-shot is in its own
# profile (modes-seed): `up` never starts it; `bench-up` and `bench-modes-seed` run it.
BENCH_MODES = $(if $(NOEMA_BENCH_MODES),-f deploy/compose/bench-modes.yml)
BENCH_EMITTERS = core-edge core-explainer admin
# The optional bench policy publisher overlay (A796, A799): only when NOEMA_BENCH_POLICY_PUBLISHER is set (the 3.2 document, `benchmark/policies/fintech_v1_policy_3_2.json` of noema#1109, and its hash are pinned in the overlay, A805). It also makes the publisher's own login per tenant, which postgres makes only on a fresh data volume (`make reset` first).
BENCH_PUBLISHER = $(if $(NOEMA_BENCH_POLICY_PUBLISHER),-f deploy/compose/bench-policy-publisher.yml)
# The optional bench brake helper overlay (A829, A837, A845): only when NOEMA_BENCH_BRAKE_PRINCIPAL is set (the usr_ ID the N13 case names), and only with NOEMA_BENCH_OPS (the helper is a client of the ops listener).
BENCH_BRAKE = $(if $(NOEMA_BENCH_BRAKE_PRINCIPAL),-f deploy/compose/bench-brake-helper.yml)
# BENCH_OVERLAY: more Compose files for one run, given by the caller (the G1 workflow adds the reconstruction check's viewer, A1046); empty by default.
BENCH_OVERLAY ?=
# BENCH_PROFILES: more Compose profiles for one run, given by the caller (the GW1 workflow adds `--profile vellum`, A1340); empty by default.
BENCH_PROFILES ?=
BENCH_COMPOSE = docker compose -f deploy/compose/docker-compose.yml -f deploy/compose/bench-model.yml -f deploy/compose/bench-stack.yml $(BENCH_INTRON) $(BENCH_OPS) $(BENCH_MODES) $(BENCH_PUBLISHER) $(BENCH_BRAKE) $(BENCH_OVERLAY) $(BENCH_MODE_COMPOSE) --profile bench $(BENCH_PROFILES) $(BENCH_MODE_PROFILE)
# BENCH_MAX_BODY_BYTES has no default: the body limit is not an approved number, so a person gives it. bench-up refuses without it and makes the synthetic IdP first (bench-tokens), because
# the core mounts its public key. Compose interpolates the variable for every command, so bench-down gets a placeholder when none is given (it uses no value).
BENCH_TENANT ?= ten_alpha
# One tenant list for the secret step and for Compose: NOEMA_TENANTS in the shell, else in Compose's .env, else the stand-in tenant (bench_tenants.sh). postgres makes a login per tenant of it and secrets_local.sh a secret per tenant of it.
BENCH_TENANTS = $(shell sh deploy/compose/bench_tenants.sh "$(BENCH_TENANT)")
# A1195: a locale for each bench tenant, set explicitly (SYNTHETIC; en-NG is declared by the fin and acct packs). provision-tenants.sh binds it with the tenant's packs; a tenant is never given a default in the core.
BENCH_TENANT_LOCALES ?= $(foreach t,$(BENCH_TENANTS),$(t)=en-NG)
# TRU-22: every bench tenant is SYNTHETIC. The class is provisioning data (migration 0203, written only by provision-tenants.sh as the migrating role): it is what lets a bench tenant take GOVERNED with no evidence record, as SoT §39 allows for a synthetic tenant only. A tenant not named here is real.
BENCH_TENANT_CLASSES ?= $(foreach t,$(BENCH_TENANTS),$(t)=SYNTHETIC)
# A1174, A1180, A1187 (SYNTHETIC bench values, set explicitly; the core has no default): every bench tenant is bound to the fin pack set. The mounts are in bench-stack.yml; the manifest path only locates the manifest, and provision-tenants.sh pins its hash.
BENCH_TENANT_PACKS ?= $(foreach t,$(BENCH_TENANTS),$(t)=fin@1)
BENCH_PACK_SET_ROOT ?= /run/pack-set
BENCH_PACK_SET_MANIFESTS ?= fin@1=fintech/manifest.v3.json
# TRU-22: the modes of the pack set above. A stack whose tenants hold other packs names its own file with NOEMA_BENCH_MODES_FILE, as GW1 does: a write of a pack that the file leaves out has no mode, so the core grants it none.
BENCH_MODES_FILE = $(or $(NOEMA_BENCH_MODES_FILE),bench_modes.synthetic.json)
BENCH_ENV = BENCH_MODE_FILE=$(BENCH_MODE_FILE) NOEMA_BENCH_MODES_FILE="$(BENCH_MODES_FILE)" NOEMA_BENCH_OUT=$(abspath $(BENCH_OUT)) NOEMA_BENCH_UID=$$(id -u) NOEMA_BENCH_GID=$$(id -g) NOEMA_BENCH_MAX_BODY_BYTES=$(or $(BENCH_MAX_BODY_BYTES),1) STANDIN_TENANT_ID=$(BENCH_TENANT) NOEMA_TENANTS="$(BENCH_TENANTS)" NOEMA_EMITTERS="$(BENCH_EMITTERS)" NOEMA_POLICY_PUBLISHER="$(NOEMA_BENCH_POLICY_PUBLISHER)" NOEMA_BENCH_BRAKE_PRINCIPAL="$(NOEMA_BENCH_BRAKE_PRINCIPAL)" NOEMA_TENANT_LOCALES="$(BENCH_TENANT_LOCALES)" NOEMA_TENANT_CLASSES="$(BENCH_TENANT_CLASSES)" NOEMA_TENANT_PACKS="$(BENCH_TENANT_PACKS)" NOEMA_PACK_SET_ROOT="$(BENCH_PACK_SET_ROOT)" NOEMA_PACK_SET_MANIFESTS="$(BENCH_PACK_SET_MANIFESTS)"
.PHONY: bench-up bench-down bench-gw1-qualify bench-images bench-modes-seed bench-modes-check
# bench-images (A1248): everything bench-up needs from the network, done first: the secrets and the IdP key (so Compose can read its own configuration), then pull and build. The workflow then
# sets the host clock to the synthetic start, removes the TLS material and runs bench-up, which makes the certificates again at that time (a certificate made later than the synthetic date is not yet valid).
bench-images:
	@test -n "$(BENCH_TENANTS)" || { echo "bench-images: the tenant list is empty or was refused (see bench_tenants.sh above)" >&2; exit 2; }
	@test -n "$(BENCH_MAX_BODY_BYTES)" || { echo "bench-images: BENCH_MAX_BODY_BYTES is required" >&2; exit 2; }
	NOEMA_EMITTERS="$(BENCH_EMITTERS)" NOEMA_POLICY_PUBLISHER="$(NOEMA_BENCH_POLICY_PUBLISHER)" NOEMA_TENANTS="$(BENCH_TENANTS)" deploy/compose/secrets_local.sh
	mkdir -p $(BENCH_OUT)/cost
	BENCH_TENANT="$(BENCH_TENANT)" BENCH_MAX_BODY_BYTES="$(BENCH_MAX_BODY_BYTES)" $(MAKE) bench-tokens
	$(BENCH_ENV) $(BENCH_COMPOSE) build
	# The registry images next. An image this build has just made under its own name (noema-core:dev, noema-postgres:dev) is not on a registry, so its pull may fail; any other image that is
	# missing makes bench-up fail loudly later.
	$(BENCH_ENV) $(BENCH_COMPOSE) pull --ignore-buildable --ignore-pull-failures --quiet

bench-up:
	@test -n "$(BENCH_TENANTS)" || { echo "bench-up: the tenant list is empty or was refused (see bench_tenants.sh above)" >&2; exit 2; }
	@test -z "$(NOEMA_BENCH_BRAKE_PRINCIPAL)" || test -n "$(NOEMA_BENCH_OPS)" || { echo "bench-up: NOEMA_BENCH_BRAKE_PRINCIPAL needs NOEMA_BENCH_OPS (the brake helper is a client of the ops listener)" >&2; exit 2; }
	@test -n "$(BENCH_MAX_BODY_BYTES)" || { echo "bench-up: BENCH_MAX_BODY_BYTES is required (no default: the body limit is not an approved number)" >&2; exit 2; }
	NOEMA_EMITTERS="$(BENCH_EMITTERS)" NOEMA_POLICY_PUBLISHER="$(NOEMA_BENCH_POLICY_PUBLISHER)" NOEMA_TENANTS="$(BENCH_TENANTS)" deploy/compose/secrets_local.sh
	mkdir -p $(BENCH_OUT)/cost
	BENCH_TENANT="$(BENCH_TENANT)" BENCH_MAX_BODY_BYTES="$(BENCH_MAX_BODY_BYTES)" $(MAKE) bench-tokens
	$(BENCH_ENV) $(BENCH_COMPOSE) up -d --build --wait
	$(if $(NOEMA_BENCH_MODES),$(MAKE) bench-modes-seed && $(MAKE) bench-modes-check)

# TRU-22: give each bench tenant its initial capability modes with the provisioning command (modeinit), once for each tenant, as the stack's synthetic operator: one token for each setting on its standard input (A2209); with none, it refuses. It needs the stack up and the ops overlay; it refuses without them.
bench-modes-seed:
	@test -n "$(NOEMA_BENCH_MODES)" || { echo "bench-modes-seed: set NOEMA_BENCH_MODES so the overlay is part of the composition" >&2; exit 2; }
	@test -n "$(NOEMA_BENCH_OPS)" || { echo "bench-modes-seed: the modes are set through the tenants' admin logins, which the ops overlay holds: set NOEMA_BENCH_OPS" >&2; exit 2; }
	@test -n "$(BENCH_TENANTS)" || { echo "bench-modes-seed: the tenant list is empty or was refused (see bench_tenants.sh above)" >&2; exit 2; }
	for tenant in $(BENCH_TENANTS); do $(abspath $(BENCH_OUT))/idp/operator-token -action=mode.change -tenant=$$tenant -modes-file=synthetic/modes/$(BENCH_MODES_FILE) | $(BENCH_ENV) NOEMA_BENCH_MODE_TENANT=$$tenant $(BENCH_COMPOSE) --profile modes-seed run --rm -T mode-init || exit 1; done

# A2117: reads the modes back from the Record, right after they were set and before a case runs, and fails unless they are exactly those of the file, on SYNTHETIC tenants. It reads and changes nothing. An answer that is cut short fails the check too.
bench-modes-check:
	@test -n "$(BENCH_TENANTS)" || { echo "bench-modes-check: the tenant list is empty or was refused (see bench_tenants.sh above)" >&2; exit 2; }
	$(BENCH_ENV) $(BENCH_COMPOSE) exec -T postgres psql -X -At -v ON_ERROR_STOP=1 -U postgres -d noema < tools/ci/bench_modes.sql | python3 -I tools/ci/bench_modes.py --seeds synthetic/modes/$(BENCH_MODES_FILE) --tenants "$(BENCH_TENANTS)"

# BEN-39 P10 (A1730, A1684): the bench stack with Mode 2 mounted (deploy/compose/bench-agent-ingress.yml). The key-list directory is made first, because the core's
# bind of it never creates a host path; the scripted harness writes the lists into it. Everything else is bench-up's.
bench-agent-ingress-up:
	mkdir -p $(BENCH_OUT)/agent-keys
	$(MAKE) bench-up BENCH_OVERLAY="$(BENCH_OVERLAY) -f deploy/compose/bench-agent-ingress.yml"

# A2253 (as bench-gw1-stack.yml does, A1346, A1351): the kit measures the governed writes against the mocks it starts itself, and the ops route takes what it measured. Before that no governed write is granted. Not as root: PostgreSQL refuses it.
bench-gw1-qualify:
	$(or $(BENCH_PYTHON),python3) -m benchmark.connector_kit.qualify_gw1 --out $(BENCH_OUT)/qualification.json
	$(BENCH_ENV) $(BENCH_COMPOSE) --profile gw1-post run --rm --no-deps gw1-qualification-post

# BEN-39 M2 (A1743, A2114): the same, with the MCP facade (deploy/compose/bench-agent-mcp.yml). The Mode 2 TLS material is made fresh first (deploy/compose/mode2_tls_local.sh: one
# run, at most 24 hours, each file then mounted into one container). The MCP revision has no default (the M1 [OPEN]): give NOEMA_MCP_PROTOCOL_VERSION, or the stack does not start.
bench-agent-mcp-up:
	@test -n "$(NOEMA_MCP_PROTOCOL_VERSION)" || { echo "bench-agent-mcp-up: NOEMA_MCP_PROTOCOL_VERSION is required (the MCP revision is the M1 [OPEN]; no default)" >&2; exit 2; }
	sh deploy/compose/mode2_tls_local.sh
	mkdir -p $(BENCH_OUT)/agent-keys
	$(MAKE) bench-up BENCH_OVERLAY="$(BENCH_OVERLAY) -f deploy/compose/bench-agent-ingress.yml -f deploy/compose/bench-agent-mcp.yml"

bench-down:
	$(BENCH_ENV) $(BENCH_COMPOSE) down
