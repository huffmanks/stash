#!/bin/bash

set -e
trap 'exit 1' INT TERM

REPO="huffmanks/stash"
APP_NAME="stash"
FORCE_INSTALL=false
INSTALL_DIR="$HOME/.local/bin"

while [ $# -gt 0 ]; do
    case "$1" in
        -f|--force)
            FORCE_INSTALL=true
            ;;
        -i|--install-dir)
            if [ -z "${2:-}" ]; then
                echo "❌ Missing directory after $1."
                exit 1
            fi
            INSTALL_DIR="$2"
            shift
            ;;
        *)
            echo "❌ Unknown option: $1"
            exit 1
            ;;
    esac
    shift
done

INSTALL_DIR="${INSTALL_DIR/#\~/$HOME}"
VERSION=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | grep '"tag_name":' | sed -E 's/.*"([^"]+)".*/\1/')

if [ -z "$VERSION" ]; then
    echo "❌ Failed to determine latest release version."
    exit 1
fi

if command -v stash >/dev/null 2>&1; then
    CURRENT_VERSION=$(stash --version | grep -oE 'v?[0-9]+\.[0-9]+\.[0-9]+' | head -n1)
    if [ "$FORCE_INSTALL" = false ] && [ "${CURRENT_VERSION#v}" = "${VERSION#v}" ]; then
        echo "✨ stash ${VERSION} is already installed and up to date!"
        exit 0
    fi

    if [ "$FORCE_INSTALL" = true ]; then
        echo "⚡ Force install triggered. Reinstalling stash ${VERSION}..."
        echo
    else
        echo "🔄 Upgrading stash from ${CURRENT_VERSION} to ${VERSION}..."
        echo
    fi
fi

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)

if [ "$ARCH" = "x86_64" ]; then
    ARCH="amd64"
elif [ "$ARCH" = "aarch64" ] || [ "$ARCH" = "arm64" ]; then
    ARCH="arm64"
fi

BINARY_NAME="${APP_NAME}_${VERSION#v}_${OS}_${ARCH}"
DOWNLOAD_URL="https://github.com/${REPO}/releases/download/${VERSION}/${BINARY_NAME}.tar.gz"

FOUND_BINARIES=$(type -a -p stash 2>/dev/null || true)

if [ -n "$FOUND_BINARIES" ]; then
    while IFS= read -r legacy; do
        if [ -f "$legacy" ] && [ "$legacy" != "$INSTALL_DIR/stash" ]; then
            echo "🧹 Removing legacy binary from $legacy..."
            echo
            if ! rm -f "$legacy" 2>/dev/null; then
                if [ "$(id -u)" -ne 0 ] && command -v sudo >/dev/null 2>&1; then
                    sudo rm -f "$legacy" || true
                fi
            fi
        fi
    done <<< "$FOUND_BINARIES"
fi

mkdir -p "$INSTALL_DIR" 2>/dev/null || true

SUDO=""
if [ ! -w "$INSTALL_DIR" ]; then
    if [ "$(id -u)" -eq 0 ]; then
        SUDO=""
    elif command -v sudo >/dev/null 2>&1; then
        SUDO="sudo"
        $SUDO -v
    else
        echo "❌ Cannot write to $INSTALL_DIR and sudo is not available."
        exit 1
    fi
fi

TMP_DIR=$(mktemp -d)

cleanup() {
    rm -rf "$TMP_DIR"
}

trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

echo "🚀 Downloading stash ${VERSION} for ${OS}/${ARCH}..."
curl -fsSL -o "$TMP_DIR/stash.tar.gz" "$DOWNLOAD_URL"

tar -xzf "$TMP_DIR/stash.tar.gz" -C "$TMP_DIR" stash
chmod +x "$TMP_DIR/stash"

if ! ${SUDO:+$SUDO }mv -f "$TMP_DIR/stash" "$INSTALL_DIR/stash"; then
    echo "❌ Installation failed."
    exit 1
fi

if [ "$OS" = "darwin" ]; then
    ${SUDO:+$SUDO }xattr -d com.apple.quarantine "$INSTALL_DIR/stash" 2>/dev/null || true
fi

install_zsh() {
    if command -v zsh >/dev/null 2>&1; then
        echo
        echo "✨ Zsh is already installed. Skipping installation."
        echo
        return 0
    fi

    echo
    echo "📥 Installing Zsh..."

    SUDO_CMD=""
    if [ "$(id -u)" -ne 0 ] && command -v sudo >/dev/null 2>&1; then
        SUDO_CMD="sudo"
    fi

    if command -v apt-get >/dev/null 2>&1; then
        $SUDO_CMD env DEBIAN_FRONTEND=noninteractive apt-get -qq update && \
        $SUDO_CMD env DEBIAN_FRONTEND=noninteractive apt-get -y -qq \
            -o Dpkg::Options::=--force-confdef \
            -o Dpkg::Options::=--force-confold \
            install zsh
    elif command -v dnf >/dev/null 2>&1; then
        $SUDO_CMD dnf -y -q install zsh
    elif command -v apk >/dev/null 2>&1; then
        $SUDO_CMD apk add -q --no-cache zsh
    elif command -v pacman >/dev/null 2>&1; then
        $SUDO_CMD pacman -S --needed --noconfirm --noprogressbar zsh
    elif command -v brew >/dev/null 2>&1; then
        HOMEBREW_NO_AUTO_UPDATE=1 NONINTERACTIVE=1 brew install -q zsh
    else
        echo "⚠️  No supported package manager found (apt, dnf, apk, pacman, brew). Please install zsh manually."
        return 1
    fi
}

if [ "$OS" = "linux" ] || uname -a | grep -qiE "android|debian|ubuntu|fedora|rhel|centos|rocky|alma"; then
    echo
    echo "📦 Linux/Android environment detected. Configuring Zsh..."
    install_zsh || true

    ZSH_PATH=$(command -v zsh 2>/dev/null || true)

    if [ -n "$ZSH_PATH" ]; then
        if ! grep -q 'command -v zsh' "$HOME/.bashrc" 2>/dev/null; then
            cat << 'EOF' >> "$HOME/.bashrc"
case $- in
*i*)
    if [ -x "$(command -v zsh)" ] && [ -z "${ZSH_VERSION:-}" ]; then
        export SHELL="$(command -v zsh)"
        exec "$SHELL" -l
    fi
    ;;
esac
EOF
        fi
    fi
fi

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    echo
    echo "⚠️  $INSTALL_DIR was not in your PATH. Adding it..."
    for rc in "$HOME/.zshrc" "$HOME/.bashrc"; do
        if [ -f "$rc" ] && ! grep -q "$INSTALL_DIR" "$rc"; then
            echo "export PATH=\"$INSTALL_DIR:\$PATH\"" >> "$rc"
        fi
    done
    export PATH="$INSTALL_DIR:$PATH"
    ;;
esac

echo
echo "✅ stash installed to $INSTALL_DIR/stash"

"$INSTALL_DIR/stash" --version

if [ -t 1 ]; then
    sleep 1
    echo
    echo "Restart your terminal or run 'exec zsh -l' to use zsh."
    echo
fi

detect_package_manager() {
    if [ "$OS" = "darwin" ]; then
        if command -v brew >/dev/null 2>&1; then
            echo "homebrew"
        elif command -v port >/dev/null 2>&1; then
            echo "macports"
        fi
    else
        if command -v apt-get >/dev/null 2>&1; then
            echo "apt"
        elif command -v dnf >/dev/null 2>&1; then
            echo "dnf"
        elif command -v pacman >/dev/null 2>&1; then
            echo "pacman"
        fi
    fi
}

CONFIG_DIR="$HOME/.config/stash"
CONFIG_FILE="$CONFIG_DIR/config.json"

if [ ! -f "$CONFIG_FILE" ]; then
    mkdir -p "$CONFIG_DIR"

    CONFIG_VERSION=$(printf '%s' "$VERSION" | sed 's/\\/\\\\/g; s/"/\\"/g')
    CONFIG_BINARY_PATH=$(printf '%s' "$INSTALL_DIR/stash" | sed 's/\\/\\\\/g; s/"/\\"/g')
    CONFIG_PACKAGE_MANAGER=$(detect_package_manager)

    umask 077

    cat > "$CONFIG_FILE" <<EOF
{
  "app": "stash",
  "version": "$CONFIG_VERSION",
  "binary_path": "$CONFIG_BINARY_PATH",
  "operation": "install",
  "package_manager": "$CONFIG_PACKAGE_MANAGER",
  "build_files": [],
  "git_name": "",
  "git_email": "",
  "git_branch": "",
  "selected_pkgs": [],
  "presets": null,
  "skip_configure": false
}
EOF
fi
