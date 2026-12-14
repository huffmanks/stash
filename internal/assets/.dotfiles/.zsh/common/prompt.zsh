# =====================================
# Prompt (common)
# =====================================

# ----- Prompt state (updated via hook) -----
_PS_MIDDLE=""
_PS_GIT=""
_PS_GIT_ROOT=""
_PS_LAST_PWD=""

_update_prompt_state() {
  local ref=""
  local repo_path=""
  local ssh_indicator=""

  [[ -n "$SSH_CONNECTION" ]] && ssh_indicator="%F{blue}↗%f "

  # Re-check git root when directory changes
  if [[ "$PWD" != "$_PS_LAST_PWD" ]]; then
    _PS_LAST_PWD="$PWD"
    _PS_GIT_ROOT=$(git rev-parse --show-toplevel 2>/dev/null) || _PS_GIT_ROOT=""
  fi

  if [[ -n "$_PS_GIT_ROOT" ]]; then
    repo_path="${PWD#$_PS_GIT_ROOT}"
    repo_path="${repo_path#/}"

    _PS_MIDDLE="${ssh_indicator}%F{magenta}%m%f %F{cyan}${_PS_GIT_ROOT:t}${repo_path:+/$repo_path}%f"
    ref=$(git symbolic-ref --quiet --short HEAD 2>/dev/null || git rev-parse --short HEAD 2>/dev/null) || ref=""
    if [[ -n "$ref" ]]; then
      _PS_GIT="%{%F{blue}%}git:(%{%F{green}%}${ref}%{%F{blue}%})%{%f%}"
      if [[ -n "$(git status --porcelain 2>/dev/null)" ]]; then
        _PS_GIT+="%F{red}[!]%f"
      fi
      _PS_GIT+=" "
    else
      _PS_GIT=""
    fi
  else
    _PS_MIDDLE="${ssh_indicator}%F{magenta}%m%f %F{cyan}%~%f"
    _PS_GIT=""
  fi

  # ----- Prompt -----
  # Line 1: ╭ host (magenta), path (cyan), git info (blue, visually purple), time (gray)
  # Line 2: ╰ username:# (red) or username:$ (yellow)
  PROMPT="%(!.%F{red}.%F{yellow})╭%f ${_PS_MIDDLE} ${_PS_GIT}%F{242}[%D{%H:%M:%S}]%f
%(!.%F{red}╰ root:#.%F{yellow}╰ %n:$)%f "
}

# ----- Ensure blinking cursor -----
echo -ne '\e[1 q'
