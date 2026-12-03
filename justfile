binary_name := "stash"
dist_path := "dist"
test_dist := dist_path + "/test"
version := "1.4.2"
ldflags := "-s -w -X github.com/huffmanks/stash/internal/config.Version=" + version

vm_prefix := binary_name + "-"
vm_base := vm_prefix + "base-"
vm_test := vm_prefix + "test-"
vm_disk := "8"

tart_bin := "/Applications/tart.app/Contents/MacOS/tart"
tart_image := "ghcr.io/cirruslabs/macos-sequoia-base:latest"

# Default recipe
default: dev

# Remove build artifacts
clean:
    rm -rf {{dist_path}}

# Run locally
dev *args:
    go run main.go {{args}}

# Build local release binaries
build:
    goreleaser release --snapshot --clean

# Create and push a version tag
tag ver=version:
    git tag v{{ver}}
    git push origin v{{ver}}

# Publish GitHub release
release:
    GITHUB_TOKEN=$(gh auth token) goreleaser release --clean

# Build test binary
_build-test goos goarch:
    mkdir -p {{test_dist}}
    CGO_ENABLED=0 GOOS={{goos}} GOARCH={{goarch}} go build -ldflags="{{ldflags}}" -o {{test_dist}}/{{binary_name}}-{{goos}}-{{goarch}} main.go

# Get a macOS VM IP address
_macos-ip vm:
    {{tart_bin}} ip --wait 60 {{vm}}

# Link the test binary in a macOS VM
_macos-link vm arch:
    @ip=$(just _macos-ip {{vm}}); \
    ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null admin@"$ip" \
        'mkdir -p "$HOME/.local/bin" && ln -sf "/Volumes/My Shared Files/stash/{{binary_name}}-darwin-{{arch}}" "$HOME/.local/bin/{{binary_name}}"'

# Build or update the persistent base VM
vm-build target="debian" arch="arm64":
    @set -eu; \
    base="{{vm_base}}{{target}}"; \
    if [ "{{target}}" = "macos" ]; then \
        just _build-test darwin {{arch}}; \
        if ! {{tart_bin}} get "$base" >/dev/null 2>&1; then \
            {{tart_bin}} clone {{tart_image}} "$base"; \
        fi; \
        {{tart_bin}} stop "$base" 2>/dev/null || true; \
        trap '{{tart_bin}} stop "$base" >/dev/null 2>&1 || true' EXIT; \
        nohup {{tart_bin}} run --dir=stash:"{{justfile_directory()}}/{{test_dist}}" "$base" >/tmp/"$base".log 2>&1 & \
        just _macos-link "$base" {{arch}}; \
        {{tart_bin}} stop "$base"; \
        trap - EXIT; \
    else \
        just _build-test linux {{arch}}; \
        if limactl list -q | grep -qx "$base"; then \
            limactl stop "$base" 2>/dev/null || true; \
            limactl edit --mount-none "$base"; \
            limactl start "$base"; \
        else \
            limactl start --name="$base" --disk={{vm_disk}} --mount-none --tty=false template:{{target}}; \
        fi; \
        trap 'limactl stop "$base" >/dev/null 2>&1 || true' EXIT; \
        guest_home=$(limactl shell "$base" -- printenv HOME); \
        limactl shell "$base" -- mkdir -p "$guest_home/.local/bin"; \
        limactl copy "{{test_dist}}/{{binary_name}}-linux-{{arch}}" "$base:$guest_home/.local/bin/{{binary_name}}"; \
        limactl stop "$base"; \
        trap - EXIT; \
    fi

# Start a persistent VM
vm-up target="debian" arch="arm64":
    @set -eu; \
    name="{{vm_prefix}}{{target}}"; \
    base="{{vm_base}}{{target}}"; \
    if [ "{{target}}" = "macos" ]; then \
        just _build-test darwin {{arch}}; \
        if ! {{tart_bin}} get "$base" >/dev/null 2>&1; then \
            echo "Base VM not found. Run: just vm-build {{target}} {{arch}}"; \
            exit 1; \
        fi; \
        if ! {{tart_bin}} get "$name" >/dev/null 2>&1; then \
            {{tart_bin}} clone "$base" "$name"; \
        fi; \
        {{tart_bin}} stop "$name" 2>/dev/null || true; \
        nohup {{tart_bin}} run --dir=stash:"{{justfile_directory()}}/{{test_dist}}" "$name" >/tmp/"$name".log 2>&1 & \
        just _macos-link "$name" {{arch}}; \
    else \
        just _build-test linux {{arch}}; \
        if ! limactl list -q | grep -qx "$base"; then \
            echo "Base VM not found. Run: just vm-build {{target}} {{arch}}"; \
            exit 1; \
        fi; \
        if ! limactl list -q | grep -qx "$name"; then \
            limactl clone "$base" "$name" --mount-none; \
        fi; \
        limactl stop "$name" 2>/dev/null || true; \
        limactl start "$name"; \
        guest_home=$(limactl shell "$name" -- printenv HOME); \
        limactl shell "$name" -- mkdir -p "$guest_home/.local/bin"; \
        limactl copy "{{test_dist}}/{{binary_name}}-linux-{{arch}}" "$name:$guest_home/.local/bin/{{binary_name}}"; \
    fi

# Start a disposable VM
vm-test target="debian" arch="arm64":
    @set -eu; \
    reset_terminal() { \
        stty sane </dev/tty 2>/dev/null || true; \
        printf '\033[?25h' >/dev/tty 2>/dev/null || true; \
    }; \
    base="{{vm_base}}{{target}}"; \
    name="{{vm_test}}{{target}}"; \
    if [ "{{target}}" = "macos" ]; then \
        just _build-test darwin {{arch}}; \
        if ! {{tart_bin}} get "$base" >/dev/null 2>&1; then \
            echo "Base VM not found. Run: just vm-build {{target}} {{arch}}"; \
            exit 1; \
        fi; \
        {{tart_bin}} stop "$base" 2>/dev/null || true; \
        {{tart_bin}} delete "$name" 2>/dev/null || true; \
        {{tart_bin}} clone "$base" "$name"; \
        trap '{{tart_bin}} stop "$name" >/dev/null 2>&1 || true; {{tart_bin}} delete "$name" >/dev/null 2>&1 || true; reset_terminal' EXIT; \
        nohup {{tart_bin}} run --dir=stash:"{{justfile_directory()}}/{{test_dist}}" "$name" >/tmp/"$name".log 2>&1 & \
        just _macos-link "$name" {{arch}}; \
        ip=$(just _macos-ip "$name"); \
        ssh -t -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null admin@"$ip"; \
    else \
        if ! limactl list -q | grep -qx "$base"; then \
            echo "Base VM not found. Run: just vm-build {{target}} {{arch}}"; \
            exit 1; \
        fi; \
        just _build-test linux {{arch}}; \
        limactl stop "$base" 2>/dev/null || true; \
        limactl delete -f "$name" 2>/dev/null || true; \
        trap 'limactl delete -f "$name" >/dev/null 2>&1 || true; reset_terminal' EXIT; \
        limactl clone "$base" "$name" --mount-none --start; \
        guest_home=$(limactl shell "$name" -- printenv HOME); \
        limactl shell "$name" -- mkdir -p "$guest_home/.local/bin"; \
        limactl copy "{{test_dist}}/{{binary_name}}-linux-{{arch}}" "$name:$guest_home/.local/bin/{{binary_name}}"; \
        limactl shell "$name"; \
    fi

# Stop a running VM
vm-down target="debian":
    @name="{{vm_prefix}}{{target}}"; \
    if [ "{{target}}" = "macos" ]; then \
        {{tart_bin}} stop "$name"; \
    else \
        limactl stop "$name"; \
    fi

# Delete persistent and test VMs; use "all" to also delete the base VM
vm-clean target="debian" scope="working":
    @set -eu; \
    names="{{vm_prefix}}{{target}} {{vm_test}}{{target}}"; \
    if [ "{{scope}}" = "all" ]; then \
        names="$names {{vm_base}}{{target}}"; \
    elif [ "{{scope}}" != "working" ]; then \
        echo "Invalid scope: {{scope}}. Use 'working' or 'all'."; \
        exit 1; \
    fi; \
    for name in $$names; do \
        if [ "{{target}}" = "macos" ]; then \
            {{tart_bin}} stop "$$name" 2>/dev/null || true; \
            {{tart_bin}} delete "$$name" 2>/dev/null || true; \
        else \
            limactl delete -f "$$name" 2>/dev/null || true; \
        fi; \
    done

# Open a shell in a VM
shell target="debian":
    @reset_terminal() { \
        stty sane </dev/tty 2>/dev/null || true; \
        printf '\033[?25h' >/dev/tty 2>/dev/null || true; \
    }; \
    trap 'reset_terminal' EXIT; \
    if [ "{{target}}" = "macos" ]; then \
        ip=$(just _macos-ip {{vm_prefix}}{{target}}); \
        ssh -t -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null admin@"$ip"; \
    else \
        limactl shell {{vm_prefix}}{{target}}; \
    fi