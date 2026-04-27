// vendor-prismarine fetches PrismarineJS minecraft-data files for the
// pinned Minecraft version into data/protocol/<version>/. The upstream
// repository shares files across versions through data/dataPaths.json,
// which we resolve before downloading.
//
// Run from the repository root: `go run ./tools/vendor-prismarine`.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	defaultVersion = "1.21"
	defaultBaseURL = "https://raw.githubusercontent.com/PrismarineJS/minecraft-data/master/data"
	httpUserAgent  = "GoBlock-vendor-prismarine/0.0 (+https://github.com/dupuishugo80/goblock)"
	requestTimeout = 60 * time.Second
)

var artifacts = map[string]string{
	"protocol":     "protocol.json",
	"version":      "version.json",
	"loginPacket":  "loginPacket.json",
}

type dataPaths struct {
	PC map[string]map[string]string `json:"pc"`
}

func main() {
	version := flag.String("version", defaultVersion, "minecraft-data version key (e.g. 1.21)")
	baseURL := flag.String("base-url", defaultBaseURL, "Base URL for raw GitHub minecraft-data")
	outputDir := flag.String("out", "data/protocol", "Output root directory")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := run(*version, *baseURL, *outputDir); err != nil {
		slog.Error("vendor-prismarine failed", "err", err)
		os.Exit(1)
	}
}

func run(version, baseURL, outputDir string) error {
	target := filepath.Join(outputDir, version)
	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", target, err)
	}

	paths, err := fetchDataPaths(baseURL)
	if err != nil {
		return fmt.Errorf("fetch dataPaths.json: %w", err)
	}
	versionMap, ok := paths.PC[version]
	if !ok {
		return fmt.Errorf("version %q not found in dataPaths.json", version)
	}

	for artifactKey, fileName := range artifacts {
		subPath, ok := versionMap[artifactKey]
		if !ok {
			slog.Warn("artifact not declared for this version, skipping", "artifact", artifactKey)
			continue
		}
		fileURL := fmt.Sprintf("%s/%s/%s", baseURL, subPath, fileName)
		dest := filepath.Join(target, fileName)
		if err := download(fileURL, dest); err != nil {
			return fmt.Errorf("%s: %w", fileName, err)
		}
	}
	slog.Info("done", "out", target)
	return nil
}

func fetchDataPaths(baseURL string) (*dataPaths, error) {
	parentCtx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(parentCtx, http.MethodGet, baseURL+"/dataPaths.json", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", httpUserAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var paths dataPaths
	if err := json.NewDecoder(resp.Body).Decode(&paths); err != nil {
		return nil, err
	}
	return &paths, nil
}

func download(fileURL, dest string) error {
	parentCtx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(parentCtx, http.MethodGet, fileURL, nil)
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
		return fmt.Errorf("GET %s: status %d", fileURL, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	checksum := sha256.Sum256(body)
	if err := os.WriteFile(dest, body, 0o644); err != nil {
		return err
	}
	slog.Info("downloaded", "dest", dest, "size", len(body), "sha256", hex.EncodeToString(checksum[:]))
	return nil
}
