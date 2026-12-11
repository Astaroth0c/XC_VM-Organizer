package main

import (
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "xcvm-organizer/internal/database"
 playlistcompare "xcvm-organizer/internal/compare"
 "xcvm-organizer/internal/diagnostics"
 "xcvm-organizer/internal/editor"
 "xcvm-organizer/internal/importer"
 "xcvm-organizer/internal/workflow"
 "github.com/wailsapp/wails/v2/pkg/runtime"
)
type App struct { ctx context.Context; store *database.Store; dbPath string; importMu sync.Mutex; importing bool; validationMu sync.Mutex; validationCancel context.CancelFunc; validating bool }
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

func(a *App)StartValidation(playlistID int64)error{
 if a.store==nil{return fmt.Errorf("banco de dados não inicializado")}
 a.validationMu.Lock()
 if a.validating { a.validationMu.Unlock(); return fmt.Errorf("já existe uma validação em andamento") }
 ctx,cancel:=context.WithCancel(a.ctx); a.validationCancel=cancel; a.validating=true; a.validationMu.Unlock()
 go func(){
  defer func(){a.validationMu.Lock();a.validationCancel=nil;a.validating=false;a.validationMu.Unlock();cancel()}()
  sum,err:=workflow.Validate(ctx,a.store.DB,playlistID,func(s workflow.ValidationSummary){runtime.EventsEmit(a.ctx,"validation:progress",s)})
  payload:=map[string]interface{}{"summary":sum}
  if errors.Is(err,context.Canceled){payload["canceled"]=true}else if err!=nil{payload["error"]=err.Error()}
  runtime.EventsEmit(a.ctx,"validation:finished",payload)
 }()
 return nil
}
func(a *App)StopValidation()error{
 a.validationMu.Lock(); defer a.validationMu.Unlock()
 if !a.validating||a.validationCancel==nil{return fmt.Errorf("não existe validação em andamento")}
 a.validationCancel(); return nil
}
func(a *App)ExportPackages(playlistID int64)(string,int,error){
 if a.store==nil{return "",0,fmt.Errorf("banco de dados não inicializado")}
 dest,err:=runtime.SaveFileDialog(a.ctx,runtime.SaveDialogOptions{Title:"Salvar pacotes M3U/M3U Plus",DefaultFilename:"xcvm-pacotes.zip",Filters:[]runtime.FileFilter{{DisplayName:"Arquivo ZIP",Pattern:"*.zip"}}})
 if err!=nil||dest==""{return "",0,err}
 count,err:=workflow.ExportPackages(context.Background(),a.store.DB,playlistID,dest,10*1024*1024);if err!=nil{return "",0,err}
 return dest,count,nil
}
func(a *App)GetValidationSummary(playlistID int64)(map[string]int64,error){
 if a.store==nil{return nil,fmt.Errorf("banco de dados não inicializado")}
 out:=map[string]int64{"active":0,"inactive":0,"indeterminate":0,"unchecked":0}
 rows,err:=a.store.DB.Query("SELECT status,COUNT(*) FROM validation_results vr JOIN streams s ON s.id=vr.stream_id WHERE s.playlist_id=? GROUP BY status",playlistID);if err!=nil{return nil,err};defer rows.Close()
 for rows.Next(){var status string;var n int64;if err=rows.Scan(&status,&n);err!=nil{return nil,err};switch status{case "ACTIVE":out["active"]=n;case "INACTIVE":out["inactive"]=n;default:out["indeterminate"]+=n}}
 var total int64;if err=a.store.DB.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=?",playlistID).Scan(&total);err!=nil{return nil,err};out["unchecked"]=total-out["active"]-out["inactive"]-out["indeterminate"];return out,rows.Err()
}

// GetPlaylistDiagnostics inspects a playlist without modifying its records.
func(a *App)GetPlaylistDiagnostics(playlistID int64)(diagnostics.Report,error){
 if a.store==nil{return diagnostics.Report{},fmt.Errorf("banco de dados não inicializado")}
 return diagnostics.Analyze(a.ctx,a.store.DB,playlistID)
}

func(a *App)UpdateStream(playlistID,streamID int64,name,category,tvgID,tvgName,tvgLogo string)error{
 if a.store==nil{return fmt.Errorf("banco de dados não inicializado")}
 return editor.UpdateStream(a.ctx,a.store.DB,playlistID,streamID,editor.StreamPatch{Name:name,Category:category,TVGID:tvgID,TVGName:tvgName,TVGLogo:tvgLogo})
}
func(a *App)BulkSetCategory(playlistID int64,streamIDs []int64,category string)(int,error){
 if a.store==nil{return 0,fmt.Errorf("banco de dados não inicializado")}
 return editor.BulkSetCategory(a.ctx,a.store.DB,playlistID,streamIDs,category)
}
func(a *App)UndoLastStreamOperation(playlistID int64)error{
 if a.store==nil{return fmt.Errorf("banco de dados não inicializado")}
 return editor.UndoLastOperation(a.ctx,a.store.DB,playlistID)
}

// ComparePlaylists compares two imported revisions without modifying either playlist.
func(a *App)ComparePlaylists(baseID,candidateID int64)(playlistcompare.Report,error){
 if a.store==nil{return playlistcompare.Report{},fmt.Errorf("banco de dados não inicializado")}
 return playlistcompare.Compare(a.ctx,a.store.DB,baseID,candidateID)
}

func(a *App)ApplyPlaylistChanges(baseID,candidateID int64,changesJSON string)(int,error){
 if a.store==nil{return 0,fmt.Errorf("banco de dados não inicializado")}
 var changes []playlistcompare.Change
 if err:=json.Unmarshal([]byte(changesJSON),&changes);err!=nil{return 0,fmt.Errorf("lista de alterações inválida: %w",err)}
 return playlistcompare.ApplySelected(a.ctx,a.store.DB,baseID,candidateID,changes)
}
func(a *App)UndoLastPlaylistUpdate(playlistID int64)error{
 if a.store==nil{return fmt.Errorf("banco de dados não inicializado")}
 return playlistcompare.UndoLastApply(a.ctx,a.store.DB,playlistID)
}
