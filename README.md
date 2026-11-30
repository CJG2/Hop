# hop

Client SSH en TUI, pensé pour remplacer sshm : arbre cluster › hôtes lu depuis
`~/.ssh/config`, recherche unique, connexion au clavier. Le comportement de
référence est décrit par `hop-prototype.html` (à ouvrir dans un navigateur).

```sh
go run ./cmd/hop            # interface
go run ./cmd/hop check      # lit la config, liste les hôtes, vérifie la réécriture (n'écrit rien)
go test ./...
```

- `~/.ssh/config` et ses `Include` restent la source de vérité.
- Clusters déduits du suffixe numérique (`ssh-nova-prod1…4` → `nova-prod`, à partir de 2 hôtes),
  ou forcés par `# hop: cluster=nova-prod tags=prod` au-dessus du bloc `Host`.
- L'état propre à Hop (dernières connexions, clusters repliés) est dans
  `~/.local/state/hop/state.json`.
