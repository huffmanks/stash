# stash

An interactive CLI tool to bootstrap system packages and dynamically build platform-specific zsh and git configurations.

---

## Features

- **Smart package detection:** Automatically identifies your package manager (`apt`, `brew`, `dnf`, `pacman`, `ports`).
- **Dynamic ZSH building:** Generates a `.zshrc` tailored to your OS (macOS/Linux) and architecture (Intel/ARM).
- **Modular configs:** Only includes exports and plugins for the packages you actually choose to install.

## Quick install

```sh
curl -sSL https://raw.githubusercontent.com/huffmanks/stash/main/install.sh | bash
```

### Force install

```sh
curl -sSL https://raw.githubusercontent.com/huffmanks/stash/main/install.sh | bash -s -- --force
```

### Custom install directory

```sh
curl -sSL https://raw.githubusercontent.com/huffmanks/stash/main/install.sh | INSTALL_DIR=$HOME/bin bash
```

Once installed, simply run the command to start the interactive prompt:

```sh
stash
```

## CLI Usage

| Command / Flag       | Shorthand       | Description                                           |
| -------------------- | --------------- | ----------------------------------------------------- |
| stash                |                 | Runs interactive setup and configuration.             |
| stash --dry-run      | stash -d        | Preview changes without writing to disk.              |
| stash update         |                 | Updates stash to the latest version.                  |
| stash update --force | stash update -f | Bypasses version check and forces a reinstall.        |
| stash uninstall      | stash -u        | Removes stash and associated configs from the system. |
| stash version        | stash -v        | Displays the current installed version.               |
| stash help           | stash -h        | Shows the help menu and available commands.           |

## VM Test Environments

### lima

Install

```sh
brew install lima
```

Start and provision Linux VMs

```sh
limactl start --name=stash-debian --disk=8 --tty=false template:debian
limactl start --name=stash-fedora --disk=8 --tty=false template:fedora
```

### tart

Install

```sh
curl -LO https://github.com/openai/tart/releases/download/2.42.0/tart.tar.gz
tar -xzf tart.tar.gz -C /Applications
rm -rf tart.tar.gz
```

Verify

```sh
/Applications/tart.app/Contents/MacOS/tart --version
```

Clear quarantine

```sh
xattr -l /Applications/tart.app
xattr -dr com.apple.quarantine /Applications/tart.app
```

### VM Testing Usage

| Command         | Defaults            | Options                                                        | Description                                  |
| --------------- | ------------------- | -------------------------------------------------------------- | -------------------------------------------- |
| `just vm-build` | `debian`, `arm64`   | Target: `debian`, `fedora`, `macos`<br>Arch: `arm64`, `amd64`  | Creates or updates the base VM.              |
| `just vm-up`    | `debian`, `arm64`   | Target: `debian`, `fedora`, `macos`<br>Arch: `arm64`, `amd64`  | Starts the persistent VM.                    |
| `just vm-test`  | `debian`, `arm64`   | Target: `debian`, `fedora`, `macos`<br>Arch: `arm64`, `amd64`  | Starts a temporary VM and opens a shell.     |
| `just shell`    | `debian`            | Target: `debian`, `fedora`, `macos`                            | Opens a shell in the persistent VM.          |
| `just vm-down`  | `debian`            | Target: `debian`, `fedora`, `macos`                            | Stops the persistent VM.                     |
| `just vm-clean` | `debian`, `working` | Target: `debian`, `fedora`, `macos`<br>Scope: `working`, `all` | Deletes VMs; `all` also deletes the base VM. |
