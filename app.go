package main

import (
 "context"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "xcvm-organizer/internal/database"
 "xcvm-organizer/internal/importer"
 "github.com/wailsapp/wails/v2/pkg/runtime"
)
type App struct { ctx context.Context; store *database.Store; dbPath string; importMu sync.Mutex; importing bool }
func NewApp()*App{return &App{}}
func(a *App)startup(ctx context.Context){a.ctx=ctx;s,p,e:=database.Open();if e!=nil{runtime.LogError(ctx,"SQLite: "+e.Error());return};a.store=s;a.dbPath=p;runtime.LogInfo(ctx,"Banco local: "+p)}
func(a *App)SelectPlaylist()(string,error){return runtime.OpenFileDialog(a.ctx,runtime.OpenDialogOptions{Title:"Selecionar playlist M3U",Filters:[]runtime.FileFilter{{DisplayName:"Playlists M3U",Pattern:"*.m3u;*.m3u8;*.txt"}}})}
func(a *App)GetDashboard()(database.Dashboard,error){if a.store==nil{return database.Dashboard{},fmt.Errorf("banco de dados não inicializado")};return a.store.Dashboard(a.dbPath)}
func(a *App)StartImport(path string)(int64,error){
 if a.store==nil{return 0,fmt.Errorf("banco de dados não inicializado")};if strings.TrimSpace(path)==""{return 0,fmt.Errorf("selecione um arquivo primeiro")}
 if e:=importer.ValidatePlaylist(path);e!=nil{return 0,e}
 a.importMu.Lock();if a.importing{a.importMu.Unlock();return 0,fmt.Errorf("já existe uma importação em andamento")};a.importing=true;a.importMu.Unlock()
 info,e:=os.Stat(path);if e!=nil{a.importMu.Lock();a.importing=false;a.importMu.Unlock();return 0,e}
 res,e:=a.store.DB.Exec("INSERT INTO playlists(name,source_path,file_size) VALUES(?,?,?)",filepath.Base(path),path,info.Size());if e!=nil{a.importMu.Lock();a.importing=false;a.importMu.Unlock();return 0,e};playlistID,_:=res.LastInsertId()
 job,e:=a.store.DB.Exec("INSERT INTO import_jobs(playlist_id,source_path,status) VALUES(?,?,'running')",playlistID,path);if e!=nil{a.store.DB.Exec("DELETE FROM playlists WHERE id=?",playlistID);a.importMu.Lock();a.importing=false;a.importMu.Unlock();return 0,e};jobID,_:=job.LastInsertId()
 go a.runImport(path,playlistID,jobID,info.Size());return jobID,nil
}
func(a *App)runImport(path string,playlistID,jobID,fileSize int64){
 defer func(){a.importMu.Lock();a.importing=false;a.importMu.Unlock()}()
 imported,err:=importer.ParseFile(path,500,func(batch []importer.Stream)error{
 tx,e:=a.store.DB.Begin();if e!=nil{return e};stmt,e:=tx.Prepare("INSERT INTO streams(playlist_id,position,name,url,group_title,tvg_id,tvg_name,tvg_logo,duration,raw_extinf,extra_tags) VALUES(?,?,?,?,?,?,?,?,?,?,?)");if e!=nil{tx.Rollback();return e}
 for _,s:=range batch{if _,e=stmt.Exec(playlistID,s.Position,s.Name,s.URL,s.GroupTitle,s.TVGID,s.TVGName,s.TVGLogo,s.Duration,s.RawExtinf,s.ExtraTags);e!=nil{stmt.Close();tx.Rollback();return e}}
 stmt.Close();if e=tx.Commit();e!=nil{return e};_,e=a.store.DB.Exec("UPDATE playlists SET stream_count=(SELECT COUNT(*) FROM streams WHERE playlist_id=?) WHERE id=?",playlistID,playlistID);return e
 },func(p importer.Progress){runtime.EventsEmit(a.ctx,"import:progress",map[string]interface{}{"jobId":jobID,"processedBytes":p.ProcessedBytes,"totalBytes":p.TotalBytes,"streams":p.Streams,"percent":percent(p.ProcessedBytes,p.TotalBytes)})})
 status:="completed";message:="";if err!=nil{status="failed";message=err.Error()}
 a.store.DB.Exec("UPDATE import_jobs SET status=?,processed_bytes=?,imported_streams=?,error=?,updated_at=CURRENT_TIMESTAMP WHERE id=?",status,fileSize,imported,message,jobID)
 runtime.EventsEmit(a.ctx,"import:finished",map[string]interface{}{"jobId":jobID,"status":status,"streams":imported,"error":message})
}
func percent(done,total int64)float64{if total<=0{return 0};p:=float64(done)*100/float64(total);if p>100{return 100};return p}

func(a *App)GetPlaylists()([]database.Playlist,error){if a.store==nil{return nil,fmt.Errorf("banco de dados não inicializado")};return a.store.Playlists()}
func(a *App)GetCategories(playlistID int64)([]database.Category,error){if a.store==nil{return nil,fmt.Errorf("banco de dados não inicializado")};return a.store.Categories(playlistID)}
func(a *App)GetStreams(playlistID int64,category,search string,limit,offset int)(database.StreamPage,error){if a.store==nil{return database.StreamPage{},fmt.Errorf("banco de dados não inicializado")};return a.store.Streams(playlistID,category,search,limit,offset)}
