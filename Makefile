SWIFTC := xcrun swiftc
SWIFTFLAGS := -O -wmo -swift-version 6 -target arm64-apple-macos26.0 -file-compilation-dir .
SWIFT_SOURCES := $(sort $(wildcard swift/*.swift))
HELPER := internal/helper/macml-helper
TOOLCHAIN := swift/toolchain.txt
GOVULNCHECK := go tool -modfile=tools/go.mod govulncheck
SWIFT_FORMAT := xcrun swift-format

.PHONY: check test lint fmt fix tidy vuln swift-lint helper verify-helper

check: fmt fix tidy lint swift-lint test vuln

test:
	go test -race -shuffle=on ./...

lint:
	golangci-lint run ./...

fmt:
	golangci-lint fmt --diff ./...

fix:
	go fix -diff ./...

tidy:
	go mod tidy -diff

vuln:
	$(GOVULNCHECK) ./...

swift-lint:
	$(SWIFT_FORMAT) lint --strict -r swift

# helper rebuilds the embedded helper and records the toolchain that built it.
helper:
	$(SWIFTC) $(SWIFTFLAGS) -o $(HELPER) $(SWIFT_SOURCES)
	./scripts/toolchain.sh > $(TOOLCHAIN)

# verify-helper checks that the committed helper is what the Swift sources
# build to. The build is reproducible only with the recorded toolchain.
verify-helper:
	@./scripts/toolchain.sh | diff -u $(TOOLCHAIN) - || \
		{ echo "toolchain differs from $(TOOLCHAIN); install that Xcode or run make helper"; exit 1; }
	@tmp=$$(mktemp -d) && \
		$(SWIFTC) $(SWIFTFLAGS) -o $$tmp/macml-helper $(SWIFT_SOURCES) && \
		cmp $$tmp/macml-helper $(HELPER); \
		status=$$?; rm -rf $$tmp; \
		if [ $$status -ne 0 ]; then echo "$(HELPER) does not match the Swift sources; run make helper"; fi; \
		exit $$status
