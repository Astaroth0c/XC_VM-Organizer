package database

import (
 "database/sql"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 _ "modernc.org/sqlite"
)

type Store struct{DB *sql.DB}
func Open()(*Store,string,error){
 base,e:=os.UserConfigDir();if e!=nil{return nil,"",e};dir:=filepath.Join(base,"XC_VM Organizer");if e=os.MkdirAll(dir,0755);e!=nil{return nil,"",e}
 path:=filepath.Join(dir,"organizer.db");db,e:=sql.Open("sqlite",path);if e!=nil{return nil,"",e};db.SetMaxOpenConns(1)
 for _,q:=range []string{"PRAGMA journal_mode=WAL","PRAGMA busy_timeout=5000","PRAGMA foreign_keys=ON"}{if _,e=db.Exec(q);e!=nil{db.Close();return nil,"",e}}
 schema:=`CREATE TABLE IF NOT EXISTS playlists(id INTEGER PRIMARY KEY,name TEXT NOT NULL,source_path TEXT NOT NULL,file_size INTEGER NOT NULL,imported_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,stream_count INTEGER NOT NULL DEFAULT 0);
 CREATE TABLE IF NOT EXISTS streams(id INTEGER PRIMARY KEY,playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,position INTEGER NOT NULL,name TEXT NOT NULL DEFAULT '',url TEXT NOT NULL,group_title TEXT NOT NULL DEFAULT '',tvg_id TEXT NOT NULL DEFAULT '',tvg_name TEXT NOT NULL DEFAULT '',tvg_logo TEXT NOT NULL DEFAULT '',duration TEXT NOT NULL DEFAULT '',raw_extinf TEXT NOT NULL DEFAULT '',extra_tags TEXT NOT NULL DEFAULT '',UNIQUE(playlist_id,position));
 CREATE INDEX IF NOT EXISTS idx_streams_playlist ON streams(playlist_id);CREATE INDEX IF NOT EXISTS idx_streams_group ON streams(playlist_id,group_title);CREATE INDEX IF NOT EXISTS idx_streams_playlist_url ON streams(playlist_id,url);
 CREATE TABLE IF NOT EXISTS import_jobs(id INTEGER PRIMARY KEY,playlist_id INTEGER REFERENCES playlists(id),source_path TEXT NOT NULL,status TEXT NOT NULL,processed_bytes INTEGER NOT NULL DEFAULT 0,imported_streams INTEGER NOT NULL DEFAULT 0,error TEXT NOT NULL DEFAULT '',updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE TABLE IF NOT EXISTS validation_results(stream_id INTEGER PRIMARY KEY REFERENCES streams(id) ON DELETE CASCADE,status TEXT NOT NULL,http_status INTEGER NOT NULL DEFAULT 0,detail TEXT NOT NULL DEFAULT '',checked_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE TABLE IF NOT EXISTS epg_channels(id TEXT PRIMARY KEY,name TEXT NOT NULL DEFAULT '',icon TEXT NOT NULL DEFAULT '');
 CREATE TABLE IF NOT EXISTS epg_programmes(id INTEGER PRIMARY KEY,channel_id TEXT NOT NULL,start_time TEXT NOT NULL DEFAULT '',stop_time TEXT NOT NULL DEFAULT '',title TEXT NOT NULL,description TEXT NOT NULL DEFAULT '');
 CREATE INDEX IF NOT EXISTS idx_epg_programmes_channel_start ON epg_programmes(channel_id,start_time);
 CREATE TABLE IF NOT EXISTS package_exports(id INTEGER PRIMARY KEY,playlist_id INTEGER NOT NULL,created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,package_count INTEGER NOT NULL,format TEXT NOT NULL,manifest TEXT NOT NULL DEFAULT '');
 CREATE TABLE IF NOT EXISTS stream_edit_batches(id INTEGER PRIMARY KEY,playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,operation TEXT NOT NULL,created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,undone_at TEXT);
 CREATE TABLE IF NOT EXISTS stream_edit_history(id INTEGER PRIMARY KEY,batch_id INTEGER NOT NULL REFERENCES stream_edit_batches(id) ON DELETE CASCADE,stream_id INTEGER NOT NULL REFERENCES streams(id) ON DELETE CASCADE,field TEXT NOT NULL,old_value TEXT NOT NULL,new_value TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS playlist_revision_batches(id INTEGER PRIMARY KEY,playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,undone_at TEXT);
 CREATE TABLE IF NOT EXISTS playlist_revision_history(id INTEGER PRIMARY KEY,batch_id INTEGER NOT NULL REFERENCES playlist_revision_batches(id) ON DELETE CASCADE,action TEXT NOT NULL,stream_id INTEGER NOT NULL,snapshot TEXT NOT NULL DEFAULT '');
 CREATE TABLE IF NOT EXISTS panel_connections(id TEXT PRIMARY KEY,name TEXT NOT NULL,kind TEXT NOT NULL,base_url TEXT NOT NULL,secret_ref TEXT NOT NULL DEFAULT '',enabled INTEGER NOT NULL DEFAULT 1,created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE TABLE IF NOT EXISTS panel_publications(id TEXT PRIMARY KEY,playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE RESTRICT,target_id TEXT NOT NULL REFERENCES panel_connections(id) ON DELETE RESTRICT,manifest_hash TEXT NOT NULL,status TEXT NOT NULL,dry_run INTEGER NOT NULL DEFAULT 1,confirmed INTEGER NOT NULL DEFAULT 0,total_items INTEGER NOT NULL DEFAULT 0,accepted_items INTEGER NOT NULL DEFAULT 0,rejected_items INTEGER NOT NULL DEFAULT 0,error TEXT NOT NULL DEFAULT '',created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE INDEX IF NOT EXISTS idx_panel_publications_playlist ON panel_publications(playlist_id,created_at DESC);
 CREATE TABLE IF NOT EXISTS panel_publication_items(publication_id TEXT NOT NULL REFERENCES panel_publications(id) ON DELETE CASCADE,source_id TEXT NOT NULL,status TEXT NOT NULL DEFAULT 'pending',destination_id TEXT NOT NULL DEFAULT '',error_code TEXT NOT NULL DEFAULT '',error_message TEXT NOT NULL DEFAULT '',updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,PRIMARY KEY(publication_id,source_id));`
 if _,e=db.Exec(schema);e!=nil{db.Close();return nil,"",fmt.Errorf("schema SQLite: %w",e)};return &Store{db},path,nil
}
type Dashboard struct{
 Playlists int64 `json:"playlists"`
 Streams int64 `json:"streams"`
 Groups int64 `json:"groups"`
 Packages int64 `json:"packages"`
 Active int64 `json:"active"`
 Inactive int64 `json:"inactive"`
 Indeterminate int64 `json:"indeterminate"`
 EPGChannels int64 `json:"epgChannels"`
 DatabasePath string `json:"databasePath"`
}
func(s *Store)Dashboard(path string)(Dashboard,error){
 var d Dashboard;d.DatabasePath=path
 queries:=[]struct{q string;v *int64}{
 {"SELECT COUNT(*) FROM playlists",&d.Playlists},
 {"SELECT COUNT(*) FROM streams",&d.Streams},
 {"SELECT COUNT(DISTINCT group_title) FROM streams WHERE group_title<>''",&d.Groups},
 {"SELECT COALESCE(SUM(package_count),0) FROM package_exports",&d.Packages},
 {"SELECT COUNT(*) FROM validation_results WHERE status='ACTIVE'",&d.Active},
 {"SELECT COUNT(*) FROM validation_results WHERE status='INACTIVE'",&d.Inactive},
 {"SELECT COUNT(*) FROM validation_results WHERE status NOT IN ('ACTIVE','INACTIVE')",&d.Indeterminate},
 {"SELECT COUNT(*) FROM epg_channels",&d.EPGChannels},
 }
 for _,item:=range queries{if e:=s.DB.QueryRow(item.q).Scan(item.v);e!=nil{return d,e}}
 return d,nil
}
type Playlist struct{ID int64 `json:"id"`;Name string `json:"name"`;SourcePath string `json:"sourcePath"`;FileSize int64 `json:"fileSize"`;ImportedAt string `json:"importedAt"`;StreamCount int64 `json:"streamCount"`}
type Category struct{Title string `json:"title"`;Count int64 `json:"count"`}
type Stream struct{ID int64 `json:"id"`;Position int `json:"position"`;Name string `json:"name"`;URL string `json:"url"`;GroupTitle string `json:"groupTitle"`;TVGID string `json:"tvgId"`;TVGName string `json:"tvgName"`;TVGLogo string `json:"tvgLogo"`}
type StreamPage struct{Items []Stream `json:"items"`;Total int64 `json:"total"`;Limit int `json:"limit"`;Offset int `json:"offset"`}
func(s *Store)Playlists()([]Playlist,error){rows,e:=s.DB.Query("SELECT id,name,source_path,file_size,imported_at,stream_count FROM playlists ORDER BY id DESC");if e!=nil{return nil,e};defer rows.Close();out:=[]Playlist{};for rows.Next(){var p Playlist;if e=rows.Scan(&p.ID,&p.Name,&p.SourcePath,&p.FileSize,&p.ImportedAt,&p.StreamCount);e!=nil{return nil,e};out=append(out,p)};return out,rows.Err()}
func(s *Store)Categories(playlistID int64)([]Category,error){q:=`SELECT CASE WHEN group_title='' THEN '(Sem categoria)' ELSE group_title END AS title,COUNT(*) FROM streams`;args:=[]any{};if playlistID>0{q+=" WHERE playlist_id=?";args=append(args,playlistID)};q+=" GROUP BY group_title ORDER BY COUNT(*) DESC,title COLLATE NOCASE";rows,e:=s.DB.Query(q,args...);if e!=nil{return nil,e};defer rows.Close();out:=[]Category{};for rows.Next(){var c Category;if e=rows.Scan(&c.Title,&c.Count);e!=nil{return nil,e};out=append(out,c)};return out,rows.Err()}
func(s *Store)Streams(playlistID int64,category,search string,limit,offset int)(StreamPage,error){if limit<1||limit>250{limit=100};if offset<0{offset=0};where:=[]string{"playlist_id=?"};args:=[]any{playlistID};if category!=""{if category=="(Sem categoria)"{where=append(where,"group_title=''")}else{where=append(where,"group_title=?");args=append(args,category)}};if strings.TrimSpace(search)!=""{where=append(where,"(name LIKE ? OR url LIKE ? OR tvg_id LIKE ?)");v:="%"+strings.TrimSpace(search)+"%";args=append(args,v,v,v)};clause:=" WHERE "+strings.Join(where," AND ");var total int64;if e:=s.DB.QueryRow("SELECT COUNT(*) FROM streams"+clause,args...).Scan(&total);e!=nil{return StreamPage{},e};query:="SELECT id,position,name,url,group_title,tvg_id,tvg_name,tvg_logo FROM streams"+clause+" ORDER BY position LIMIT ? OFFSET ?";args=append(args,limit,offset);rows,e:=s.DB.Query(query,args...);if e!=nil{return StreamPage{},e};defer rows.Close();items:=[]Stream{};for rows.Next(){var x Stream;if e=rows.Scan(&x.ID,&x.Position,&x.Name,&x.URL,&x.GroupTitle,&x.TVGID,&x.TVGName,&x.TVGLogo);e!=nil{return StreamPage{},e};items=append(items,x)};if e=rows.Err();e!=nil{return StreamPage{},e};return StreamPage{Items:items,Total:total,Limit:limit,Offset:offset},nil}
