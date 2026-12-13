# =====================================
# Builtins (common)
# =====================================

autoload -Uz add-zsh-hook compinit
compinit
add-zsh-hook precmd _update_prompt_state
