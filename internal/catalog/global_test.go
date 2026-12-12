package catalog

import (
 "database/sql"
 "testing"
 _ "modernc.org/sqlite"
)
func TestAnalyzeGlobalFindsMatchesAcrossPlaylists(t *testing.T){
 db,err:=sql.Open("sqlite",":memory:");if err!=nil{t.Fatal(err)};defer db.Close()
 _,err=db.Exec(`CREATE TABLE playlists(id INTEGER PRIMARY KEY,name TEXT);
 CREATE TABLE streams(id INTEGER PRIMARY KEY,playlist_id INTEGER,position INTEGER,name TEXT,group_title TEXT,tvg_id TEXT,url TEXT);
 INSERT INTO playlists VALUES(1,'Lista A'),(2,'Lista B'),(3,'Lista C');
 INSERT INTO streams VALUES
 (1,1,1,'Globo HD','Canais','globo.br','https://a.example/live'),
 (2,2,1,'Globo','TV','GLOBO.BR','https://b.example/live'),
 (3,3,1,'Discovery','Documentários','','https://c.example/live'),
 (4,1,2,'Band News','Notícias','','https://a.example/band'),
 (5,2,2,'BAND-NEWS','News','','https://b.example/band');`)
 if err!=nil{t.Fatal(err)}
 r,err:=AnalyzeGlobal(db,100);if err!=nil{t.Fatal(err)}
 if r.Playlists!=3||r.TotalStreams!=5||r.CrossPlaylistGroups!=2||r.CrossPlaylistStreams!=4{t.Fatalf("unexpected report: %#v",r)}
 for _,g:=range r.Groups{if g.PlaylistCount!=2||len(g.Candidates)!=2{t.Fatalf("unexpected group: %#v",g)}}
}
