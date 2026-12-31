# Local settings, if any. See .env.example.
-include .env
export FORMSNEXUS_ALERT_EMAIL

CDK := npx --yes aws-cdk@2.1153.0
MOCKERY := go run github.com/vektra/mockery/v3@v3.10.0
LINT_VERSION := $(shell cat .golangci-lint-version)

# check runs everything a change must pass. With -j the steps run in parallel.
.PHONY: check
check: fmt vet lint test synth

.PHONY: fmt
fmt:
	@files=$$(gofmt -l .) || exit 1; \
	if [ -n "$$files" ]; then echo "run gofmt -w on:"; echo "$$files"; exit 1; fi

# The next steps read the mocks, so these are generated first. CI fails if they
# differ from the committed ones.
.PHONY: mocks
mocks:
	$(MOCKERY)

.PHONY: vet
vet: mocks
	go vet ./...

.PHONY: lint
lint: mocks
	@golangci-lint version --short | grep -qxF "$(LINT_VERSION:v%=%)" || \
		{ echo "golangci-lint $(LINT_VERSION) is required"; exit 1; }
	golangci-lint run

.PHONY: test
test: mocks
	go test ./...

.PHONY: synth
synth: synth-dev synth-prod

# Each environment has its own output directory, so both can run at once.
.PHONY: synth-dev synth-prod
synth-dev synth-prod: synth-%:
	$(CDK) synth --quiet --context env=$* --output cdk.out/$*
