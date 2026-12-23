APP_NAME := Kairo
BUILD_DIR := build
APP_BUNDLE := $(BUILD_DIR)/$(APP_NAME).app
CONTENTS_DIR := $(APP_BUNDLE)/Contents
MACOS_DIR := $(CONTENTS_DIR)/MacOS
FRAMEWORKS_DIR := $(CONTENTS_DIR)/Frameworks
RESOURCES_DIR := $(CONTENTS_DIR)/Resources
APP_ICON := assets/brand/$(APP_NAME).icns
NATIVE_DIR := native/macos
NATIVE_LIB := libkairo_macos.dylib
NATIVE_STAGE := $(BUILD_DIR)/native/$(NATIVE_LIB)
GO ?= go
# The native SwiftPM build avoids invalid platform search paths emitted by
# the current standalone Command Line Tools build system.
SWIFT_BUILD_FLAGS := --build-system native
SWIFT_BUILD := ../../scripts/swift-build.sh

.PHONY: all native build build-app test vet lint verify clean

all: build-app

native:
	cd $(NATIVE_DIR) && $(SWIFT_BUILD) build $(SWIFT_BUILD_FLAGS) -c release
	@mkdir -p $(BUILD_DIR)/native
	@BIN_DIR="$$(cd $(NATIVE_DIR) && $(SWIFT_BUILD) build $(SWIFT_BUILD_FLAGS) -c release --show-bin-path)"; \
		cp "$$BIN_DIR/$(NATIVE_LIB)" "$(NATIVE_STAGE)"
	# Drop debug and local symbols, keeping the bridge's exported entry points.
	strip -S -x "$(NATIVE_STAGE)"
	install_name_tool -id @rpath/$(NATIVE_LIB) "$(NATIVE_STAGE)"

build: build-app

# Preserve inlining in hot standard packages, reduce inline metadata elsewhere.
RELEASE_GOFLAGS := -gcflags=all=-l -gcflags=runtime/...= -gcflags=internal/...= -gcflags=image/...= -gcflags=crypto/...=

build-app: native $(APP_ICON)
	CGO_ENABLED=0 $(GO) build -tags mygo_noinspector -trimpath $(RELEASE_GOFLAGS) -ldflags="-s -w -funcalign=4" -o $(BUILD_DIR)/$(APP_NAME) ./cmd/kairo
	rm -rf "$(APP_BUNDLE)"
	mkdir -p "$(MACOS_DIR)" "$(FRAMEWORKS_DIR)" "$(RESOURCES_DIR)"
	cp "$(BUILD_DIR)/$(APP_NAME)" "$(MACOS_DIR)/$(APP_NAME)"
	cp "$(NATIVE_STAGE)" "$(FRAMEWORKS_DIR)/$(NATIVE_LIB)"
	install_name_tool -id @rpath/$(NATIVE_LIB) "$(FRAMEWORKS_DIR)/$(NATIVE_LIB)"
	cp packaging/Info.plist "$(CONTENTS_DIR)/Info.plist"
	bash packaging/version.sh stamp "$(CONTENTS_DIR)/Info.plist"
	cp "$(APP_ICON)" "$(RESOURCES_DIR)/"
	@MOEJS_DIR="$$($(GO) list -m -f '{{.Dir}}' github.com/MoeForge/moejs)"; \
		cp "$$MOEJS_DIR/LICENSE" "$(RESOURCES_DIR)/moejs-LICENSE" && \
		cp "$$MOEJS_DIR/THIRD_PARTY_NOTICES" "$(RESOURCES_DIR)/moejs-NOTICES"
	codesign --force --sign - "$(FRAMEWORKS_DIR)/$(NATIVE_LIB)"
	codesign --force --sign - --entitlements packaging/Kairo.entitlements "$(APP_BUNDLE)"
	codesign --verify --deep --strict "$(APP_BUNDLE)"

test:
	CGO_ENABLED=0 $(GO) test -race -count=1 ./...

vet:
	CGO_ENABLED=0 $(GO) vet ./...

lint:
	golangci-lint run

verify:
	cd $(NATIVE_DIR) && $(SWIFT_BUILD) build $(SWIFT_BUILD_FLAGS) -c release
	cd $(NATIVE_DIR) && $(SWIFT_BUILD) test $(SWIFT_BUILD_FLAGS) --no-parallel
	CGO_ENABLED=0 $(GO) vet ./...
	golangci-lint run
	CGO_ENABLED=0 $(GO) test -race -count=1 ./...
	$(MAKE) build-app
	codesign --verify --deep --strict "$(APP_BUNDLE)"

clean:
	rm -rf $(BUILD_DIR) $(NATIVE_DIR)/.build
