package diagnostics

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
)

type Finding struct {
	StreamID int64  `json:"streamId"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Problem  string `json:"problem"`
}

type Report struct {
	PlaylistID          int64     `json:"playlistId"`
	Total               int64     `json:"total"`
	MissingName         int64     `json:"missingName"`
	MissingCategory     int64     `json:"missingCategory"`
	InvalidURL          int64     `json:"invalidUrl"`
	NonHTTPURL          int64     `json:"nonHttpUrl"`
	IncompleteTVG       int64     `json:"incompleteTvg"`
	DuplicateURLGroups  int64     `json:"duplicateUrlGroups"`
	DuplicateURLStreams int64     `json:"duplicateUrlStreams"`
	Findings            []Finding `json:"findings"`
}

// Analyze inspects playlist metadata without changing or deleting any stream.
// It reads rows incrementally and keeps only a bounded sample of findings.
func Analyze(ctx context.Context, db *sql.DB, playlistID int64) (Report, error) {
	report := Report{PlaylistID: playlistID, Findings: make([]Finding, 0, 100)}
	rows, err := db.QueryContext(ctx, `SELECT id,name,url,group_title,tvg_id,tvg_name,tvg_logo
		FROM streams WHERE playlist_id=? ORDER BY id`, playlistID)
	if err != nil {
		return report, err
	}
	defer rows.Close()

	add := func(id int64, name, rawURL, problem string) {
		if len(report.Findings) < 100 {
			report.Findings = append(report.Findings, Finding{StreamID: id, Name: name, URL: rawURL, Problem: problem})
		}
	}

	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		var id int64
		var name, rawURL, category, tvgID, tvgName, tvgLogo string
		if err := rows.Scan(&id, &name, &rawURL, &category, &tvgID, &tvgName, &tvgLogo); err != nil {
			return report, err
		}
		report.Total++
		problems := make([]string, 0, 3)
		if strings.TrimSpace(name) == "" {
			report.MissingName++
			problems = append(problems, "Nome ausente")
		}
		if strings.TrimSpace(category) == "" {
			report.MissingCategory++
			problems = append(problems, "Categoria ausente")
		}
		parsed, parseErr := url.Parse(strings.TrimSpace(rawURL))
		if parseErr != nil || parsed == nil || parsed.Scheme == "" || parsed.Host == "" {
			report.InvalidURL++
			problems = append(problems, "URL inválida ou incompleta")
		} else if parsed.Scheme != "http" && parsed.Scheme != "https" {
			report.NonHTTPURL++
			problems = append(problems, "Protocolo diferente de HTTP/HTTPS")
		}
		if strings.TrimSpace(tvgID) == "" || strings.TrimSpace(tvgName) == "" || strings.TrimSpace(tvgLogo) == "" {
			report.IncompleteTVG++
			problems = append(problems, "Metadados TVG incompletos")
		}
		if len(problems) > 0 {
			add(id, name, rawURL, strings.Join(problems, "; "))
		}
	}
	if err := rows.Err(); err != nil {
		return report, err
	}

	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (
		SELECT url FROM streams WHERE playlist_id=? GROUP BY url HAVING COUNT(*) > 1
	)`, playlistID).Scan(&report.DuplicateURLGroups); err != nil {
		return report, err
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM streams s
		WHERE s.playlist_id=? AND EXISTS (
			SELECT 1 FROM streams d WHERE d.playlist_id=s.playlist_id AND d.url=s.url AND d.id<>s.id
		)`, playlistID).Scan(&report.DuplicateURLStreams); err != nil {
		return report, err
	}
	return report, nil
}
