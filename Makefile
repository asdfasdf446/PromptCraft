PYTHON ?= .venv/bin/python
DURATION ?= 1800
PLAYERS ?= 1
DEV_HOST ?= 127.0.0.1
export PYTHONPATH := $(CURDIR)/sdk/python
export NO_PROXY := localhost,127.0.0.1,$(DEV_HOST)
export no_proxy := $(NO_PROXY)

.PHONY: experiment guide verify docs setup check server frontend build integration e2e camp survival benchmark soak deploy-dev

setup:
	cd frontend && npm ci
	uv venv --allow-existing .venv
	uv pip install --python $(PYTHON) -r sdk/python/requirements.txt

docs:
	python3 tools/check_decisions.py
	python3 tools/check_docs.py
	python3 tools/check_assets.py

check: docs
	bash -n scripts/deploy-dev.sh
	python3 -m compileall -q sdk/python tests scripts/world_backup.py scripts/simulate_survival.py
	cd backend && test -z "$$(gofmt -l .)" && go vet ./... && go test -race ./...

server:
	mkdir -p build
	cd backend && go build -trimpath -o ../build/promptcraft .

frontend:
	cd frontend && npm run typecheck && node --experimental-strip-types --test tests/world.test.mjs && npm run build

build: server frontend

integration: server
	$(PYTHON) -m unittest discover -s tests -v

verify: check build integration

e2e: build
	$(PYTHON) tests/local_server.py node frontend/tests/browser.mjs

camp: server
	$(PYTHON) tests/local_server.py $(PYTHON) tests/camp.py

survival:
	cd backend && PROMPTCRAFT_SOAK=1 go test ./game -run TestSurvivalSeeds -count=1 -v

benchmark:
	cd backend && go test ./game -run '^$$' -bench . -benchmem

soak: server
	$(PYTHON) tests/local_server.py $(PYTHON) tests/soak.py $(DURATION) $(PLAYERS)

deploy-dev: verify
	DEV_HOST=$(DEV_HOST) bash scripts/deploy-dev.sh

guide: build
	$(PYTHON) tests/local_server.py node frontend/tests/guide.mjs

experiment: server
	$(PYTHON) tests/local_server.py $(PYTHON) experiments/camp_agent.py
