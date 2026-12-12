package streamcheck

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxManifestBytes = 1 << 20
	segmentProbeSize = 564
)

type Result struct {
	Status string
	Code   int
	Detail string
}

func Check(ctx context.Context, client *http.Client, raw string) Result {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return Result{"INDETERMINATE", 0, "URL inválida"}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return Result{"INDETERMINATE", 0, "Protocolo não HTTP"}
	}

	resp, body, err := get(ctx, client, raw, maxManifestBytes)
	if err != nil {
		return networkResult(err)
	}
	code := resp.StatusCode
	if !successCode(code) {
		return classifyHTTP(code, resp.Status)
	}

	if isHLS(resp.Header.Get("Content-Type"), body) {
		return inspectHLS(ctx, client, resp, body, code, 0)
	}

	if isMPEGTS(resp.Header.Get("Content-Type"), body) {
		if !validTS(body) {
			return Result{"INDETERMINATE", code, "Resposta parece MPEG-TS, mas a amostra não contém sincronismo TS válido"}
		}
		return Result{"ACTIVE", code, "Fluxo MPEG-TS respondeu e apresentou sincronismo válido"}
	}

	return Result{"ACTIVE", code, "Resposta HTTP válida"}
}

func inspectHLS(ctx context.Context, client *http.Client, resp *http.Response, body []byte, code, depth int) Result {
	if depth > 2 {
		return Result{"INDETERMINATE", code, "Playlist HLS com níveis de variante além do limite de análise"}
	}
	base := resp.Request.URL
	variant := ""
	segment := ""
	initMap := ""
	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	scanner.Buffer(make([]byte, 4096), maxManifestBytes)
	expectVariant := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			expectVariant = true
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-MAP:") {
			if v := attributeURI(line); v != "" && initMap == "" {
				initMap = v
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if expectVariant && variant == "" {
			variant = line
			expectVariant = false
		}
		if segment == "" {
			segment = line
		}
	}
	if err := scanner.Err(); err != nil {
		return Result{"INDETERMINATE", code, "Manifesto HLS excedeu o limite ou não pôde ser lido"}
	}
	if variant != "" {
		nextURL, resolveErr := resolveURL(base, variant)
		if resolveErr != nil { return Result{"INDETERMINATE", code, "URL da variante HLS inválida"} }
		r, data, err := get(ctx, client, nextURL, maxManifestBytes)
		if err != nil {
			return networkResult(err)
		}
		if !successCode(r.StatusCode) {
			return classifyChildHTTP(r.StatusCode, r.Status)
		}
		if !isHLS(r.Header.Get("Content-Type"), data) {
			return Result{"INDETERMINATE", r.StatusCode, "A variante HLS não retornou um manifesto válido"}
		}
		return inspectHLS(ctx, client, r, data, r.StatusCode, depth+1)
	}
	if segment == "" {
		return Result{"INDETERMINATE", code, "Manifesto HLS sem segmentos de mídia"}
	}
	if initMap != "" {
		mapURL, resolveErr := resolveURL(base, initMap)
		if resolveErr != nil { return Result{"INDETERMINATE", code, "URL do mapa HLS inválida"} }
		r, _, err := get(ctx, client, mapURL, segmentProbeSize)
		if err != nil {
			return networkResult(err)
		}
		if !successCode(r.StatusCode) {
			return classifyChildHTTP(r.StatusCode, r.Status)
		}
	}
	segmentURL, resolveErr := resolveURL(base, segment)
	if resolveErr != nil { return Result{"INDETERMINATE", code, "URL do segmento HLS inválida"} }
	r, sample, err := get(ctx, client, segmentURL, segmentProbeSize)
	if err != nil {
		return networkResult(err)
	}
	if !successCode(r.StatusCode) {
		return classifyChildHTTP(r.StatusCode, r.Status)
	}
	if initMap == "" && isMPEGTS(r.Header.Get("Content-Type"), sample) && !validTS(sample) {
		return Result{"INDETERMINATE", r.StatusCode, "Segmento HLS respondeu, mas a amostra MPEG-TS não passou na verificação de sincronismo"}
	}
	if initMap != "" {
		return Result{"ACTIVE", code, "Manifesto HLS válido; segmento e mapa de inicialização acessíveis"}
	}
	if isMPEGTS(r.Header.Get("Content-Type"), sample) && validTS(sample) {
		return Result{"ACTIVE", code, "Manifesto HLS válido; primeiro segmento MPEG-TS acessível e sincronizado"}
	}
	return Result{"ACTIVE", code, "Manifesto HLS válido e primeiro segmento acessível"}
}

func get(ctx context.Context, client *http.Client, raw string, limit int64) (*http.Response, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, nil, err
	}
	end := limit - 1
	if end < 0 {
		end = 0
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", end))
	req.Header.Set("User-Agent", "XC_VM-Organizer/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, limit))
	if readErr != nil {
		return resp, nil, readErr
	}
	if resp.Request == nil {
		resp.Request = req
	}
	if resp.Request.URL == nil {
		resp.Request.URL, _ = url.Parse(raw)
	}
	return resp, body, nil
}

func isHLS(contentType string, body []byte) bool {
	return strings.Contains(strings.ToLower(contentType), "mpegurl") || strings.HasPrefix(strings.TrimSpace(string(body)), "#EXTM3U")
}

func isMPEGTS(contentType string, body []byte) bool {
	ct := strings.ToLower(contentType)
	return strings.Contains(ct, "mp2t") || strings.Contains(ct, "mpeg-ts") || (len(body) > 0 && body[0] == 0x47)
}

func validTS(data []byte) bool {
	if len(data) < 188 || data[0] != 0x47 {
		return false
	}
	for offset := 188; offset < len(data) && offset < 564; offset += 188 {
		if data[offset] != 0x47 {
			return false
		}
	}
	return true
}

func attributeURI(line string) string {
	for _, part := range strings.Split(line, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "URI=") {
			return strings.Trim(strings.TrimPrefix(part, "URI="), "\"")
		}
	}
	return ""
}

func resolveURL(base *url.URL, raw string) (string, error) {
	reference, err := url.Parse(strings.TrimSpace(raw))
	if err != nil { return "", err }
	return base.ResolveReference(reference).String(), nil
}

func successCode(code int) bool {
	return code >= 200 && code < 300
}

func classifyChildHTTP(code int, status string) Result {
	// Um segmento HLS pode expirar durante a rotação normal de uma transmissão ao vivo.
	// A falha de um único recurso filho não prova que o canal inteiro está inativo.
	if code == 404 || code == 410 {
		return Result{"INDETERMINATE", code, "Segmento ou recurso HLS temporariamente indisponível"}
	}
	return classifyHTTP(code, status)
}

func classifyHTTP(code int, status string) Result {
	if code == 404 || code == 410 {
		return Result{"INACTIVE", code, "Recurso não encontrado"}
	}
	if code == 401 || code == 403 || code == 408 || code == 429 || code >= 500 {
		return Result{"INDETERMINATE", code, "Resposta temporária, autenticação ou limite de acesso"}
	}
	return Result{"INDETERMINATE", code, status}
}

func networkResult(err error) Result {
	var ne net.Error
	if ok := asNetError(err, &ne); ok && ne.Timeout() {
		return Result{"INDETERMINATE", 0, "Tempo esgotado"}
	}
	return Result{"INDETERMINATE", 0, "Falha de rede ou conexão"}
}

func asNetError(err error, target *net.Error) bool {
	for err != nil {
		if value, ok := err.(net.Error); ok {
			*target = value
			return true
		}
		unwrapper, ok := err.(interface{ Unwrap() error })
		if !ok {
			break
		}
		err = unwrapper.Unwrap()
	}
	return false
}

func DefaultClient() *http.Client {
	return &http.Client{
		Timeout: 12 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("muitos redirecionamentos")
			}
			return nil
		},
	}
}
