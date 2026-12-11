package catalog

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type Candidate struct {
	StreamID int64 `json:"streamId"`
	Name string `json:"name"`
	Category string `json:"category"`
	TVGID string `json:"tvgId"`
	URLHost string `json:"urlHost"`
}

type Group struct {
	Key string `json:"key"`
	DisplayName string `json:"displayName"`
	Count int `json:"count"`
	Categories []string `json:"categories"`
	TVGIDs []string `json:"tvgIds"`
	Candidates []Candidate `json:"candidates"`
	DecisionStreamID int64 `json:"decisionStreamId"`
}

type Report struct {
	PlaylistID int64 `json:"playlistId"`
	Total int64 `json:"total"`
	MissingTVGID int64 `json:"missingTvgId"`
	MissingName int64 `json:"missingName"`
	UniqueNames int64 `json:"uniqueNames"`
	PossibleDuplicates int64 `json:"possibleDuplicates"`
	Groups []Group `json:"groups"`
}

func Init(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS catalog_decisions (
		playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
		normalized_name TEXT NOT NULL,
		canonical_stream_id INTEGER NOT NULL,
		updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY(playlist_id, normalized_name)
	)`)
	return err
}

func Normalize(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = norm.NFD.String(value)
	var b strings.Builder
	space := false
	for _, r := range value {
		if unicode.Is(unicode.Mn, r) { continue }
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space && b.Len() > 0 {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func host(raw string) string {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "://"); i >= 0 {
		raw = raw[i+3:]
	}
	if i := strings.IndexAny(raw, "/?#"); i >= 0 { raw = raw[:i] }
	return strings.ToLower(raw)
}

func Analyze(db *sql.DB, playlistID int64, limit int) (Report, error) {
	if playlistID <= 0 { return Report{}, fmt.Errorf("selecione uma playlist") }
	if limit < 1 || limit > 500 { limit = 100 }
	report := Report{PlaylistID: playlistID, Groups: []Group{}}
	rows, err := db.Query(`SELECT id,name,group_title,tvg_id,url FROM streams WHERE playlist_id=? ORDER BY position`, playlistID)
	if err != nil { return report, err }
	defer rows.Close()

	type aggregate struct {
		group Group
		categories map[string]bool
		tvg map[string]bool
	}
	groups := make(map[string]*aggregate)
	seen := make(map[string]bool)
	for rows.Next() {
		var id int64
		var name, category, tvgID, rawURL string
		if err = rows.Scan(&id,&name,&category,&tvgID,&rawURL); err != nil { return report, err }
		report.Total++
		if strings.TrimSpace(name)=="" { report.MissingName++ }
		if strings.TrimSpace(tvgID)=="" { report.MissingTVGID++ }
		key := Normalize(name)
		if key=="" || len(key)<3 { continue }
		seen[key]=true
		g:=groups[key]
		if g==nil {
			g=&aggregate{group:Group{Key:key,DisplayName:strings.TrimSpace(name),Candidates:[]Candidate{}},categories:map[string]bool{},tvg:map[string]bool{}}
			groups[key]=g
		}
		g.group.Count++
		cat:=strings.TrimSpace(category); if cat=="" { cat="(Sem categoria)" }
		g.categories[cat]=true
		if strings.TrimSpace(tvgID)!="" { g.tvg[strings.TrimSpace(tvgID)]=true }
		if len(g.group.Candidates)<5 {
			g.group.Candidates=append(g.group.Candidates,Candidate{StreamID:id,Name:name,Category:cat,TVGID:tvgID,URLHost:host(rawURL)})
		}
	}
	if err=rows.Err(); err!=nil { return report, err }
	report.UniqueNames=int64(len(seen))
	decisionRows,err:=db.Query("SELECT normalized_name,canonical_stream_id FROM catalog_decisions WHERE playlist_id=?",playlistID)
	if err!=nil{return report,err}
	decisions:=map[string]int64{}
	for decisionRows.Next(){var key string;var id int64;if err=decisionRows.Scan(&key,&id);err!=nil{decisionRows.Close();return report,err};decisions[key]=id}
	if err=decisionRows.Close();err!=nil{return report,err}

	for key,item:=range groups {
		if item.group.Count<2 { continue }
		report.PossibleDuplicates += int64(item.group.Count-1)
		for v:=range item.categories { item.group.Categories=append(item.group.Categories,v) }
		for v:=range item.tvg { item.group.TVGIDs=append(item.group.TVGIDs,v) }
		sort.Strings(item.group.Categories);sort.Strings(item.group.TVGIDs)
		item.group.DecisionStreamID=decisions[key]
		report.Groups=append(report.Groups,item.group)
	}
	sort.Slice(report.Groups,func(i,j int)bool{
		if report.Groups[i].Count!=report.Groups[j].Count{return report.Groups[i].Count>report.Groups[j].Count}
		return report.Groups[i].DisplayName<report.Groups[j].DisplayName
	})
	if len(report.Groups)>limit { report.Groups=report.Groups[:limit] }
	return report,nil
}

func SaveDecision(db *sql.DB, playlistID int64, key string, streamID int64) error {
	key=Normalize(key)
	if key=="" { return fmt.Errorf("nome normalizado inválido") }
	var count int
	if err:=db.QueryRow("SELECT COUNT(*) FROM streams WHERE id=? AND playlist_id=?",streamID,playlistID).Scan(&count);err!=nil{return err}
	if count==0{return fmt.Errorf("canal selecionado não pertence a esta playlist")}
	_,err:=db.Exec(`INSERT INTO catalog_decisions(playlist_id,normalized_name,canonical_stream_id,updated_at)
		VALUES(?,?,?,CURRENT_TIMESTAMP)
		ON CONFLICT(playlist_id,normalized_name) DO UPDATE SET canonical_stream_id=excluded.canonical_stream_id,updated_at=CURRENT_TIMESTAMP`,playlistID,key,streamID)
	return err
}

func DeleteDecision(db *sql.DB, playlistID int64, key string) error {
	_,err:=db.Exec("DELETE FROM catalog_decisions WHERE playlist_id=? AND normalized_name=?",playlistID,Normalize(key))
	return err
}
