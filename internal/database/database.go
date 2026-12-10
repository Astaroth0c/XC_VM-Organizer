package database
import("database/sql";"fmt";"os";"path/filepath";_ "modernc.org/sqlite")
type Store struct{DB *sql.DB}
func Open()(*Store,string,error){
 base,e:=os.UserConfigDir();if e!=nil{return nil,"",e};dir:=filepath.Join(base,"XC_VM Organizer");if e=os.MkdirAll(dir,0755);e!=nil{return nil,"",e}
 path:=filepath.Join(dir,"organizer.db");db,e:=sql.Open("sqlite",path);if e!=nil{return nil,"",e};db.SetMaxOpenConns(1)
 for _,q:=range []string{"PRAGMA journal_mode=WAL","PRAGMA busy_timeout=5000","PRAGMA foreign_keys=ON"}{if _,e=db.Exec(q);e!=nil{db.Close();return nil,"",e}}
 schema:=`CREATE TABLE IF NOT EXISTS playlists(id INTEGER PRIMARY KEY,name TEXT NOT NULL,source_path TEXT NOT NULL,file_size INTEGER NOT NULL,imported_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,stream_count INTEGER NOT NULL DEFAULT 0);
 CREATE TABLE IF NOT EXISTS streams(id INTEGER PRIMARY KEY,playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,position INTEGER NOT NULL,name TEXT NOT NULL DEFAULT '',url TEXT NOT NULL,group_title TEXT NOT NULL DEFAULT '',tvg_id TEXT NOT NULL DEFAULT '',tvg_name TEXT NOT NULL DEFAULT '',tvg_logo TEXT NOT NULL DEFAULT '',duration TEXT NOT NULL DEFAULT '',raw_extinf TEXT NOT NULL DEFAULT '',extra_tags TEXT NOT NULL DEFAULT '',UNIQUE(playlist_id,position));
 CREATE INDEX IF NOT EXISTS idx_streams_playlist ON streams(playlist_id);CREATE INDEX IF NOT EXISTS idx_streams_group ON streams(playlist_id,group_title);
 CREATE TABLE IF NOT EXISTS import_jobs(id INTEGER PRIMARY KEY,playlist_id INTEGER REFERENCES playlists(id),source_path TEXT NOT NULL,status TEXT NOT NULL,processed_bytes INTEGER NOT NULL DEFAULT 0,imported_streams INTEGER NOT NULL DEFAULT 0,error TEXT NOT NULL DEFAULT '',updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);`
 if _,e=db.Exec(schema);e!=nil{db.Close();return nil,"",fmt.Errorf("schema SQLite: %w",e)};return &Store{db},path,nil
}
type Dashboard struct{Playlists int64 `json:"playlists"`;Streams int64 `json:"streams"`;Groups int64 `json:"groups"`;DatabasePath string `json:"databasePath"`}
func(s *Store)Dashboard(path string)(Dashboard,error){var d Dashboard;d.DatabasePath=path;for q,p:=range map[string]*int64{"SELECT COUNT(*) FROM playlists":&d.Playlists,"SELECT COUNT(*) FROM streams":&d.Streams,"SELECT COUNT(DISTINCT group_title) FROM streams WHERE group_title<>''":&d.Groups}{if e:=s.DB.QueryRow(q).Scan(p);e!=nil{return d,e}};return d,nil}
