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
	dir := wd
	ini := filepath.Join(wd, ".vale.ini")
	useVale := false
	if valeConfig != "" {
		abs, err := filepath.Abs(valeConfig)
		if err != nil {
			return nil, nil, err
		}
		if st, err := os.Stat(abs); err != nil || st.IsDir() {
			return nil, nil, fmt.Errorf("the Vale config %s is not a file", valeConfig)
		}
		ini, dir, useVale = abs, filepath.Dir(abs), true
	} else if _, err := os.Stat(ini); err == nil {
		useVale = true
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
	checkers := []Checker{x}
	if useVale {
		v, err := NewVale(vale.Options{ConfigPath: ini})
		if err != nil {
			return nil, nil, err
		}
		v.SetIgnore(cfg.IgnoreExprs())
		checkers = append(checkers, v)
	}
	return checkers, cfg, nil
}
