package catalog

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func testDB(t *testing.T)*sql.DB{
	t.Helper();db,err:=sql.Open("sqlite",":memory:");if err!=nil{t.Fatal(err)}
	_,err=db.Exec(`CREATE TABLE playlists(id INTEGER PRIMARY KEY);
	CREATE TABLE streams(id INTEGER PRIMARY KEY,playlist_id INTEGER,position INTEGER,name TEXT,group_title TEXT,tvg_id TEXT,url TEXT);
	INSERT INTO playlists(id) VALUES(1);
	INSERT INTO streams VALUES(1,1,1,'Globo HD','Filmes','globo.br','https://one.test/a');
	INSERT INTO streams VALUES(2,1,2,'GLOBÓ HD','Canais','', 'https://two.test/b');
	INSERT INTO streams VALUES(3,1,3,'','', '', 'https://three.test/c');`)
	if err!=nil{t.Fatal(err)};if err=Init(db);err!=nil{t.Fatal(err)};return db
}
func TestNormalizeAccentsAndPunctuation(t *testing.T){
	if got:=Normalize("  GLOBÓ-HD!  ");got!="globo hd"{t.Fatalf("got %q",got)}
}
func TestAnalyzeAndPersistCanonicalChoice(t *testing.T){
	db:=testDB(t);defer db.Close()
	r,err:=Analyze(db,1,100);if err!=nil{t.Fatal(err)}
	if r.Total!=3||r.MissingName!=1||r.MissingTVGID!=2||len(r.Groups)!=1||r.Groups[0].Count!=2{t.Fatalf("unexpected report: %#v",r)}
	if err=SaveDecision(db,1,r.Groups[0].Key,2);err!=nil{t.Fatal(err)}
	r,err=Analyze(db,1,100);if err!=nil{t.Fatal(err)}
	if r.Groups[0].DecisionStreamID!=2{t.Fatalf("decision not persisted: %#v",r.Groups[0])}
	if err=DeleteDecision(db,1,r.Groups[0].Key);err!=nil{t.Fatal(err)}
	r,err=Analyze(db,1,100);if err!=nil{t.Fatal(err)}
	if r.Groups[0].DecisionStreamID!=0{t.Fatal("decision should be deleted")}
}
