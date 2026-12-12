package workflow

import (
 "archive/zip"
 "context"
 "database/sql"
 "encoding/json"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "time"
 "xcvm-organizer/internal/streamcheck"
)

type ValidationSummary struct{Total int `json:"total"`;Done int `json:"done"`;Active int `json:"active"`;Inactive int `json:"inactive"`;Indeterminate int `json:"indeterminate"`}
type validationItem struct{id int64; url string}
func Validate(ctx context.Context, db *sql.DB, playlistID int64, progress func(ValidationSummary)) (ValidationSummary, error) {
 var pending int
 if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM streams s WHERE s.playlist_id=? AND NOT EXISTS (SELECT 1 FROM validation_results v WHERE v.stream_id=s.id)`, playlistID).Scan(&pending); err != nil { return ValidationSummary{}, err }
 sum := ValidationSummary{Total: pending}
 const batchSize = 500
 const workerCount = 20
 var lastID int64
 for {
  if err := ctx.Err(); err != nil { return sum, err }
  rows, err := db.QueryContext(ctx, `SELECT s.id,s.url FROM streams s WHERE s.playlist_id=? AND s.id>? AND NOT EXISTS (SELECT 1 FROM validation_results v WHERE v.stream_id=s.id) ORDER BY s.id LIMIT ?`, playlistID, lastID, batchSize)
  if err != nil { return sum, err }
  items := make([]validationItem, 0, batchSize)
  for rows.Next() { var item validationItem; if err = rows.Scan(&item.id, &item.url); err != nil { rows.Close(); return sum, err }; items = append(items, item) }
  err = rows.Err(); rows.Close(); if err != nil { return sum, err }; if len(items) == 0 { break }; lastID = items[len(items)-1].id
  type checked struct { item validationItem; status string; code int; detail string }
  results := make(chan checked, len(items)); sem := make(chan struct{}, workerCount); var wg sync.WaitGroup
  client := streamcheck.DefaultClient()
  for _, item := range items {
   if ctx.Err() != nil { break }
   sem <- struct{}{}; wg.Add(1)
   go func(x validationItem) { defer wg.Done(); defer func(){ <-sem }(); checkedResult := streamcheck.Check(ctx, client, x.url); if ctx.Err()==nil { results <- checked{item:x,status:checkedResult.Status,code:checkedResult.Code,detail:checkedResult.Detail} } }(item)
  }
  wg.Wait(); close(results)
  tx, err := db.Begin(); if err != nil { return sum, err }
  stmt, err := tx.Prepare(`INSERT INTO validation_results(stream_id,status,http_status,detail,checked_at) VALUES(?,?,?,?,CURRENT_TIMESTAMP) ON CONFLICT(stream_id) DO UPDATE SET status=excluded.status,http_status=excluded.http_status,detail=excluded.detail,checked_at=CURRENT_TIMESTAMP`)
  if err != nil { tx.Rollback(); return sum, err }
  for r := range results {
   if _, err = stmt.Exec(r.item.id,r.status,r.code,r.detail); err != nil { stmt.Close(); tx.Rollback(); return sum, err }
   sum.Done++; switch r.status { case "ACTIVE": sum.Active++; case "INACTIVE": sum.Inactive++; default: sum.Indeterminate++ }
  }
  stmt.Close(); if err = tx.Commit(); err != nil { return sum, err }
  if progress != nil { progress(sum) }
  if ctx.Err() != nil { return sum, ctx.Err() }
 }
 return sum, nil
}
type manifestPackage struct{Category string `json:"category"`;Part int `json:"part"`;Entries int `json:"entries"`;Bytes int `json:"bytes"`;File string `json:"file"`}
type Manifest struct{PlaylistID int64 `json:"playlistId"`;GeneratedAt string `json:"generatedAt"`;MaxBytes int `json:"maxBytes"`;Formats []string `json:"formats"`;Packages []manifestPackage `json:"packages"`}
type streamRow struct{name,url,group,extinf,tags string}
func ExportPackages(ctx context.Context, db *sql.DB, playlistID int64, dest string, maxBytes int64) (int,error) { return ExportPackagesProfile(ctx,db,playlistID,dest,maxBytes,"complete") }

func ExportPackagesProfile(ctx context.Context, db *sql.DB, playlistID int64, dest string, maxBytes int64, profile string) (int,error) {
 if maxBytes<=0 { maxBytes=10*1024*1024 }
 if maxBytes>10*1024*1024 { return 0,fmt.Errorf("limite máximo permitido: 10 MiB") }
 if filepath.Ext(dest)=="" { dest+=".zip" }
 if profile!="complete"&&profile!="light"&&profile!="active"&&profile!="category"{return 0,fmt.Errorf("perfil de exportação inválido")}
 query:="SELECT name,url,group_title,raw_extinf,extra_tags FROM streams WHERE playlist_id=?"
 if profile=="active"{query+=" AND EXISTS(SELECT 1 FROM validation_results v WHERE v.stream_id=streams.id AND v.status='ACTIVE')"}
 query+=" ORDER BY group_title COLLATE NOCASE,position"
 rows,err:=db.QueryContext(ctx,query,playlistID)
 if err!=nil{return 0,err}
 defer rows.Close()
 zf,err:=os.Create(dest);if err!=nil{return 0,err}
 zw:=zip.NewWriter(zf)
 formats:=[]string{"m3u","m3u_plus"};if profile=="light"{formats=[]string{"m3u"}}
 manifest:=Manifest{PlaylistID:playlistID,GeneratedAt:time.Now().Format(time.RFC3339),MaxBytes:int(maxBytes),Formats:formats}
 type part struct{cat string;simple strings.Builder;plus strings.Builder;entries int;bytes int}
 current:=part{}
 partNumbers:=map[string]int{}
 packageCount:=0
 writePart:=func()error{
  if current.entries==0{return nil}
  partNumbers[current.cat]++
  packageCount++
  base:=fmt.Sprintf("%02d_%s_parte_%02d",packageCount,sanitize(current.cat),partNumbers[current.cat])
  formatsToWrite:=[]struct{ext,data string}{{"m3u",current.simple.String()}}
  if profile!="light"{formatsToWrite=append(formatsToWrite,struct{ext,data string}{"m3u_plus",current.plus.String()})}
  for _,f:=range formatsToWrite{
   name:=base+"."+f.ext
   w,e:=zw.Create(name);if e!=nil{return e}
   if _,e=w.Write([]byte(f.data));e!=nil{return e}
   manifest.Packages=append(manifest.Packages,manifestPackage{Category:current.cat,Part:partNumbers[current.cat],Entries:current.entries,Bytes:len(f.data),File:name})
  }
  current=part{}
  return nil
 }
 fail:=func(e error)(int,error){_ = zw.Close();_ = zf.Close();_ = os.Remove(dest);return 0,e}
 for rows.Next(){
  if err=ctx.Err();err!=nil{return fail(err)}
  var s streamRow
  if err=rows.Scan(&s.name,&s.url,&s.group,&s.extinf,&s.tags);err!=nil{return fail(err)}
  cat:=s.group;if cat==""{cat="Sem categoria"}
  simpleEntry:=fmt.Sprintf("#EXTINF:-1,%s\n%s\n",s.name,s.url)
  plusEntry:=s.extinf+"\n";if s.tags!=""{plusEntry+=s.tags+"\n"};plusEntry+=s.url+"\n"
  entrySize:=len(simpleEntry)+len(plusEntry)
  if int64(entrySize)>maxBytes{return fail(fmt.Errorf("uma entrada excede o limite configurado: %s",s.name))}
  if current.entries>0&&(current.cat!=cat||int64(current.bytes+entrySize)>maxBytes){
   if err=writePart();err!=nil{return fail(err)}
  }
  if current.entries==0{current.cat=cat}
  current.simple.WriteString(simpleEntry);current.plus.WriteString(plusEntry);current.entries++;current.bytes+=entrySize
 }
 if err=rows.Err();err!=nil{return fail(err)}
 if err=writePart();err!=nil{return fail(err)}
 raw,err:=json.MarshalIndent(manifest,"","  ");if err!=nil{return fail(err)}
 w,err:=zw.Create("manifest.json");if err!=nil{return fail(err)}
 if _,err=w.Write(raw);err!=nil{return fail(err)}
 if err=zw.Close();err!=nil{_ = zf.Close();_ = os.Remove(dest);return 0,err}
 if err=zf.Close();err!=nil{_ = os.Remove(dest);return 0,err}
 // Reopen and read every ZIP entry to force CRC verification before reporting success.
 zr,err:=zip.OpenReader(dest);if err!=nil{_ = os.Remove(dest);return 0,fmt.Errorf("ZIP inválido após geração: %w",err)}
 for _,file:=range zr.File{
  if strings.HasSuffix(file.Name,".m3u")||strings.HasSuffix(file.Name,".m3u_plus"){
   if file.UncompressedSize64>uint64(maxBytes){zr.Close();_ = os.Remove(dest);return 0,fmt.Errorf("arquivo excede o limite de 10 MiB: %s",file.Name)}
  }
  rc,e:=file.Open();if e!=nil{zr.Close();_ = os.Remove(dest);return 0,fmt.Errorf("falha ao abrir %s no ZIP: %w",file.Name,e)}
  _,e=io.Copy(io.Discard,rc);ce:=rc.Close()
  if e==nil{e=ce}
  if e!=nil{zr.Close();_ = os.Remove(dest);return 0,fmt.Errorf("falha na verificação de integridade de %s: %w",file.Name,e)}
 }
 if err=zr.Close();err!=nil{_ = os.Remove(dest);return 0,err}
 return packageCount,nil
}
func sanitize(s string)string{s=strings.TrimSpace(s);var b strings.Builder;for _,r:=range s{if r>='a'&&r<='z'||r>='A'&&r<='Z'||r>='0'&&r<='9'||r=='-'||r=='_'{b.WriteRune(r)}else if r==' '||r=='.'{b.WriteRune('_')}};v:=strings.Trim(b.String(),"_");if v==""{return "categoria"};if len(v)>60{return v[:60]};return v}
