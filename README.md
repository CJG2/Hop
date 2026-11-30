# hop

Client SSH en TUI, pensé pour remplacer sshm : arbre cluster › hôtes lu depuis
`~/.ssh/config`, recherche unique, connexion au clavier. Le comportement de
référence est décrit par `hop-prototype.html` (à ouvrir dans un navigateur).

```sh
go install ./cmd/hop        # installe le binaire hop (recommandé : les onglets relancent ce binaire)
hop                         # interface (onglets tmux si tmux est installé)
HOP_NO_TMUX=1 hop           # sans onglets : ssh en plein écran puis retour à la liste
go run ./cmd/hop            # interface
go run ./cmd/hop check      # lit la config, liste les hôtes, vérifie la réécriture (n'écrit rien)
go test ./...
```

- `~/.ssh/config` et ses `Include` restent la source de vérité.
- Clusters déduits du suffixe numérique (`ssh-nova-prod1…4` → `nova-prod`, à partir de 2 hôtes),
  ou forcés par `# hop: cluster=nova-prod tags=prod` au-dessus du bloc `Host`.
- `a` / `c` / `e` / `d` ajoutent, créent, éditent et suppriment hôtes et clusters directement
  dans `~/.ssh/config` : un hôte ajouté va après le dernier nœud de son cluster, seules les
  lignes concernées changent, et chaque écriture est précédée d'une sauvegarde dans
  `~/.local/state/hop/backups/`. Renommer un cluster écrit `# hop: cluster=<nom>` sans
  toucher aux alias ; `# hop: cluster=-` force un hôte dans « sans cluster ».
- Sessions : avec tmux, `hop` s'ouvre dans un serveur tmux dédié (`tmux -L hop`, sa propre
  configuration, sans préfixe ; `~/.tmux.conf` n'est pas lu). Chaque session ssh,
  `docker exec` ou `docker logs` a son onglet ; Ctrl+G passe de la liste à la dernière
  session et inversement, Alt+1…9 change d'onglet, Alt+0 revient à la liste. Fermer le
  terminal ne ferme rien : relancer `hop` retrouve les sessions. `q` les ferme toutes,
  après confirmation.
- Au lancement, Hop pingue les hôtes (TCP sur le port SSH) puis lance `docker ps` sur ceux
  qui répondent. Conteneurs groupés par service ECS (labels de l'agent), `docker` ou
  `sudo -n docker` détecté par hôte. Hop ne modifie jamais les conteneurs.
- ssh passe par le binaire du système et une connexion maître partagée par hôte
  (ControlMaster, sockets dans `~/.local/state/hop/cm`).
- L'état propre à Hop est dans `~/.local/state/hop/` : `state.json` (dernières connexions,
  clusters repliés) et `containers.json` (derniers `docker ps`).
