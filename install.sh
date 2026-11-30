#!/bin/sh
# Installe hop depuis ce dépôt : ./install.sh
#   - vérifie Go (proposé via Homebrew s'il manque) et tmux (recommandé : onglets, Ctrl+G) ;
#   - compile et installe le binaire (make install) ;
#   - ajoute le dossier des binaires Go au PATH du shell s'il n'y est pas.
set -eu
cd "$(dirname "$0")"

say()  { printf '\033[36m›\033[0m %s\n' "$*"; }
warn() { printf '\033[33m!\033[0m %s\n' "$*"; }

# Question oui/non (non par défaut). Sans terminal interactif, la réponse est non.
ask() {
	[ -r /dev/tty ] || return 1
	printf '%s [o/N] ' "$1"
	read -r answer </dev/tty || return 1
	case "$answer" in [oOyY]*) return 0 ;; *) return 1 ;; esac
}

# 1. Go
if ! command -v go >/dev/null 2>&1; then
	if command -v brew >/dev/null 2>&1 && ask "Go est nécessaire pour compiler hop. L'installer avec Homebrew ?"; then
		brew install go
	else
		warn "Go est nécessaire : https://go.dev/dl (ou brew install go), puis relance ./install.sh"
		exit 1
	fi
fi

# 2. tmux (facultatif)
if ! command -v tmux >/dev/null 2>&1; then
	warn "tmux absent : hop fonctionnera, mais sans onglets ni Ctrl+G."
	if command -v brew >/dev/null 2>&1 && ask "Installer tmux avec Homebrew ?"; then
		brew install tmux
	fi
fi

# 3. Compilation et installation
say "Compilation de hop…"
if command -v make >/dev/null 2>&1; then
	make install
else
	version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
	go install -ldflags "-s -w -X main.version=$version" ./cmd/hop
fi

# 4. PATH
bindir=$(go env GOBIN)
[ -n "$bindir" ] || bindir="$(go env GOPATH)/bin"
case ":$PATH:" in
*":$bindir:"*) ;;
*)
	case "$(basename "${SHELL:-sh}")" in
	zsh) rc="$HOME/.zshrc" ;;
	bash) if [ "$(uname)" = Darwin ]; then rc="$HOME/.bash_profile"; else rc="$HOME/.bashrc"; fi ;;
	*) rc="" ;;
	esac
	if [ -z "$rc" ]; then
		warn "Ajoute $bindir à ton PATH pour lancer hop."
	elif grep -qs "# hop : binaires Go" "$rc"; then
		: # déjà ajouté par une installation précédente
	else
		printf '\n# hop : binaires Go installés avec go install\nexport PATH="%s:$PATH"\n' "$bindir" >>"$rc"
		say "$bindir ajouté au PATH dans $rc"
	fi
	warn "Ouvre un nouveau terminal (ou : source $rc) avant de lancer hop."
	;;
esac

say "C'est prêt : tape « hop » dans un terminal."
