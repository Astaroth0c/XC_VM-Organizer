package main

import (
 "context"
 "fmt"
 "path/filepath"
 "xcvm-organizer/internal/workflow"
 "github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) ExportPackagesProfile(playlistID int64, profile string) (PackageExportResult,error) {
 if a.store==nil{return PackageExportResult{},fmt.Errorf("banco de dados não inicializado")}
 labels:=map[string]string{"complete":"XC_VM completo","light":"Lista leve","active":"Somente ativos","category":"Por categoria"}
 label,ok:=labels[profile];if !ok{return PackageExportResult{},fmt.Errorf("perfil de exportação inválido")}
 dest,err:=runtime.SaveFileDialog(a.ctx,runtime.SaveDialogOptions{Title:"Exportar perfil: "+label,DefaultFilename:"xcvm-"+profile+".zip",Filters:[]runtime.FileFilter{{DisplayName:"Arquivo ZIP",Pattern:"*.zip"}}})
 if err!=nil||dest==""{return PackageExportResult{},err}
 count,err:=workflow.ExportPackagesProfile(context.Background(),a.store.DB,playlistID,dest,10*1024*1024,profile)
 if err!=nil{return PackageExportResult{},err}
 if _,trackErr:=a.store.DB.Exec("INSERT INTO package_exports(playlist_id,package_count,format,manifest) VALUES(?,?,?,?)",playlistID,count,label,filepath.Base(dest));trackErr!=nil{runtime.LogWarning(a.ctx,"Pacote exportado, mas não foi possível registrar o histórico: "+trackErr.Error())}
 return PackageExportResult{Path:dest,Parts:count},nil
}
