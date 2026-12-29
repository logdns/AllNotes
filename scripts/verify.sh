#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$(go env GOPATH)/bin:$PATH"
# Fail closed if a required check is not installed.
command -v govulncheck
command -v gitleaks
# Public snapshots must not include personal tooling or signing inputs.
if git ls-files | grep -Ei '(^|/)(SKILL\.md|dev-[^/]*\.md|\.agents/|\.pi/)|\.(p12|pfx|pass|key|pem|jks|keystore|mobileprovision)$'; then
  echo 'Private file in the public source tree'
  exit 1
fi
go mod verify
go mod tidy -diff
git diff --check
unformatted=$(gofmt -l ./*.go internal)
if [[ -n "$unformatted" ]]; then printf 'Run gofmt on:\n%s\n' "$unformatted"; exit 1; fi
go vet ./...
go test -race -count=1 -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -1
govulncheck ./...
gitleaks git --no-banner --redact .
if [[ -n "$(git ls-files -ci --exclude-standard)" ]]; then
  echo 'Ignored files found in Git. Review: git ls-files -ci --exclude-standard'
  exit 1
fi
