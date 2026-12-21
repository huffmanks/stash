# =====================================
# Config (common)
# =====================================

typeset -U path PATH

export TZ="America/New_York"
export PATH="$HOME/.local/bin:$PATH"

if [ "$TERM" = "xterm" ]; then
  export TERM="xterm-256color"
fi

# ----- zsh config -----
HISTFILE="$HOME/.zsh_history"
HISTSIZE=100000
SAVEHIST=100000

setopt EXTENDED_HISTORY
setopt HIST_EXPIRE_DUPS_FIRST
setopt HIST_IGNORE_ALL_DUPS
setopt APPEND_HISTORY
setopt AUTO_CD
setopt SHARE_HISTORY
unsetopt HIST_IGNORE_SPACE
