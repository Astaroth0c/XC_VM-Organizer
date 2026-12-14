package main

import (
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "time"
 "os"
 "path/filepath"
 "strings"
 "sort"
 "sync"
 "xcvm-organizer/internal/database"
 playlistcompare "xcvm-organizer/internal/compare"
 "xcvm-organizer/internal/catalog"
 "xcvm-organizer/internal/diagnostics"
 "xcvm-organizer/internal/editor"
 "xcvm-organizer/internal/evolution"
 "xcvm-organizer/internal/epg"
 "xcvm-organizer/internal/importer"
 "xcvm-organizer/internal/workflow"
 "github.com/wailsapp/wails/v2/pkg/runtime"
)
type App struct { ctx context.Context; store *database.Store; dbPath string; importMu sync.Mutex; importing bool; validationMu sync.Mutex; validationCancel context.CancelFunc; validating bool }
func NewApp()*App{return &App{}}
func(a *App)startup(ctx context.Context){a.ctx=ctx;s,p,e:=database.Open();if e!=nil{runtime.LogError(ctx,"SQLite: "+e.Error());return};a.store=s;a.dbPath=p;if e=evolution.Init(s.DB);e!=nil{runtime.LogError(ctx,"Evolução SQLite: "+e.Error());return};if e=catalog.Init(s.DB);e!=nil{runtime.LogError(ctx,"Catálogo SQLite: "+e.Error());return};runtime.LogInfo(ctx,"Banco local: "+p);go a.autoRefreshLoop()}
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
 evolution.MarkImportResult(a.store.DB,playlistID,err==nil,message)
 if strings.Contains(filepath.ToSlash(path),"/remote-cache/"){_ = os.Remove(path)}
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
type PackageExportResult struct { Path string `json:"path"`; Parts int `json:"parts"` }
func(a *App)ExportPackages(playlistID int64)(PackageExportResult,error){
 if a.store==nil{return PackageExportResult{},fmt.Errorf("banco de dados não inicializado")}
 dest,err:=runtime.SaveFileDialog(a.ctx,runtime.SaveDialogOptions{Title:"Salvar pacotes M3U/M3U Plus",DefaultFilename:"xcvm-pacotes.zip",Filters:[]runtime.FileFilter{{DisplayName:"Arquivo ZIP",Pattern:"*.zip"}}})
 if err!=nil||dest==""{return PackageExportResult{},err}
 count,err:=workflow.ExportPackages(context.Background(),a.store.DB,playlistID,dest,10*1024*1024);if err!=nil{return PackageExportResult{},err}
 if _,trackErr:=a.store.DB.Exec("INSERT INTO package_exports(playlist_id,package_count,format,manifest) VALUES(?,?,?,?)",playlistID,count,"M3U + M3U Plus",filepath.Base(dest));trackErr!=nil{runtime.LogWarning(a.ctx,"Pacote exportado, mas não foi possível registrar o histórico: "+trackErr.Error())}
 return PackageExportResult{Path:dest,Parts:count},nil
}
func(a *App)GetValidationSummary(playlistID int64)(map[string]int64,error){
 if a.store==nil{return nil,fmt.Errorf("banco de dados não inicializado")}
 out:=map[string]int64{"active":0,"inactive":0,"indeterminate":0,"unchecked":0}
 rows,err:=a.store.DB.Query("SELECT status,COUNT(*) FROM validation_results vr JOIN streams s ON s.id=vr.stream_id WHERE s.playlist_id=? GROUP BY status",playlistID);if err!=nil{return nil,err};defer rows.Close()
 for rows.Next(){var status string;var n int64;if err=rows.Scan(&status,&n);err!=nil{return nil,err};switch status{case "ACTIVE":out["active"]=n;case "INACTIVE":out["inactive"]=n;default:out["indeterminate"]+=n}}
 if err=rows.Err();err!=nil{return nil,err};if err=rows.Close();err!=nil{return nil,err}
 var total int64;if err=a.store.DB.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=?",playlistID).Scan(&total);err!=nil{return nil,err};out["unchecked"]=total-out["active"]-out["inactive"]-out["indeterminate"];return out,nil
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
 if err:=a.automaticBackup();err!=nil{return 0,fmt.Errorf("backup automático falhou; alteração não aplicada: %w",err)}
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
 if err:=a.automaticBackup();err!=nil{return 0,fmt.Errorf("backup automático falhou; atualização não aplicada: %w",err)}
 return playlistcompare.ApplySelected(a.ctx,a.store.DB,baseID,candidateID,changes)
}
func(a *App)UndoLastPlaylistUpdate(playlistID int64)error{
 if a.store==nil{return fmt.Errorf("banco de dados não inicializado")}
 return playlistcompare.UndoLastApply(a.ctx,a.store.DB,playlistID)
}


// Remote source manager
func(a *App)AddRemoteSource(name,rawURL string)(int64,error){if a.store==nil{return 0,fmt.Errorf("banco não inicializado")};return evolution.AddRemoteSource(a.store.DB,name,rawURL)}
func(a *App)GetRemoteSources()([]evolution.RemoteSource,error){if a.store==nil{return nil,fmt.Errorf("banco não inicializado")};return evolution.ListRemoteSources(a.store.DB)}
func(a *App)DeleteRemoteSource(id int64)error{if a.store==nil{return fmt.Errorf("banco não inicializado")};return evolution.DeleteRemoteSource(a.store.DB,id)}
func(a *App)RefreshRemoteSource(id int64)(int64,error){
 if a.store==nil{return 0,fmt.Errorf("banco não inicializado")}
 a.importMu.Lock();busy:=a.importing;a.importMu.Unlock();if busy{return 0,fmt.Errorf("já existe uma importação em andamento")}
 rawURL,err:=evolution.RemoteSourceURL(a.store.DB,id);if err!=nil{return 0,err}
 if err=evolution.ValidateRemoteURL(rawURL);err!=nil{return 0,err}
 req,err:=http.NewRequestWithContext(a.ctx,http.MethodGet,rawURL,nil);if err!=nil{return 0,err}
 req.Header.Set("User-Agent","XC_VM-Organizer/1.0");client:=&http.Client{Timeout:45*time.Second}
 resp,err:=client.Do(req);if err!=nil{evolution.MarkSource(a.store.DB,id,"FALHOU","Falha de rede ou timeout");return 0,fmt.Errorf("falha de rede ou timeout ao acessar a fonte; detalhes de acesso foram ocultados")}
 defer resp.Body.Close()
 if resp.StatusCode<200||resp.StatusCode>=300{evolution.MarkSource(a.store.DB,id,"FALHOU",fmt.Sprintf("HTTP %d",resp.StatusCode));return 0,fmt.Errorf("a fonte respondeu HTTP %d",resp.StatusCode)}
 base,err:=os.UserConfigDir();if err!=nil{return 0,err};dir:=filepath.Join(base,"XC_VM Organizer","remote-cache");if err=os.MkdirAll(dir,0755);err!=nil{return 0,err}
 tmp,err:=os.CreateTemp(dir,"source-*.m3u");if err!=nil{return 0,err}
 path:=tmp.Name();written,copyErr:=io.Copy(tmp,io.LimitReader(resp.Body,100*1024*1024+1));closeErr:=tmp.Close()
 if copyErr!=nil{os.Remove(path);return 0,copyErr};if closeErr!=nil{os.Remove(path);return 0,closeErr}
 if written>100*1024*1024{os.Remove(path);evolution.MarkSource(a.store.DB,id,"FALHOU","Arquivo excede o limite de 100 MiB");return 0,fmt.Errorf("a fonte excede o limite de 100 MiB")}
 if err=importer.ValidatePlaylist(path);err!=nil{os.Remove(path);evolution.MarkSource(a.store.DB,id,"FALHOU","Resposta não é uma playlist M3U válida");return 0,err}
 jobID,err:=a.StartImport(path);if err!=nil{os.Remove(path);if !strings.Contains(strings.ToLower(err.Error()),"importação em andamento"){evolution.MarkSource(a.store.DB,id,"FALHOU","Não foi possível iniciar a importação")};return 0,err}
 var playlistID int64
 if err=a.store.DB.QueryRow("SELECT playlist_id FROM import_jobs WHERE id=?",jobID).Scan(&playlistID);err!=nil{return 0,err}
 if err=evolution.LinkRevision(a.store.DB,id,playlistID);err!=nil{return 0,err}
 var status,detail string
 if err=a.store.DB.QueryRow("SELECT status,error FROM import_jobs WHERE id=?",jobID).Scan(&status,&detail);err==nil&&status!="running"{evolution.MarkImportResult(a.store.DB,playlistID,status=="completed",detail)}
 return jobID,nil
}

// Composer, duplicate review, rules and monitoring
type PlaylistCollectionResult struct { PlaylistID int64 `json:"playlistId"`; Count int `json:"count"` }
func(a *App)CreatePlaylistCollection(name string,streamIDs []int64)(PlaylistCollectionResult,error){
 if a.store==nil{return PlaylistCollectionResult{},fmt.Errorf("banco não inicializado")}
 id,count,err:=evolution.CreateCollection(a.store.DB,name,streamIDs)
 if err!=nil{return PlaylistCollectionResult{},err}
 return PlaylistCollectionResult{PlaylistID:id,Count:count},nil
}
func(a *App)FindDuplicateStreams(playlistID int64)([]evolution.DuplicateGroup,error){if a.store==nil{return nil,fmt.Errorf("banco não inicializado")};return evolution.FindDuplicates(a.store.DB,playlistID)}
func(a *App)SaveOrganizerRule(name,field,matchType,pattern,replacement string,enabled bool)(int64,error){if a.store==nil{return 0,fmt.Errorf("banco não inicializado")};return evolution.SaveRule(a.store.DB,evolution.Rule{Name:name,Field:field,MatchType:matchType,Pattern:pattern,Replacement:replacement,Enabled:enabled})}
func(a *App)GetOrganizerRules()([]evolution.Rule,error){if a.store==nil{return nil,fmt.Errorf("banco não inicializado")};return evolution.ListRules(a.store.DB)}
func(a *App)DeleteOrganizerRule(id int64)error{if a.store==nil{return fmt.Errorf("banco não inicializado")};return evolution.DeleteRule(a.store.DB,id)}
func(a *App)PreviewOrganizerRule(playlistID,ruleID int64)(evolution.RulePreview,error){if a.store==nil{return evolution.RulePreview{},fmt.Errorf("banco não inicializado")};return evolution.PreviewRule(a.store.DB,playlistID,ruleID)}
func(a *App)ApplyOrganizerRule(playlistID,ruleID int64)(int,error){
 if a.store==nil{return 0,fmt.Errorf("banco não inicializado")}
 var field,matchType,pattern,replacement string;var enabled int
 if err:=a.store.DB.QueryRow("SELECT field,match_type,pattern,replacement,enabled FROM organizer_rules WHERE id=?",ruleID).Scan(&field,&matchType,&pattern,&replacement,&enabled);err!=nil{return 0,err}
 if enabled!=1{return 0,fmt.Errorf("esta regra está desativada")}
 if field=="category"{field="group_title"}
 if err:=a.automaticBackup();err!=nil{return 0,fmt.Errorf("backup automático falhou; regra não aplicada: %w",err)}
 return editor.ApplyTransform(a.ctx,a.store.DB,playlistID,field,matchType,pattern,replacement)
}
func(a *App)GetMonitoringSummary(playlistID int64)(map[string]int64,error){if a.store==nil{return nil,fmt.Errorf("banco não inicializado")};return evolution.MonitoringSummary(a.store.DB,playlistID)}

// Database backup and restore
func(a *App)CreateDatabaseBackup()(string,error){
 if a.store==nil{return "",fmt.Errorf("banco não inicializado")}
 dest,err:=runtime.SaveFileDialog(a.ctx,runtime.SaveDialogOptions{Title:"Salvar backup do XC_VM Organizer",DefaultFilename:"xcvm-backup-"+time.Now().Format("20060102-150405.000000000")+".db",Filters:[]runtime.FileFilter{{DisplayName:"Backup SQLite",Pattern:"*.db"}}})
 if err!=nil||dest==""{return "",err}
 if _,err=os.Stat(dest);err==nil{return "",fmt.Errorf("já existe um arquivo nesse caminho; escolha outro nome")}
 if _,err=a.store.DB.Exec("PRAGMA wal_checkpoint(FULL)");err!=nil{return "",err}
 escaped:=strings.ReplaceAll(dest,"'","''")
 if _,err=a.store.DB.Exec("VACUUM INTO '"+escaped+"'");err!=nil{return "",err}
 return dest,nil
}
func(a *App)RestoreDatabaseBackup()error{
 if a.store==nil{return fmt.Errorf("banco não inicializado")}
 source,err:=runtime.OpenFileDialog(a.ctx,runtime.OpenDialogOptions{Title:"Selecionar backup para restauração",Filters:[]runtime.FileFilter{{DisplayName:"Backup SQLite",Pattern:"*.db"}}})
 if err!=nil||source==""{return err}
 if filepath.Clean(source)==filepath.Clean(a.dbPath){return fmt.Errorf("o arquivo selecionado é o próprio banco em uso")}
 temp:=a.dbPath+".restore";if err=os.Remove(temp);err!=nil&&!os.IsNotExist(err){return err}
 in,err:=os.Open(source);if err!=nil{return err};out,err:=os.Create(temp);if err!=nil{in.Close();return err}
 _,copyErr:=io.Copy(out,in);closeIn:=in.Close();closeOut:=out.Close();if copyErr!=nil{return copyErr};if closeIn!=nil{return closeIn};if closeOut!=nil{return closeOut}
 old:=a.dbPath+".pre-restore";_ = os.Remove(old)
 if _,err=a.store.DB.Exec("PRAGMA wal_checkpoint(FULL)");err!=nil{os.Remove(temp);return err}
 if err=a.store.DB.Close();err!=nil{os.Remove(temp);return err}
 _ = os.Remove(a.dbPath+"-wal");_ = os.Remove(a.dbPath+"-shm")
 if err=os.Rename(a.dbPath,old);err!=nil{a.store,_,_=database.Open();os.Remove(temp);return err}
 if err=os.Rename(temp,a.dbPath);err!=nil{_ = os.Rename(old,a.dbPath);a.store,_,_=database.Open();return err}
 s,p,err:=database.Open();if err!=nil{_ = os.Remove(a.dbPath);_ = os.Rename(old,a.dbPath);a.store,_,_=database.Open();return err}
 if err=evolution.Init(s.DB);err!=nil{
  s.DB.Close();_ = os.Remove(a.dbPath);_ = os.Rename(old,a.dbPath)
  a.store,_,_=database.Open();if a.store!=nil{_ = evolution.Init(a.store.DB)}
  return err
 }
 a.store=s;a.dbPath=p
 return nil
}


type EPGSummary struct {
 Channels int64 `json:"channels"`
 Programmes int64 `json:"programmes"`
 Matched int64 `json:"matched"`
 Unmatched int64 `json:"unmatched"`
}
func(a *App)ImportXMLTV()(EPGSummary,error){
 if a.store==nil{return EPGSummary{},fmt.Errorf("banco não inicializado")}
 path,err:=runtime.OpenFileDialog(a.ctx,runtime.OpenDialogOptions{Title:"Importar guia XMLTV",Filters:[]runtime.FileFilter{{DisplayName:"Guia XMLTV",Pattern:"*.xml;*.xmltv"}}})
 if err!=nil||path==""{return EPGSummary{},err}
 info,err:=os.Stat(path);if err!=nil{return EPGSummary{},err};if info.Size()>512*1024*1024{return EPGSummary{},fmt.Errorf("arquivo XMLTV excede o limite de 512 MiB")}
 file,err:=os.Open(path);if err!=nil{return EPGSummary{},err};defer file.Close()
 tx,err:=a.store.DB.Begin();if err!=nil{return EPGSummary{},err};defer tx.Rollback()
 for _,q:=range []string{
  "CREATE TEMP TABLE IF NOT EXISTS stage_epg_channels(id TEXT PRIMARY KEY,name TEXT NOT NULL,icon TEXT NOT NULL)",
  "CREATE TEMP TABLE IF NOT EXISTS stage_epg_programmes(channel_id TEXT NOT NULL,start_time TEXT NOT NULL,stop_time TEXT NOT NULL,title TEXT NOT NULL,description TEXT NOT NULL)",
  "DELETE FROM stage_epg_channels","DELETE FROM stage_epg_programmes",
 }{if _,err=tx.Exec(q);err!=nil{return EPGSummary{},err}}
 chStmt,err:=tx.Prepare("INSERT OR REPLACE INTO stage_epg_channels(id,name,icon) VALUES(?,?,?)");if err!=nil{return EPGSummary{},err};defer chStmt.Close()
 prStmt,err:=tx.Prepare("INSERT INTO stage_epg_programmes(channel_id,start_time,stop_time,title,description) VALUES(?,?,?,?,?)");if err!=nil{return EPGSummary{},err};defer prStmt.Close()
 channels,programmes,err:=epg.Parse(file,func(c epg.Channel)error{_,e:=chStmt.Exec(c.ID,c.Name,c.Icon);return e},func(p epg.Programme)error{_,e:=prStmt.Exec(p.ChannelID,p.Start,p.Stop,p.Title,p.Description);return e})
 if err!=nil{return EPGSummary{},err}
 for _,q:=range []string{"DELETE FROM epg_programmes","DELETE FROM epg_channels","INSERT INTO epg_channels(id,name,icon) SELECT id,name,icon FROM stage_epg_channels","INSERT INTO epg_programmes(channel_id,start_time,stop_time,title,description) SELECT channel_id,start_time,stop_time,title,description FROM stage_epg_programmes"}{if _,err=tx.Exec(q);err!=nil{return EPGSummary{},err}}
 if err=tx.Commit();err!=nil{return EPGSummary{},err}
 return EPGSummary{Channels:channels,Programmes:programmes},nil
}

type EPGChannelRow struct {
 ID string `json:"id"`
 Name string `json:"name"`
 Icon string `json:"icon"`
 Programmes int64 `json:"programmes"`
 Matched bool `json:"matched"`
}
func(a *App)GetEPGChannels(playlistID int64)([]EPGChannelRow,error){
 if a.store==nil{return nil,fmt.Errorf("banco não inicializado")}
 rows,err:=a.store.DB.Query(`SELECT c.id,c.name,c.icon,COUNT(DISTINCT p.id),COUNT(DISTINCT s.id)>0 FROM epg_channels c LEFT JOIN epg_programmes p ON p.channel_id=c.id LEFT JOIN streams s ON s.tvg_id=c.id AND s.playlist_id=? GROUP BY c.id,c.name,c.icon ORDER BY c.name COLLATE NOCASE,c.id LIMIT 200`,playlistID)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]EPGChannelRow{}
 for rows.Next(){var x EPGChannelRow;if err=rows.Scan(&x.ID,&x.Name,&x.Icon,&x.Programmes,&x.Matched);err!=nil{return nil,err};out=append(out,x)}
 return out,rows.Err()
}

func(a *App)GetEPGSummary(playlistID int64)(EPGSummary,error){
 if a.store==nil{return EPGSummary{},fmt.Errorf("banco não inicializado")}
 var out EPGSummary
 if err:=a.store.DB.QueryRow("SELECT COUNT(*) FROM epg_channels").Scan(&out.Channels);err!=nil{return out,err}
 if err:=a.store.DB.QueryRow("SELECT COUNT(*) FROM epg_programmes").Scan(&out.Programmes);err!=nil{return out,err}
 if playlistID>0{
  if err:=a.store.DB.QueryRow("SELECT COUNT(DISTINCT s.id) FROM streams s JOIN epg_channels c ON c.id=s.tvg_id WHERE s.playlist_id=? AND s.tvg_id<>''",playlistID).Scan(&out.Matched);err!=nil{return out,err}
  if err:=a.store.DB.QueryRow("SELECT COUNT(*) FROM streams s WHERE s.playlist_id=? AND s.tvg_id<>'' AND NOT EXISTS(SELECT 1 FROM epg_channels c WHERE c.id=s.tvg_id)",playlistID).Scan(&out.Unmatched);err!=nil{return out,err}
 }
 return out,nil
}

func(a *App)GetSourceRevisions(sourceID int64)([]evolution.SourceRevision,error){if a.store==nil{return nil,fmt.Errorf("banco não inicializado")};return evolution.SourceRevisions(a.store.DB,sourceID)}
func(a *App)SetDuplicateCanonical(kind,key string,streamID int64)error{if a.store==nil{return fmt.Errorf("banco não inicializado")};return evolution.SetDuplicateCanonical(a.store.DB,kind,key,streamID)}
func(a *App)GetDuplicateCanonical(kind,key string)(int64,error){if a.store==nil{return 0,fmt.Errorf("banco não inicializado")};return evolution.GetDuplicateCanonical(a.store.DB,kind,key)}

func(a *App)SetRemoteAutoUpdate(id int64,enabled bool)error{if a.store==nil{return fmt.Errorf("banco não inicializado")};return evolution.SetRemoteAutoUpdate(a.store.DB,id,enabled)}
func(a *App)autoRefreshLoop(){
 ticker:=time.NewTicker(30*time.Minute);defer ticker.Stop()
 for{select{case <-a.ctx.Done():return;case <-ticker.C:
  if a.store==nil{continue};ids,err:=evolution.AutoUpdateCandidates(a.store.DB);if err!=nil{runtime.LogError(a.ctx,"Autoatualização: "+err.Error());continue}
  for _,id:=range ids{if a.ctx.Err()!=nil{return};if _,err=a.RefreshRemoteSource(id);err!=nil{runtime.LogWarning(a.ctx,"Fonte remota "+fmt.Sprint(id)+": "+err.Error())}}
 }}
}

func(a *App)automaticBackup()error{
 if a.store==nil{return fmt.Errorf("banco não inicializado")}
 dir:=filepath.Join(filepath.Dir(a.dbPath),"backups");if err:=os.MkdirAll(dir,0755);err!=nil{return err}
 name:="auto-"+time.Now().Format("20060102-150405")+".db";dest:=filepath.Join(dir,name)
 if _,err:=a.store.DB.Exec("PRAGMA wal_checkpoint(FULL)");err!=nil{return err}
 escaped:=strings.ReplaceAll(dest,"'","''")
 if _,err:=a.store.DB.Exec("VACUUM INTO '"+escaped+"'");err!=nil{return err}
 entries,err:=os.ReadDir(dir);if err!=nil{return err}
 type backupFile struct{name string;modified time.Time}
 files:=[]backupFile{}
 for _,entry:=range entries{if entry.IsDir()||!strings.HasPrefix(entry.Name(),"auto-")||!strings.HasSuffix(entry.Name(),".db"){continue};info,e:=entry.Info();if e==nil{files=append(files,backupFile{entry.Name(),info.ModTime()})}}
 sort.Slice(files,func(i,j int)bool{return files[i].modified.After(files[j].modified)})
 for i:=10;i<len(files);i++{_ = os.Remove(filepath.Join(dir,files[i].name))}
 return nil
}


// Intelligent channel catalog. Analysis is read-only; only explicit canonical choices are persisted.
func(a *App)GetCatalogInsights(playlistID int64)(catalog.Report,error){
 if a.store==nil{return catalog.Report{},fmt.Errorf("banco não inicializado")}
 return catalog.Analyze(a.store.DB,playlistID,100)
}
func(a *App)SaveCatalogCanonicalChoice(playlistID int64,key string,streamID int64)error{
 if a.store==nil{return fmt.Errorf("banco não inicializado")}
 return catalog.SaveDecision(a.store.DB,playlistID,key,streamID)
}
func(a *App)DeleteCatalogCanonicalChoice(playlistID int64,key string)error{
 if a.store==nil{return fmt.Errorf("banco não inicializado")}
 return catalog.DeleteDecision(a.store.DB,playlistID,key)
}



func(a *App)GetGlobalCatalogInsights(limit int)(catalog.GlobalReport,error){
 if a.store==nil{return catalog.GlobalReport{},fmt.Errorf("banco não inicializado")}
 return catalog.AnalyzeGlobal(a.store.DB,limit)
}

func(a *App)GetEPGSchedule(playlistID int64)([]epg.ScheduleEntry,error){
 if a.store==nil{return nil,fmt.Errorf("banco não inicializado")}
 return epg.Upcoming(a.store.DB,playlistID,time.Now(),100)
}

func(a *App)SavePanelConnection(c database.PanelConnection)error{
 if a.store==nil{return fmt.Errorf("banco não inicializado")}
 return a.store.SavePanelConnection(c)
}
func(a *App)GetPanelConnections()([]database.PanelConnection,error){
 if a.store==nil{return nil,fmt.Errorf("banco não inicializado")}
 return a.store.PanelConnections()
}
func(a *App)GetPanelPublications(playlistID int64)([]database.PanelPublication,error){
 if a.store==nil{return nil,fmt.Errorf("banco não inicializado")}
 return a.store.PanelPublications(playlistID)
}
