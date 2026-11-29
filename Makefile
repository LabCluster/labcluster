# Common tasks. `make help` lists them.
BIN ?= bin
LAB ?=

.PHONY: help build test lint validate lab-test new-lab bins dev images clean

help: ## list targets
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

build: ## build bin/labcluster
	go build -o $(BIN)/labcluster ./cmd/labcluster

test: ## vet and unit tests (set TEST_DATABASE_URL for the Postgres tests)
	go vet ./...
	go test ./...

lint: ## formatting and vet
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
	go vet ./...

validate: build ## check every lab against the schema
	$(BIN)/labcluster lab validate labs

lab-test: build ## run lab CI on a real cluster: all labs, or LAB=<id>
	$(BIN)/labcluster lab test --bin-dir $(BIN) $(if $(LAB),--lab $(LAB)) labs

new-lab: ## scaffold a lab: make new-lab ID=<id> [TRACK=<track>]
	@hack/new-lab.sh "$(ID)" "$(TRACK)"

bins: ## download the pinned Kubernetes, KWOK and ttyd binaries into bin/
	hack/fetch-bins.sh $(BIN)

dev: ## run the whole platform locally on http://127.0.0.1:8080
	hack/dev-up.sh

images: ## build the container images locally
	docker build -t labcluster:dev .
	docker build -t labcluster-terminal:dev images/terminal

clean: ## remove build output
	rm -f $(BIN)/labcluster
