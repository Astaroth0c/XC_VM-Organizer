package workflow

import (
 "archive/zip"
 "database/sql"
 "io"
 "os"
 "path/filepath"
 "strings"
 "testing"

 _ "modernc.org/sqlite"
)

func testDB(t *testing.T) *sql.DB {
 t.Helper()
 db,err:=sql.Open("sqlite",":memory:")
 if err!=nil{t.Fatal(err)}
 db.SetMaxOpenConns(1)
 _,err=db.Exec(`CREATE TABLE streams(id INTEGER PRIMARY KEY,playlist_id INTEGER,position INTEGER,name TEXT,url TEXT,group_title TEXT,raw_extinf TEXT,extra_tags TEXT)`)
 if err!=nil{db.Close();t.Fatal(err)}
 return db
}

func TestExportPackagesCreatesReadableBoundedFiles(t *testing.T) {
 db:=testDB(t);defer db.Close()
 _,err:=db.Exec(`INSERT INTO streams(playlist_id,position,name,url,group_title,raw_extinf,extra_tags) VALUES
 (1,1,'Canal A','https://example.test/a','Esportes','#EXTINF:-1 tvg-id="a" group-title="Esportes",Canal A','#EXTVLCOPT:http-user-agent=XCVM'),
 (1,2,'Canal B','https://example.test/b','Esportes','#EXTINF:-1 tvg-id="b" group-title="Esportes",Canal B',''),
 (1,3,'Canal C','https://example.test/c','Filmes','#EXTINF:-1 tvg-id="c" group-title="Filmes",Canal C','')`)
 if err!=nil{t.Fatal(err)}
 dest:=filepath.Join(t.TempDir(),"packages.zip")
 count,err:=ExportPackages(t.Context(),db,1,dest,1024)
 if err!=nil{t.Fatal(err)}
 if count!=2{t.Fatalf("esperava 2 pacotes, recebeu %d",count)}
 zr,err:=zip.OpenReader(dest);if err!=nil{t.Fatal(err)};defer zr.Close()
 files:=map[string]string{}
 for _,f:=range zr.File{
  rc,e:=f.Open();if e!=nil{t.Fatal(e)}
  b,e:=io.ReadAll(rc);ce:=rc.Close();if e!=nil{t.Fatal(e)};if ce!=nil{t.Fatal(ce)}
  if strings.HasSuffix(f.Name,".m3u")||strings.HasSuffix(f.Name,".m3u_plus"){
   if len(b)>1024{t.Fatalf("%s excedeu 1024 bytes: %d",f.Name,len(b))}
   files[f.Name]=string(b)
  }
 }
 if len(files)!=4{t.Fatalf("esperava 4 arquivos de playlist, recebeu %d",len(files))}
 plusFound:=false
 for name,data:=range files{if strings.HasSuffix(name,".m3u_plus")&&strings.Contains(data,"tvg-id="){plusFound=true}}
 if !plusFound{t.Fatal("M3U Plus não preservou os atributos EXTINF")}
}

func TestExportPackagesRemovesPartialFileOnOversizedEntry(t *testing.T) {
 db:=testDB(t);defer db.Close()
 _,err:=db.Exec("INSERT INTO streams(playlist_id,position,name,url,group_title,raw_extinf) VALUES(1,1,'Canal enorme',?,'Teste','#EXTINF:-1,Canal enorme')", "https://example.test/"+strings.Repeat("x",300))
 if err!=nil{t.Fatal(err)}
 dest:=filepath.Join(t.TempDir(),"oversized.zip")
 if _,err=ExportPackages(t.Context(),db,1,dest,100);err==nil{t.Fatal("esperava erro para entrada acima do limite")}
 if _,err=os.Stat(dest);!os.IsNotExist(err){t.Fatalf("arquivo parcial não foi removido: %v",err)}
}
