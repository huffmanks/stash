set dotenv-load
set script-interpreter := ["bash", "-e", "-u", "-o", "pipefail"]

binary_name := "stash"
dist_path := "dist"
dist_test_path := "dist/test"
version := "1.4.2"
ldflags := "-s -w -X github.com/huffmanks/" + binary_name + "/internal/config.Version=" + version

vm_base := binary_name + "-base-"
vm_test := binary_name + "-test-"
vm_disk := "40"

macos_version := "15"

# Default recipe
default: dev

# Run locally
dev *args:
    go run main.go {{args}}

# Remove build artifacts
clean:
    rm -rf {{dist_path}}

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

# Build base VM
[script]
vm-build target="debian" arch="arm64":
    case "{{arch}}" in
        arm64) lima_arch="aarch64" ;;
        amd64) lima_arch="x86_64" ;;
        *) echo "Unsupported architecture: {{arch}}"; exit 1 ;;
    esac

    if [ "{{target}}" = "macos" ] && [ "{{arch}}" != "arm64" ]; then
        echo "macOS guests only support arm64"
        exit 1
    fi

    base="{{vm_base}}{{target}}-{{arch}}"
    mount_path="$PWD/{{dist_test_path}}/{{binary_name}}-{{target}}-{{arch}}"

    just _build-test {{target}} {{arch}}

    limactl stop "$base" 2>/dev/null || true
    limactl delete -f "$base" 2>/dev/null || true

    if [ "{{target}}" = "macos" ]; then
        limactl start \
            --name="$base" \
            --arch="$lima_arch" \
            --cpus="4" \
            --memory="8" \
            --disk="40" \
            --mount-only "$mount_path" \
            --set='.osOpts.Darwin.suppressFirstLoginSetup = true' \
            -y "template:{{target}}-{{macos_version}}"
    else
        limactl start \
            --name="$base" \
            --arch="$lima_arch" \
            --cpus="2" \
            --memory="4" \
            --disk="8" \
            --mount-only "$mount_path" \
            -y "template:{{target}}"
    fi

    just _vm-provision {{target}} {{arch}}

    limactl stop "$base"
    limactl protect "$base"

    echo "Base VM ready: $base"

# Start VM
[script]
vm-up target="debian" arch="arm64":
    just _require-base {{target}} {{arch}}
    just _build-test {{target}} {{arch}}

    base="{{vm_base}}{{target}}-{{arch}}"
    instance="{{binary_name}}-{{target}}-{{arch}}"
    mount_path="$PWD/{{dist_test_path}}/{{binary_name}}-{{target}}-{{arch}}"

    if limactl list -q 2>/dev/null | grep -Fxq "$instance" 2>/dev/null; then
        echo "Starting persistent VM: $instance"
        limactl start "$instance" --mount-only "$mount_path"
    else
        echo "Creating persistent VM: $instance"
        limactl clone "$base" "$instance" --mount-only "$mount_path" --start
    fi

    limactl shell "$instance"

# Open VM in shell
[script]
vm-shell target="debian" arch="arm64":
    instance="{{binary_name}}-{{target}}-{{arch}}"

    if limactl list -q 2>/dev/null | grep -Fxq "$instance" 2>/dev/null; then
        limactl shell "$instance"
    else
        echo "VM not found: $instance"
    fi

# Stop VM
[script]
vm-down target="debian" arch="arm64":
    instance="{{binary_name}}-{{target}}-{{arch}}"

    if limactl list -q 2>/dev/null | grep -Fxq "$instance" 2>/dev/null; then
        limactl stop "$instance"
    else
        echo "VM not found: $instance"
    fi

# Run ephemeral VM
[script]
vm-test target="debian" arch="arm64":
    just _require-base {{target}} {{arch}}
    just _build-test {{target}} {{arch}}

    base="{{vm_base}}{{target}}-{{arch}}"
    instance="{{vm_test}}{{target}}-{{arch}}"
    mount_path="$PWD/{{dist_test_path}}/{{binary_name}}-{{target}}-{{arch}}"

    limactl stop "$instance" 2>/dev/null || true
    limactl delete -f "$instance" 2>/dev/null || true

    cleanup() {
        status=$?
        trap - EXIT
        echo "Removing temporary VM: $instance"
        limactl stop "$instance" 2>/dev/null || true
        limactl delete -f "$instance" 2>/dev/null || true
        exit "$status"
    }

    trap cleanup EXIT
    echo "Creating temporary VM: $instance"

    limactl clone "$base" "$instance" --mount-only "$mount_path" --start
    limactl shell "$instance"

# Delete VMs; use "all" to include base VMs
[script]
vm-clean scope="working":
    if [ "{{scope}}" != "working" ] && [ "{{scope}}" != "all" ]; then
        echo "Invalid scope: {{scope}} (use working or all)"
        exit 1
    fi

    while IFS= read -r name; do
        case "$name" in
            {{binary_name}}-*)
                if [ "{{scope}}" = "working" ] && [[ "$name" == {{binary_name}}-base-* ]]; then
                    continue
                fi

                echo "Deleting VM: $name"
                limactl stop "$name" 2>/dev/null || true
                limactl delete -f "$name"
                ;;
        esac
    done < <(limactl list -q 2>/dev/null)
    echo "All instances have been removed."

# Build test binary
[script]
_build-test target arch:
    case "{{target}}" in
        macos) goos="darwin" ;;
        debian|fedora|oracle|ubuntu) goos="linux" ;;
        *) echo "Unsupported target: {{target}}"; exit 1 ;;
    esac

    mount_path="{{dist_test_path}}/{{binary_name}}-{{target}}-{{arch}}"
    mkdir -p "$mount_path"

    CGO_ENABLED=0 GOOS="$goos" GOARCH={{arch}} \
        go build -ldflags="{{ldflags}}" \
        -o "$mount_path/{{binary_name}}-{{target}}-{{arch}}" main.go

# Require base VM
_require-base target arch:
    @if ! limactl list -q | grep -Fxq "{{vm_base}}{{target}}-{{arch}}"; then \
        echo "Base VM not found. Run: just vm-build {{target}} {{arch}}"; \
        exit 1; \
    fi

# Provision VM
[script]
_vm-provision target arch:
    base="{{vm_base}}{{target}}-{{arch}}"

    limactl shell "$base" -- sh -c '
        set -e

        binary="$(find /home /Users /Volumes -type f -name "{{binary_name}}-{{target}}-{{arch}}" -print -quit 2>/dev/null)"

        if [ ! -f "$binary" ]; then
            echo "stash binary not found: $binary"
            exit 1
        fi

        guest_user="$(id -un)"

        if [ "{{target}}" = "debian" ]; then
            sudo apt-get update
            sudo DEBIAN_FRONTEND=noninteractive apt-get install -y zsh
        elif [ "{{target}}" = "oracle" ] || [ "{{target}}" = "fedora" ]; then
            sudo dnf install -y zsh
        fi

        mkdir -p "$HOME/.local/bin"
        ln -sfn "$binary" "$HOME/.local/bin/stash"

        touch "$HOME/.zshrc"
        grep -Fqx 'export PATH="$HOME/.local/bin:$PATH"' "$HOME/.zshrc" ||
            echo 'export PATH="$HOME/.local/bin:$PATH"' >> "$HOME/.zshrc"
    '