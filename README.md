# unzipmac

A minimal `unzip` that correctly restores file names with accents (and emoji)
on macOS.

## The problem

Many zip archives (Google Drive, Windows, WhatsApp…) contain UTF-8 names
without setting the header's "UTF-8" flag (bit 11), or store the real name in
the *Info-ZIP Unicode Path* extra field (`0x7075`). The `unzip` shipped with
macOS ignores that field and reads the bytes as CP437, which gives:

```
Photos dΓÇÖ├⌐t├⌐/R├⌐sum├⌐.pdf
```

instead of:

```
Photos d’été/Résumé.pdf
```

## Installation

```sh
go install github.com/rene-d/unzipmac@latest
```

The binary goes to `$(go env GOPATH)/bin` (usually `~/go/bin`), which must be
in your `PATH`.

No dependencies beyond the Go standard library.

## Usage

```sh
unzipmac -l archive.zip                 # list contents
unzipmac -t archive.zip                 # test integrity (CRC)
unzipmac archive.zip                    # extract into the current directory
unzipmac archive.zip -d dir             # extract into "dir"
unzipmac archive.zip '*.jpg' -d photos  # extract only the .jpg files
```

| Option   | Effect                                                      |
|----------|-------------------------------------------------------------|
| `-l`     | list contents                                               |
| `-t`     | test integrity without extracting                           |
| `-d dir` | destination directory (before or after the archive name)    |
| `-o`     | overwrite existing files without prompting                  |
| `-n`     | never overwrite existing files                              |
| `-j`     | junk paths: extract everything into the same directory      |
| `-q`     | quiet                                                       |

Glob patterns match either the full path or the bare file name.
Short options can be combined: `-oq`.

Without `-o` or `-n`, you are prompted for each existing file:
`y` (yes), `n` (no), `A` (replace all), `N` (replace none).

## Name decoding

For each entry, the name is chosen in this order:

1. the `0x7075` extra field, if its CRC matches the raw name;
2. the raw name, if it is flagged UTF-8 or is valid UTF-8;
3. otherwise, CP437 decoding (legacy behaviour of DOS archives).

## Other details

- Absolute paths and paths containing `..` are rejected ("zip slip"
  protection).
- Modification times are restored, including those of directories; a bare
  MS-DOS timestamp is interpreted as local time.
- Unix permissions and symbolic links are restored when the archive has them;
  otherwise files are created with mode `0644`.
- Zip64 (archives over 4 GB) is supported.
- Encrypted archives are not supported.
