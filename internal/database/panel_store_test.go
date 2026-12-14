package database

import (
	"database/sql"
	"errors"
	"testing"

	_ "modernc.org/sqlite"
)

func panelTestStore(t *testing.T) *Store {
	t.Helper()
	db,err:=sql.Open("sqlite",":memory:")
	if err!=nil{t.Fatal(err)}
	db.SetMaxOpenConns(1)
	for _,q:=range []string{
		`CREATE TABLE panel_connections(id TEXT PRIMARY KEY,name TEXT NOT NULL,kind TEXT NOT NULL,base_url TEXT NOT NULL,secret_ref TEXT NOT NULL DEFAULT '',enabled INTEGER NOT NULL DEFAULT 1,created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE playlists(id INTEGER PRIMARY KEY,name TEXT NOT NULL)`,
		`CREATE TABLE panel_publications(id TEXT PRIMARY KEY,playlist_id INTEGER NOT NULL REFERENCES playlists(id),target_id TEXT NOT NULL REFERENCES panel_connections(id),manifest_hash TEXT NOT NULL,status TEXT NOT NULL,dry_run INTEGER NOT NULL DEFAULT 1,confirmed INTEGER NOT NULL DEFAULT 0,total_items INTEGER NOT NULL DEFAULT 0,accepted_items INTEGER NOT NULL DEFAULT 0,rejected_items INTEGER NOT NULL DEFAULT 0,error TEXT NOT NULL DEFAULT '',created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE panel_publication_items(publication_id TEXT NOT NULL REFERENCES panel_publications(id),source_id TEXT NOT NULL,status TEXT NOT NULL DEFAULT 'pending',destination_id TEXT NOT NULL DEFAULT '',error_code TEXT NOT NULL DEFAULT '',error_message TEXT NOT NULL DEFAULT '',updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,PRIMARY KEY(publication_id,source_id))`,
		`INSERT INTO playlists(id,name) VALUES(1,'test')`,
	}{if _,err=db.Exec(q);err!=nil{t.Fatal(err)}}
	t.Cleanup(func(){db.Close()})
	return &Store{DB:db}
}

func TestSavePanelConnectionRequiresHTTPS(t *testing.T){
	s:=panelTestStore(t)
	c:=PanelConnection{ID:"next",Name:"Next",Kind:"orangenext",BaseURL:"http://panel.example",Enabled:true}
	if err:=s.SavePanelConnection(c);err==nil{t.Fatal("expected HTTP URL to be rejected")}
	c.BaseURL="https://panel.example/"
	c.SecretRef="os-keyring:panel-next"
	if err:=s.SavePanelConnection(c);err!=nil{t.Fatal(err)}
	rows,err:=s.PanelConnections();if err!=nil{t.Fatal(err)}
	if len(rows)!=1||rows[0].BaseURL!="https://panel.example"||rows[0].SecretRef!="os-keyring:panel-next"{t.Fatalf("unexpected saved connection: %#v",rows)}
}

func TestSavePanelConnectionRejectsUnsafeURLs(t *testing.T) {
	s := panelTestStore(t)
	invalid := []string{
		"https://",
		"https://user:pass@panel.example",
		"https://panel.example?api_key=secret",
		"https://panel.example#fragment",
		"ftp://panel.example",
		"not-a-url",
	}
	for _, raw := range invalid {
		t.Run(raw, func(t *testing.T) {
			err := s.SavePanelConnection(PanelConnection{ID: "bad", Name: "Bad", Kind: "orangexcvm", BaseURL: raw, Enabled: true})
			if err == nil {
				t.Fatalf("expected unsafe URL %q to be rejected", raw)
			}
		})
	}
}

func TestCreatePanelPublicationRequiresConfirmation(t *testing.T){
	s:=panelTestStore(t)
	if err:=s.SavePanelConnection(PanelConnection{ID:"next",Name:"Next",Kind:"orangenext",BaseURL:"https://panel.example",Enabled:true});err!=nil{t.Fatal(err)}
	p:=PanelPublication{ID:"p1",PlaylistID:1,TargetID:"next",ManifestHash:"sha256:abc",TotalItems:3}
	if err:=s.CreatePanelPublication(p);!errors.Is(err,ErrPanelConfirmationRequired){t.Fatalf("expected confirmation guard, got %v",err)}
	p.DryRun=true
	if err:=s.CreatePanelPublication(p);err!=nil{t.Fatal(err)}
	items,err:=s.PanelPublications(1);if err!=nil{t.Fatal(err)}
	if len(items)!=1||items[0].Status!="preview"{t.Fatalf("unexpected publication history: %#v",items)}
}
