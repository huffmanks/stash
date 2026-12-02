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

| Command         | Default Arguments                | Other Options                                         | Description                                                     |
| --------------- | -------------------------------- | ----------------------------------------------------- | --------------------------------------------------------------- |
| `just vm-build` | `target="debian"` `arch="arm64"` | `fedora`, `macos`; `arch`: any supported architecture | Creates or updates the persistent base VM.                      |
| `just vm-up`    | `target="debian"` `arch="arm64"` | `fedora`, `macos`                                     | Starts the persistent VM.                                       |
| `just vm-test`  | `target="debian"` `arch="arm64"` | `fedora`, `macos`                                     | Creates a disposable VM, opens a shell, and deletes it on exit. |
| `just shell`    | `target="debian"`                | `fedora`, `macos`                                     | Opens an interactive shell in the persistent VM.                |
| `just vm-down`  | `target="debian"`                | `fedora`, `macos`                                     | Stops the persistent VM without deleting it.                    |
| `just vm-clean` | `target="debian"`                | `fedora`, `macos`                                     | Deletes the working, base, and test VMs.                        |
