// Package markdown reads the Markdown documents Adar previews, the pictures beside them and where their links lead
// on this machine; and, on macOS, the app Markdown files open with. Nothing a document says is ever run. It mirrors
// src/main/markdown.ts.
package markdown

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// ReadFile reads a Markdown file by its full path, by the type of the real file behind any link; nil when its
// version is still unless (unchanged). Anything but a Markdown file is CodeInvalidArgument.
func ReadFile(path, unless string) (*shared.MarkdownFile, error) {
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return nil, invalid("A Markdown file needs its full path")
	}
	real, e := filepath.EvalSymlinks(path)
	if e != nil {
		return nil, &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Code: shared.CodeNotFound, Message: "No file at " + path}}
	}
	fi, e := os.Stat(real)
	if e != nil {
		return nil, e
	}
	if !fi.Mode().IsRegular() || !shared.IsMarkdownPath(real) || fi.Size() > shared.MaxMarkdownBytes {
		return nil, invalid("Not a previewable Markdown file")
	}
	v := fmt.Sprintf("%d:%d", fi.ModTime().UnixNano(), fi.Size())
	if v == unless {
		return nil, nil
	}
	data, e := os.ReadFile(real)
	if e != nil {
		return nil, e
	}
	return &shared.MarkdownFile{Path: path, Text: strings.TrimPrefix(string(data), "\ufeff"), Size: fi.Size(), Version: v}, nil
}
func invalid(msg string) error {
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Code: shared.CodeInvalidArgument, Message: msg}}
}

// Reference is a file a document refers to, and the part after # of the reference.
type Reference struct {
	Path   string
	Anchor string
}

// ResolveReference finds what ref refers to from the document doc: beside it, from its repository's root for
// /paths (as GitHub reads them), from the home for ~/, or a file: URL; ok is false for the web, other schemes and
// what is no reference.
func ResolveReference(doc, ref string) (Reference, bool) {
	s := strings.TrimSpace(ref)
	if !filepath.IsAbs(doc) || s == "" || strings.ContainsRune(doc+s, 0) || strings.HasPrefix(s, "//") {
		return Reference{}, false
	}
	if strings.HasPrefix(strings.ToLower(s), "file://") {
		u, e := url.Parse(s)
		if e != nil || u.User != nil || u.Host != "" && !strings.EqualFold(u.Host, "localhost") || strings.ContainsRune(u.Path, 0) {
			return Reference{}, false
		}
		p := u.Path
		if runtime.GOOS == "windows" {
			p = strings.TrimPrefix(p, "/")
		}
		return Reference{filepath.FromSlash(p), u.Fragment}, filepath.IsAbs(p)
	}
	if regexp.MustCompile("(?i)^[a-z][a-z0-9+.-]*:").MatchString(s) && !filepath.IsAbs(s) {
		return Reference{}, false
	}
	s, a, _ := strings.Cut(s, "#")
	s, _, _ = strings.Cut(s, "?")
	if v, e := url.PathUnescape(s); e == nil {
		s = v
	}
	if v, e := url.PathUnescape(a); e == nil {
		a = v
	}
	if strings.ContainsRune(s, 0) || strings.HasPrefix(s, "//") || strings.HasPrefix(s, "\\\\") {
		return Reference{}, false
	}
	dir := filepath.Dir(doc)
	switch {
	case s == "":
		s = doc
	case s == "~" || strings.HasPrefix(s, "~/"):
		home, e := os.UserHomeDir()
		if e != nil {
			return Reference{}, false
		}
		s = filepath.Join(home, s[1:])
	case strings.HasPrefix(s, "/"):
		if _, e := os.Stat(s); e != nil {
			for d := dir; ; d = filepath.Dir(d) {
				if _, e := os.Stat(filepath.Join(d, ".git")); e == nil {
					s = filepath.Join(d, s)
					break
				}
				if filepath.Dir(d) == d {
					break
				}
			}
		}
	case !filepath.IsAbs(s):
		s = filepath.Join(dir, s)
	}
	return Reference{filepath.Clean(s), a}, true
}

// ReadImage reads a picture a document shows, as a data: URL; ok is false for anything but a picture.
func ReadImage(doc, src string) (string, bool) {
	r, ok := ResolveReference(doc, src)
	if !ok {
		return "", false
	}
	p, e := filepath.EvalSymlinks(r.Path)
	if e != nil {
		return "", false
	}
	kind := map[string]string{".png": "png", ".jpg": "jpeg", ".jpeg": "jpeg", ".gif": "gif", ".webp": "webp", ".bmp": "bmp", ".svg": "svg+xml", ".avif": "avif", ".ico": "x-icon"}[strings.ToLower(filepath.Ext(p))]
	fi, e := os.Stat(p)
	if kind == "" || e != nil || !fi.Mode().IsRegular() || fi.Size() > 20<<20 {
		return "", false
	}
	data, e := os.ReadFile(p)
	if e != nil {
		return "", false
	}
	return "data:image/" + kind + ";base64," + base64.StdEncoding.EncodeToString(data), true
}

// ResolveLink says where a link of a document leads, when it is a file on this machine that is there.
func ResolveLink(doc, href string) (*shared.MarkdownLink, error) {
	r, ok := ResolveReference(doc, href)
	if !ok {
		return nil, nil
	}
	p, e := filepath.EvalSymlinks(r.Path)
	if e != nil {
		return nil, nil
	}
	fi, e := os.Stat(p)
	if e != nil {
		return nil, nil
	}
	return &shared.MarkdownLink{Path: r.Path, Markdown: fi.Mode().IsRegular() && shared.IsMarkdownPath(p), Anchor: r.Anchor}, nil
}

// Handler is the bundle id of the app Markdown files open with on macOS ("" when none).
func Handler() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", nil
	}
	return launchServices("get", "")
}
func launchServices(action, id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, e := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", `function run(argv) {
  ObjC.import("CoreServices");
  if (argv[0] === "get") {
    ObjC.bindFunction("LSCopyDefaultRoleHandlerForContentType", ["id", ["id", "unsigned int"]]);
    var handler = $.LSCopyDefaultRoleHandlerForContentType($(argv[1]), 0xFFFFFFFF);
    return handler.isNil() ? "" : ObjC.unwrap(handler);
  }
  ObjC.bindFunction("LSSetDefaultRoleHandlerForContentType", ["int", ["id", "unsigned int", "id"]]);
  return String($.LSSetDefaultRoleHandlerForContentType($(argv[1]), 0xFFFFFFFF, $(argv[2])));
}`, action, "net.daringfireball.markdown", id).Output()
	return strings.TrimSpace(string(out)), e
}

// SetHandler makes the app with this bundle id the one Markdown files open with; anything that is no bundle id is
// CodeInvalidArgument.
func SetHandler(bundleID string) error {
	if runtime.GOOS != "darwin" || !regexp.MustCompile("^[A-Za-z0-9.-]+$").MatchString(bundleID) {
		return invalid("Expected an installed macOS app")
	}
	v, e := launchServices("set", bundleID)
	if e != nil {
		return e
	}
	if v != "0" {
		return fmt.Errorf("Launch Services returned %s", v)
	}
	return nil
}
