# hop

**Le client SSH qui organise tes serveurs en clusters et t'emmène jusque dans leurs conteneurs
Docker, entièrement au clavier.** Hop lit tes hôtes dans `~/.ssh/config`, les regroupe en clusters,
montre les conteneurs qui tournent sur chaque nœud et ouvre chaque session dans un onglet : on
passe d'un serveur à l'autre, ou dans un conteneur, sans jamais faire `exit`.

```
◆ hop  7 hôtes · 2 clusters · 19 conteneurs · 5/7 joignables                                    ? aide
╭─────────────────────────────────────────────────────╮ ╭────────╮ ╭──────────────╮ ╭────────────────╮
│ /  chercher : hôte, cluster, IP, conteneur, image … │ │ Tous 7 │ │ Joignables 5 │ │ Injoignables 2 │
╰─────────────────────────────────────────────────────╯ ╰────────╯ ╰──────────────╯ ╰────────────────╯
╭───────────────────────────────────────────────────╮ ╭──────────────────────────────────────────────╮
│ ▾ nova-prod · 2 hôtes               ● 2/2 joignables │ │ nova-rec ›                                      │
│   ● ssh-nova-prod1        10.200.0.193  12 ms        │ │ ssh-nova-rec1  ● joignable · 12 ms              │
│   ● ssh-nova-prod2        10.200.0.194  12 ms        │ │ ec2-user@10.200.1.209:22 · vu jamais · #rec… │
│ ▾ nova-rec · 2 hôtes  #recette      ● 2/2 joignables │ │                                              │
│   ● ssh-nova-rec1         10.200.1.209  12 ms        │ │ ▾ Conteneurs Docker (19)     à l’instant · r │
│   ● ssh-nova-rec2         10.200.1.210  12 ms        │ │ ╭──────────────────────────────────────────╮ │
│ ▾ sans cluster · 3 hôtes         ● 1/3 joignables │ │ │ kibana #recette           7.3.1 · rév. 9 │ │
│   ● VM-OPS-PROD        10.88.7.80    injoignable  │ │ │   ▣ kibana      32786→5601         8 min │ │
│   ● ssh-static         10.88.7.71    injoignable  │ │ │ iam-v2 #recette         v1.0.2 · rév. 43 │ │
│   ● github.com         github.com    12 ms        │ │ ╰──────────────────────────────────────────╯ │
│                                                   │ │                                              │
│                                                   │ │  ⏎  connecter   →  conteneurs   r  docker ps │
│                                                   │ │  p  ping   e  éditer   d  supprimer          │
╰───────────────────────────────────────────────────╯ ╰──────────────────────────────────────────────╯
 ↑↓  naviguer   →  conteneurs   ⏎  connecter   /  chercher   p  ping   P  tout pinger   a  hôte
```

Le comportement et le design de référence sont décrits par `hop-prototype.html`, une maquette
interactive à ouvrir dans un navigateur.

## Fonctionnalités

- **Clusters › nœuds › conteneurs** : tes hôtes sont regroupés en clusters, et les conteneurs
  Docker de chaque nœud sont listés par service ECS.
- **Une seule recherche** pour tout retrouver : hôte, cluster, IP, `#tag`, `@user`, conteneur ou
  image. Un conteneur trouvé s'ouvre directement.
- **État du parc en un coup d'œil** : ping des hôtes et des clusters (« 3/4 joignables »), filtre
  joignables / injoignables.
- **Sessions en onglets** : on revient à la liste sans fermer la session, et les sessions survivent
  à la fermeture du terminal.
- **Gestion au clavier** : ajouter, éditer, déplacer ou supprimer hôtes et clusters, sans jamais
  abîmer `~/.ssh/config`, qui reste la source de vérité.

## Installation

Prérequis : macOS ou Linux, Go 1.27+, et **tmux** (recommandé, pour les onglets).

```sh
git clone https://github.com/CJG2/Hop.git
cd Hop
./install.sh
```

Le script vérifie Go (et propose de l'installer avec Homebrew s'il manque), recommande tmux,
installe `hop` puis ajoute le dossier des binaires Go à ton `PATH` si besoin. Ouvre ensuite un
nouveau terminal et tape `hop`.

| | |
|---|---|
| Mettre à jour | `git pull && make install` |
| Désinstaller | `make uninstall` |
| Version installée | `hop --version` |

## Utilisation

```sh
hop                  # l'interface (dans des onglets tmux si tmux est installé)
hop check            # lit la config, liste les hôtes par cluster, vérifie la réécriture ; n'écrit rien
HOP_NO_TMUX=1 hop    # sans onglets : ssh en plein écran, puis retour à la liste
```

Au lancement, Hop pingue tous les hôtes puis lance `docker ps` en arrière-plan sur ceux qui
répondent : la recherche trouve aussitôt les conteneurs.

## Raccourcis

`?` affiche l'aide dans Hop.

### Liste et recherche

| Touche | Action |
|---|---|
| `↑` `↓` / `j` `k` | naviguer · `g` `G` début / fin · `PgUp` `PgDn` page |
| `←` / `h` | remonter au cluster, puis le replier |
| `→` | déplier un cluster · entrer dans les conteneurs d'un hôte |
| `⏎` | se connecter à l'hôte · shell dans un conteneur trouvé · plier un cluster |
| `/` | chercher : hôte, cluster, IP, `#tag`, `@user`, conteneur, image |
| `Esc` | effacer la recherche, puis revenir à la dernière session |
| `p` / `P` | pinger l'hôte ou le cluster / tous les hôtes |
| `Tab` / `Maj+Tab` | filtre : tous, joignables, injoignables |
| `r` | relancer `docker ps` (hôte, ou tous les nœuds du cluster) |
| `y` | copier la commande `ssh` (ou `docker exec`) |
| `q` / `Ctrl+C` | quitter (confirmation si des sessions sont ouvertes : elles seront fermées) |

Dans la recherche : `↑` `↓` choisir un résultat, `⏎` l'ouvrir, `Ctrl+U` / `Ctrl+W` effacer tout / un mot.

### Conteneurs (`→` sur un hôte)

| Touche | Action |
|---|---|
| `↑` `↓` / `j` `k` · `g` `G` | choisir un conteneur |
| `⏎` | shell dans le conteneur (`bash` s'il existe, sinon `sh`) |
| `l` | suivre les logs (`docker logs -f`, `Ctrl+C` pour revenir) |
| `y` | copier la commande `docker exec` |
| `←` / `Esc` | revenir à la liste |

Hop ne modifie jamais les conteneurs : ils sont gérés par ECS.

### Gestion des hôtes

| Touche | Action |
|---|---|
| `a` | ajouter un hôte (nom et IP suivants proposés ; coller une commande `ssh -i … -p … user@ip` remplit les champs) |
| `c` | créer un cluster à partir d'une plage d'IP : `10.200.2.10-13` ou `10.0.0.5, 10.0.0.9` |
| `e` | éditer, renommer ou déplacer un hôte · renommer un cluster et ses tags |
| `d` | supprimer (confirmation `y` / `n` ; sur un cluster, `k` garde ses hôtes) |

### Onglets de sessions (avec tmux)

| Touche | Action |
|---|---|
| `Maj+←` / `Maj+→` | onglet précédent / suivant (en boucle, liste comprise) |
| `Ctrl+G` | liste ⇄ dernière session |
| `Ctrl+G` puis `1`…`9` | onglet n depuis une session (chiffre avec ou sans Maj en AZERTY) |
| `1`…`9` (dans la liste) | onglet n |
| `Maj+PgUp` | remonter dans l'historique d'une session (`q` pour sortir) |
| `Ctrl+D` / `exit` | fermer la session et revenir à la liste |

Fermer la fenêtre du terminal ne ferme rien : relancer `hop` retrouve les sessions ouvertes.
`Alt+1…9` et `Ctrl+1…9` sont aussi reliés aux onglets, mais beaucoup de terminaux macOS ne les
transmettent pas (voir [Dépannage](#dépannage)).

## Ta configuration SSH

- **`~/.ssh/config` et ses `Include` restent la source de vérité.** Hop écrit des blocs `Host`
  standards : `ssh`, `scp` et tous les outils qui lisent `~/.ssh/config` continuent de fonctionner.
- **Clusters déduits du suffixe numérique** : `ssh-nova-prod1…4` → `nova-prod`, à partir de 2 hôtes.
  Les autres hôtes vont dans « sans cluster ».
- **Commentaire Hop** au-dessus d'un bloc pour forcer un cluster ou ajouter des tags :

  ```
  # hop: cluster=nova-prod tags=prod,web
  Host bastion-prod
      HostName 10.0.0.9
  ```

  `cluster=-` force l'hôte dans « sans cluster ». Renommer un cluster avec `e` ajoute ce
  commentaire à ses hôtes, sans toucher à leurs alias.
- **Écriture sûre** : seules les lignes modifiées changent (commentaires, indentation et ordre
  conservés), un nouvel hôte va après le dernier nœud de son cluster, chaque écriture est
  précédée d'une sauvegarde, et Hop refuse d'écrire si le fichier a été modifié ailleurs entre-temps.

## Ce que Hop garde sur ta machine

Tout est dans `~/.local/state/hop/` (ou `$XDG_STATE_HOME/hop`), jamais dans `~/.ssh` :

| Fichier | Contenu |
|---|---|
| `backups/` | une copie de `~/.ssh/config` avant chaque modification |
| `state.json` | dernières connexions, clusters repliés |
| `containers.json` | dernier `docker ps` de chaque hôte |
| `cm/` | connexions ssh partagées (ControlMaster) |
| `tmux.conf` | configuration du tmux de Hop, régénérée à chaque lancement |

## Comment ça marche

- **ssh** : Hop utilise le binaire `ssh` du système (donc ta config, ton agent, tes clés). Les
  appels en arrière-plan passent par une connexion partagée par hôte (ControlMaster, 10 min
  d'inactivité) et ne demandent jamais de mot de passe (`BatchMode`).
- **Ping** : connexion TCP sur le port SSH (l'ICMP est souvent filtré sur AWS), 3 s de délai,
  16 hôtes en parallèle.
- **Docker** : Hop détecte s'il faut `docker` ou `sudo -n docker`, et groupe les conteneurs
  grâce aux labels de l'agent ECS (famille, révision, conteneur), avec un repli sur le nom
  `ecs-<service>-<révision>-<conteneur>-<hash>`.
- **Onglets** : un serveur tmux dédié (`tmux -L hop`) avec sa propre configuration, sans touche
  préfixe ; `~/.tmux.conf` n'est ni lu ni modifié.

## Dépannage

- **`hop: command not found`** : ouvre un nouveau terminal après `./install.sh`, ou ajoute
  `$(go env GOPATH)/bin` à ton `PATH`.
- **Les raccourcis d'onglets ne marchent pas** : sur macOS, `Ctrl+←/→` et `Ctrl+Maj+←/→` sont
  pris par Mission Control (changement d'espace), et la touche Option ne sert pas de Alt dans
  la plupart des terminaux. Utilise `Maj+←/→` ou `Ctrl+G`.
- **Les couleurs sont fausses dans les onglets** : Hop active les couleurs 24 bits si ton
  terminal les annonce (`COLORTERM=truecolor`) ; sinon tmux les convertit en 256 couleurs.
- **Après une mise à jour**, quitte Hop (`q` puis `y`) et relance-le : la liste ouverte tourne
  encore avec l'ancien binaire.

## Développement

```sh
make build           # compile ./hop
make test            # go test ./...
go run ./cmd/hop     # lancer sans installer
```

### Architecture

```
cmd/hop                          point d'entrée : passe les arguments à app
└── internal/app                 commandes, environnement, assemblage des dépendances
    ├── internal/ui              interface (Bubble Tea)
    ├── internal/manage          ajout / édition / suppression « tout ou rien »
    │   └── internal/inventory   arbre cluster › hôtes, recherche
    │       └── internal/sshconfig   lecture et réécriture sans perte de ~/.ssh/config
    ├── internal/remote          ssh, docker ps / exec / logs  (→ docker)
    ├── internal/probe           ping TCP
    ├── internal/session         onglets tmux
    ├── internal/docker          lecture de docker ps, cache
    ├── internal/state           état local
    └── internal/clipboard       presse-papiers
```

`cmd/hop` ne fait que passer les arguments à `internal/app`, seul endroit où les paquets
sont branchés entre eux. Les paquets de base ne dépendent d'aucun autre paquet du projet.

| Paquet | Rôle |
|---|---|
| `internal/app` | commandes (`cli.go`), environnement, lancement dans tmux, assemblage des dépendances, `hop check` |
| `internal/ui` | interface Bubble Tea v2 / Lip Gloss v2 (détail ci-dessous) |
| `internal/manage` | ajout, édition, suppression « tout ou rien » : hôtes, clusters, placement dans les clusters, validation |
| `internal/inventory` | arbre cluster › hôtes, déduction des clusters, recherche |
| `internal/sshconfig` | lecture et réécriture sans perte de `ssh_config` (`Include`, commentaires `# hop:`, sauvegardes, écriture atomique) |
| `internal/remote` | ssh du système, ControlMaster, `docker ps` / `exec` / `logs` |
| `internal/docker` | lecture de `docker ps`, regroupement par service ECS, cache |
| `internal/probe` | ping TCP |
| `internal/session` | onglets tmux : client, lancement, configuration, script de session |
| `internal/state` | état local (dernières connexions, clusters repliés) |
| `internal/clipboard` | presse-papiers du système |

Fichiers de `internal/ui` :

| Fichier | Rôle |
|---|---|
| `model.go` | état de l'interface, dépendances (`Deps`), boucle `Update` |
| `keys.go` · `navigation.go` | clavier (liste, recherche, onglets) · sélection, pliage, déplacements |
| `ping.go` · `containers.go` · `sessions.go` | ping et filtre · `docker ps`, panneau des conteneurs, exec / logs · connexion et onglets |
| `forms.go` · `form_input.go` · `form_submit.go` | formulaires : ouverture · saisie · enregistrement |
| `feedback.go` | messages et presse-papiers |
| `layout.go` · `chrome.go` | mise en page · en-tête, recherche, filtres, barre de touches |
| `tree_view.go` · `detail_view.go` · `containers_view.go` · `modal.go` | rendu de l'arbre · du détail · des conteneurs · des fenêtres |
| `theme.go` · `widgets.go` · `rowstyle.go` · `format.go` | couleurs du prototype · cadres et pastilles · couleurs d'une ligne · mise en forme du texte |
| `rows.go` | lignes de l'arbre et filtre (logique pure) |

Les tests de `internal/session` utilisent un vrai tmux, sur un socket isolé.
