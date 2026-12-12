package main

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	"xcvm-organizer/internal/evolution"
)

type IntelligenceOverview struct {
	PlaylistID int64 `json:"playlistId"`
	Total int64 `json:"total"`
	Active int64 `json:"active"`
	Inactive int64 `json:"inactive"`
	Indeterminate int64 `json:"indeterminate"`
	Unchecked int64 `json:"unchecked"`
	Categories int64 `json:"categories"`
	DuplicateURLGroups int64 `json:"duplicateUrlGroups"`
	CrossPlaylistMatches int64 `json:"crossPlaylistMatches"`
	EPGMatched int64 `json:"epgMatched"`
	EPGMissing int64 `json:"epgMissing"`
}

type DNAHost struct { Host string `json:"host"`; Count int64 `json:"count"` }
type DNACategory struct { Name string `json:"name"`; Count int64 `json:"count"` }
type PlaylistDNA struct {
	PlaylistID int64 `json:"playlistId"`
	Name string `json:"name"`
	Total int64 `json:"total"`
	Categories int64 `json:"categories"`
	TVGCoverage int64 `json:"tvgCoverage"`
	Hosts []DNAHost `json:"hosts"`
	TopCategories []DNACategory `json:"topCategories"`
}

type RecoveryCandidate struct {
	InactiveStreamID int64 `json:"inactiveStreamId"`
	Name string `json:"name"`
	Category string `json:"category"`
	AlternativeStreamID int64 `json:"alternativeStreamId"`
	AlternativePlaylist string `json:"alternativePlaylist"`
	MatchReason string `json:"matchReason"`
	AlternativeStatus string `json:"alternativeStatus"`
}

type ValidationTimelinePoint struct {
	Day string `json:"day"`
	Active int64 `json:"active"`
	Inactive int64 `json:"inactive"`
	Indeterminate int64 `json:"indeterminate"`
}

type PerformanceMetrics struct {
	DatabaseBytes int64 `json:"databaseBytes"`
	Playlists int64 `json:"playlists"`
	Streams int64 `json:"streams"`
	ImportJobs int64 `json:"importJobs"`
	ImportedBytes int64 `json:"importedBytes"`
	ValidationChecks int64 `json:"validationChecks"`
	DatabasePath string `json:"databasePath"`
}

type SmartFilter struct {
	Categories []string `json:"categories"`
	ActiveOnly bool `json:"activeOnly"`
	RequireEPG bool `json:"requireEPG"`
	ExcludeNoCategory bool `json:"excludeNoCategory"`
}
type SmartFilterPreview struct {
	Total int64 `json:"total"`
	Selected int64 `json:"selected"`
	Active int64 `json:"active"`
	WithoutEPG int64 `json:"withoutEpg"`
	IDs []int64 `json:"ids"`
}

func (a *App) GetIntelligenceOverview(playlistID int64) (IntelligenceOverview, error) {
	var out IntelligenceOverview
	if a.store == nil { return out, fmt.Errorf("banco não inicializado") }
	out.PlaylistID = playlistID
	db := a.store.DB
	if err := db.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=?", playlistID).Scan(&out.Total); err != nil { return out, err }
	if err := db.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=? AND EXISTS(SELECT 1 FROM validation_results v WHERE v.stream_id=streams.id AND v.status='ACTIVE')", playlistID).Scan(&out.Active); err != nil { return out, err }
	if err := db.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=? AND EXISTS(SELECT 1 FROM validation_results v WHERE v.stream_id=streams.id AND v.status='INACTIVE')", playlistID).Scan(&out.Inactive); err != nil { return out, err }
	if err := db.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=? AND EXISTS(SELECT 1 FROM validation_results v WHERE v.stream_id=streams.id AND v.status NOT IN ('ACTIVE','INACTIVE'))", playlistID).Scan(&out.Indeterminate); err != nil { return out, err }
	out.Unchecked = out.Total-out.Active-out.Inactive-out.Indeterminate
	if err := db.QueryRow("SELECT COUNT(DISTINCT group_title) FROM streams WHERE playlist_id=? AND trim(group_title)<>''", playlistID).Scan(&out.Categories); err != nil { return out, err }
	if err := db.QueryRow("SELECT COUNT(*) FROM (SELECT lower(trim(url)) FROM streams WHERE playlist_id=? AND trim(url)<>'' GROUP BY lower(trim(url)) HAVING COUNT(*)>1)", playlistID).Scan(&out.DuplicateURLGroups); err != nil { return out, err }
	if err := db.QueryRow("SELECT COUNT(*) FROM streams s WHERE s.playlist_id=? AND EXISTS(SELECT 1 FROM streams x WHERE x.playlist_id<>s.playlist_id AND ((s.tvg_id<>'' AND x.tvg_id=s.tvg_id) OR (s.tvg_id='' AND lower(trim(x.name))=lower(trim(s.name)))))", playlistID).Scan(&out.CrossPlaylistMatches); err != nil { return out, err }
	if err := db.QueryRow("SELECT COUNT(*) FROM streams s WHERE s.playlist_id=? AND s.tvg_id<>'' AND EXISTS(SELECT 1 FROM epg_channels e WHERE e.id=s.tvg_id)", playlistID).Scan(&out.EPGMatched); err != nil { return out, err }
	if err := db.QueryRow("SELECT COUNT(*) FROM streams s WHERE s.playlist_id=? AND s.tvg_id<>'' AND NOT EXISTS(SELECT 1 FROM epg_channels e WHERE e.id=s.tvg_id)", playlistID).Scan(&out.EPGMissing); err != nil { return out, err }
	return out, nil
}

func (a *App) GetPlaylistDNA(playlistID int64) (PlaylistDNA, error) {
	var out PlaylistDNA
	if a.store == nil { return out, fmt.Errorf("banco não inicializado") }
	out.PlaylistID = playlistID
	if err := a.store.DB.QueryRow("SELECT name,stream_count FROM playlists WHERE id=?", playlistID).Scan(&out.Name,&out.Total); err != nil { return out, err }
	if err := a.store.DB.QueryRow("SELECT COUNT(DISTINCT group_title) FROM streams WHERE playlist_id=? AND trim(group_title)<>''",playlistID).Scan(&out.Categories); err != nil { return out, err }
	if err := a.store.DB.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=? AND tvg_id<>''",playlistID).Scan(&out.TVGCoverage); err != nil { return out, err }
	rows,err:=a.store.DB.Query("SELECT CASE WHEN instr(url,'://')>0 THEN lower(substr(url,instr(url,'://')+3,instr(substr(url,instr(url,'://')+3),'/')-1)) ELSE '(host desconhecido)' END,COUNT(*) FROM streams WHERE playlist_id=? GROUP BY 1 ORDER BY 2 DESC LIMIT 12",playlistID)
	if err!=nil{return out,err};out.Hosts=[]DNAHost{}
	for rows.Next(){var x DNAHost;if err=rows.Scan(&x.Host,&x.Count);err!=nil{rows.Close();return out,err};out.Hosts=append(out.Hosts,x)}
	if err=rows.Err();err!=nil{rows.Close();return out,err};rows.Close()
	rows,err=a.store.DB.Query("SELECT CASE WHEN trim(group_title)='' THEN '(Sem categoria)' ELSE group_title END,COUNT(*) FROM streams WHERE playlist_id=? GROUP BY group_title ORDER BY 2 DESC LIMIT 12",playlistID)
	if err!=nil{return out,err};out.TopCategories=[]DNACategory{}
	for rows.Next(){var x DNACategory;if err=rows.Scan(&x.Name,&x.Count);err!=nil{rows.Close();return out,err};out.TopCategories=append(out.TopCategories,x)}
	if err=rows.Err();err!=nil{rows.Close();return out,err};rows.Close()
	return out,nil
}

func (a *App) GetRecoveryCandidates(playlistID int64) ([]RecoveryCandidate,error) {
	if a.store==nil{return nil,fmt.Errorf("banco não inicializado")}
	rows,err:=a.store.DB.Query(`SELECT s.id,s.name,s.group_title,x.id,p.name,CASE WHEN s.tvg_id<>'' AND x.tvg_id=s.tvg_id THEN 'TVG-ID' ELSE 'Nome normalizado' END,v.status
	FROM streams s JOIN validation_results sv ON sv.stream_id=s.id AND sv.status='INACTIVE'
	JOIN streams x ON x.playlist_id<>s.playlist_id AND ((s.tvg_id<>'' AND x.tvg_id=s.tvg_id) OR (s.tvg_id='' AND lower(trim(x.name))=lower(trim(s.name))))
	JOIN playlists p ON p.id=x.playlist_id JOIN validation_results v ON v.stream_id=x.id AND v.status='ACTIVE'
	WHERE s.playlist_id=? AND trim(s.name)<>'' ORDER BY CASE WHEN s.tvg_id<>'' AND x.tvg_id=s.tvg_id THEN 0 ELSE 1 END,s.name COLLATE NOCASE LIMIT 300`,playlistID)
	if err!=nil{return nil,err};defer rows.Close()
	out:=[]RecoveryCandidate{}
	seen:=map[string]bool{}
	for rows.Next(){var x RecoveryCandidate;if err=rows.Scan(&x.InactiveStreamID,&x.Name,&x.Category,&x.AlternativeStreamID,&x.AlternativePlaylist,&x.MatchReason,&x.AlternativeStatus);err!=nil{return nil,err};key:=fmt.Sprintf("%d:%d",x.InactiveStreamID,x.AlternativeStreamID);if !seen[key]{seen[key]=true;out=append(out,x)}}
	return out,rows.Err()
}

func (a *App) GetValidationTimeline(playlistID int64) ([]ValidationTimelinePoint,error) {
	if a.store==nil{return nil,fmt.Errorf("banco não inicializado")}
	rows,err:=a.store.DB.Query(`SELECT substr(v.checked_at,1,10),SUM(CASE WHEN v.status='ACTIVE' THEN 1 ELSE 0 END),SUM(CASE WHEN v.status='INACTIVE' THEN 1 ELSE 0 END),SUM(CASE WHEN v.status NOT IN ('ACTIVE','INACTIVE') THEN 1 ELSE 0 END)
	FROM validation_history v JOIN streams s ON s.id=v.stream_id WHERE s.playlist_id=? GROUP BY substr(v.checked_at,1,10) ORDER BY 1 DESC LIMIT 30`,playlistID)
	if err!=nil{return nil,err};defer rows.Close();out:=[]ValidationTimelinePoint{}
	for rows.Next(){var x ValidationTimelinePoint;if err=rows.Scan(&x.Day,&x.Active,&x.Inactive,&x.Indeterminate);err!=nil{return nil,err};out=append(out,x)}
	return out,rows.Err()
}

func (a *App) GetPerformanceMetrics() (PerformanceMetrics,error) {
	var out PerformanceMetrics
	if a.store==nil{return out,fmt.Errorf("banco não inicializado")}
	out.DatabasePath=a.dbPath
	if info,err:=os.Stat(a.dbPath);err==nil{out.DatabaseBytes=info.Size()}
	db:=a.store.DB
	for _,q:=range []struct{sql string;dest *int64}{
		{"SELECT COUNT(*) FROM playlists",&out.Playlists},
		{"SELECT COUNT(*) FROM streams",&out.Streams},
		{"SELECT COUNT(*) FROM import_jobs",&out.ImportJobs},
		{"SELECT COALESCE(SUM(processed_bytes),0) FROM import_jobs",&out.ImportedBytes},
		{"SELECT COUNT(*) FROM validation_history",&out.ValidationChecks},
	}{if err:=db.QueryRow(q.sql).Scan(q.dest);err!=nil{return out,err}}
	return out,nil
}

func (a *App) PreviewSmartFilter(playlistID int64, filter SmartFilter) (SmartFilterPreview,error) {
	var out SmartFilterPreview
	if a.store==nil{return out,fmt.Errorf("banco não inicializado")}
	var total int64
	if err:=a.store.DB.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=?",playlistID).Scan(&total);err!=nil{return out,err}
	out.Total=total;out.IDs=[]int64{}
	where:=[]string{"s.playlist_id=?"};args:=[]any{playlistID}
	if filter.ActiveOnly{where=append(where,"EXISTS(SELECT 1 FROM validation_results v WHERE v.stream_id=s.id AND v.status='ACTIVE')")}
	if filter.RequireEPG{where=append(where,"s.tvg_id<>'' AND EXISTS(SELECT 1 FROM epg_channels e WHERE e.id=s.tvg_id)")}
	if filter.ExcludeNoCategory{where=append(where,"trim(s.group_title)<>''")}
	if len(filter.Categories)>0{marks:=make([]string,len(filter.Categories));for i,c:=range filter.Categories{marks[i]="?";args=append(args,c)};where=append(where,"s.group_title IN ("+strings.Join(marks,",")+")")}
	query:="SELECT s.id FROM streams s WHERE "+strings.Join(where," AND ")+" ORDER BY s.position LIMIT 50000"
	rows,err:=a.store.DB.Query(query,args...);if err!=nil{return out,err};defer rows.Close()
	for rows.Next(){var id int64;if err=rows.Scan(&id);err!=nil{return out,err};out.IDs=append(out.IDs,id)}
	if err=rows.Err();err!=nil{return out,err};out.Selected=int64(len(out.IDs))
	if err=a.store.DB.QueryRow("SELECT COUNT(*) FROM streams s WHERE s.playlist_id=? AND NOT EXISTS(SELECT 1 FROM epg_channels e WHERE e.id=s.tvg_id AND s.tvg_id<>'')",playlistID).Scan(&out.WithoutEPG);err!=nil{return out,err}
	if err=a.store.DB.QueryRow("SELECT COUNT(*) FROM streams s WHERE s.playlist_id=? AND EXISTS(SELECT 1 FROM validation_results v WHERE v.stream_id=s.id AND v.status='ACTIVE')",playlistID).Scan(&out.Active);err!=nil{return out,err}
	return out,nil
}

func (a *App) BuildSmartPlaylist(name string, playlistID int64, filter SmartFilter) (PlaylistCollectionResult,error) {
	if a.store==nil{return PlaylistCollectionResult{},fmt.Errorf("banco não inicializado")}
	preview,err:=a.PreviewSmartFilter(playlistID,filter);if err!=nil{return PlaylistCollectionResult{},err}
	if preview.Selected==0{return PlaylistCollectionResult{},fmt.Errorf("nenhum canal corresponde aos filtros")}
	if preview.Selected>=50000{return PlaylistCollectionResult{},fmt.Errorf("o resultado atingiu o limite de 50.000 canais; refine os filtros")}
	id,count,err:=evolution.CreateCollection(a.store.DB,name,preview.IDs);if err!=nil{return PlaylistCollectionResult{},err}
	return PlaylistCollectionResult{PlaylistID:id,Count:count},nil
}

func (a *App) GetLocalValidationAge(playlistID int64) (string,error) {
	if a.store==nil{return "",fmt.Errorf("banco não inicializado")}
	var last sql.NullString
	err:=a.store.DB.QueryRow("SELECT MAX(v.checked_at) FROM validation_results v JOIN streams s ON s.id=v.stream_id WHERE s.playlist_id=?",playlistID).Scan(&last)
	if err!=nil{return "",err};if !last.Valid{return "Nunca validada",nil}
	t,err:=time.Parse("2006-01-02 15:04:05",last.String);if err!=nil{return last.String,nil}
	return time.Since(t).Round(time.Minute).String(),nil
}
