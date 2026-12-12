package editor

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func setupEditorDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil { t.Fatal(err) }
	db.SetMaxOpenConns(1)
	_, err = db.Exec("CREATE TABLE playlists(id INTEGER PRIMARY KEY); CREATE TABLE streams(id INTEGER PRIMARY KEY,playlist_id INTEGER,name TEXT,group_title TEXT,tvg_id TEXT,tvg_name TEXT,tvg_logo TEXT,raw_extinf TEXT); CREATE TABLE stream_edit_batches(id INTEGER PRIMARY KEY,playlist_id INTEGER,operation TEXT,created_at TEXT DEFAULT CURRENT_TIMESTAMP,undone_at TEXT); CREATE TABLE stream_edit_history(id INTEGER PRIMARY KEY,batch_id INTEGER,stream_id INTEGER,field TEXT,old_value TEXT,new_value TEXT); INSERT INTO playlists(id) VALUES(1);")
	if err != nil { db.Close(); t.Fatal(err) }
	_, err = db.Exec("INSERT INTO streams(id,playlist_id,name,group_title,tvg_id,tvg_name,tvg_logo,raw_extinf) VALUES(1,1,?,?,?,?,?,?),(2,1,?,?,?,?,?,?)",
		"Canal A","Antiga","","","","#EXTINF:-1 group-title=\"Antiga\",Canal A",
		"Canal B","Antiga","","","","#EXTINF:-1 group-title=\"Antiga\",Canal B")
	if err != nil { db.Close(); t.Fatal(err) }
	return db
}

func TestBulkCategoryCanBeUndone(t *testing.T) {
	db := setupEditorDB(t); defer db.Close()
	ctx := context.Background()
	n, err := BulkSetCategory(ctx, db, 1, []int64{1, 2}, "Nova")
	if err != nil { t.Fatal(err) }
	if n != 2 { t.Fatalf("esperava 2 canais alterados, recebeu %d", n) }
	var changed string
	if err = db.QueryRow("SELECT raw_extinf FROM streams WHERE id=1").Scan(&changed); err != nil { t.Fatal(err) }
	if !strings.Contains(changed, "group-title=\"Nova\"") { t.Fatalf("EXTINF não recebeu a categoria nova: %s", changed) }
	if err = UndoLastOperation(ctx, db, 1); err != nil { t.Fatal(err) }
	var a, b, ext string
	if err = db.QueryRow("SELECT group_title,raw_extinf FROM streams WHERE id=1").Scan(&a, &ext); err != nil { t.Fatal(err) }
	if err = db.QueryRow("SELECT group_title FROM streams WHERE id=2").Scan(&b); err != nil { t.Fatal(err) }
	if a != "Antiga" || b != "Antiga" || !strings.Contains(ext, "group-title=\"Antiga\"") { t.Fatalf("desfazer não restaurou categorias/EXTINF: %q %q %q", a, b, ext) }
}

func TestUpdateStreamCanBeUndone(t *testing.T) {
	db := setupEditorDB(t); defer db.Close()
	ctx := context.Background()
	err := UpdateStream(ctx, db, 1, 1, StreamPatch{Name:"Canal A HD", Category:"Esportes", TVGID:"a1", TVGName:"Canal A HD", TVGLogo:"https://example.test/logo.png"})
	if err != nil { t.Fatal(err) }
	var changed string
	if err = db.QueryRow("SELECT raw_extinf FROM streams WHERE id=1").Scan(&changed); err != nil { t.Fatal(err) }
	for _, expected := range []string{"Canal A HD", "group-title=\"Esportes\"", "tvg-id=\"a1\"", "tvg-name=\"Canal A HD\"", "tvg-logo=\"https://example.test/logo.png\""} {
		if !strings.Contains(changed, expected) { t.Fatalf("EXTINF não contém %q: %s", expected, changed) }
	}
	if err = UndoLastOperation(ctx, db, 1); err != nil { t.Fatal(err) }
	var name, category, tvgID, tvgName, tvgLogo, ext string
	err = db.QueryRow("SELECT name,group_title,tvg_id,tvg_name,tvg_logo,raw_extinf FROM streams WHERE id=1").Scan(&name,&category,&tvgID,&tvgName,&tvgLogo,&ext)
	if err != nil { t.Fatal(err) }
	if name!="Canal A" || category!="Antiga" || tvgID!="" || tvgName!="" || tvgLogo!="" || !strings.Contains(ext, "group-title=\"Antiga\"") { t.Fatalf("desfazer não restaurou metadados: %q %q %q %q %q %q",name,category,tvgID,tvgName,tvgLogo,ext) }
}

func TestApplyNameRulePreservesTVGAndCanBeUndone(t *testing.T) {
	db:=setupEditorDB(t);defer db.Close()
	ctx:=context.Background()
	_,err:=db.Exec(`UPDATE streams SET tvg_id='channel.1',tvg_name='Canal A',tvg_logo='https://example.test/logo.png',raw_extinf='#EXTINF:-1 tvg-id="channel.1" tvg-name="Canal A" tvg-logo="https://example.test/logo.png" group-title="Antiga",Canal A' WHERE id=1`)
	if err!=nil{t.Fatal(err)}
	n,err:=ApplyTransform(ctx,db,1,"name","contains","Canal","TV")
	if err!=nil{t.Fatal(err)}
	if n!=2{t.Fatalf("esperava 2 alterações, veio %d",n)}
	var name,ext string
	if err=db.QueryRow("SELECT name,raw_extinf FROM streams WHERE id=1").Scan(&name,&ext);err!=nil{t.Fatal(err)}
	if name!="TV A"||!strings.Contains(ext,`tvg-id="channel.1"`)||!strings.Contains(ext,`tvg-logo="https://example.test/logo.png"`){t.Fatalf("regra danificou metadados: %q %q",name,ext)}
	if err=UndoLastOperation(ctx,db,1);err!=nil{t.Fatal(err)}
	if err=db.QueryRow("SELECT name,raw_extinf FROM streams WHERE id=1").Scan(&name,&ext);err!=nil{t.Fatal(err)}
	if name!="Canal A"||!strings.Contains(ext,",Canal A"){t.Fatalf("desfazer não restaurou o canal: %q %q",name,ext)}
}
