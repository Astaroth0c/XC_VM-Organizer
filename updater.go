package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const latestReleaseAPI = "https://api.github.com/repos/Astaroth0c/XC_VM-Organizer/releases/latest"

var appVersion = "0.0.0-dev"

type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	Available      bool   `json:"available"`
	ReleaseURL     string `json:"releaseUrl"`
	Notes          string `json:"notes"`
	PublishedAt    string `json:"publishedAt"`
}

type githubRelease struct {
	TagName     string `json:"tag_name"`
	HTMLURL     string `json:"html_url"`
	Body        string `json:"body"`
	Prerelease  bool   `json:"prerelease"`
	Draft       bool   `json:"draft"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func parseNumericVersion(v string) ([]uint64, bool) {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	if v == "" {
		return nil, false
	}
	chunks := strings.Split(v, ".")
	parts := make([]uint64, len(chunks))
	for i, chunk := range chunks {
		if chunk == "" {
			return nil, false
		}
		for _, r := range chunk {
			if r < '0' || r > '9' {
				return nil, false
			}
		}
		n, err := strconv.ParseUint(chunk, 10, 64)
		if err != nil {
			return nil, false
		}
		parts[i] = n
	}
	return parts, true
}

func isNewerVersion(latest, current string) bool {
	a, okA := parseNumericVersion(latest)
	b, okB := parseNumericVersion(current)
	if !okA || !okB {
		return false
	}
	for i := 0; i < len(a) || i < len(b); i++ {
		var av, bv uint64
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av != bv {
			return av > bv
		}
	}
	return false
}

func fetchLatestRelease() (githubRelease, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodGet, latestReleaseAPI, nil)
	if err != nil {
		return githubRelease{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "XC_VM-Organizer-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return githubRelease{}, fmt.Errorf("não foi possível consultar as atualizações: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return githubRelease{}, fmt.Errorf("servidor de atualizações respondeu HTTP %d", resp.StatusCode)
	}
	var release githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&release); err != nil {
		return githubRelease{}, fmt.Errorf("resposta de atualização inválida: %w", err)
	}
	if release.Draft || release.Prerelease || release.TagName == "" {
		return githubRelease{}, fmt.Errorf("não há uma versão estável publicada")
	}
	if _, ok := parseNumericVersion(release.TagName); !ok {
		return githubRelease{}, fmt.Errorf("a versão publicada possui formato inválido")
	}
	return release, nil
}

func (a *App) CheckForUpdates() (UpdateInfo, error) {
	info := UpdateInfo{CurrentVersion: appVersion, LatestVersion: appVersion}
	if runtime.GOOS != "windows" {
		return info, nil
	}
	release, err := fetchLatestRelease()
	if err != nil {
		return info, err
	}
	info.LatestVersion = strings.TrimPrefix(release.TagName, "v")
	info.Available = isNewerVersion(info.LatestVersion, appVersion)
	info.ReleaseURL, info.Notes, info.PublishedAt = release.HTMLURL, release.Body, release.PublishedAt
	return info, nil
}

func safeReleaseAsset(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	return u.Host == "github.com" &&
		strings.HasPrefix(u.Path, "/Astaroth0c/XC_VM-Organizer/releases/download/")
}

func allowedReleaseRedirect(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	default:
		return false
	}
}

func (a *App) DownloadAndInstallUpdate() error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("atualização automática está disponível no instalador Windows")
	}
	release, err := fetchLatestRelease()
	if err != nil {
		return err
	}
	latest := strings.TrimPrefix(release.TagName, "v")
	if !isNewerVersion(latest, appVersion) {
		return fmt.Errorf("este aplicativo já está na versão mais recente")
	}

	assets := map[string]string{}
	for _, asset := range release.Assets {
		assets[asset.Name] = asset.BrowserDownloadURL
	}
	installerURL, ok := assets["XC_VM-Organizer-Setup.exe"]
	if !ok || !safeReleaseAsset(installerURL) {
		return fmt.Errorf("o instalador desta versão não está disponível")
	}
	checksumURL, ok := assets["SHA256SUMS.txt"]
	if !ok || !safeReleaseAsset(checksumURL) {
		return fmt.Errorf("o arquivo de verificação desta versão não está disponível")
	}

	tempDir, err := os.MkdirTemp("", "xcvm-update-*")
	if err != nil {
		return err
	}
	installerPath := filepath.Join(tempDir, "XC_VM-Organizer-Setup.exe")
	checksumPath := filepath.Join(tempDir, "SHA256SUMS.txt")
	if err := downloadUpdateAsset(installerURL, installerPath, 300<<20); err != nil {
		os.RemoveAll(tempDir)
		return err
	}
	if err := downloadUpdateAsset(checksumURL, checksumPath, 1<<20); err != nil {
		os.RemoveAll(tempDir)
		return err
	}

	expected, err := checksumForAsset(checksumPath, "XC_VM-Organizer-Setup.exe")
	if err != nil {
		os.RemoveAll(tempDir)
		return err
	}
	actual, err := fileSHA256(installerPath)
	if err != nil {
		os.RemoveAll(tempDir)
		return err
	}
	if !strings.EqualFold(expected, actual) {
		os.RemoveAll(tempDir)
		return fmt.Errorf("a verificação de integridade do instalador falhou; atualização cancelada")
	}

	cmd := exec.Command(installerPath, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/CLOSEAPPLICATIONS", "/RESTARTAPPLICATIONS")
	if err := cmd.Start(); err != nil {
		os.RemoveAll(tempDir)
		return fmt.Errorf("não foi possível iniciar o instalador: %w", err)
	}
	wailsruntime.Quit(a.ctx)
	return nil
}

func downloadUpdateAsset(rawURL, destination string, maxBytes int64) error {
	if !safeReleaseAsset(rawURL) {
		return fmt.Errorf("endereço de download não confiável")
	}
	client := &http.Client{
		Timeout: 3 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || !allowedReleaseRedirect(req.URL) {
				return fmt.Errorf("redirecionamento de download não confiável")
			}
			return nil
		},
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "XC_VM-Organizer-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("falha ao baixar atualização: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download respondeu HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return fmt.Errorf("arquivo de atualização excede o limite permitido")
	}
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, io.LimitReader(resp.Body, maxBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written == 0 || written > maxBytes {
		os.Remove(destination)
		return fmt.Errorf("arquivo de atualização inválido ou muito grande")
	}
	return nil
}

func checksumForAsset(path, filename string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == filename {
			if len(fields[0]) != 64 {
				break
			}
			if _, err := hex.DecodeString(fields[0]); err != nil {
				break
			}
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("checksum do instalador não encontrado")
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
