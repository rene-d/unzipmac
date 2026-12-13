// unzipmac : un unzip minimal qui décode correctement les noms de fichiers.
//
// Beaucoup d'archives (Google Drive, Windows, WhatsApp…) stockent des noms en
// UTF-8 sans positionner le drapeau « UTF-8 » (bit 11), ou mettent le vrai nom
// dans le champ extra « Info-ZIP Unicode Path » (0x7075). Le unzip de macOS
// interprète alors les octets en CP437 et produit des noms illisibles.
//
// Ordre de résolution du nom :
//  1. champ extra 0x7075, si son CRC correspond au nom brut ;
//  2. nom brut, s'il s'agit d'UTF-8 valide ;
//  3. décodage CP437 (comportement historique des archives DOS).
package main

import (
	"archive/zip"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

type options struct {
	list      bool
	test      bool
	overwrite bool
	never     bool
	quiet     bool
	junk      bool
	dest      string
	archive   string
	patterns  []string
}

func usage() {
	fmt.Fprint(os.Stderr, `Usage : unzipmac [-l|-t] [-o|-n] [-q] [-j] archive.zip [motifs…] [-d dossier]

  -l          liste le contenu
  -t          vérifie l'intégrité (CRC) sans extraire
  -d dossier  extrait dans ce dossier (défaut : dossier courant)
  -o          écrase les fichiers existants sans demander
  -n          n'écrase jamais les fichiers existants
  -j          ignore l'arborescence (tout dans le même dossier)
  -q          silencieux
  motifs      ne traite que les entrées correspondantes (glob, ex. '*.jpg')
`)
	os.Exit(2)
}

func parseArgs(args []string) options {
	var o options
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-d" {
			if i+1 >= len(args) {
				usage()
			}
			i++
			o.dest = args[i]
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			for _, c := range a[1:] {
				switch c {
				case 'l':
					o.list = true
				case 't':
					o.test = true
				case 'o':
					o.overwrite = true
				case 'n':
					o.never = true
				case 'q':
					o.quiet = true
				case 'j':
					o.junk = true
				case 'h':
					usage()
				default:
					fmt.Fprintf(os.Stderr, "option inconnue : -%c\n", c)
					usage()
				}
			}
			continue
		}
		if o.archive == "" {
			o.archive = a
		} else {
			o.patterns = append(o.patterns, a)
		}
	}
	if o.archive == "" {
		usage()
	}
	return o
}

// cp437 : correspondance des octets 0x80–0xFF.
var cp437 = []rune("ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■ ")

func decodeCP437(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		if c < 0x80 {
			sb.WriteByte(c)
		} else {
			sb.WriteRune(cp437[c-0x80])
		}
	}
	return sb.String()
}

// unicodePathExtra cherche le champ 0x7075 et renvoie le nom UTF-8 qu'il contient.
func unicodePathExtra(extra []byte, rawName string) (string, bool) {
	for len(extra) >= 4 {
		id := binary.LittleEndian.Uint16(extra[0:2])
		size := int(binary.LittleEndian.Uint16(extra[2:4]))
		if 4+size > len(extra) {
			return "", false
		}
		data := extra[4 : 4+size]
		extra = extra[4+size:]
		if id != 0x7075 || len(data) < 5 || data[0] != 1 {
			continue
		}
		crc := binary.LittleEndian.Uint32(data[1:5])
		if crc != crc32.ChecksumIEEE([]byte(rawName)) {
			continue // nom modifié depuis : le champ n'est plus fiable
		}
		if name := data[5:]; utf8.Valid(name) {
			return string(name), true
		}
	}
	return "", false
}

func entryName(f *zip.File) string {
	if name, ok := unicodePathExtra(f.Extra, f.Name); ok {
		return name
	}
	if f.Flags&0x800 != 0 || utf8.ValidString(f.Name) {
		return f.Name
	}
	return decodeCP437([]byte(f.Name))
}

// modTime : une date MS-DOS seule est une heure locale, que Go marque UTC.
func modTime(f *zip.File) time.Time {
	t := f.Modified
	if t.Location() == time.UTC {
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
	}
	return t
}

func matches(name string, patterns []string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, p := range patterns {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
		if ok, _ := path.Match(p, path.Base(name)); ok {
			return true
		}
	}
	return false
}

// safePath construit le chemin de destination en refusant toute sortie du dossier.
func safePath(dest, name string, junk bool) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if junk {
		name = path.Base(name)
	}
	clean := path.Clean("/" + name)[1:]
	if clean == "" || clean == "." {
		return "", fmt.Errorf("nom vide")
	}
	if strings.HasPrefix(name, "/") || strings.Contains("/"+name+"/", "/../") {
		return "", fmt.Errorf("chemin dangereux : %q", name)
	}
	return filepath.Join(dest, filepath.FromSlash(clean)), nil
}

func main() {
	o := parseArgs(os.Args[1:])

	r, err := zip.OpenReader(o.archive)
	if err != nil {
		fmt.Fprintf(os.Stderr, "unzipmac : %v\n", err)
		os.Exit(1)
	}
	defer r.Close()

	switch {
	case o.list:
		os.Exit(list(r, o))
	case o.test:
		os.Exit(test(r, o))
	default:
		os.Exit(extract(r, o))
	}
}

func list(r *zip.ReadCloser, o options) int {
	fmt.Printf("Archive :  %s\n", o.archive)
	fmt.Println("   Taille        Date  Heure  Nom")
	fmt.Println("---------  ---------- -----  ----")
	var total uint64
	n := 0
	for _, f := range r.File {
		name := entryName(f)
		if !matches(name, o.patterns) {
			continue
		}
		fmt.Printf("%9d  %s  %s\n", f.UncompressedSize64, modTime(f).Format("2006-01-02 15:04"), name)
		total += f.UncompressedSize64
		n++
	}
	fmt.Println("---------                     -------")
	fmt.Printf("%9d                     %d fichier(s)\n", total, n)
	return 0
}

func test(r *zip.ReadCloser, o options) int {
	bad := 0
	for _, f := range r.File {
		name := entryName(f)
		if !matches(name, o.patterns) || f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err == nil {
			_, err = io.Copy(io.Discard, rc) // le lecteur vérifie le CRC en fin de flux
			rc.Close()
		}
		if err != nil {
			fmt.Printf("    test : %s  ERREUR (%v)\n", name, err)
			bad++
		} else if !o.quiet {
			fmt.Printf("    test : %s  OK\n", name)
		}
	}
	if bad == 0 {
		fmt.Printf("Aucune erreur détectée dans %s.\n", o.archive)
		return 0
	}
	fmt.Printf("%d erreur(s) dans %s.\n", bad, o.archive)
	return 1
}

func extract(r *zip.ReadCloser, o options) int {
	dest := o.dest
	if dest == "" {
		dest = "."
	}
	if !o.quiet {
		fmt.Printf("Archive :  %s\n", o.archive)
	}
	errs := 0
	type dirTime struct {
		path string
		t    time.Time
	}
	var dirs []dirTime

	for _, f := range r.File {
		name := entryName(f)
		if !matches(name, o.patterns) {
			continue
		}
		isDir := f.FileInfo().IsDir() || strings.HasSuffix(name, "/")
		if isDir && o.junk {
			continue
		}
		target, err := safePath(dest, name, o.junk)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ignoré : %v\n", err)
			errs++
			continue
		}

		if isDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				fmt.Fprintf(os.Stderr, "erreur : %v\n", err)
				errs++
				continue
			}
			if !o.quiet {
				fmt.Printf("   création : %s/\n", target)
			}
			dirs = append(dirs, dirTime{target, modTime(f)})
			continue
		}

		if _, err := os.Lstat(target); err == nil {
			if o.never {
				continue
			}
			if !o.overwrite {
				switch ask(target) {
				case 'n':
					continue
				case 'A':
					o.overwrite = true
				case 'N':
					o.never = true
					continue
				}
			}
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "erreur : %v\n", err)
			errs++
			continue
		}
		if err := writeEntry(f, target); err != nil {
			fmt.Fprintf(os.Stderr, "erreur : %s : %v\n", name, err)
			errs++
			continue
		}
		if !o.quiet {
			fmt.Printf("  extraction : %s\n", target)
		}
	}

	// Les dates des dossiers en dernier : écrire dedans les modifie.
	for i := len(dirs) - 1; i >= 0; i-- {
		os.Chtimes(dirs[i].path, dirs[i].t, dirs[i].t)
	}
	if errs > 0 {
		return 1
	}
	return 0
}

func ask(target string) byte {
	fmt.Printf("remplacer %s ? [o]ui, [n]on, [A]ll (tout), [N]one (aucun) : ", target)
	var s string
	fmt.Scanln(&s)
	switch {
	case s == "A":
		return 'A'
	case s == "N":
		return 'N'
	case strings.HasPrefix(strings.ToLower(s), "o"), strings.HasPrefix(strings.ToLower(s), "y"):
		return 'o'
	default:
		return 'n'
	}
}

func writeEntry(f *zip.File, target string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	mode := f.Mode()
	if mode&os.ModeSymlink != 0 {
		b, err := io.ReadAll(rc)
		if err != nil {
			return err
		}
		os.Remove(target)
		return os.Symlink(string(b), target)
	}

	perm := mode.Perm()
	if perm == 0 {
		perm = 0o644 // archives DOS/Windows : pas de droits Unix
	}
	os.Remove(target)
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chtimes(target, modTime(f), modTime(f))
}
