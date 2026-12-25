package lint

import (
	"fmt"
	"os"
	"path/filepath"

	"git.grey.ooo/grey.ooo/lexi"
	"github.com/matthewbaggett/vale/v3/pkg/vale"
)

// Setup builds the checkers of a run, and the lint settings of the project.
//
// With valeConfig empty, it reads the .alexrc and the .vale.ini of wd, and Vale runs only when
// wd holds a .vale.ini. With valeConfig set, that file is the Vale config, it must exist, and the
// .alexrc and the .vcs.yml come from its directory. This lets one repo send text with the rules of
// another.
func Setup(wd, valeConfig string) ([]Checker, *Config, error) {
	dir, ini, useVale, err := configDir(wd, valeConfig)
	if err != nil {
		return nil, nil, err
	}
	cfg, err := LoadConfig(dir)
	if err != nil {
		return nil, nil, err
	}
	opts, err := lexi.LoadOptions(dir)
	if err != nil {
		return nil, nil, err
	}
	x, err := NewLexi(opts)
	if err != nil {
		return nil, nil, err
	}
	x.SetAllow(cfg.Allow)
	checkers := []Checker{x}
	if useVale {
		v, err := NewVale(vale.Options{ConfigPath: ini})
		if err != nil {
			return nil, nil, err
		}
		v.SetIgnore(cfg.IgnoreExprs())
		v.SetAllow(cfg.Allow)
		checkers = append(checkers, v)
	}
	return checkers, cfg, nil
}

// configDir gives the directory that holds the lint settings, the .vale.ini, and whether Vale
// runs.
func configDir(wd, valeConfig string) (dir, ini string, useVale bool, err error) {
	dir, ini = wd, filepath.Join(wd, ".vale.ini")
	if valeConfig == "" {
		_, statErr := os.Stat(ini)
		return dir, ini, statErr == nil, nil
	}
	abs, err := filepath.Abs(valeConfig)
	if err != nil {
		return "", "", false, err
	}
	if st, err := os.Stat(abs); err != nil || st.IsDir() {
		return "", "", false, fmt.Errorf("the Vale config %s is not a file", valeConfig)
	}
	return filepath.Dir(abs), abs, true, nil
}
