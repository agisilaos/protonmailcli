.PHONY: build test vet fmt fmt-check verify examples-check check-help update-help help-script-test session-script-test docs-check changelog-context release-check release-check-ci release release-dry-run

build:
	go build -o protonmailcli ./cmd/protonmailcli

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

fmt-check:
	@test -z "$$(gofmt -l cmd internal)"

verify:
	./scripts/verify.sh

examples-check:
	python3 -B tests/examples-test.py
	python3 -B examples/run.py --check

check-help:
	./scripts/check-help.sh

update-help:
	./scripts/update-help.sh

help-script-test:
	python3 tests/help-scripts-test.py

session-script-test:
	python3 tests/session-script-test.py

docs-check:
	./scripts/docs-check.sh

changelog-context:
	@if [ -z "$(VERSION)" ]; then echo "VERSION is required (e.g. make changelog-context VERSION=v0.1.0)"; exit 2; fi
	./scripts/changelog-context.sh "$(VERSION)"

release-check:
	@if [ -z "$(VERSION)" ]; then echo "VERSION is required (e.g. make release-check VERSION=v0.1.0)"; exit 2; fi
	./scripts/release-check.sh "$(VERSION)"

release-check-ci:
	./scripts/release-check.sh --ci

release:
	@if [ -z "$(VERSION)" ]; then echo "VERSION is required (e.g. make release VERSION=v0.1.0)"; exit 2; fi
	./scripts/release.sh "$(VERSION)"

release-dry-run:
	@if [ -z "$(VERSION)" ]; then echo "VERSION is required (e.g. make release-dry-run VERSION=v0.1.0)"; exit 2; fi
	./scripts/release.sh "$(VERSION)" --dry-run
