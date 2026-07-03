// Command run is the container entrypoint. At boot it injects runtime
// configuration into the already-built SPA — without rebuilding it — then execs
// the server binary.
//
// It collects every VITE_* environment variable, writes them to
// {DIST_DIR}/env.js as `window.__ENV__ = {...}`, and rewrites the
// `<script src="/env.js">` tag in index.html with a content hash (cache-bust) and
// SRI integrity attribute. This lets the same image be reconfigured per
// deployment via env vars at boot, instead of baking config in at build time.
package main

import (
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func main() {
	distDir := getenvDefault("DIST_DIR", "/app/dist")
	serverBin := getenvDefault("SERVER_BIN", "./server")

	if err := injectEnv(distDir); err != nil {
		// Non-fatal: log and continue so the server still boots.
		fmt.Fprintln(os.Stderr, "run: env injection skipped:", err)
	}

	args := append([]string{serverBin}, os.Args[1:]...)
	if err := syscall.Exec(serverBin, args, os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, "run: exec server:", err)
		os.Exit(1)
	}
}

func injectEnv(distDir string) error {
	envJSPath := filepath.Join(distDir, "env.js")
	indexPath := filepath.Join(distDir, "index.html")

	envJS := renderEnvJS(collectViteEnv())
	if err := os.WriteFile(envJSPath, envJS, 0o644); err != nil {
		return fmt.Errorf("write env.js: %w", err)
	}

	index, err := os.ReadFile(indexPath)
	if err != nil {
		return fmt.Errorf("read index.html: %w", err)
	}
	tag := fmt.Sprintf(`<script src="/env.js?v=%s" integrity="%s" crossorigin="anonymous"></script>`,
		sha256Hex(envJS), sha384Integrity(envJS))
	updated, changed := replaceEnvScriptTag(string(index), tag)
	if !changed {
		fmt.Fprintln(os.Stderr, "run: warning: no /env.js script tag found in index.html")
		return nil
	}
	if err := os.WriteFile(indexPath, []byte(updated), 0o644); err != nil {
		return fmt.Errorf("write index.html: %w", err)
	}
	return nil
}

func collectViteEnv() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "VITE_") {
			out[k] = v
		}
	}
	// SITE_TITLE is a friendlier alias for the browser-tab product name; surface
	// it to the SPA as VITE_SITE_TITLE (an explicit VITE_SITE_TITLE still wins).
	if t := strings.TrimSpace(os.Getenv("SITE_TITLE")); t != "" {
		if _, ok := out["VITE_SITE_TITLE"]; !ok {
			out["VITE_SITE_TITLE"] = t
		}
	}
	return out
}

func renderEnvJS(env map[string]string) []byte {
	raw, _ := json.Marshal(env)
	return []byte("window.__ENV__ = " + string(raw) + ";\n")
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum[:])
}

func sha384Integrity(data []byte) string {
	sum := sha512.Sum384(data)
	return "sha384-" + base64.StdEncoding.EncodeToString(sum[:])
}

func replaceEnvScriptTag(index, newTag string) (string, bool) {
	const exact = `<script src="/env.js"></script>`
	if strings.Contains(index, exact) {
		return strings.Replace(index, exact, newTag, 1), true
	}
	// Fallback: replace any existing /env.js script tag.
	start := strings.Index(index, `<script src="/env.js`)
	if start == -1 {
		return index, false
	}
	rel := strings.Index(index[start:], `</script>`)
	if rel == -1 {
		return index, false
	}
	end := start + rel + len(`</script>`)
	return index[:start] + newTag + index[end:], true
}

func getenvDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
