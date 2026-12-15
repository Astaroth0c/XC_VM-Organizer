package main

import (
	"database/sql"
	"testing"

	"xcvm-organizer/internal/database"
	_ "modernc.org/sqlite"
)

func newPanelBatchTestApp(t *testing.T) *App {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil { t.Fatal(err) }
	db.SetMaxOpenConns(1)
	schema := `
	CREATE TABLE streams(id INTEGER PRIMARY KEY, playlist_id INTEGER NOT NULL, name TEXT NOT NULL, url TEXT NOT NULL, group_title TEXT NOT NULL DEFAULT '', tvg_id TEXT NOT NULL DEFAULT '', tvg_name TEXT NOT NULL DEFAULT '', tvg_logo TEXT NOT NULL DEFAULT '');
	CREATE TABLE validation_results(stream_id INTEGER PRIMARY KEY, status TEXT NOT NULL);
	INSERT INTO streams(id,playlist_id,name,url,group_title,tvg_id) VALUES
		(1,7,'Canal A','https://a.example/live','Brasil','a.br'),
		(2,7,'Canal B','https://b.example/live','Brasil','b.br'),
		(3,7,'Canal C','https://c.example/live','Brasil','c.br'),
		(4,7,'Canal D','https://d.example/live','Brasil','d.br');
	INSERT INTO validation_results(stream_id,status) VALUES (1,'ACTIVE'),(2,'INACTIVE'),(3,'ACTIVE'),(4,'INDETERMINATE');`
	if _, err = db.Exec(schema); err != nil { db.Close(); t.Fatal(err) }
	t.Cleanup(func(){ db.Close() })
	return &App{store:&database.Store{DB:db}}
}

func TestPanelPublicationBatchOnlyActiveAndPaginates(t *testing.T) {
	a := newPanelBatchTestApp(t)
	first, err := a.GetPanelPublicationBatch(7,0,1)
	if err != nil { t.Fatal(err) }
	if len(first.Items)!=1 || first.Items[0].Name!="Canal A" { t.Fatalf("unexpected first page: %#v",first.Items) }
	if !first.HasMore || first.NextAfterID!=1 { t.Fatalf("unexpected cursor: %#v",first) }
	if first.Active!=2 || first.Inactive!=1 || first.Indeterminate!=1 || first.Unchecked!=0 || first.Skipped!=2 {
		t.Fatalf("unexpected preflight counts: %#v",first)
	}
	second, err := a.GetPanelPublicationBatch(7,first.NextAfterID,1)
	if err != nil { t.Fatal(err) }
	if len(second.Items)!=1 || second.Items[0].Name!="Canal C" { t.Fatalf("inactive/indeterminate stream leaked or cursor skipped: %#v",second.Items) }
	if second.HasMore { t.Fatalf("expected final page: %#v",second) }
}

func TestPanelPublicationBatchRejectsMissingPlaylist(t *testing.T) {
	a := newPanelBatchTestApp(t)
	if _,err:=a.GetPanelPublicationBatch(0,0,100);err==nil { t.Fatal("expected playlist validation error") }
}

func TestPanelPublicationCountsIncludesUnchecked(t *testing.T) {
	a := newPanelBatchTestApp(t)
	if _,err:=a.store.DB.Exec("INSERT INTO streams(id,playlist_id,name,url,group_title,tvg_id) VALUES(5,7,'Canal E','https://e.example/live','Brasil','e.br')");err!=nil{t.Fatal(err)}
	counts,err:=a.GetPanelPublicationCounts(7)
	if err!=nil{t.Fatal(err)}
	if counts["active"]!=2 || counts["inactive"]!=1 || counts["indeterminate"]!=1 || counts["unchecked"]!=1 {
		t.Fatalf("unexpected counts: %#v",counts)
	}
}

func TestPanelPublicationCountsRejectsIdentityCollisionAcrossPages(t *testing.T) {
	a := newPanelBatchTestApp(t)
	if _, err := a.store.DB.Exec(`INSERT INTO streams(id,playlist_id,name,url,group_title,tvg_id)
		VALUES(5,7,'Canal A','https://different.example/live','Brasil','a.br');
		INSERT INTO validation_results(stream_id,status) VALUES(5,'ACTIVE')`); err != nil { t.Fatal(err) }
	if _, err := a.GetPanelPublicationCounts(7); err == nil {
		t.Fatal("expected playlist-wide identity collision to block publication preflight")
	}
}

func TestPanelPlaylistIdentityValidationIgnoresInactiveDuplicates(t *testing.T) {
	a := newPanelBatchTestApp(t)
	if _, err := a.store.DB.Exec(`INSERT INTO streams(id,playlist_id,name,url,group_title,tvg_id)
		VALUES(5,7,'Canal A','https://different.example/live','Brasil','a.br');
		INSERT INTO validation_results(stream_id,status) VALUES(5,'INACTIVE')`); err != nil { t.Fatal(err) }
	if err := a.ValidatePanelPlaylistIdentities(7); err != nil {
		t.Fatalf("inactive duplicate must not block active catalog publication: %v", err)
	}
}
