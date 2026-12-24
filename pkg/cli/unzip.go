package cli

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// maxUnzip stops an archive that unpacks to more than this many bytes in all.
const maxUnzip = 20 << 30

// unzipNew unpacks the zip file src into dir. dir must not exist yet: the function makes it. Each
// entry stays inside dir. The function refuses a link, an absolute path, and a ".." step. On an
// error it removes dir, so it never leaves a half tree.
func unzipNew(src, dir string) (err error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("the artifact is not a zip archive: %w", err)
	}
	defer func() { _ = zr.Close() }()
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	var total int64
	for _, f := range zr.File {
		name := path.Clean(strings.ReplaceAll(f.Name, `\`, "/"))
		if name == "." || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") || filepath.VolumeName(name) != "" {
			return fmt.Errorf("the archive holds an entry outside its folder: %q", f.Name)
		}
		mode := f.Mode()
		switch {
		case mode.IsDir():
			if err := root.MkdirAll(name, 0o755); err != nil {
				return err
			}
			continue
		case !mode.IsRegular():
			return fmt.Errorf("the archive holds an entry that is not a plain file: %q", f.Name)
		}
		if d := path.Dir(name); d != "." {
			if err := root.MkdirAll(d, 0o755); err != nil {
				return err
			}
		}
		n, err := unzipOne(root, f, name, maxUnzip-total)
		if err != nil {
			return err
		}
		total += n
	}
	return nil
}

// unzipOne writes one entry. It refuses to write more than room bytes.
func unzipOne(root *os.Root, f *zip.File, name string, room int64) (int64, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer func() { _ = rc.Close() }()
	out, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(rc, room+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > room {
		err = fmt.Errorf("the archive unpacks to more than %d bytes", int64(maxUnzip))
	}
	return n, err
}
