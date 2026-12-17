.PHONY: build web embed server test test-go test-web run clean apple

build: web embed server

web:
	cd web && pnpm install --frozen-lockfile && pnpm build

embed:
	rm -rf server/internal/webui/dist
	cp -R web/dist server/internal/webui/dist

server:
	go build -o bin/orbipin ./server/cmd/orbipin

test: test-go test-web

test-go:
	go test ./...

test-web:
	cd web && pnpm typecheck

run:
	go run ./server/cmd/orbipin

apple:
	cd apple && xcodegen generate && xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPin -destination 'platform=iOS Simulator,name=iPhone 17 Pro' build CODE_SIGNING_ALLOWED=NO

clean:
	rm -rf bin web/dist
