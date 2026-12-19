package officebinary

import (
	"strings"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
)

// RootStream resolves an Office stream by its standard ASCII name. Compound
// file directory names are case-insensitive, and embedded files can have their
// own streams with the same name.
func RootStream(container *cfb.Container, name string) (cfb.Entry, bool) {
	if entry, ok := container.Stream(name); ok {
		return entry, true
	}
	upperName := strings.ToUpper(name)
	for _, entry := range container.Entries() {
		if !entry.IsStorage && len(entry.Path) == 1 && strings.ToUpper(entry.Path[0]) == upperName {
			return entry, true
		}
	}
	return cfb.Entry{}, false
}
