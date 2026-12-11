package compare

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

const SampleLimit = 500

type Stream struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Category  string `json:"category"`
	TVGID     string `json:"tvgId"`
	TVGName   string `json:"tvgName"`
	TVGLogo   string `json:"tvgLogo"`
}

type Change struct {
	Kind             string   `json:"kind"`
	BaseStreamID     int64    `json:"baseStreamId"`
	CandidateStreamID int64   `json:"candidateStreamId"`
	Name             string   `json:"name"`
	OldURL           string   `json:"oldUrl"`
	NewURL           string   `json:"newUrl"`
	Details          []string `json:"details"`
}

type Report struct {
	BasePlaylistID      int64    `json:"basePlaylistId"`
	CandidatePlaylistID int64    `json:"candidatePlaylistId"`
	BaseName            string   `json:"baseName"`
	CandidateName       string   `json:"candidateName"`
	BaseTotal           int64    `json:"baseTotal"`
	CandidateTotal      int64    `json:"candidateTotal"`
	Matched             int64    `json:"matched"`
	Added               int64    `json:"added"`
	Removed             int64    `json:"removed"`
	Changed             int64    `json:"changed"`
	URLChanged          int64    `json:"urlChanged"`
	Ambiguous           int64    `json:"ambiguous"`
	Samples             []Change `json:"samples"`
}

func Compare(ctx context.Context, db *sql.DB, baseID, candidateID int64) (Report, error) {
	report := Report{BasePlaylistID: baseID, CandidatePlaylistID: candidateID, Samples: make([]Change, 0, SampleLimit)}
	if baseID <= 0 || candidateID <= 0 || baseID == candidateID {
		return report, fmt.Errorf("selecione duas playlists diferentes")
	}
	if err := db.QueryRowContext(ctx, "SELECT name FROM playlists WHERE id=?", baseID).Scan(&report.BaseName); err != nil {
		return report, fmt.Errorf("playlist original: %w", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT name FROM playlists WHERE id=?", candidateID).Scan(&report.CandidateName); err != nil {
		return report, fmt.Errorf("playlist nova: %w", err)
	}
	base, err := load(ctx, db, baseID)
	if err != nil { return report, err }
	candidate, err := load(ctx, db, candidateID)
	if err != nil { return report, err }
	report.BaseTotal, report.CandidateTotal = int64(len(base)), int64(len(candidate))

	baseTVG, candidateTVG := counts(base, func(s Stream) string { return strings.ToLower(strings.TrimSpace(s.TVGID)) }), counts(candidate, func(s Stream) string { return strings.ToLower(strings.TrimSpace(s.TVGID)) })
	baseURL, candidateURL := counts(base, func(s Stream) string { return strings.TrimSpace(s.URL) }), counts(candidate, func(s Stream) string { return strings.TrimSpace(s.URL) })

	candidateByKey := make(map[string]Stream, len(candidate))
	candidateKeyByID := make(map[int64]string, len(candidate))
	for _, s := range candidate {
		key := identity(s, baseTVG, candidateTVG, baseURL, candidateURL)
		if key != "" { candidateByKey[key] = s; candidateKeyByID[s.ID] = key }
	}
	used := make(map[string]bool, len(candidateByKey))
	add := func(change Change) {
		if len(report.Samples) < SampleLimit { report.Samples = append(report.Samples, change) }
	}
	for _, old := range base {
		key := identity(old, baseTVG, candidateTVG, baseURL, candidateURL)
		if key == "" {
			report.Removed++
			if duplicated(old, baseTVG, candidateTVG, baseURL, candidateURL) { report.Ambiguous++ }
			add(Change{Kind:"removed", BaseStreamID:old.ID, Name:old.Name, OldURL:old.URL})
			continue
		}
		next, ok := candidateByKey[key]
		if !ok {
			report.Removed++
			add(Change{Kind:"removed", BaseStreamID:old.ID, Name:old.Name, OldURL:old.URL})
			continue
		}
		used[key] = true
		report.Matched++
		details := make([]string, 0, 6)
		if old.URL != next.URL { details = append(details, "URL alterada"); report.URLChanged++ }
		if old.Name != next.Name { details = append(details, "Nome alterado") }
		if old.Category != next.Category { details = append(details, "Categoria alterada") }
		if old.TVGID != next.TVGID { details = append(details, "TVG ID alterado") }
		if old.TVGName != next.TVGName { details = append(details, "TVG Name alterado") }
		if old.TVGLogo != next.TVGLogo { details = append(details, "Logo alterado") }
		if len(details) > 0 {
			report.Changed++
			add(Change{Kind:"changed", BaseStreamID:old.ID, CandidateStreamID:next.ID, Name:next.Name, OldURL:old.URL, NewURL:next.URL, Details:details})
		}
	}
	for _, next := range candidate {
		key := candidateKeyByID[next.ID]
		if key != "" && used[key] { continue }
		report.Added++
		if duplicated(next, baseTVG, candidateTVG, baseURL, candidateURL) { report.Ambiguous++ }
		add(Change{Kind:"added", CandidateStreamID:next.ID, Name:next.Name, NewURL:next.URL})
	}
	return report, nil
}

func load(ctx context.Context, db *sql.DB, playlistID int64) ([]Stream, error) {
	rows, err := db.QueryContext(ctx, "SELECT id,name,url,group_title,tvg_id,tvg_name,tvg_logo FROM streams WHERE playlist_id=? ORDER BY position,id", playlistID)
	if err != nil { return nil, err }
	defer rows.Close()
	out := make([]Stream, 0)
	for rows.Next() {
		var s Stream
		if err := rows.Scan(&s.ID,&s.Name,&s.URL,&s.Category,&s.TVGID,&s.TVGName,&s.TVGLogo); err != nil { return nil, err }
		out = append(out, s)
	}
	return out, rows.Err()
}

func counts(items []Stream, value func(Stream) string) map[string]int {
	out := make(map[string]int, len(items))
	for _, s := range items { if key := value(s); key != "" { out[key]++ } }
	return out
}

func identity(s Stream, baseTVG, candidateTVG, baseURL, candidateURL map[string]int) string {
	if id := strings.ToLower(strings.TrimSpace(s.TVGID)); id != "" && baseTVG[id] == 1 && candidateTVG[id] == 1 { return "tvg:" + id }
	if u := strings.TrimSpace(s.URL); u != "" && baseURL[u] == 1 && candidateURL[u] == 1 { return "url:" + u }
	return ""
}

func duplicated(s Stream, baseTVG, candidateTVG, baseURL, candidateURL map[string]int) bool {
	id, u := strings.ToLower(strings.TrimSpace(s.TVGID)), strings.TrimSpace(s.URL)
	return (id != "" && (baseTVG[id] > 1 || candidateTVG[id] > 1)) || (u != "" && (baseURL[u] > 1 || candidateURL[u] > 1))
}
