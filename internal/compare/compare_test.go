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
		(8,2,'Duplicado 2','https://dup.test/live','X','','','',4);`)
	if err != nil { t.Fatal(err) }
	got, err := Compare(context.Background(), db, 1, 2)
	if err != nil { t.Fatal(err) }
	if got.BaseTotal != 4 || got.CandidateTotal != 4 || got.Changed != 1 || got.URLChanged != 1 || got.Added != 3 || got.Removed != 3 {
		t.Fatalf("resumo inesperado: %+v", got)
	}
	if got.Ambiguous == 0 { t.Fatalf("duplicidades deveriam ser sinalizadas: %+v", got) }
	if len(got.Samples) != 7 { t.Fatalf("amostras inesperadas: %+v", got.Samples) }
}

func TestCompareRejectsSamePlaylist(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil { t.Fatal(err) }
	defer db.Close()
	_, err = Compare(context.Background(), db, 1, 1)
	if err == nil { t.Fatal("esperava erro para comparar a mesma playlist") }
}
