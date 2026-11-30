package session

// Wrap enveloppe une commande ssh dans un petit script shell :
//   - si ssh lui-même échoue (code 255), on attend Entrée pour que l'erreur reste lisible ;
//   - inTmux : à la fin de la session, si son onglet est affiché, on revient à la liste.
func Wrap(sshArgs []string, inTmux bool) []string {
	script := `ssh "$@"; rc=$?
if [ "$rc" -eq 255 ]; then
  printf '\n\033[33mhop › ssh a échoué (code 255). Entrée pour revenir à la liste…\033[0m'
  read -r _
fi
`
	if inTmux {
		script += `if [ "$(tmux -L ` + Socket + ` display-message -p -t "$TMUX_PANE" '#{window_active}' 2>/dev/null)" = 1 ]; then
  tmux -L ` + Socket + ` select-window -t ':=` + Name + `' 2>/dev/null
fi
`
	}
	script += `exit "$rc"`
	return append([]string{"sh", "-c", script, "hop"}, sshArgs...)
}
