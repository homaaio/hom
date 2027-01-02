package app

import (
	"github.com/homaaio/hom/pkg/cfg"
	"github.com/homaaio/hom/pkg/idx"
)

// cmdHold adds a package to the hold list or takes it off. Without a name it shows the list
// (and creates the file, so that it can be edited by hand).
func (e *Env) cmdHold(name string, on bool) (any, error) {
	path := e.cfgPath(cfg.HoldName)
	if name != "" {
		if err := idx.SafeName(name, true); err != nil {
			return nil, errUsage("bad package name '%s': %v", name, err)
		}
	}
	if err := cfg.SetHold(path, name, on); err != nil {
		return nil, errGeneric("couldn't write the hold list: %v", err)
	}
	hold, err := cfg.LoadHold(path)
	if err != nil {
		return nil, errGeneric("couldn't read the hold list: %v", err)
	}
	switch {
	case name == "":
		e.Say("Hold list: %s\n", path)
		for _, n := range hold {
			e.Say("  %s\n", n)
		}
	case on:
		e.Say("'%s' is on hold: 'hom upgrade' will skip it.\n", name)
	default:
		e.Say("'%s' is not on hold.\n", name)
	}
	return map[string]any{"file": path, "held": append([]string{}, hold...)}, nil
}
