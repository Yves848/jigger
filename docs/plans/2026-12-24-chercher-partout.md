# Chercher partout quand rien ne commence par le mot — plan (F-4, #220)

**Date :** 2026-12-24 · **Spec :** [analyse du 24 décembre, F-4](../specs/2026-12-24-jigger-improvements.md#f-4--chercher-partout-quand-rien-ne-commence-par-le-mot)

## Ce qui change

`brew install player` : aucun nom ne commence par « player », 28 le contiennent. Le popup les
montre, sans ligne courante :

```text
╭─ brew install ──────────────────────────────────── –/28 ─╮
│  ▣  5kplayer                                             │
│  ▣  blu-ray-player                                       │
╰─ contient « player »  ↓ parcourir  ^G fermer ────────────╯
```

Dès qu'un nom commence par le mot, le popup est celui d'avant. En mode regex (`^R`), rien ne
change non plus : le motif cherche déjà partout.

## Qui décide de quoi

| Geste | Avant ↓ | Après ↓ |
|---|---|---|
| `⏎` | la ligne part telle quelle | pose le candidat, exécute |
| `⇥` | rendu au shell | pose le candidat |
| `↓` | va sur le premier nom | descend |
| `↑` | l'historique | remonte, puis rend le clavier |
| taper | refiltre | refiltre, et **plus rien n'est choisi** |

### ⇥ avant ↓ : rendu au shell

C'était le point laissé ouvert par le ticket. Trois réponses se défendaient :

- **Insérer le premier nom.** C'est ce que ⇥ fait partout ailleurs. Mais compléter, c'est
  prolonger ce qui est tapé ; ici, `player` deviendrait `5kplayer` sans que rien ne l'ait
  désigné.
- **Entrer dans la liste, comme ↓.** La plus tentante : un appui de plus, et la ligne visée
  s'allume. Mais ⇥⏎ est un réflexe de shell. Avec une faute de frappe (`ython` pour `python`),
  il installerait `bpython` sans que le nom soit jamais passé par la ligne : exactement ce que
  le ticket interdit.
- **Rendre la touche au shell.** C'est ce qui se passe aujourd'hui sur la même ligne, où le
  popup n'a rien à proposer. **Retenue** : un seul geste, ↓, ouvre cette liste, et c'est le
  seul que le pied annonce.

### Taper après ↓

Le popup garde le clavier quand on continue de taper : `py`, ↓, puis `thonn`. Le greffon
remettait alors le candidat courant à 0, le premier. Dans une liste « contient », ce serait un
choix que personne n'a fait. Il le remet donc à −1, « rien de choisi » ; `render` en fait 0
dans une liste ordinaire, où le premier reste désigné comme avant.

## Le protocole

`render` rend `sel=-1 enter=0 left=<la ligne telle quelle>` tant que rien n'est choisi.

**Un greffon d'avant ne doit pas voir ces listes.** Un shell ouvert garde son greffon en
mémoire quand Homebrew remplace le binaire. Cet ancien greffon envoie `--sel 0 --focus=true`
aussi bien pour « ↓ sur le premier » que pour « a tapé après ↓ » : ⏎ y prendrait un inconnu. Le
nouveau s'annonce donc par `JIGGER_PARTOUT=1` dans l'environnement de l'appel ; sans elle,
`render` répond « rien ne commence par », comme avant. Une variable, et non un drapeau : un
binaire plus ancien l'ignore, alors qu'un drapeau inconnu ferait échouer l'appel et disparaître
le popup.

## Ce qui n'est pas concerné

- Les verbes, sous-commandes et options : des listes courtes, qui gardent leur préfixe.
- `ssh`, `scp`, `sftp` : le popup s'y tait quand rien ne correspond (ADR-0006).
- `jigger complete` et le sélecteur plein écran (`JIGGER_LIVE=0`), qui cherche déjà partout dès
  qu'on tape dans son filtre.

## Vérifier

- [x] Le premier jeu de noms : `brew install player`, natif et façade, installés compris.
- [x] Dans un vrai pseudo-terminal, zsh **et** PowerShell : ⏎ seul, ⇥ puis ⏎, taper après ↓ puis
      ⏎ → la ligne telle quelle. ↓⏎ et ↓⇥ → le candidat. Pour PowerShell, sous Linux ;
      `tests/pty.ps1` porte les mêmes cas pour Windows.
- [x] Le test du ⏎ tombe quand `render` désigne le premier nom, quand le greffon revient à 0
      après une lettre ou après `^R`, et quand il accepte un cadre en retard (quatre mutants).
- [x] Le temps d'une frappe qui parcourt tout le catalogue (147 000 noms) : 15 ms, contre 5
      pour un mot qui commence un nom. Regarder les noms un par un en coûtait 43 ; le mot se
      cherche donc dans le fichier entier, d'un bloc (`Index.contenant`).

## Trouvé en chemin

Sous zsh, quand le terminal tardait une fois à dire où est le curseur, le cadre gardait une
frappe de retard et ⏎ exécutait le candidat du mot d'avant. Le défaut existait déjà pour les
listes ordinaires ; `_jigger_a_jour` refait le rendu avant de poser quoi que ce soit.
