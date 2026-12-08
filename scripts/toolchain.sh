#!/bin/sh
# Prints the toolchain that builds the helper.
set -eu
xcrun swiftc --version 2>/dev/null | head -n 1
echo "macOS SDK $(xcrun --show-sdk-version)"
