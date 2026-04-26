// vendor-mojang downloads the official Minecraft Java server.jar for the
// pinned version, verifies it, fetches Mojang Mappings, and runs the
// data generator (--reports) to produce the JSON dumps GoBlock's
// code-gen depends on.
//
// Run from the repository root: `go run ./tools/vendor-mojang`.
package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

const (
	pinnedVersion  = "1.21"
	manifestURL    = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
	dataMainClass  = "net.minecraft.data.Main"
	httpUserAgent  = "GoBlock-vendor-mojang/0.0 (+https://github.com/dupuishugo80/goblock)"
	requestTimeout = 5 * time.Minute
)

type manifest struct {
	Versions []struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	} `json:"versions"`
}

type versionPackage struct {
	Downloads struct {
		Server         download `json:"server"`
		ServerMappings download `json:"server_mappings"`
	} `json:"downloads"`
}

type download struct {
	URL  string `json:"url"`
	SHA1 string `json:"sha1"`
	Size int64  `json:"size"`
}

func main() {
	var (
		dataDir = flag.String("data-dir", "data", "Output root for vendored Mojang artifacts")
		force   = flag.Bool("force", false, "Re-download even when local files match the expected SHA1")
		skipGen = flag.Bool("skip-reports", false, "Skip the java --reports step (only download jar + mappings)")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := run(ctx, *dataDir, *force, *skipGen); err != nil {
		slog.Error("vendor failed", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dataDir string, force, skipReports bool) error {
	jarsDir := filepath.Join(dataDir, "jars")
	mapsDir := filepath.Join(dataDir, "mappings")
	reportsOut := filepath.Join(dataDir, "generated", "reports")
	for _, d := range []string{jarsDir, mapsDir, reportsOut} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", d, err)
		}
	}

	slog.Info("fetching version manifest", "url", manifestURL)
	var m manifest
	if err := getJSON(ctx, manifestURL, &m); err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	var pkgURL string
	for _, v := range m.Versions {
		if v.ID == pinnedVersion {
			pkgURL = v.URL
			break
		}
	}
	if pkgURL == "" {
		return fmt.Errorf("version %q not found in manifest", pinnedVersion)
	}
	slog.Info("located version", "version", pinnedVersion, "url", pkgURL)

	var pkg versionPackage
	if err := getJSON(ctx, pkgURL, &pkg); err != nil {
		return fmt.Errorf("version package: %w", err)
	}
	if pkg.Downloads.Server.URL == "" {
		return fmt.Errorf("version %q has no server download (Mojang may have removed it)", pinnedVersion)
	}

	jarPath := filepath.Join(jarsDir, fmt.Sprintf("server-%s.jar", pinnedVersion))
	if err := downloadVerified(ctx, pkg.Downloads.Server, jarPath, force); err != nil {
		return fmt.Errorf("server jar: %w", err)
	}

	mapPath := filepath.Join(mapsDir, fmt.Sprintf("server-%s.txt", pinnedVersion))
	if err := downloadVerified(ctx, pkg.Downloads.ServerMappings, mapPath, force); err != nil {
		return fmt.Errorf("server mappings: %w", err)
	}

	if skipReports {
		slog.Info("skipping --reports step (--skip-reports)")
		return nil
	}
	return runReports(ctx, jarPath, reportsOut)
}

func getJSON(ctx context.Context, url string, into any) error {
	cctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", httpUserAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(into)
}

func downloadVerified(ctx context.Context, want download, dst string, force bool) error {
	if !force {
		ok, err := sha1Matches(dst, want.SHA1)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if ok {
			slog.Info("up to date", "path", dst, "sha1", want.SHA1)
			return nil
		}
	}

	slog.Info("downloading", "url", want.URL, "dst", dst, "size", want.Size)
	cctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, want.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", httpUserAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", want.URL, resp.StatusCode)
	}

	tmp, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".part-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	hasher := sha1.New()
	if _, err := io.Copy(io.MultiWriter(tmp, hasher), resp.Body); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	got := hex.EncodeToString(hasher.Sum(nil))
	if got != want.SHA1 {
		os.Remove(tmpPath)
		return fmt.Errorf("sha1 mismatch for %s: got %s want %s", dst, got, want.SHA1)
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		os.Remove(tmpPath)
		return err
	}
	slog.Info("downloaded", "path", dst, "sha1", got)
	return nil
}

func sha1Matches(path, want string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	return hex.EncodeToString(h.Sum(nil)) == want, nil
}

// runReports invokes the Mojang data generator inside a temp working
// directory, then copies generated/reports/ to dst.
func runReports(ctx context.Context, jarPath, dst string) error {
	java, err := exec.LookPath("java")
	if err != nil {
		return fmt.Errorf("java not found in PATH (need JDK 21+): %w", err)
	}

	workDir, err := os.MkdirTemp("", "goblock-reports-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)

	absJar, err := filepath.Abs(jarPath)
	if err != nil {
		return err
	}

	args := []string{
		"-DbundlerMainClass=" + dataMainClass,
		"-jar", absJar,
		"--reports",
		"--server",
	}
	slog.Info("running data generator", "java", java, "workDir", workDir, "args", args)

	cmd := exec.CommandContext(ctx, java, args...)
	cmd.Dir = workDir
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("java --reports: %w", err)
	}

	src := filepath.Join(workDir, "generated", "reports")
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("expected reports directory %s: %w", src, err)
	}

	if err := os.RemoveAll(dst); err != nil {
		return fmt.Errorf("clean dst: %w", err)
	}
	if err := copyDir(src, dst); err != nil {
		return fmt.Errorf("copy reports: %w", err)
	}
	slog.Info("reports written", "dst", dst, "platform", runtime.GOOS)
	return nil
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target, info.Mode())
	})
}

func copyFile(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
