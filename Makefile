BINARY := tickbox
GUI_BINARY := tickbox-gui
# Linux: load WebKitGTK 4.1 at run time, so no C compiler is needed.
GUI_TAGS := purego,gtk3
FRONTEND := internal/gui/frontend

.PHONY: build test lint run clean release-snapshot gui gui-frontend gui-bindings gui-run

build:
	go build -trimpath -ldflags "-s -w" -o $(BINARY) ./cmd/tickbox

test:
	go test -race ./...

lint:
	go vet ./...
	golangci-lint run

run: build
	./$(BINARY)

# The desktop app. The built frontend is committed, so "make gui" works
# without Node; run gui-frontend after changing internal/gui/frontend.
gui:
	CGO_ENABLED=0 go build -tags $(GUI_TAGS) -trimpath -ldflags "-s -w" -o $(GUI_BINARY) ./cmd/tickbox-gui

gui-run: gui
	./$(GUI_BINARY)

gui-frontend:
	cd $(FRONTEND) && pnpm install --frozen-lockfile && pnpm run check && pnpm run build

# Regenerates the TypeScript bindings after changing the Service methods.
gui-bindings:
	cd internal/gui && wails3 generate bindings -ts -d frontend/bindings -f "-tags=$(GUI_TAGS)" ./...

release-snapshot:
	goreleaser release --snapshot --clean

clean:
	$(RM) $(BINARY) $(GUI_BINARY)
	dist/
