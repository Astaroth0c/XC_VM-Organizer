package compare

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestCompareDetectsChangesAndDoesNotMergeDuplicateURLs(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil { t.Fatal(err) }
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE playlists(id INTEGER PRIMARY KEY,name TEXT);
		CREATE TABLE streams(id INTEGER PRIMARY KEY,playlist_id INTEGER,name TEXT,url TEXT,group_title TEXT,tvg_id TEXT,tvg_name TEXT,tvg_logo TEXT,position INTEGER);
		INSERT INTO playlists VALUES(1,'antiga'),(2,'nova');
		INSERT INTO streams VALUES
		(1,1,'Canal A','https://a.test/live','News','canal.a','Canal A','old.png',1),
		(2,1,'Canal B','https://b.test/live','Sports','','','',2),
		(3,1,'Duplicado 1','https://dup.test/live','X','','','',3),
		(4,1,'Duplicado 2','https://dup.test/live','X','','','',4),
		(5,2,'Canal A HD','https://a.test/new','News HD','canal.a','Canal A HD','new.png',1),
		(6,2,'Canal C','https://c.test/live','Movies','','','',2),
		(7,2,'Duplicado 1','https://dup.test/live','X','','','',3),
		(8,2,'Duplicado 2','https://dup.test/live','X','','','',4),
		(9,1,'Canal OK','https://ok.test/live','News','canal.ok','Canal OK','ok.png',5),
		(10,2,'Canal OK','https://ok.test/live','News','canal.ok','Canal OK','ok.png',5);`)
	if err != nil { t.Fatal(err) }
	got, err := Compare(context.Background(), db, 1, 2)
	if err != nil { t.Fatal(err) }
	if got.BaseTotal != 5 || got.CandidateTotal != 5 || got.Unchanged != 1 || got.Changed != 1 || got.URLChanged != 1 || got.Added != 3 || got.Removed != 3 {
		t.Fatalf("resumo inesperado: %+v", got)
	}
	if got.Ambiguous == 0 { t.Fatalf("duplicidades deveriam ser sinalizadas: %+v", got) }
	if len(got.Samples) != 7 { t.Fatalf("amostras inesperadas: %+v", got.Samples) }
	if !got.Samples[2].Ambiguous || !got.Samples[5].Ambiguous { t.Fatalf("duplicidades não foram marcadas como ambíguas: %+v", got.Samples) }
}

func TestCompareRejectsSamePlaylist(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil { t.Fatal(err) }
	defer db.Close()
	_, err = Compare(context.Background(), db, 1, 1)
	if err == nil { t.Fatal("esperava erro para comparar a mesma playlist") }
}


func TestApplySelectedAndUndoRestoresOriginalPlaylist(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil { t.Fatal(err) }
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`PRAGMA foreign_keys=ON;
		CREATE TABLE playlists(id INTEGER PRIMARY KEY,name TEXT,stream_count INTEGER DEFAULT 0);
		CREATE TABLE streams(id INTEGER PRIMARY KEY,playlist_id INTEGER NOT NULL,position INTEGER NOT NULL,name TEXT,url TEXT,group_title TEXT,tvg_id TEXT,tvg_name TEXT,tvg_logo TEXT,duration TEXT,raw_extinf TEXT,extra_tags TEXT,UNIQUE(playlist_id,position));
		CREATE TABLE validation_results(stream_id INTEGER PRIMARY KEY,status TEXT);
		CREATE TABLE playlist_revision_batches(id INTEGER PRIMARY KEY,playlist_id INTEGER,created_at TEXT DEFAULT CURRENT_TIMESTAMP,undone_at TEXT);
		CREATE TABLE playlist_revision_history(id INTEGER PRIMARY KEY,batch_id INTEGER,action TEXT,stream_id INTEGER,snapshot TEXT);
		INSERT INTO playlists VALUES(1,'antiga',4),(2,'nova',4);
		INSERT INTO streams VALUES
		(1,1,1,'Canal A','https://a.test/live','News','canal.a','Canal A','old.png','-1','#EXTINF:-1 tvg-id="canal.a",Canal A',''),
		(2,1,2,'Canal B','https://b.test/live','Sports','','','','-1','#EXTINF:-1,Canal B',''),
		(3,1,3,'Duplicado 1','https://dup.test/live','X','','','','-1','#EXTINF:-1,Duplicado 1',''),
		(4,1,4,'Duplicado 2','https://dup.test/live','X','','','','-1','#EXTINF:-1,Duplicado 2',''),
		(5,2,1,'Canal A HD','https://a.test/new','News HD','canal.a','Canal A HD','new.png','-1','#EXTINF:-1 tvg-id="canal.a",Canal A HD',''),
		(6,2,2,'Canal C','https://c.test/live','Movies','','','','-1','#EXTINF:-1,Canal C',''),
		(7,2,3,'Duplicado 1','https://dup.test/live','X','','','','-1','#EXTINF:-1,Duplicado 1',''),
		(8,2,4,'Duplicado 2','https://dup.test/live','X','','','','-1','#EXTINF:-1,Duplicado 2','');`)
	if err != nil { t.Fatal(err) }
	report, err := Compare(context.Background(), db, 1, 2)
	if err != nil { t.Fatal(err) }
	selected := []Change{report.Samples[0], report.Samples[1], report.Samples[4]}
	n, err := ApplySelected(context.Background(), db, 1, 2, selected)
	if err != nil { t.Fatal(err) }
	if n != 3 { t.Fatalf("esperava 3 alterações aplicadas, recebeu %d", n) }
	var count int
	if err=db.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=1").Scan(&count);err!=nil{t.Fatal(err)}
	if count!=4 { t.Fatalf("quantidade após atualização inesperada: %d",count) }
	var name,url string
	if err=db.QueryRow("SELECT name,url FROM streams WHERE id=1").Scan(&name,&url);err!=nil{t.Fatal(err)}
	if name!="Canal A HD"||url!="https://a.test/new"{t.Fatalf("canal modificado não atualizado: %s %s",name,url)}
	if err=UndoLastApply(context.Background(),db,1);err!=nil{t.Fatal(err)}
	if err=db.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=1").Scan(&count);err!=nil{t.Fatal(err)}
	if count!=4 { t.Fatalf("quantidade após desfazer inesperada: %d",count) }
	if err=db.QueryRow("SELECT name,url FROM streams WHERE id=1").Scan(&name,&url);err!=nil{t.Fatal(err)}
	if name!="Canal A"||url!="https://a.test/live"{t.Fatalf("canal original não restaurado: %s %s",name,url)}
	if err=db.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=1 AND name='Canal B'").Scan(&count);err!=nil{t.Fatal(err)}
	if count!=1 { t.Fatalf("canal removido não foi restaurado: %d",count) }
	if err=db.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=1 AND name='Canal C'").Scan(&count);err!=nil{t.Fatal(err)}
	if count!=0 { t.Fatalf("canal adicionado não foi removido pelo desfazer: %d",count) }
	if _,err=ApplySelected(context.Background(),db,1,2,[]Change{report.Samples[2]});err==nil{t.Fatal("não deveria permitir aplicar diferença ambígua")}
}
