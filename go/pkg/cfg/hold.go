package cfg

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// HoldName is the list of packages that plain "hom upgrade" never touches: one name per line,
// '#' starts a comment. The format is the same as in the C++ client.
const HoldName = "hom_hold.txt"

func holdLineName(line string) string {
	line, _, _ = strings.Cut(strings.TrimPrefix(line, "\ufeff"), "#")
	return strings.TrimSpace(line)
}

func readLines(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := strings.TrimRight(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	return strings.Split(s, "\n"), nil
}

// LoadHold returns the names on the hold list. A missing file is an empty list; a file that
// can't be read is an error, so that held packages are never upgraded by mistake.
func LoadHold(path string) ([]string, error) {
	lines, err := readLines(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range lines {
		if n := holdLineName(l); n != "" {
			out = append(out, n)
		}
	}
	return out, nil
}

// IsHeld reports whether name is on the list.
func IsHeld(hold []string, name string) bool {
	for _, h := range hold {
		if strings.EqualFold(h, name) {
			return true
		}
	}
	return false
}

// SetHold adds or removes a name and keeps comments. An empty name only creates the file.
func SetHold(path, name string, on bool) error {
	lines, err := readLines(path)
	if errors.Is(err, fs.ErrNotExist) {
		lines = []string{
			"# Packages that 'hom upgrade' never updates, one name per line.",
			"# To update them: hom upgrade-held [name]",
		}
	} else if err != nil {
		return err
	}
	var keep []string
	present := false
	for _, l := range lines {
		match := name != "" && strings.EqualFold(holdLineName(l), name)
		present = present || match
		if !match || on {
			keep = append(keep, l)
		}
	}
	if on && !present && name != "" {
		keep = append(keep, name)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strings.Join(keep, "\n")+"\n"), 0o644)
}
