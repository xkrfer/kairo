APP_NAME := Kairo
BUILD_DIR := build
APP_BUNDLE := $(BUILD_DIR)/$(APP_NAME).app
CONTENTS_DIR := $(APP_BUNDLE)/Contents
MACOS_DIR := $(CONTENTS_DIR)/MacOS
FRAMEWORKS_DIR := $(CONTENTS_DIR)/Frameworks
RESOURCES_DIR := $(CONTENTS_DIR)/Resources
ICONSET := $(BUILD_DIR)/$(APP_NAME).iconset
APP_ICON := $(BUILD_DIR)/$(APP_NAME).icns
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
	# Remove debug symbols containing absolute build paths before signing.
	strip -S "$(NATIVE_STAGE)"
	install_name_tool -id @rpath/$(NATIVE_LIB) "$(NATIVE_STAGE)"

build: build-app

$(APP_ICON): assets/brand/app-icon.png
	mkdir -p "$(ICONSET)"
	@set -e; for size in 16 32 128 256 512; do \
		base="$(ICONSET)/icon_$${size}x$${size}"; \
		sips -s format png -Z $$size "$<" --out "$$base.png" >/dev/null; \
		sips -s format png -Z $$((size * 2)) "$<" --out "$$base@2x.png" >/dev/null; \
	done
	iconutil -c icns "$(ICONSET)" -o "$@"

build-app: native $(APP_ICON)
	CGO_ENABLED=0 $(GO) build -tags mygo_noinspector -trimpath -ldflags="-s -w" -o $(BUILD_DIR)/$(APP_NAME) ./cmd/kairo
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
