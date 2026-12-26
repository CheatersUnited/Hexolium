SERVER_ADDRESS ?= https://api.hexolium.xyz
UPDATE_PUBLIC_KEY ?= packaging/update.pub
RELEASE := dist/release
RELEASE_FILES := $(addprefix $(RELEASE)/hexolium-,windows-amd64.zip linux-amd64.tar.gz)
DOWNLOAD_ADDRESS = https://github.com/CheatersUnited/Hexolium/releases/download/v$(VERSION)/
RELEASE_FLAGS = -s -w -X main.version=$(VERSION) -X main.serverAddress=$(SERVER_ADDRESS) \
	-X main.updateKey=$(shell base64 -w0 $(UPDATE_PUBLIC_KEY)) $(EXTRA_FLAGS)
WAILS_VERSION = $(shell go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3)

.PHONY: build tools frontend target test test-proton test-native clean release-check release release-sign release-container

build: tools frontend
	go build -tags production -trimpath -ldflags "-s -w" -o dist/hexolium .

frontend:
	wails3 generate bindings -ts -silent -d frontend/bindings
	cd frontend && pnpm install --frozen-lockfile && pnpm build

tools:
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -H=windowsgui" -o dist/hexolium-agent.exe ./cmd/hexolium-agent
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

release-check:
	@echo "$(VERSION)" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$$' || { echo "Set VERSION, for example VERSION=1.0.0"; exit 1; }
	@test -s "$(UPDATE_PUBLIC_KEY)" || { echo "$(UPDATE_PUBLIC_KEY) is missing. See the section about releases in README.md"; exit 1; }

release: release-check tools frontend
	rm -rf $(RELEASE)
	mkdir -p $(RELEASE)/build
	sed 's/@VERSION@/$(VERSION)/' packaging/windows/info.json > $(RELEASE)/build/info.json
	sed 's/@VERSION@/$(VERSION)/' packaging/windows/app.manifest > $(RELEASE)/build/app.manifest
	wails3 generate syso -arch amd64 -icon packaging/windows/icon.ico -manifest $(RELEASE)/build/app.manifest \
		-info $(RELEASE)/build/info.json -out hexolium_windows_amd64.syso
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags production -trimpath -buildvcs=false \
		-ldflags "$(RELEASE_FLAGS) -H=windowsgui" -o $(RELEASE)/build/Hexolium.exe .
	rm hexolium_windows_amd64.syso
	go build -tags production -trimpath -buildvcs=false -ldflags "$(RELEASE_FLAGS)" -o $(RELEASE)/build/hexolium .
	wails3 generate webview2bootstrapper -dir $(RELEASE)/build
	makensis -V2 -DVERSION=$(VERSION) -DAPPLICATION=$(CURDIR)/$(RELEASE)/build/Hexolium.exe -DLICENSE=$(CURDIR)/LICENSE \
		-DWEBVIEW=$(CURDIR)/$(RELEASE)/build/MicrosoftEdgeWebview2Setup.exe \
		-DOUTPUT=$(CURDIR)/$(RELEASE)/hexolium-windows-amd64-setup.exe $(CURDIR)/packaging/windows/installer.nsi
	cd $(RELEASE)/build && zip -q ../hexolium-windows-amd64.zip Hexolium.exe
	tar -czf $(RELEASE)/hexolium-linux-amd64.tar.gz -C $(RELEASE)/build --owner=0 --group=0 hexolium
	for format in deb rpm archlinux; do \
		VERSION=$(VERSION) wails3 tool package -name hexolium-linux-amd64 -format $$format \
			-config packaging/linux/package.yaml -out $(RELEASE) || exit 1; \
	done
	rm -rf $(RELEASE)/build

release-sign: release-check
	@test -s "$(UPDATE_PRIVATE_KEY)" || { echo "Set UPDATE_PRIVATE_KEY to the file with the private key"; exit 1; }
	wails3 updater manifest -version $(VERSION) -key $(UPDATE_PRIVATE_KEY) -url-prefix $(DOWNLOAD_ADDRESS) \
		-output $(RELEASE)/manifest.json $(RELEASE_FILES)
	wails3 updater verify -manifest $(RELEASE)/manifest.json -publickey $(UPDATE_PUBLIC_KEY)
	cd $(RELEASE) && sha256sum hexolium-* > checksums.txt

release-container: release-check
	docker build --build-arg WAILS_VERSION=$(WAILS_VERSION) --tag hexolium-release packaging
	rm -rf $(RELEASE)
	mkdir -p $(RELEASE)
	docker run --rm --user $(shell id -u):$(shell id -g) --volume $(CURDIR):/source:ro --volume $(CURDIR)/$(RELEASE):/release \
		--env VERSION=$(VERSION) --env SERVER_ADDRESS=$(SERVER_ADDRESS) --env UPDATE_PUBLIC_KEY=$(UPDATE_PUBLIC_KEY) \
		--env EXTRA_FLAGS="$(EXTRA_FLAGS)" hexolium-release /source/packaging/build.sh

clean:
	rm -rf dist
