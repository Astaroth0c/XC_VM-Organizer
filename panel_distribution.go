package main

import (
	"fmt"

	paneladapter "xcvm-organizer/internal/panel"
)

// PanelPublicationBatch is a bounded page read from SQLite. Only streams
// explicitly validated as ACTIVE are included in Items.
type PanelPublicationBatch struct {
	Items          []paneladapter.Stream `json:"items"`
	NextAfterID    int64                 `json:"nextAfterId"`
	HasMore        bool                  `json:"hasMore"`
	Active         int64                 `json:"active"`
	Inactive       int64                 `json:"inactive"`
	Indeterminate  int64                 `json:"indeterminate"`
	Unchecked      int64                 `json:"unchecked"`
	Skipped        int64                 `json:"skipped"`
}

// GetPanelPublicationBatch reads a small keyset page, avoiding OFFSET scans
// and never loading a full playlist (which may contain hundreds of thousands
// of records) into memory. The caller repeats with NextAfterID until HasMore
// is false. Unknown and unchecked URLs are never sent to a panel.
func (a *App) GetPanelPublicationBatch(playlistID, afterID int64, limit int) (PanelPublicationBatch, error) {
	out := PanelPublicationBatch{Items: []paneladapter.Stream{}}
	if a.store == nil { return out, fmt.Errorf("banco de dados não inicializado") }
	if playlistID <= 0 { return out, fmt.Errorf("selecione uma playlist válida") }
	if afterID < 0 { return out, fmt.Errorf("cursor inválido") }
	if limit < 1 || limit > 500 { limit = 250 }

	if err := a.store.DB.QueryRow(`SELECT
		COALESCE(SUM(CASE WHEN vr.status='ACTIVE' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN vr.status='INACTIVE' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN vr.status NOT IN ('ACTIVE','INACTIVE') THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN vr.stream_id IS NULL THEN 1 ELSE 0 END),0)
		FROM streams s LEFT JOIN validation_results vr ON vr.stream_id=s.id
		WHERE s.playlist_id=?`, playlistID).Scan(&out.Active,&out.Inactive,&out.Indeterminate,&out.Unchecked); err != nil {
		return out, err
	}
	out.Skipped = out.Inactive + out.Indeterminate + out.Unchecked

	rows, err := a.store.DB.Query(`SELECT s.id,s.name,s.url,s.group_title,s.tvg_id,s.tvg_name,s.tvg_logo
		FROM streams s JOIN validation_results vr ON vr.stream_id=s.id
		WHERE s.playlist_id=? AND s.id>? AND vr.status='ACTIVE'
		ORDER BY s.id LIMIT ?`, playlistID, afterID, limit+1)
	if err != nil { return out, err }
	defer rows.Close()
	lastIncludedID := afterID
	for rows.Next() {
		var rowID int64
		var stream paneladapter.Stream
		if err := rows.Scan(&rowID,&stream.Name,&stream.URL,&stream.Category,&stream.TVGID,&stream.TVGName,&stream.Logo); err != nil { return out, err }
		out.Items = append(out.Items, stream)
		if len(out.Items) <= limit { lastIncludedID = rowID }
	}
	if err := rows.Err(); err != nil { return out, err }
	if len(out.Items) > limit {
		out.HasMore = true
		out.Items = out.Items[:limit]
		out.NextAfterID = lastIncludedID
	}
	if err := paneladapter.ValidateStableIDs(out.Items); err != nil {
		return PanelPublicationBatch{}, fmt.Errorf("conflito de identidade no lote; nenhum canal foi preparado: %w", err)
	}
	return out,nil
}

// ValidatePanelPlaylistIdentities streams ACTIVE records from SQLite and retains only
// the compact identity-to-row index needed to detect collisions across publication batches.
// Run this preflight once before reading publication batches or contacting a destination.
func (a *App) ValidatePanelPlaylistIdentities(playlistID int64) error {
	if a.store == nil { return fmt.Errorf("banco de dados não inicializado") }
	if playlistID <= 0 { return fmt.Errorf("selecione uma playlist válida") }
	rows, err := a.store.DB.Query(`SELECT s.id,s.name,s.group_title,s.tvg_id
		FROM streams s JOIN validation_results vr ON vr.stream_id=s.id
		WHERE s.playlist_id=? AND vr.status='ACTIVE' ORDER BY s.id`, playlistID)
	if err != nil { return err }
	defer rows.Close()
	seen := make(map[string]int64)
	for rows.Next() {
		var rowID int64
		var stream paneladapter.Stream
		if err := rows.Scan(&rowID,&stream.Name,&stream.Category,&stream.TVGID); err != nil { return err }
		sourceID, err := paneladapter.StableSourceID(stream)
		if err != nil { return fmt.Errorf("canal local %d: %w", rowID, err) }
		if previous, ok := seen[sourceID]; ok {
			return fmt.Errorf("identidade duplicada entre os canais locais %d e %d (%s); corrija a lista antes de publicar", previous, rowID, sourceID)
		}
		seen[sourceID] = rowID
	}
	return rows.Err()
}

// GetPanelPublicationCounts provides the preflight totals before a publication.
func (a *App) GetPanelPublicationCounts(playlistID int64) (map[string]int64,error) {
	if a.store == nil { return nil, fmt.Errorf("banco de dados não inicializado") }
	if playlistID <= 0 { return nil, fmt.Errorf("selecione uma playlist válida") }
	if err := a.ValidatePanelPlaylistIdentities(playlistID); err != nil { return nil, err }
	out := map[string]int64{"active":0,"inactive":0,"indeterminate":0,"unchecked":0}
	rows,err := a.store.DB.Query(`SELECT CASE
		WHEN vr.status='ACTIVE' THEN 'active'
		WHEN vr.status='INACTIVE' THEN 'inactive'
		WHEN vr.stream_id IS NULL THEN 'unchecked'
		ELSE 'indeterminate' END, COUNT(*)
		FROM streams s LEFT JOIN validation_results vr ON vr.stream_id=s.id
		WHERE s.playlist_id=? GROUP BY 1`,playlistID)
	if err != nil { return nil,err }
	defer rows.Close()
	for rows.Next() { var key string; var n int64; if err=rows.Scan(&key,&n);err!=nil{return nil,err};out[key]=n }
	return out,rows.Err()
}
