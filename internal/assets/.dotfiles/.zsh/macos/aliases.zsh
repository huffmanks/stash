# ----- Aliases (macOS) -----
alias ls='ls -AG'
alias cat='bat'
alias copy='pbcopy'
alias paste='pbpaste'
alias sl="printf '%s' ' style=\"color: #8a6e4b; text-decoration: none; font-weight: bold;\"' | pbcopy"

# ----- Named directories (macOS) -----
hash -d dev=$HOME/Documents/dev

# ----- Functions (macOS) -----
zip() {
  COPYFILE_DISABLE=1 command zip -x "**/.DS_Store" "$@"
}
