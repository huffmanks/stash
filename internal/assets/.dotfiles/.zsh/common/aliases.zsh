# =====================================
# Aliases (common)
# =====================================

# ----- Opinionated defaults -----
alias grep='grep --color=auto'

# ----- Traversing -----
alias ..='cd ..'
alias ...='cd ../../../'
alias ....='cd ../../../../'

# ----- Git -----
alias gs='git status'
alias ga='git add'
alias gc='git commit'
alias gp='git push'
alias gd='git diff'
alias glog='git log --oneline --graph --decorate'
alias gsu='git submodule update --remote --merge'
alias gfix='git add . && git commit --amend --no-edit && git push origin main --force-with-lease'

# ----- Docker -----
alias dcp='docker compose pull'
alias dcu='docker compose up -d'
alias dcd='docker compose down'
alias dcl='docker compose logs -f'
alias dri='dr image'
alias drc='dr container'
alias drv='dr volume'
alias drn='dr network'

# ----- Functions -----
nuke-cache() {
  echo "Starting cache purge..."

  if type docker &>/dev/null && docker info &>/dev/null; then
    docker system prune -a -f
  else
    echo "Docker not running or not installed, skipping..."
  fi

  type pnpm &>/dev/null && pnpm store prune || echo "pnpm not found, skipping..."
  type npm &>/dev/null && npm cache clean --force || echo "npm not found, skipping..."
  type go &>/dev/null && go clean -cache -modcache || echo "Go not found, skipping..."
  type uv &>/dev/null && uv cache clean || echo "uv not found, skipping..."

  echo "Cache purge complete!"
}

dr() {
    local selected

    if ! type docker &>/dev/null || ! docker info &>/dev/null; then
        echo "Docker not running, exiting..."
        return 1
    fi

    case "$1" in
        (image|images)
            selected=$(docker image ls --format '{{.Repository}}:{{.Tag}}\t{{.ID}}' | fzf --ansi) || return
            docker image rm "${selected##*$'\t'}"
            ;;
        (container|containers)
            selected=$(docker ps -a --format '{{.Names}}\t{{.ID}}' | fzf --ansi) || return
            docker rm "${selected##*$'\t'}"
            ;;
        (volume|volumes)
            selected=$(docker volume ls --format '{{.Name}}' | fzf --ansi) || return
            docker volume rm "$selected"
            ;;
        (network|networks)
            selected=$(docker network ls --format '{{.Name}}\t{{.ID}}' | fzf --ansi) || return
            docker network rm "${selected##*$'\t'}"
            ;;
        (*)
            echo "Usage: dr [image|container|volume|network]"
            return 1
            ;;
    esac
}
