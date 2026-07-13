// Package hf resolves the file list of a Hugging Face repo to download URLs.
// Files stored on Hugging Face's Xet backend are served, transparently, from
// the xet CDN bridge over plain HTTPS via these resolve URLs — so an ordinary
// HTTP downloader (aria2) fetches them with no xet-specific code.
package hf

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// File is one entry in a repo. SHA256 is the content hash recorded in the
// LFS/xet pointer (empty for small git-stored files, which are verified by
// size only).
type File struct {
	Path   string
	Size   int64
	SHA256 string
}

// Endpoint is the Hugging Face host; override with the HF_ENDPOINT env var
// (e.g. a mirror) exactly like the official tooling.
func Endpoint() string {
	if e := strings.TrimRight(os.Getenv("HF_ENDPOINT"), "/"); e != "" {
		return e
	}
	return "https://huggingface.co"
}

func token() string {
	for _, k := range []string{"HF_TOKEN", "HUGGING_FACE_HUB_TOKEN", "HUGGINGFACE_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// apiBase maps a repo type to its API and resolve URL prefixes.
func prefixes(repoType string) (apiSeg, resolveSeg string) {
	switch repoType {
	case "dataset", "datasets":
		return "datasets", "datasets"
	case "space", "spaces":
		return "spaces", "spaces"
	default:
		return "models", ""
	}
}

type treeEntry struct {
	Type string `json:"type"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	LFS  *struct {
		Oid string `json:"oid"`
	} `json:"lfs"`
}

// ListTree returns every file in repo at revision along with its recorded
// sha256 (from the LFS/xet pointer) where available. Used for integrity
// verification. It follows the API's Link pagination for large repos.
func ListTree(repoType, repo, revision string) ([]File, error) {
	if revision == "" {
		revision = "main"
	}
	apiSeg, _ := prefixes(repoType)
	next := fmt.Sprintf("%s/api/%s/%s/tree/%s?recursive=true", Endpoint(), apiSeg, repo, url.PathEscape(revision))
	client := &http.Client{Timeout: 30 * time.Second}

	var files []File
	for next != "" {
		req, err := http.NewRequest(http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		if t := token(); t != "" {
			req.Header.Set("Authorization", "Bearer "+t)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("hf tree api %s: %s", next, resp.Status)
		}
		var entries []treeEntry
		derr := json.NewDecoder(resp.Body).Decode(&entries)
		link := resp.Header.Get("Link")
		resp.Body.Close()
		if derr != nil {
			return nil, derr
		}
		for _, e := range entries {
			if e.Type != "file" {
				continue
			}
			sha := ""
			if e.LFS != nil {
				sha = e.LFS.Oid
			}
			files = append(files, File{Path: e.Path, Size: e.Size, SHA256: sha})
		}
		next = nextLink(link)
	}
	return files, nil
}

// nextLink extracts the rel="next" URL from an RFC 5988 Link header, if present.
func nextLink(header string) string {
	for _, part := range strings.Split(header, ",") {
		if !strings.Contains(part, `rel="next"`) {
			continue
		}
		if i, j := strings.Index(part, "<"), strings.Index(part, ">"); i >= 0 && j > i {
			return part[i+1 : j]
		}
	}
	return ""
}

// ResolveURL is the download URL for one file. It 302-redirects to the xet CDN
// bridge (or LFS) as appropriate; the downloader just follows it.
func ResolveURL(repoType, repo, revision, filePath string) string {
	if revision == "" {
		revision = "main"
	}
	_, resolveSeg := prefixes(repoType)
	var b strings.Builder
	b.WriteString(Endpoint())
	b.WriteString("/")
	if resolveSeg != "" {
		b.WriteString(resolveSeg)
		b.WriteString("/")
	}
	b.WriteString(repo)
	b.WriteString("/resolve/")
	b.WriteString(revision)
	b.WriteString("/")
	b.WriteString(filePath)
	return b.String()
}

// Filter keeps files matching any include pattern (all if none) and drops any
// matching an exclude pattern. Patterns are fnmatch-style globs where '*'
// spans '/', matching the official huggingface-cli --include/--exclude.
func Filter(files []File, include, exclude []string) []File {
	inc := compile(include)
	exc := compile(exclude)
	out := make([]File, 0, len(files))
	for _, f := range files {
		if len(inc) > 0 && !anyMatch(inc, f.Path) {
			continue
		}
		if anyMatch(exc, f.Path) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func compile(globs []string) []*regexp.Regexp {
	res := make([]*regexp.Regexp, 0, len(globs))
	for _, g := range globs {
		res = append(res, regexp.MustCompile(globToRegex(g)))
	}
	return res
}

func anyMatch(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

func globToRegex(g string) string {
	var b strings.Builder
	b.WriteString("^")
	for _, r := range g {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		case '.', '(', ')', '+', '|', '^', '$', '\\', '{', '}', '[', ']':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteString("$")
	return b.String()
}
