package editor

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type StreamPatch struct {
	Name     string
	Category string
	TVGID    string
	TVGName  string
	TVGLogo  string
}

var editableFields = map[string]bool{
	"name": true, "group_title": true, "tvg_id": true, "tvg_name": true, "tvg_logo": true, "raw_extinf": true,
}

func UpdateStream(ctx context.Context, db *sql.DB, playlistID, streamID int64, patch StreamPatch) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil { return err }
	defer tx.Rollback()
	var old StreamPatch
	var oldEXTINF string
	if err = tx.QueryRowContext(ctx, `SELECT name,group_title,tvg_id,tvg_name,tvg_logo,raw_extinf FROM streams WHERE id=? AND playlist_id=?`, streamID, playlistID).
		Scan(&old.Name,&old.Category,&old.TVGID,&old.TVGName,&old.TVGLogo,&oldEXTINF); err != nil { return err }
	newEXTINF := rewriteEXTINF(oldEXTINF, patch)
	batchID, err := createBatch(ctx, tx, playlistID, "Edição individual")
	if err != nil { return err }
	values := []struct{ field, before, after string }{
		{"name",old.Name,patch.Name},{"group_title",old.Category,patch.Category},
		{"tvg_id",old.TVGID,patch.TVGID},{"tvg_name",old.TVGName,patch.TVGName},{"tvg_logo",old.TVGLogo,patch.TVGLogo},{"raw_extinf",oldEXTINF,newEXTINF},
	}
	for _, v := range values {
		if v.before == v.after { continue }
		if _,err=tx.ExecContext(ctx,`INSERT INTO stream_edit_history(batch_id,stream_id,field,old_value,new_value) VALUES(?,?,?,?,?)`,batchID,streamID,v.field,v.before,v.after);err!=nil{return err}
	}
	if _,err=tx.ExecContext(ctx,`UPDATE streams SET name=?,group_title=?,tvg_id=?,tvg_name=?,tvg_logo=?,raw_extinf=? WHERE id=? AND playlist_id=?`,patch.Name,patch.Category,patch.TVGID,patch.TVGName,patch.TVGLogo,newEXTINF,streamID,playlistID);err!=nil{return err}
	return tx.Commit()
}

func BulkSetCategory(ctx context.Context, db *sql.DB, playlistID int64, streamIDs []int64, category string) (int,error) {
	if len(streamIDs)==0{return 0,errors.New("selecione ao menos um canal")}
	if len(streamIDs)>10000{return 0,errors.New("limite de 10.000 canais por operação")}
	category=strings.TrimSpace(category)
	tx,err:=db.BeginTx(ctx,nil);if err!=nil{return 0,err};defer tx.Rollback()
	batchID,err:=createBatch(ctx,tx,playlistID,"Alteração em massa de categoria");if err!=nil{return 0,err}
	stmt,err:=tx.PrepareContext(ctx,`INSERT INTO stream_edit_history(batch_id,stream_id,field,old_value,new_value) VALUES(?,?,'group_title',?,?)`);if err!=nil{return 0,err};defer stmt.Close()
	update,err:=tx.PrepareContext(ctx,`UPDATE streams SET group_title=?,raw_extinf=? WHERE id=? AND playlist_id=?`);if err!=nil{return 0,err};defer update.Close()
	changed:=0
	for _,id:=range streamIDs{
		var old, oldEXTINF string
		if err=tx.QueryRowContext(ctx,`SELECT group_title,raw_extinf FROM streams WHERE id=? AND playlist_id=?`,id,playlistID).Scan(&old,&oldEXTINF);err!=nil{return changed,err}
		if old==category{continue}
		newEXTINF:=rewriteCategoryEXTINF(oldEXTINF,category)
		if _,err=stmt.ExecContext(ctx,batchID,id,old,category);err!=nil{return changed,err}
		if _,err=tx.ExecContext(ctx,`INSERT INTO stream_edit_history(batch_id,stream_id,field,old_value,new_value) VALUES(?,?,'raw_extinf',?,?)`,batchID,id,oldEXTINF,newEXTINF);err!=nil{return changed,err}
		res,e:=update.ExecContext(ctx,category,newEXTINF,id,playlistID);if e!=nil{return changed,e}
		n,e:=res.RowsAffected();if e!=nil{return changed,e};changed+=int(n)
	}
	if err=tx.Commit();err!=nil{return 0,err}
	return changed,nil
}

func UndoLastOperation(ctx context.Context, db *sql.DB, playlistID int64) error {
	tx,err:=db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
	var batchID int64
	if err=tx.QueryRowContext(ctx,`SELECT id FROM stream_edit_batches WHERE playlist_id=? AND undone_at IS NULL ORDER BY id DESC LIMIT 1`,playlistID).Scan(&batchID);err!=nil{return err}
	rows,err:=tx.QueryContext(ctx,`SELECT stream_id,field,old_value FROM stream_edit_history WHERE batch_id=? ORDER BY id DESC`,batchID);if err!=nil{return err}
	type change struct{id int64;field,value string};changes:=[]change{}
	for rows.Next(){var c change;if err=rows.Scan(&c.id,&c.field,&c.value);err!=nil{rows.Close();return err};changes=append(changes,c)}
	if err=rows.Err();err!=nil{rows.Close();return err};rows.Close()
	for _,c:=range changes{
		if !editableFields[c.field]{return fmt.Errorf("campo de histórico não permitido: %s",c.field)}
		q:=fmt.Sprintf("UPDATE streams SET %s=? WHERE id=? AND playlist_id=?",c.field)
		if _,err=tx.ExecContext(ctx,q,c.value,c.id,playlistID);err!=nil{return err}
	}
	if _,err=tx.ExecContext(ctx,`UPDATE stream_edit_batches SET undone_at=CURRENT_TIMESTAMP WHERE id=?`,batchID);err!=nil{return err}
	return tx.Commit()
}

func createBatch(ctx context.Context, tx *sql.Tx, playlistID int64, operation string) (int64,error) {
	res,err:=tx.ExecContext(ctx,`INSERT INTO stream_edit_batches(playlist_id,operation) VALUES(?,?)`,playlistID,operation)
	if err!=nil{return 0,err}
	return res.LastInsertId()
}


// ApplyTransform applies a name/category rule atomically and records one reversible batch.
func ApplyTransform(ctx context.Context, db *sql.DB, playlistID int64, field, matchType, pattern, replacement string) (int,error) {
	if field!="name" && field!="group_title" { return 0,fmt.Errorf("campo inválido") }
	if matchType!="contains" && matchType!="equals" && matchType!="regex" { return 0,fmt.Errorf("correspondência inválida") }
	var re *regexp.Regexp
	var err error
	if matchType=="regex" { re,err=regexp.Compile(pattern);if err!=nil{return 0,err} }
	if matchType=="contains" { re=regexp.MustCompile("(?i)"+regexp.QuoteMeta(pattern)) }
	tx,err:=db.BeginTx(ctx,nil);if err!=nil{return 0,err};defer tx.Rollback()
	batchID,err:=createBatch(ctx,tx,playlistID,"Regra automática");if err!=nil{return 0,err}
	changed:=0
	var lastID int64
	for {
		rows,e:=tx.QueryContext(ctx,"SELECT id,name,group_title,raw_extinf FROM streams WHERE playlist_id=? AND id>? ORDER BY id LIMIT 500",playlistID,lastID)
		if e!=nil{return changed,e}
		type item struct{id int64;name,category,raw string};items:=[]item{}
		for rows.Next(){var x item;if e=rows.Scan(&x.id,&x.name,&x.category,&x.raw);e!=nil{rows.Close();return changed,e};items=append(items,x)}
		if e=rows.Err();e!=nil{rows.Close();return changed,e};if e=rows.Close();e!=nil{return changed,e}
		if len(items)==0{break}
		lastID=items[len(items)-1].id
		for _,x:=range items{
			old:=x.name;if field=="group_title"{old=x.category}
			matched:=false
			switch matchType{case "contains":matched=re.MatchString(old);case "equals":matched=strings.EqualFold(strings.TrimSpace(old),strings.TrimSpace(pattern));case "regex":matched=re.MatchString(old)}
			if !matched{continue}
			next:=replacement
			if matchType=="contains"||matchType=="regex"{next=re.ReplaceAllString(old,replacement)}
			if next==old{continue}
			newRaw:=x.raw
			if field=="group_title"{newRaw=rewriteCategoryEXTINF(x.raw,next)}else{newRaw=rewriteNameEXTINF(x.raw,next)}
			column:="name";if field=="group_title"{column="group_title"}
			if _,err=tx.ExecContext(ctx,"INSERT INTO stream_edit_history(batch_id,stream_id,field,old_value,new_value) VALUES(?,?,?,?,?)",batchID,x.id,column,old,next);err!=nil{return changed,err}
			if newRaw!=x.raw{if _,err=tx.ExecContext(ctx,"INSERT INTO stream_edit_history(batch_id,stream_id,field,old_value,new_value) VALUES(?,?,'raw_extinf',?,?)",batchID,x.id,x.raw,newRaw);err!=nil{return changed,err}}
			if _,err=tx.ExecContext(ctx,"UPDATE streams SET "+column+"=?,raw_extinf=? WHERE id=? AND playlist_id=?",next,newRaw,x.id,playlistID);err!=nil{return changed,err}
			changed++
		}
	}
	if err=tx.Commit();err!=nil{return 0,err};return changed,nil
}
