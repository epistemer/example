// Command readmail prints the messages of the development "dir" transport as
// a person would read them: decoded, with their links as they are. The .eml
// files are quoted-printable, so a link copied out of one is wrong (its "="
// is "=3D", and a long line is cut); run `make mail` instead.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/epistemer/example/internal/mailview"
)

func main() {
	dir := "outbox"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.eml"))
	if err != nil || len(files) == 0 {
		fmt.Fprintf(os.Stderr, "readmail: no messages in %s/\n", dir)
		os.Exit(1)
	}
	type item struct {
		path string
		mod  int64
	}
	var items []item
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil {
			items = append(items, item{f, fi.ModTime().UnixNano()})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].mod < items[j].mod })
	for _, it := range items {
		raw, err := os.ReadFile(it.path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "readmail:", err)
			continue
		}
		m, err := mailview.Parse(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "readmail: %s: %v\n", it.path, err)
			continue
		}
		fmt.Printf("=== %s\nTo: %s\nSubject: %s\n\n%s\n", filepath.Base(it.path), m.To, m.Subject, m.Text)
		for _, l := range m.Links() {
			fmt.Printf("link: %s\n", l)
		}
		fmt.Println()
	}
}
