# terraform-provider-firefly-iii — local dev helpers.
#
# Actual releases are cut by .github/workflows/release.yaml on every
# push to main; this Makefile only exists to shorten the local
# edit-build-test loop when iterating against a real terraform
# consumer (e.g. ~/code/personal-infra/firefly/base).
#
# Prereq: ~/.terraformrc contains a `dev_overrides` block pointing at
# ./bin for terraform.quanianitis.com/ian-cq/firefly-iii. Once that's
# in place, `make dev` in this repo followed by `terraform plan` in
# the consumer directory picks up the rebuilt binary immediately — no
# `terraform init`, no version bump, no publish.

BIN_DIR := bin
BIN     := $(BIN_DIR)/terraform-provider-firefly-iii

.PHONY: dev
dev: $(BIN_DIR)
	go build -o $(BIN) ./
	@echo "built $(BIN) — dev_overrides in ~/.terraformrc will pick it up on next terraform plan"

.PHONY: test
test:
	go test -race ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: check
check: vet test

.PHONY: clean
clean:
	rm -rf $(BIN_DIR) dist

$(BIN_DIR):
	mkdir -p $(BIN_DIR)
