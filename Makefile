.PHONY: build tools frontend target test test-proton test-native clean

build: tools frontend
	go build -tags production -trimpath -ldflags "-s -w" -o dist/hexolium .

frontend:
	wails3 generate bindings -ts -silent -d frontend/bindings
	cd frontend && pnpm install --frozen-lockfile && pnpm build

tools:
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/hexolium-agent.exe ./cmd/hexolium-agent
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o dist/hexolium-agent ./cmd/hexolium-agent
	cp dist/hexolium-agent.exe dist/hexolium-agent internal/companion/files/
	go build -trimpath -o dist/ ./cmd/catalyst

target:
	mkdir -p dist
	i686-w64-mingw32-gcc -O1 -Wall -Wextra -mwindows -o dist/target32.exe test/target/target.c
	x86_64-w64-mingw32-gcc -O1 -Wall -Wextra -mwindows -o dist/target64.exe test/target/target.c
	gcc -m32 -no-pie -O1 -Wall -Wextra -pthread -o dist/target32 test/target/target.c
	gcc -O1 -Wall -Wextra -pthread -o dist/target64 test/target/target.c

test:
	go test -race ./...

test-proton: tools target
	go test -count=1 -v -tags proton -run TestCatalystInsideProton ./test/proton

test-native: tools target
	go test -count=1 -v -tags proton -run TestCatalystOnLinux ./test/proton

clean:
	rm -rf dist
