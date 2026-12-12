package main

import "fmt"

type ProjectSettings struct {
 PlaylistID int64 `json:"playlistId"`
 DefaultExportProfile string `json:"defaultExportProfile"`
 Notes string `json:"notes"`
 UpdatedAt string `json:"updatedAt"`
}

func (a *App) GetProjectSettings(playlistID int64) (ProjectSettings,error) {
 var out ProjectSettings
 if a.store==nil{return out,fmt.Errorf("banco não inicializado")}
 if _,err:=a.store.DB.Exec("INSERT OR IGNORE INTO playlist_project_settings(playlist_id) SELECT id FROM playlists WHERE id=?",playlistID);err!=nil{return out,err}
 err:=a.store.DB.QueryRow("SELECT playlist_id,default_export_profile,notes,updated_at FROM playlist_project_settings WHERE playlist_id=?",playlistID).Scan(&out.PlaylistID,&out.DefaultExportProfile,&out.Notes,&out.UpdatedAt)
 return out,err
}

func (a *App) SaveProjectSettings(playlistID int64,profile,notes string) error {
 if a.store==nil{return fmt.Errorf("banco não inicializado")}
 if profile!="complete"&&profile!="light"&&profile!="active"&&profile!="category"{return fmt.Errorf("perfil padrão inválido")}
 var exists int
 if err:=a.store.DB.QueryRow("SELECT COUNT(*) FROM playlists WHERE id=?",playlistID).Scan(&exists);err!=nil{return err}
 if exists==0{return fmt.Errorf("projeto não encontrado")}
 _,err:=a.store.DB.Exec("INSERT INTO playlist_project_settings(playlist_id,default_export_profile,notes,updated_at) VALUES(?,?,?,CURRENT_TIMESTAMP) ON CONFLICT(playlist_id) DO UPDATE SET default_export_profile=excluded.default_export_profile,notes=excluded.notes,updated_at=CURRENT_TIMESTAMP",playlistID,profile,notes)
 return err
}
