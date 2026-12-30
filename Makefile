# Local settings, if any. See .env.example.
-include .env
export FORMSNEXUS_ALERT_EMAIL

CDK := npx --yes aws-cdk@2.1153.0
LINT_VERSION := $(shell cat .golangci-lint-version)

# check runs everything a change must pass. With -j the steps run in parallel.
.PHONY: check
check: fmt vet lint test synth

.PHONY: fmt
fmt:
	@files=$$(gofmt -l .) || exit 1; \
	if [ -n "$$files" ]; then echo "run gofmt -w on:"; echo "$$files"; exit 1; fi

.PHONY: vet
vet:
	go vet ./...

.PHONY: lint
lint:
	@golangci-lint version --short | grep -qxF "$(LINT_VERSION:v%=%)" || \
		{ echo "golangci-lint $(LINT_VERSION) is required"; exit 1; }
	golangci-lint run

.PHONY: test
test:
	go test ./...

# The CDK rejects a stack without resources. Add synth-dev here when dev has one.
.PHONY: synth
synth: synth-prod

# Each environment has its own output directory, so both can run at once.
.PHONY: synth-dev synth-prod
synth-dev synth-prod: synth-%:
	$(CDK) synth --quiet --context env=$* --output cdk.out/$*
