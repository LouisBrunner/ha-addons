package testhelpers

import (
	"archive/tar"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"go.yaml.in/yaml/v3"
)

func merge(dst, src map[string]any) {
	for k, v := range src {
		sm, sok := v.(map[string]any)
		dm, dok := dst[k].(map[string]any)
		switch {
		case sok && dok:
			merge(dm, sm)
		case sok:
			nm := map[string]any{}
			merge(nm, sm)
			dst[k] = nm
		default:
			dst[k] = v
		}
	}
}

func repoRoot(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "_common")); err == nil {
			return d
		}
		if d == filepath.Dir(d) {
			return dir
		}
	}
}

func copyFile(path, target string, mode fs.FileMode) (err error) {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	_, err = io.Copy(out, in)
	return err
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyFile(path, target, info.Mode())
	})
}

func writeTarball(root, dest string) (err error) {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root || d.Name() == ".DS_Store" {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = "./" + filepath.ToSlash(rel)
		hdr.Uid, hdr.Gid, hdr.Uname, hdr.Gname = 0, 0, "", ""
		err = tw.WriteHeader(hdr)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(tw, in)
		return err
	})
	if err != nil {
		return err
	}
	err = tw.Close()
	if err != nil {
		return err
	}
	return gz.Close()
}

// Secret returns a random value that passes password-strength checks.
func Secret(t *testing.T) string {
	t.Helper()
	b := make([]byte, 24)
	_, err := rand.Read(b)
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// Render executes text as a text/template with the given data.
func Render(t *testing.T, text string, data any) string {
	t.Helper()
	var out strings.Builder
	err := template.Must(template.New("options").Parse(text)).Execute(&out, data)
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// Patch applies patch (YAML or JSON) over base following JSON merge patch semantics, where null removes a key and lists are replaced.
func Patch(t *testing.T, base, patch string) map[string]any {
	t.Helper()
	var doc, over map[string]any
	err := yaml.Unmarshal([]byte(base), &doc)
	if err != nil {
		t.Fatal(err)
	}
	err = yaml.Unmarshal([]byte(patch), &over)
	if err != nil {
		t.Fatal(err)
	}
	mergePatch(doc, over)
	return doc
}

func mergePatch(dst, src map[string]any) {
	for k, v := range src {
		if v == nil {
			delete(dst, k)
			continue
		}
		sm, sok := v.(map[string]any)
		dm, dok := dst[k].(map[string]any)
		if sok && dok {
			mergePatch(dm, sm)
			continue
		}
		dst[k] = v
	}
}

// Parse decodes a YAML or JSON document into the same generic shape Patch produces.
func Parse(t *testing.T, text string) map[string]any {
	t.Helper()
	var doc map[string]any
	err := yaml.Unmarshal([]byte(text), &doc)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// Overlay returns base with the entries of delta applied; an empty value removes the entry.
func Overlay(base, delta map[string]string) map[string]string {
	out := map[string]string{}
	maps.Copy(out, base)
	for k, v := range delta {
		if v == "" {
			delete(out, k)
			continue
		}
		out[k] = v
	}
	return out
}
