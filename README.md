# unzipmac

Un `unzip` minimal qui restitue correctement les noms de fichiers accentués
(et les emoji) sur macOS.

## Le problème

Beaucoup d'archives zip (Google Drive, Windows, WhatsApp…) contiennent des noms
en UTF-8 sans positionner le drapeau « UTF-8 » de l'en-tête (bit 11), ou rangent
le vrai nom dans le champ extra *Info-ZIP Unicode Path* (`0x7075`). Le `unzip`
livré avec macOS ignore ce champ et lit les octets en CP437, ce qui donne :

```
Photos dΓÇÖ├⌐t├⌐/R├⌐sum├⌐.pdf
```

au lieu de :

```
Photos d’été/Résumé.pdf
```

## Installation

```sh
go install github.com/rene-d/unzipmac@latest
```

Le binaire est placé dans `$(go env GOPATH)/bin` (en général `~/go/bin`), qui
doit figurer dans le `PATH`.

Aucune dépendance en dehors de la bibliothèque standard de Go.

## Utilisation

```sh
unzipmac -l archive.zip                 # lister le contenu
unzipmac -t archive.zip                 # vérifier l'intégrité (CRC)
unzipmac archive.zip                    # extraire dans le dossier courant
unzipmac archive.zip -d dossier         # extraire dans « dossier »
unzipmac archive.zip '*.jpg' -d photos  # extraire seulement les .jpg
```

| Option       | Effet                                                    |
|--------------|----------------------------------------------------------|
| `-l`         | liste le contenu                                         |
| `-t`         | vérifie l'intégrité sans extraire                        |
| `-d dossier` | dossier de destination (avant ou après le nom d'archive) |
| `-o`         | écrase les fichiers existants sans demander              |
| `-n`         | n'écrase jamais les fichiers existants                   |
| `-j`         | ignore l'arborescence : tout dans le même dossier        |
| `-q`         | silencieux                                               |

Les motifs (glob) portent sur le chemin complet ou sur le seul nom de fichier.
Les options courtes peuvent se combiner : `-oq`.

Sans `-o` ni `-n`, une confirmation est demandée pour chaque fichier existant :
`o` (oui), `n` (non), `A` (tout remplacer), `N` (ne rien remplacer).

## Décodage des noms

Pour chaque entrée, le nom est choisi dans cet ordre :

1. le champ extra `0x7075`, si son CRC correspond au nom brut ;
2. le nom brut, s'il est marqué UTF-8 ou s'il est de l'UTF-8 valide ;
3. sinon, un décodage CP437 (comportement historique des archives DOS).

## Autres détails

- Les chemins absolus ou contenant `..` sont refusés (protection « zip slip »).
- Les dates de modification sont restaurées, y compris celles des dossiers ;
  une date MS-DOS seule est interprétée comme une heure locale.
- Les droits Unix et les liens symboliques sont restaurés quand l'archive les
  contient ; sinon les fichiers sont créés en `0644`.
- Zip64 (archives de plus de 4 Go) est pris en charge.
- Pas de prise en charge des archives chiffrées.
