.PHONY: build tools frontend target test test-proton clean

build: tools frontend
	go build -tags production -trimpath -ldflags "-s -w" -o dist/hexolium .

frontend:
	wails3 generate bindings -ts -silent -d frontend/bindings
	cd frontend && pnpm install --frozen-lockfile && pnpm build

tools:
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/hexolium-agent.exe ./cmd/hexolium-agent
	cp dist/hexolium-agent.exe internal/companion/files/
	go build -trimpath -o dist/ ./cmd/catalyst

target:
	mkdir -p dist
	i686-w64-mingw32-gcc -O1 -Wall -Wextra -mwindows -o dist/target32.exe test/target/target.c
	x86_64-w64-mingw32-gcc -O1 -Wall -Wextra -mwindows -o dist/target64.exe test/target/target.c

test:
	go test -race ./...

test-proton: tools target
	go test -count=1 -v -tags proton ./test/proton

clean:
	rm -rf dist
