package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunfmin/filetransfer/internal/engine"
	"github.com/sunfmin/filetransfer/internal/hf"
)

// A manifest records what a `filetransfer hf` invocation is downloading, so the
// manager can auto-verify (and repair) the repo once every file has landed.
// Manifests live centrally under the state dir; re-running hf for the same
// repo+dir overwrites the same manifest (idempotent).
type manifest struct {
	RepoType string    `json:"repo_type"`
	Repo     string    `json:"repo"`
	Revision string    `json:"revision"`
	Base     string    `json:"base"`
	Status   string    `json:"status"` // "downloading" | "verified"
	Files    []hf.File `json:"files"`
}

func manifestsDir() string { return filepath.Join(engine.Dir(), "manifests") }

// repoStorePath is the one canonical location for a repo's files: a pure
// function of the repo id under the machine-wide store, independent of cwd.
func repoStorePath(repoType, repo string) string {
	return filepath.Join(engine.ModelsDir(), filepath.FromSlash(repo))
}

// ensureLink points linkPath at target (the store copy) via a symlink, so a
// project sees the files without a second physical copy. It is idempotent and
// refuses to clobber a real (non-symlink) path.
func ensureLink(linkPath, target string) error {
	abs, err := filepath.Abs(linkPath)
	if err != nil {
		return err
	}
	if fi, err := os.Lstat(abs); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			if dest, _ := os.Readlink(abs); dest == target {
				return nil // already linked correctly
			}
			_ = os.Remove(abs) // repoint a stale symlink
		} else {
			return fmt.Errorf("--link %s exists and is not a symlink; refusing to overwrite", abs)
		}
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return os.Symlink(target, abs)
}

func manifestID(repoType, repo, revision, base string) string {
	h := sha256.Sum256([]byte(repoType + "\x00" + repo + "\x00" + revision + "\x00" + base))
	return hex.EncodeToString(h[:8])
}

func writeManifest(m *manifest) error {
	if err := os.MkdirAll(manifestsDir(), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	id := manifestID(m.RepoType, m.Repo, m.Revision, m.Base)
	return os.WriteFile(filepath.Join(manifestsDir(), id+".json"), b, 0o644)
}

type manifestOnDisk struct {
	path string
	m    manifest
}

func listManifests() []manifestOnDisk {
	entries, _ := os.ReadDir(manifestsDir())
	var out []manifestOnDisk
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		p := filepath.Join(manifestsDir(), e.Name())
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var m manifest
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		out = append(out, manifestOnDisk{path: p, m: m})
	}
	return out
}

// filesReady reports whether every file is present at the recorded size with no
// in-progress .aria2 control file — i.e. the download looks finished.
func filesReady(base string, files []hf.File) bool {
	for _, f := range files {
		local := filepath.Join(base, f.Path)
		fi, err := os.Stat(local)
		if err != nil {
			return false
		}
		if f.Size > 0 && fi.Size() != f.Size {
			return false
		}
		if _, err := os.Stat(local + ".aria2"); err == nil {
			return false
		}
	}
	return true
}

// verifyFiles checks size and, where a sha256 is recorded, content hash of each
// file, returning those that fail. log may be nil.
func verifyFiles(base string, files []hf.File, log func(status, path string)) []hf.File {
	emit := func(status, path string) {
		if log != nil {
			log(status, path)
		}
	}
	var broken []hf.File
	for _, f := range files {
		local := filepath.Join(base, f.Path)
		fi, err := os.Stat(local)
		if err != nil {
			emit("MISSING", f.Path)
			broken = append(broken, f)
			continue
		}
		if f.Size > 0 && fi.Size() != f.Size {
			emit("BAD-SIZE", f.Path)
			broken = append(broken, f)
			continue
		}
		if f.SHA256 != "" {
			emit("hashing", f.Path)
			sum, herr := sha256File(local)
			if herr != nil || !strings.EqualFold(sum, f.SHA256) {
				emit("BAD-HASH", f.Path)
				broken = append(broken, f)
				continue
			}
		}
		emit("OK", f.Path)
	}
	return broken
}

// requeueBroken removes each broken file (dropping any partial) and re-adds it
// with a fresh resolve URL so it downloads cleanly.
func requeueBroken(c *engine.Client, repoType, repo, revision, base string, broken []hf.File) error {
	for _, f := range broken {
		local := filepath.Join(base, f.Path)
		_ = os.Remove(local)
		_ = os.Remove(local + ".aria2")
		u := hf.ResolveURL(repoType, repo, revision, f.Path)
		if _, err := c.AddUri(u, filepath.Dir(local), filepath.Base(local)); err != nil {
			return err
		}
	}
	return nil
}
