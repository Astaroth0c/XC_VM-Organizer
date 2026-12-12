package evolution

import (
	"database/sql"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

type RemoteSource struct {
	ID int64 `json:"id"`
	Name string `json:"name"`
	URL string `json:"-"`
	DisplayURL string `json:"url"`
	CreatedAt string `json:"createdAt"`
	LastCheckedAt string `json:"lastCheckedAt"`
	LastStatus string `json:"lastStatus"`
	LastError string `json:"lastError"`
	CurrentPlaylistID int64 `json:"currentPlaylistId"`
	RevisionCount int64 `json:"revisionCount"`
	AutoUpdate bool `json:"autoUpdate"`
}

type DuplicateGroup struct {
	Kind string `json:"kind"`
	Key string `json:"key"`
	Count int `json:"count"`
	Samples []DuplicateItem `json:"samples"`
}
type DuplicateItem struct {
	StreamID int64 `json:"streamId"`
	PlaylistID int64 `json:"playlistId"`
	PlaylistName string `json:"playlistName"`
	Name string `json:"name"`
	URL string `json:"url"`
	TVGID string `json:"tvgId"`
	Category string `json:"category"`
}
type Rule struct {
	ID int64 `json:"id"`
	Name string `json:"name"`
	Field string `json:"field"`
	MatchType string `json:"matchType"`
	Pattern string `json:"pattern"`
	Replacement string `json:"replacement"`
	Enabled bool `json:"enabled"`
}
type RulePreview struct {
	RuleID int64 `json:"ruleId"`
	Matches int `json:"matches"`
	Samples []DuplicateItem `json:"samples"`
}

func Init(db *sql.DB) error {
	_, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS remote_sources (
		id INTEGER PRIMARY KEY, name TEXT NOT NULL, url TEXT NOT NULL,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		last_checked_at TEXT NOT NULL DEFAULT '', last_status TEXT NOT NULL DEFAULT 'PENDENTE',
		last_error TEXT NOT NULL DEFAULT '', current_playlist_id INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS source_revisions (
		id INTEGER PRIMARY KEY, source_id INTEGER NOT NULL REFERENCES remote_sources(id) ON DELETE CASCADE,
		playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, status TEXT NOT NULL DEFAULT 'IMPORTADO'
	);
	CREATE INDEX IF NOT EXISTS idx_source_revisions_source ON source_revisions(source_id, id DESC);
	CREATE TABLE IF NOT EXISTS playlist_collections (
		id INTEGER PRIMARY KEY, name TEXT NOT NULL, playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS organizer_rules (
		id INTEGER PRIMARY KEY, name TEXT NOT NULL, field TEXT NOT NULL, match_type TEXT NOT NULL,
		pattern TEXT NOT NULL, replacement TEXT NOT NULL DEFAULT '', enabled INTEGER NOT NULL DEFAULT 1,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS playlist_project_settings (
		playlist_id INTEGER PRIMARY KEY REFERENCES playlists(id) ON DELETE CASCADE,
		default_export_profile TEXT NOT NULL DEFAULT 'complete', notes TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS duplicate_decisions (
		kind TEXT NOT NULL, match_key TEXT NOT NULL, canonical_stream_id INTEGER NOT NULL,
		decided_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY(kind,match_key)
	);
	CREATE TABLE IF NOT EXISTS validation_history (
		id INTEGER PRIMARY KEY, stream_id INTEGER NOT NULL, status TEXT NOT NULL,
		http_status INTEGER NOT NULL DEFAULT 0, detail TEXT NOT NULL DEFAULT '',
		checked_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX IF NOT EXISTS idx_validation_history_stream ON validation_history(stream_id, id DESC);
	CREATE TRIGGER IF NOT EXISTS trg_validation_history_insert AFTER INSERT ON validation_results
	BEGIN INSERT INTO validation_history(stream_id,status,http_status,detail,checked_at)
	VALUES(NEW.stream_id,NEW.status,NEW.http_status,NEW.detail,NEW.checked_at); END;
	CREATE TRIGGER IF NOT EXISTS trg_validation_history_update AFTER UPDATE ON validation_results
	BEGIN INSERT INTO validation_history(stream_id,status,http_status,detail,checked_at)
	VALUES(NEW.stream_id,NEW.status,NEW.http_status,NEW.detail,NEW.checked_at); END;
	`)
	if err!=nil{return err}
	if _,e:=db.Exec("ALTER TABLE remote_sources ADD COLUMN auto_update INTEGER NOT NULL DEFAULT 0");e!=nil&&!strings.Contains(strings.ToLower(e.Error()),"duplicate column"){return e}
	return nil
}

func ValidateRemoteURL(raw string) error {
	u, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("informe uma URL HTTP ou HTTPS válida")
	}
	if u.User != nil { return fmt.Errorf("credenciais embutidas na URL não são aceitas; use uma URL com token de consulta se necessário") }
	return nil
}

func AddRemoteSource(db *sql.DB, name, rawURL string) (int64,error) {
	name = strings.TrimSpace(name); rawURL = strings.TrimSpace(rawURL)
	if name == "" { return 0,fmt.Errorf("informe um nome para a fonte") }
	if err:=ValidateRemoteURL(rawURL); err!=nil{return 0,err}
	res,err:=db.Exec("INSERT INTO remote_sources(name,url) VALUES(?,?)",name,rawURL)
	if err!=nil{return 0,err}; return res.LastInsertId()
}
func ListRemoteSources(db *sql.DB) ([]RemoteSource,error) {
	rows,err:=db.Query(`SELECT s.id,s.name,s.url,s.created_at,s.last_checked_at,s.last_status,s.last_error,s.current_playlist_id,
	(SELECT COUNT(*) FROM source_revisions r WHERE r.source_id=s.id),s.auto_update FROM remote_sources s ORDER BY s.id DESC`)
	if err!=nil{return nil,err};defer rows.Close();out:=[]RemoteSource{}
	for rows.Next(){var x RemoteSource;if err=rows.Scan(&x.ID,&x.Name,&x.URL,&x.CreatedAt,&x.LastCheckedAt,&x.LastStatus,&x.LastError,&x.CurrentPlaylistID,&x.RevisionCount,&x.AutoUpdate);err!=nil{return nil,err};x.DisplayURL=maskURL(x.URL);out=append(out,x)}
	return out,rows.Err()
}
func maskURL(raw string) string { u,err:=url.Parse(raw);if err!=nil{return "(URL cadastrada)"};if u.RawQuery!=""{u.RawQuery="credenciais ocultas"};return u.String() }
func RemoteSourceURL(db *sql.DB,id int64)(string,error){var raw string;err:=db.QueryRow("SELECT url FROM remote_sources WHERE id=?",id).Scan(&raw);return raw,err}
func MarkSource(db *sql.DB,id int64,status,detail string) error {
	_,err:=db.Exec("UPDATE remote_sources SET last_checked_at=CURRENT_TIMESTAMP,last_status=?,last_error=? WHERE id=?",status,detail,id);return err
}
func LinkRevision(db *sql.DB,sourceID,playlistID int64) error {
	tx,err:=db.Begin();if err!=nil{return err};defer tx.Rollback()
	if _,err=tx.Exec("INSERT INTO source_revisions(source_id,playlist_id) VALUES(?,?)",sourceID,playlistID);err!=nil{return err}
	if _,err=tx.Exec("UPDATE remote_sources SET current_playlist_id=?,last_status='IMPORTANDO',last_error='',last_checked_at=CURRENT_TIMESTAMP WHERE id=?",playlistID,sourceID);err!=nil{return err}
	if _,err=tx.Exec("UPDATE playlists SET source_path=? WHERE id=?",fmt.Sprintf("remote://source/%d",sourceID),playlistID);err!=nil{return err}
	return tx.Commit()
}
func FinishRevision(db *sql.DB,playlistID int64,ok bool,detail string) error {
	status:="IMPORTADO";if !ok{status="FALHOU"}
	_,err:=db.Exec(`UPDATE source_revisions SET status=? WHERE playlist_id=?;
	UPDATE remote_sources SET last_checked_at=CURRENT_TIMESTAMP,last_status=?,last_error=? WHERE id=(SELECT source_id FROM source_revisions WHERE playlist_id=? ORDER BY id DESC LIMIT 1)`,status,playlistID,status,detail,playlistID)
	return err
}
func DeleteRemoteSource(db *sql.DB,id int64) error { _,err:=db.Exec("DELETE FROM remote_sources WHERE id=?",id);return err }

func FindDuplicates(db *sql.DB, playlistID int64) ([]DuplicateGroup,error) {
	groups:=[]DuplicateGroup{}
	type spec struct{kind,expr,col string}
	for _,s:=range []spec{{"URL","lower(trim(url))","url"},{"TVG ID","lower(trim(tvg_id))","tvg_id"},{"NOME","lower(trim(name))","name"}} {
		q:=`SELECT `+s.expr+`,COUNT(*) FROM streams WHERE trim(`+s.col+`)<>''`
		args:=[]any{}
		if playlistID>0{q+=" AND playlist_id=?";args=append(args,playlistID)}
		q+=" GROUP BY "+s.expr+" HAVING COUNT(*)>1 ORDER BY COUNT(*) DESC LIMIT 200"
		rows,err:=db.Query(q,args...);if err!=nil{return nil,err}
		type keyCount struct{key string;count int};keys:=[]keyCount{}
		for rows.Next(){var x keyCount;if err=rows.Scan(&x.key,&x.count);err!=nil{rows.Close();return nil,err};keys=append(keys,x)}
		if err=rows.Err();err!=nil{rows.Close();return nil,err};if err=rows.Close();err!=nil{return nil,err}
		for _,kc:=range keys{
			g:=DuplicateGroup{Kind:s.kind,Key:kc.key,Count:kc.count,Samples:[]DuplicateItem{}}
			itemQ:=`SELECT s.id,s.playlist_id,p.name,s.name,s.url,COALESCE(s.tvg_id,''),COALESCE(s.group_title,'') FROM streams s JOIN playlists p ON p.id=s.playlist_id WHERE lower(trim(s.`+s.col+`))=?`
			itemArgs:=[]any{kc.key};if playlistID>0{itemQ+=" AND s.playlist_id=?";itemArgs=append(itemArgs,playlistID)};itemQ+=" ORDER BY s.id LIMIT 10"
			ir,e:=db.Query(itemQ,itemArgs...);if e!=nil{return nil,e}
			for ir.Next(){var x DuplicateItem;if e=ir.Scan(&x.StreamID,&x.PlaylistID,&x.PlaylistName,&x.Name,&x.URL,&x.TVGID,&x.Category);e!=nil{ir.Close();return nil,e};g.Samples=append(g.Samples,x)}
			if e=ir.Err();e!=nil{ir.Close();return nil,e};if e=ir.Close();e!=nil{return nil,e}
			groups=append(groups,g)
		}
	}
	return groups,nil
}

func CreateCollection(db *sql.DB,name string,streamIDs []int64)(int64,int,error){
	name=strings.TrimSpace(name);if name==""{return 0,0,fmt.Errorf("informe o nome da nova playlist")};if len(streamIDs)==0{return 0,0,fmt.Errorf("selecione pelo menos um canal")}
	if len(streamIDs)>50000{return 0,0,fmt.Errorf("limite de 50.000 canais por montagem")}
	tx,err:=db.Begin();if err!=nil{return 0,0,err};defer tx.Rollback()
	res,err:=tx.Exec("INSERT INTO playlists(name,source_path,file_size) VALUES(?,?,0)",name,"collection://builder");if err!=nil{return 0,0,err};pid,err:=res.LastInsertId();if err!=nil{return 0,0,err}
	ins,err:=tx.Prepare(`INSERT INTO streams(playlist_id,position,name,url,group_title,tvg_id,tvg_name,tvg_logo,duration,raw_extinf,extra_tags)
	SELECT ?,?,name,url,group_title,tvg_id,tvg_name,tvg_logo,duration,raw_extinf,extra_tags FROM streams WHERE id=?`)
	if err!=nil{return 0,0,err}
	seen:=map[int64]bool{};position:=0
	for _,id:=range streamIDs{if id<=0||seen[id]{continue};seen[id]=true;position++;r,e:=ins.Exec(pid,position,id);if e!=nil{ins.Close();return 0,0,e};n,_:=r.RowsAffected();if n==0{ins.Close();return 0,0,fmt.Errorf("canal %d não encontrado",id)}}
	ins.Close()
	if _,err=tx.Exec("UPDATE playlists SET stream_count=(SELECT COUNT(*) FROM streams WHERE playlist_id=?) WHERE id=?",pid,pid);err!=nil{return 0,0,err}
	if _,err=tx.Exec("INSERT INTO playlist_collections(name,playlist_id) VALUES(?,?)",name,pid);err!=nil{return 0,0,err}
	if err=tx.Commit();err!=nil{return 0,0,err};return pid,position,nil
}

func SaveRule(db *sql.DB,r Rule)(int64,error){
	r.Name=strings.TrimSpace(r.Name);if r.Name==""{return 0,fmt.Errorf("informe o nome da regra")}
	if r.Field!="name"&&r.Field!="category"{return 0,fmt.Errorf("campo da regra inválido")}
	if r.MatchType!="contains"&&r.MatchType!="equals"&&r.MatchType!="regex"{return 0,fmt.Errorf("tipo de correspondência inválido")}
	if strings.TrimSpace(r.Pattern)==""{return 0,fmt.Errorf("informe o padrão da regra")}
	if r.MatchType=="regex"{if _,err:=regexp.Compile(r.Pattern);err!=nil{return 0,fmt.Errorf("expressão regular inválida: %w",err)}}
	res,err:=db.Exec("INSERT INTO organizer_rules(name,field,match_type,pattern,replacement,enabled) VALUES(?,?,?,?,?,?)",r.Name,r.Field,r.MatchType,r.Pattern,r.Replacement,r.Enabled)
	if err!=nil{return 0,err};return res.LastInsertId()
}
func ListRules(db *sql.DB)([]Rule,error){
	rows,err:=db.Query("SELECT id,name,field,match_type,pattern,replacement,enabled FROM organizer_rules ORDER BY id DESC");if err!=nil{return nil,err};defer rows.Close();out:=[]Rule{}
	for rows.Next(){var r Rule;var enabled int;if err=rows.Scan(&r.ID,&r.Name,&r.Field,&r.MatchType,&r.Pattern,&r.Replacement,&enabled);err!=nil{return nil,err};r.Enabled=enabled==1;out=append(out,r)}
	return out,rows.Err()
}
func PreviewRule(db *sql.DB,playlistID,ruleID int64)(RulePreview,error){
	var r Rule;var enabled int
	if err:=db.QueryRow("SELECT id,name,field,match_type,pattern,replacement,enabled FROM organizer_rules WHERE id=?",ruleID).Scan(&r.ID,&r.Name,&r.Field,&r.MatchType,&r.Pattern,&r.Replacement,&enabled);err!=nil{return RulePreview{},err};r.Enabled=enabled==1
	rows,err:=db.Query("SELECT id,playlist_id,'',name,url,COALESCE(tvg_id,''),COALESCE(group_title,'') FROM streams WHERE playlist_id=? ORDER BY position",playlistID);if err!=nil{return RulePreview{},err};defer rows.Close()
	re:=(*regexp.Regexp)(nil);if r.MatchType=="regex"{re,err=regexp.Compile(r.Pattern);if err!=nil{return RulePreview{},err}}
	out:=RulePreview{RuleID:ruleID,Samples:[]DuplicateItem{}}
	for rows.Next(){var x DuplicateItem;if err=rows.Scan(&x.StreamID,&x.PlaylistID,&x.PlaylistName,&x.Name,&x.URL,&x.TVGID,&x.Category);err!=nil{return out,err};value:=x.Name;if r.Field=="category"{value=x.Category};matched:=false
		switch r.MatchType{case "contains":matched=strings.Contains(strings.ToLower(value),strings.ToLower(r.Pattern));case "equals":matched=strings.EqualFold(strings.TrimSpace(value),strings.TrimSpace(r.Pattern));case "regex":matched=re.MatchString(value)}
		if matched{out.Matches++;if len(out.Samples)<20{out.Samples=append(out.Samples,x)}}
	};return out,rows.Err()
}
func DeleteRule(db *sql.DB,id int64)error{_,err:=db.Exec("DELETE FROM organizer_rules WHERE id=?",id);return err}

func MonitoringSummary(db *sql.DB,playlistID int64)(map[string]int64,error){
	out:=map[string]int64{"active":0,"inactive":0,"indeterminate":0,"unchecked":0,"everChanged":0}
	q:=`SELECT vr.status,COUNT(*) FROM streams s LEFT JOIN validation_results vr ON vr.stream_id=s.id WHERE s.playlist_id=? GROUP BY vr.status`
	rows,err:=db.Query(q,playlistID);if err!=nil{return nil,err};defer rows.Close()
	for rows.Next(){var status sql.NullString;var n int64;if err=rows.Scan(&status,&n);err!=nil{rows.Close();return nil,err};if !status.Valid{out["unchecked"]+=n}else{switch status.String{case "ACTIVE":out["active"]+=n;case "INACTIVE":out["inactive"]+=n;default:out["indeterminate"]+=n}}}
	if err=rows.Err();err!=nil{rows.Close();return nil,err};if err=rows.Close();err!=nil{return nil,err}
	var everChanged int64
	if err=db.QueryRow(`SELECT COUNT(*) FROM (SELECT vh.stream_id FROM validation_history vh JOIN streams s ON s.id=vh.stream_id WHERE s.playlist_id=? GROUP BY vh.stream_id HAVING COUNT(DISTINCT vh.status)>1)`,playlistID).Scan(&everChanged);err!=nil{return nil,err}
	out["everChanged"]=everChanged
	return out,nil
}

func MarkImportResult(db *sql.DB,playlistID int64,success bool,detail string)error{
	status:="IMPORTADO";if !success{status="FALHOU"}
	_,err:=db.Exec("UPDATE source_revisions SET status=? WHERE playlist_id=?",status,playlistID)
	if err!=nil{return err}
	_,err=db.Exec("UPDATE remote_sources SET last_status=?,last_error=?,last_checked_at=CURRENT_TIMESTAMP WHERE id=(SELECT source_id FROM source_revisions WHERE playlist_id=? ORDER BY id DESC LIMIT 1)",status,detail,playlistID)
	return err
}


type SourceRevision struct { PlaylistID int64 `json:"playlistId"`; Name string `json:"name"`; CreatedAt string `json:"createdAt"`; Status string `json:"status"`; StreamCount int64 `json:"streamCount"` }
func SourceRevisions(db *sql.DB,sourceID int64)([]SourceRevision,error){
 rows,err:=db.Query(`SELECT p.id,p.name,r.created_at,r.status,p.stream_count FROM source_revisions r JOIN playlists p ON p.id=r.playlist_id WHERE r.source_id=? AND r.status='IMPORTADO' ORDER BY r.id DESC`,sourceID)
 if err!=nil{return nil,err};defer rows.Close();out:=[]SourceRevision{}
 for rows.Next(){var x SourceRevision;if err=rows.Scan(&x.PlaylistID,&x.Name,&x.CreatedAt,&x.Status,&x.StreamCount);err!=nil{return nil,err};out=append(out,x)}
 return out,rows.Err()
}
func SetDuplicateCanonical(db *sql.DB,kind,key string,streamID int64)error{
 if kind!="URL"&&kind!="TVG ID"&&kind!="NOME"{return fmt.Errorf("tipo de duplicidade inválido")}
 var col string;switch kind{case "URL":col="url";case "TVG ID":col="tvg_id";case "NOME":col="name"}
 var count int
 if err:=db.QueryRow("SELECT COUNT(*) FROM streams WHERE lower(trim("+col+"))=? AND id=?",strings.ToLower(strings.TrimSpace(key)),streamID).Scan(&count);err!=nil{return err}
 if count!=1{return fmt.Errorf("o canal escolhido não pertence ao grupo")}
 _,err:=db.Exec(`INSERT INTO duplicate_decisions(kind,match_key,canonical_stream_id) VALUES(?,?,?) ON CONFLICT(kind,match_key) DO UPDATE SET canonical_stream_id=excluded.canonical_stream_id,decided_at=CURRENT_TIMESTAMP`,kind,strings.ToLower(strings.TrimSpace(key)),streamID)
 return err
}
func GetDuplicateCanonical(db *sql.DB,kind,key string)(int64,error){var id int64;err:=db.QueryRow("SELECT canonical_stream_id FROM duplicate_decisions WHERE kind=? AND match_key=?",kind,strings.ToLower(strings.TrimSpace(key))).Scan(&id);return id,err}

func SetRemoteAutoUpdate(db *sql.DB,id int64,enabled bool)error{value:=0;if enabled{value=1};_,err:=db.Exec("UPDATE remote_sources SET auto_update=? WHERE id=?",value,id);return err}
func AutoUpdateCandidates(db *sql.DB)([]int64,error){
 rows,err:=db.Query("SELECT id FROM remote_sources WHERE auto_update=1 AND (last_checked_at='' OR datetime(last_checked_at)<=datetime('now','-1 day')) ORDER BY id")
 if err!=nil{return nil,err};defer rows.Close();ids:=[]int64{};for rows.Next(){var id int64;if err=rows.Scan(&id);err!=nil{return nil,err};ids=append(ids,id)};return ids,rows.Err()
}
