.PHONY: build target test test-proton clean

build:
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/hexolium-agent.exe ./cmd/hexolium-agent
	go build -trimpath -o dist/ ./cmd/catalyst

target:
	mkdir -p dist
	i686-w64-mingw32-gcc -O1 -Wall -Wextra -o dist/target32.exe test/target/target.c
	x86_64-w64-mingw32-gcc -O1 -Wall -Wextra -o dist/target64.exe test/target/target.c

test:
	go test -race ./...

test-proton: build target
	go test -count=1 -v -tags proton ./test/proton

clean:
	rm -rf dist
