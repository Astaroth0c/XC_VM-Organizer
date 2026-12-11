package evolution

import (
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func testDB(t *testing.T)*sql.DB{
	t.Helper();db,err:=sql.Open("sqlite",":memory:");if err!=nil{t.Fatal(err)}
	db.SetMaxOpenConns(1)
	_,err=db.Exec(`
	CREATE TABLE playlists(id INTEGER PRIMARY KEY,name TEXT,source_path TEXT,file_size INTEGER,imported_at TEXT DEFAULT CURRENT_TIMESTAMP,stream_count INTEGER DEFAULT 0);
	CREATE TABLE streams(id INTEGER PRIMARY KEY,playlist_id INTEGER,position INTEGER,name TEXT,url TEXT,group_title TEXT,tvg_id TEXT,tvg_name TEXT,tvg_logo TEXT,duration TEXT,raw_extinf TEXT,extra_tags TEXT);
	CREATE TABLE validation_results(stream_id INTEGER PRIMARY KEY,status TEXT,http_status INTEGER,detail TEXT,checked_at TEXT DEFAULT CURRENT_TIMESTAMP);
	`);if err!=nil{t.Fatal(err)}
	if err=Init(db);err!=nil{t.Fatal(err)}
	t.Cleanup(func(){db.Close()});return db
}
func TestRemoteSourceMasksQueryAndStoresRevision(t *testing.T){
	db:=testDB(t)
	id,err:=AddRemoteSource(db,"Teste","https://example.com/list.m3u?username=abc&password=secret");if err!=nil{t.Fatal(err)}
	rows,err:=ListRemoteSources(db);if err!=nil{t.Fatal(err)}
	if len(rows)!=1||strings.Contains(rows[0].DisplayURL,"secret"){t.Fatalf("URL não foi mascarada: %+v",rows)}
	if _,err=db.Exec("INSERT INTO playlists(id,name,source_path,file_size,stream_count) VALUES(1,'Revisão','local',10,0)");err!=nil{t.Fatal(err)}
	if err=LinkRevision(db,id,1);err!=nil{t.Fatal(err)}
	revs,err:=SourceRevisions(db,id);if err!=nil{t.Fatal(err)}
	if len(revs)!=1||revs[0].PlaylistID!=1{t.Fatalf("revisão inesperada: %+v",revs)}
}
func TestDuplicateDetectionAndCanonicalChoice(t *testing.T){
	db:=testDB(t)
	if _,err:=db.Exec("INSERT INTO playlists(id,name,source_path,file_size) VALUES(1,'Lista','x',0)");err!=nil{t.Fatal(err)}
	_,err:=db.Exec(`INSERT INTO streams(id,playlist_id,position,name,url,group_title,tvg_id) VALUES
	(1,1,1,'Canal A','https://a.test/live','TV','id-a'),
	(2,1,2,'Canal A','https://a.test/live','TV','id-a')`);if err!=nil{t.Fatal(err)}
	groups,err:=FindDuplicates(db,1);if err!=nil{t.Fatal(err)}
	if len(groups)<3{t.Fatalf("esperava duplicidade por URL, TVG e nome; veio %d",len(groups))}
	if err=SetDuplicateCanonical(db,"URL","https://a.test/live",1);err!=nil{t.Fatal(err)}
	id,err:=GetDuplicateCanonical(db,"URL","https://a.test/live");if err!=nil||id!=1{t.Fatalf("canônico incorreto: %d %v",id,err)}
}
func TestComposerCopiesSelectedStreams(t *testing.T){
	db:=testDB(t)
	if _,err:=db.Exec("INSERT INTO playlists(id,name,source_path,file_size) VALUES(1,'Origem','x',0)");err!=nil{t.Fatal(err)}
	_,err:=db.Exec("INSERT INTO streams(id,playlist_id,position,name,url,group_title,raw_extinf) VALUES(7,1,1,'Canal','https://a.test','TV','#EXTINF:-1,Canal')");if err!=nil{t.Fatal(err)}
	pid,n,err:=CreateCollection(db,"Minha lista",[]int64{7,7});if err!=nil{t.Fatal(err)}
	if n!=1{t.Fatalf("esperava 1 canal sem duplicar seleção; veio %d",n)}
	var name,raw string
	if err=db.QueryRow("SELECT name,raw_extinf FROM streams WHERE playlist_id=?",pid).Scan(&name,&raw);err!=nil{t.Fatal(err)}
	if name!="Canal"||raw!="#EXTINF:-1,Canal"{t.Fatalf("metadados não preservados: %s %s",name,raw)}
}
func TestRulePreview(t *testing.T){
	db:=testDB(t)
	if _,err:=db.Exec("INSERT INTO playlists(id,name,source_path,file_size) VALUES(1,'Origem','x',0)");err!=nil{t.Fatal(err)}
	_,err:=db.Exec("INSERT INTO streams(id,playlist_id,position,name,url,group_title) VALUES(1,1,1,'Canal HD','https://a.test','Infantil')");if err!=nil{t.Fatal(err)}
	id,err:=SaveRule(db,Rule{Name:"Normalizar",Field:"name",MatchType:"contains",Pattern:"HD",Replacement:""});if err!=nil{t.Fatal(err)}
	preview,err:=PreviewRule(db,1,id);if err!=nil{t.Fatal(err)}
	if preview.Matches!=1{t.Fatalf("esperava 1 correspondência, veio %d",preview.Matches)}
}
