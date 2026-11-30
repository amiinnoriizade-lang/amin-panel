APP=amin-panel
VERSION?=0.1.0-dev
LDFLAGS=-s -w -X github.com/amiinnoriizade-lang/amin-panel/internal/httpapi.Version=$(VERSION)

.PHONY: test build clean

test:
	go test ./...

build:
	mkdir -p dist
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(APP) ./cmd/amin-panel

clean:
	rm -rf dist
