package compare

import (
	"context"
	"database/sql"
	"encoding/json"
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
	Ambiguous        bool     `json:"ambiguous"`
}

type Report struct {
	BasePlaylistID      int64    `json:"basePlaylistId"`
	CandidatePlaylistID int64    `json:"candidatePlaylistId"`
	BaseName            string   `json:"baseName"`
	CandidateName       string   `json:"candidateName"`
	BaseTotal           int64    `json:"baseTotal"`
	CandidateTotal      int64    `json:"candidateTotal"`
	Matched             int64    `json:"matched"`
	Unchanged           int64    `json:"unchanged"`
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
			add(Change{Kind:"removed", BaseStreamID:old.ID, Name:old.Name, OldURL:old.URL, Ambiguous:duplicated(old, baseTVG, candidateTVG, baseURL, candidateURL)})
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
		} else {
			report.Unchanged++
		}
	}
	for _, next := range candidate {
		key := candidateKeyByID[next.ID]
		if key != "" && used[key] { continue }
		report.Added++
		if duplicated(next, baseTVG, candidateTVG, baseURL, candidateURL) { report.Ambiguous++ }
		add(Change{Kind:"added", CandidateStreamID:next.ID, Name:next.Name, NewURL:next.URL, Ambiguous:duplicated(next, baseTVG, candidateTVG, baseURL, candidateURL)})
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


type storedStream struct {
	ID int64 `json:"id"`
	PlaylistID int64 `json:"playlistId"`
	Position int `json:"position"`
	Name string `json:"name"`
	URL string `json:"url"`
	Category string `json:"category"`
	TVGID string `json:"tvgId"`
	TVGName string `json:"tvgName"`
	TVGLogo string `json:"tvgLogo"`
	Duration string `json:"duration"`
	RawEXTINF string `json:"rawExtinf"`
	ExtraTags string `json:"extraTags"`
}

func ApplySelected(ctx context.Context, db *sql.DB, baseID, candidateID int64, changes []Change) (int, error) {
	if baseID <= 0 || candidateID <= 0 || baseID == candidateID { return 0, fmt.Errorf("selecione duas playlists diferentes") }
	if len(changes) == 0 { return 0, fmt.Errorf("selecione ao menos uma alteração") }
	tx, err := db.BeginTx(ctx, nil)
	if err != nil { return 0, err }
	defer tx.Rollback()
	var exists int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM playlists WHERE id IN (?,?)", baseID, candidateID).Scan(&exists); err != nil { return 0, err }
	if exists != 2 { return 0, fmt.Errorf("uma das playlists não existe mais") }
	res, err := tx.ExecContext(ctx, "INSERT INTO playlist_revision_batches(playlist_id) VALUES(?)", baseID)
	if err != nil { return 0, err }
	batchID, err := res.LastInsertId()
	if err != nil { return 0, err }
	position := 0
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(position),0) FROM streams WHERE playlist_id=?", baseID).Scan(&position); err != nil { return 0, err }
	seen := map[string]bool{}
	applied := 0
	for _, change := range changes {
		if err := ctx.Err(); err != nil { return applied, err }
		key := fmt.Sprintf("%s:%d:%d", change.Kind, change.BaseStreamID, change.CandidateStreamID)
		if seen[key] { continue }; seen[key] = true
		if change.Ambiguous { return applied, fmt.Errorf("diferenças ambíguas não podem ser aplicadas automaticamente") }
		switch change.Kind {
		case "added":
			if change.BaseStreamID != 0 || change.CandidateStreamID <= 0 { return applied, fmt.Errorf("alteração de inclusão inválida") }
			source, err := readStoredStream(ctx, tx, change.CandidateStreamID, candidateID)
			if err != nil { return applied, err }
			position++
			inserted, err := tx.ExecContext(ctx, `INSERT INTO streams(playlist_id,position,name,url,group_title,tvg_id,tvg_name,tvg_logo,duration,raw_extinf,extra_tags) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, baseID,position,source.Name,source.URL,source.Category,source.TVGID,source.TVGName,source.TVGLogo,source.Duration,source.RawEXTINF,source.ExtraTags)
			if err != nil { return applied, err }
			newID, err := inserted.LastInsertId(); if err != nil { return applied, err }
			if _,err=tx.ExecContext(ctx,"INSERT INTO playlist_revision_history(batch_id,action,stream_id,snapshot) VALUES(?,'inserted',?,'')",batchID,newID);err!=nil{return applied,err}
		case "removed":
			if change.BaseStreamID <= 0 || change.CandidateStreamID != 0 { return applied, fmt.Errorf("alteração de remoção inválida") }
			old, err := readStoredStream(ctx, tx, change.BaseStreamID, baseID); if err != nil { return applied, err }
			snapshot, err := json.Marshal(old); if err != nil { return applied, err }
			if _,err=tx.ExecContext(ctx,"INSERT INTO playlist_revision_history(batch_id,action,stream_id,snapshot) VALUES(?,'restored',?,?)",batchID,old.ID,string(snapshot));err!=nil{return applied,err}
			if _,err=tx.ExecContext(ctx,"DELETE FROM validation_results WHERE stream_id=?",old.ID);err!=nil{return applied,err}
			if _,err=tx.ExecContext(ctx,"DELETE FROM streams WHERE id=? AND playlist_id=?",old.ID,baseID);err!=nil{return applied,err}
		case "changed":
			if change.BaseStreamID <= 0 || change.CandidateStreamID <= 0 { return applied, fmt.Errorf("alteração de canal inválida") }
			old, err := readStoredStream(ctx, tx, change.BaseStreamID, baseID); if err != nil { return applied, err }
			source, err := readStoredStream(ctx, tx, change.CandidateStreamID, candidateID); if err != nil { return applied, err }
			snapshot, err := json.Marshal(old); if err != nil { return applied, err }
			if _,err=tx.ExecContext(ctx,"INSERT INTO playlist_revision_history(batch_id,action,stream_id,snapshot) VALUES(?,'restored',?,?)",batchID,old.ID,string(snapshot));err!=nil{return applied,err}
			if _,err=tx.ExecContext(ctx,`UPDATE streams SET name=?,url=?,group_title=?,tvg_id=?,tvg_name=?,tvg_logo=?,duration=?,raw_extinf=?,extra_tags=? WHERE id=? AND playlist_id=?`,source.Name,source.URL,source.Category,source.TVGID,source.TVGName,source.TVGLogo,source.Duration,source.RawEXTINF,source.ExtraTags,old.ID,baseID);err!=nil{return applied,err}
			if _,err=tx.ExecContext(ctx,"DELETE FROM validation_results WHERE stream_id=?",old.ID);err!=nil{return applied,err}
		default:
			return applied, fmt.Errorf("tipo de alteração desconhecido: %s", change.Kind)
		}
		applied++
	}
	if _,err=tx.ExecContext(ctx,"UPDATE playlists SET stream_count=(SELECT COUNT(*) FROM streams WHERE playlist_id=?) WHERE id=?",baseID,baseID);err!=nil{return applied,err}
	if err=tx.Commit();err!=nil{return 0,err}
	return applied,nil
}

func UndoLastApply(ctx context.Context, db *sql.DB, playlistID int64) error {
	tx, err := db.BeginTx(ctx,nil); if err != nil { return err }; defer tx.Rollback()
	var batchID int64
	if err=tx.QueryRowContext(ctx,"SELECT id FROM playlist_revision_batches WHERE playlist_id=? AND undone_at IS NULL ORDER BY id DESC LIMIT 1",playlistID).Scan(&batchID);err!=nil{return err}
	rows,err:=tx.QueryContext(ctx,"SELECT action,stream_id,snapshot FROM playlist_revision_history WHERE batch_id=? ORDER BY id DESC",batchID);if err!=nil{return err}
	type history struct{action string;id int64;snapshot string};items:=[]history{}
	for rows.Next(){var h history;if err=rows.Scan(&h.action,&h.id,&h.snapshot);err!=nil{rows.Close();return err};items=append(items,h)}
	if err=rows.Err();err!=nil{rows.Close();return err};rows.Close()
	for _,h:=range items {
		if h.action=="inserted" {
			if _,err=tx.ExecContext(ctx,"DELETE FROM validation_results WHERE stream_id=?",h.id);err!=nil{return err}
			if _,err=tx.ExecContext(ctx,"DELETE FROM streams WHERE id=? AND playlist_id=?",h.id,playlistID);err!=nil{return err}
			continue
		}
		var old storedStream
		if err=json.Unmarshal([]byte(h.snapshot),&old);err!=nil{return err}
		_,err=tx.ExecContext(ctx,`INSERT INTO streams(id,playlist_id,position,name,url,group_title,tvg_id,tvg_name,tvg_logo,duration,raw_extinf,extra_tags)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET playlist_id=excluded.playlist_id,position=excluded.position,name=excluded.name,url=excluded.url,group_title=excluded.group_title,tvg_id=excluded.tvg_id,tvg_name=excluded.tvg_name,tvg_logo=excluded.tvg_logo,duration=excluded.duration,raw_extinf=excluded.raw_extinf,extra_tags=excluded.extra_tags`,
			old.ID,old.PlaylistID,old.Position,old.Name,old.URL,old.Category,old.TVGID,old.TVGName,old.TVGLogo,old.Duration,old.RawEXTINF,old.ExtraTags)
		if err!=nil{return err}
	}
	if _,err=tx.ExecContext(ctx,"UPDATE playlist_revision_batches SET undone_at=CURRENT_TIMESTAMP WHERE id=?",batchID);err!=nil{return err}
	if _,err=tx.ExecContext(ctx,"UPDATE playlists SET stream_count=(SELECT COUNT(*) FROM streams WHERE playlist_id=?) WHERE id=?",playlistID,playlistID);err!=nil{return err}
	return tx.Commit()
}

type rowQuery interface { QueryRowContext(context.Context,string,...any) *sql.Row }

func readStoredStream(ctx context.Context, q rowQuery, streamID, playlistID int64) (storedStream,error) {
	var s storedStream
	err:=q.QueryRowContext(ctx,`SELECT id,playlist_id,position,name,url,group_title,tvg_id,tvg_name,tvg_logo,duration,raw_extinf,extra_tags
		FROM streams WHERE id=? AND playlist_id=?`,streamID,playlistID).Scan(&s.ID,&s.PlaylistID,&s.Position,&s.Name,&s.URL,&s.Category,&s.TVGID,&s.TVGName,&s.TVGLogo,&s.Duration,&s.RawEXTINF,&s.ExtraTags)
	if err!=nil{return s,fmt.Errorf("canal %d não encontrado na playlist esperada: %w",streamID,err)}
	return s,nil
}
