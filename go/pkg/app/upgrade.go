package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/homaaio/hom/pkg/cfg"
	"github.com/homaaio/hom/pkg/idx"
)

type upgradedJSON struct {
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
}

type skippedJSON struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type failedJSON struct {
	Name    string `json:"name"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type upgradeData struct {
	Upgraded []upgradedJSON `json:"upgraded"`
	Skipped  []skippedJSON  `json:"skipped"`
	Failed   []failedJSON   `json:"failed"`
}

type upgradeOpts struct {
	force    bool   // also reinstall packages that are up to date
	heldOnly bool   // only the hold list, instead of everything but it
	only     string // with heldOnly: just this package
}

// cmdUpgrade lists the installed packages that have a newer version, asks, and installs them.
// A package whose version is not known (a plugin put there by hand) is fetched again.
func (e *Env) cmdUpgrade(ctx context.Context, uo upgradeOpts) (any, error) {
	d := &upgradeData{Upgraded: []upgradedJSON{}, Skipped: []skippedJSON{}, Failed: []failedJSON{}}
	hold, herr := cfg.LoadHold(e.cfgPath(cfg.HoldName))
	if herr != nil {
		return nil, errGeneric("can't read the hold list, so nothing was upgraded: %v", herr)
	}
	if uo.only != "" && !cfg.IsHeld(hold, uo.only) {
		return nil, errUsage("'%s' is not on the hold list", uo.only)
	}
	locals := e.listLocal()
	if len(locals) == 0 {
		e.Say("Nothing is installed yet, so there is nothing to upgrade.\n")
		return d, nil
	}
	c, err := e.fetchCatalog(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.needSupported(); err != nil {
		return nil, err
	}

	type item struct {
		l    local
		ent  *idx.Entry
		from string
	}
	var plan []item
	db := cfg.LoadDB(e.dbPath())
	seen := map[string]bool{}
	for _, l := range locals {
		if cfg.IsHeld(hold, l.Name) != uo.heldOnly || seen[l.Name] {
			continue // the hold list is silently left alone
		}
		if uo.only != "" && !strings.EqualFold(l.Name, uo.only) {
			continue
		}
		ent, perr := c.ix.Pick(l.Name, e.Plat)
		if perr != nil {
			d.Skipped = append(d.Skipped, skippedJSON{Name: l.Name, Reason: "not in the repo (or no build for this computer)"})
			continue
		}
		if localType(l.Kind) != ent.Type {
			d.Skipped = append(d.Skipped, skippedJSON{Name: l.Name, Reason: "the repo's package has a different type"})
			continue
		}
		// A plugin that HomRec has not unpacked again yet: the install record is newer.
		if r := cfg.FindRec(db, l.Name); r != nil && l.Version != "" && idx.Gt(r.Version, l.Version) {
			l.Version = r.Version
		}
		newer := l.Version == "" || idx.Gt(ent.Version, l.Version)
		reinstall := uo.force && !idx.Gt(l.Version, ent.Version)
		if !newer && !reinstall {
			d.Skipped = append(d.Skipped, skippedJSON{Name: l.Name, Reason: "up to date"})
			continue
		}
		from := l.Version
		if from == "" {
			from = "unknown"
		}
		seen[l.Name] = true
		plan = append(plan, item{l: l, ent: ent, from: from})
	}

	if len(plan) == 0 {
		e.Say("Nothing to upgrade.\n")
		return d, nil
	}
	e.Say("Packages to upgrade (%d):\n", len(plan))
	for _, it := range plan {
		e.Say("  %s: %s -> %s\n", it.l.Name, it.from, orQ(it.ent.Version))
	}
	// No question with --json or piped input (spec 5.1).
	if e.Interactive() && !e.Yes && !e.ask("Upgrade them?", true) {
		return nil, errDeclined("", "upgrade cancelled, nothing was changed")
	}

	var first *Error
	for _, it := range plan {
		if ctx.Err() != nil {
			break
		}
		l, ent, from := it.l, it.ent, it.from
		o := Opts{Force: uo.force}
		switch l.Kind { // keep a package where the user put it with --to
		case "file":
			if ent.Into == "" && !isUnder(l.Path, filepath.Join(e.D.Data, "files")) {
				o.To = filepath.Dir(l.Path)
			}
		case "archive":
			if ent.Into == "" && !isUnder(l.Path, filepath.Join(e.D.Data, "apps")) {
				o.To = l.Path
			}
		}
		e.Say("Upgrading '%s' %s -> %s...\n", l.Name, from, orQ(ent.Version))
		if _, ierr := e.installEntry(ctx, c, ent, o); ierr != nil {
			he := asErr(ierr)
			if he.Pkg == "" {
				he.Pkg = l.Name
			}
			fmt.Fprintf(e.Stderr, "hom: %s\n", he.Msg)
			d.Failed = append(d.Failed, failedJSON{Name: l.Name, Code: he.Code, Message: he.Msg})
			if first == nil {
				first = he
			}
			continue
		}
		d.Upgraded = append(d.Upgraded, upgradedJSON{Name: l.Name, From: from, To: ent.Version})
	}

	e.Say("Done: %d upgraded, %d skipped, %d failed.\n", len(d.Upgraded), len(d.Skipped), len(d.Failed))
	if first != nil {
		return d, &Error{Exit: first.Exit, Code: first.Code, Pkg: first.Pkg,
			Msg: fmt.Sprintf("%d package(s) could not be upgraded", len(d.Failed))}
	}
	if ctx.Err() != nil {
		return d, errGeneric("interrupted")
	}
	return d, nil
}
