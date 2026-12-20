.PHONY: build server release test test-go run clean apple

build: server

server:
	go build -o bin/orbipin ./server/cmd/orbipin

release:
	./deploy/build.sh

test: test-go

test-go:
	go test ./...

run:
	go run ./server/cmd/orbipin

apple:
	cd apple && xcodegen generate && xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPin -destination 'generic/platform=iOS Simulator' build CODE_SIGN_IDENTITY=-

clean:
	rm -f bin/orbipin
	rm -rf bin/release
