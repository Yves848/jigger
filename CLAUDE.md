# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Les conventions communes à `~/git` (GitLab, commit + push systématiques, anglais pour
commits/issues/MR, français pour le reste) sont dans `~/git/CLAUDE.md` ; ne sont consignées
ici que les particularités de jigger.

## Ce que c'est

Binaire Go autonome (Bubble Tea / Lip Gloss) branché dans zsh et PowerShell : popup de
complétion sous le prompt pour `brew`, `winget`, `scoop`, `pacman`, `yay`, plus `ssh`/`scp`/`sftp`
(candidats = hôtes de `~/.ssh/config`). `jg` est l'alias de la **façade** multi-gestionnaires.
Pas de dépendance à Cocktails. Module `gitlab.yg-devworks.com/yves/jigger`, Go ≥ 1.26.5.

## Commandes

```sh
make build           # ./jigger, avec l'empreinte du commit injectée (-X main.build)
make install         # → ~/.local/bin/jigger (PREFIX=… pour changer)
make test            # go test ./...
go test ./internal/facade -run TestRoutageAmbiguite -v     # un seul test
make test-shell      # widget zsh dans un vrai pseudo-terminal (tests/zpty.zsh --suite)
make test-all        # test + test-shell (Windows : test-shell-ps + test-pty, via pwsh)
make test-golden     # rendu du popup inchangé octet pour octet (dans test-all, hors Windows)
go vet ./...         # la CI le lance avant go test
```

- `make test-all` est la porte de `forge-cycle livrer` (`.claude/verifier.toml`).
- `test-golden` porte son propre catalogue (`tests/golden/catalogue`) : même réponse sur toute
  machine. Un changement de rendu voulu se recapture dans le même commit
  (`tests/render-golden.sh --capturer`), et la différence de la référence se relit.
- Les tests shell exigent `./jigger` compilé (`make build` est une dépendance de la cible).
- Médias de la doc : `make media` (vhs, ffmpeg, tmux). Sur macOS le binaire pris est celui du
  `PATH` (Homebrew) : `make build && PATH="$PWD:$PATH" ./docs/media/capturer.sh`.

## Architecture

**Règle qui gouverne tout : rien de lent dans le chemin d'un rendu.** `jigger render` est
appelé par le widget du shell à *chaque frappe* ; il ne lit que des caches ou des
répertoires, jamais un gestionnaire de paquets. Cache périmé → on s'en contente et on lance
`jigger warm` détaché (`pm.TriggerWarm`), qui le refait pour la frappe suivante. Toute
régression ici est silencieuse : le popup « marche », mais le terminal rame.

Sous-commandes (`main.go`) : `render` (popup sans état, appelé par le widget), `pick`
(sélecteur plein écran, codes de sortie 0 = insérer, 10 = exécuter, 2 = annulé), `complete`,
`prompt` (état en cache pour oh-my-posh/starship), `warm`, `config`, `demo`, et la façade
(`jigger <verbe> …`, aussi `jg`).

Deux contrats distincts, volontairement indépendants (ADR-0002) :

- **`pm.Manager`** (`internal/pm`) — *observation* : `Subcommands`, `Options`, `InstalledOnly`,
  `Load`, `Insert`, `Warm`. Il ne fait que répondre à des questions. Implémenté par
  `internal/{brew,winget,scoop,pacman,ssh}`. La complétion n'appelle pas `Load` mais
  `pm.Chercher`, qui rend un catalogue **partiel**, cherché dans un fichier trié (ADR-0013) :
  un tri faux y ferait disparaître des candidats, seul `pm.StoreTrie` écrit ces fichiers.
  Trois contrats facultatifs s'y ajoutent, chacun nourri par `warm` : `pm.Chercheur`,
  `pm.Retardataire` (ce que `upgrade ⇥` propose) et `pm.Descripteur` (la description du
  candidat courant). Un nom valide qui n'est pas celui d'un paquet — alias, groupe — est un
  `pm.Renvoi` du catalogue, et ⏎ ne remplace jamais un nom valide (ADR-0014).
- **`pm.Bindings`** — *action* : table déclarative `verbe → Binding{Native|Build|Direct}`, et un
  moteur unique (`internal/facade`) qui construit l'argv, exécute et normalise. Ajouter un
  verbe = ajouter une ligne à la table du gestionnaire (`verbs.go`), pas du code par verbe.

Flux : `internal/managers` désigne le gestionnaire d'après le **premier mot de la ligne**
(natifs d'abord, puis plugins ; un plugin ne peut pas reprendre le mot d'un natif) →
`internal/complete` analyse la ligne (position, sous-commande, mode installés-seulement,
filtre texte/regex) → `internal/ui` dessine (`frame.go` = le popup, `picker.go` = plein
écran). `internal/facade` route les noms vers les gestionnaires, **sans jamais trancher seul
une ambiguïté** (deux `git` qui ne sont pas le même logiciel) ; verbes d'écriture relayés au
terminal, verbes de lecture (`list`, `outdated`, `search`, `source`) capturés puis refondus en
tableau. `internal/elevate` + `pm/droits.go` : élévation *constatée*, pas supposée (ADR-0004, 0011).

Plugins (`internal/plugin`, `docs/plugins.md`, ADR-0008/0009) : un dossier
`~/.config/jigger/plugins/<nom>/{config.json, jigger-<nom>}`, un protocole JSON, exécution par le
chemin natif de la façade (stdout/stderr relayés, pas d'enveloppe). Un plugin sans binaire est
ignoré en silence ; un échec de warm **laisse l'ancien cache** plutôt que de l'écraser par du vide.

Les greffons shell (`shell/jigger.plugin.zsh`, `shell/jigger.psm1`) portent le popup vivant,
les touches et les réglages `JIGGER_*` ; ils importent leur configuration par
`jigger config --export`. Les deux doivent rester d'accord avec le binaire (langue, commandes
interceptées, `JIGGER_BIN`). Catalogue de messages : `internal/i18n` (fr/en) ; le rendu du popup
en français ne doit pas bouger d'un octet (golden).

Un résultat **vide** n'est pas une erreur : `Result.Silencieux` fait que `render` n'émet aucun
cadre (ADR-0006) — pas de boîte vide qui clignote quand `~/.ssh/config` n'existe pas.

## Documentation

Tout vit sous `docs/` **dans ce dépôt** (le coffre Obsidian y accède par lien symbolique —
n'écrire jamais dans le coffre) : `adr/` (14 décisions, à lire avant de toucher un contrat),
`plans/`, `specs/` (pas `docs/superpowers/`), `historique/AAAA-MM-JJ.md` (journal, skill
`historiser`), `architecture/`, `fr/` (versions françaises des guides). README et guides sont
bilingues ; les bannières « jigger X.Y.Z » (README ×2, guides ×2, site ×2) suivent `var version`
de `main.go` — `TestLesBannieresSuiventLaVersion` nomme les fichiers en retard.

## Forge et release

Détail dans `.claude/forge.md` — à lire avant tout geste de release. L'essentiel :

- **GitLab est la référence** ; `github.com/Yves848/jigger` n'est qu'un miroir poussé. Ne jamais
  y pousser. Skills `tagout` GitHub-only : inutilisables ici, passer par `glab`/`forge-cycle`.
- **`main` refuse le force-push** (hook serveur) : un commit raté se corrige par un commit de plus.
- La CI ne tourne **que sur tag** (`verifier` → `construire` → `publier`) ; le job `release:`
  crée la release et tire ses notes de `CHANGELOG.md` — ne pas la créer à la main.
- Avant de taguer : `GITHUB_RELEASE_TOKEN` doit être valide, et **seule une écriture réelle le
  prouve** (procédure dans `forge.md`). Pas de tag sans en parler tant que la version n'est pas
  « déployable publiquement » : le miroir est de nouveau actif depuis le 2026-12-24, limité à
  `main` et aux tags, et ce qui est fusionné devient public. Sa planification de surveillance,
  elle, reste suspendue.
- Chaque commit donne une issue GitLab (labels `type::*` + version cible) agrégée en `CHANGELOG.md`.

## Déploiement pour test

Après chaque changement, déployer une version à éprouver sans le demander : macOS en local
(`make install`) ; le conteneur Arch du homelab pour pacman ; la VM Windows pour
scoop/winget. Dire en une ligne comment l'essayer.
