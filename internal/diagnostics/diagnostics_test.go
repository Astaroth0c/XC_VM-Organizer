package diagnostics

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestAnalyzeReportsProblemsWithoutChangingStreams(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE streams(
		id INTEGER PRIMARY KEY, playlist_id INTEGER, name TEXT, url TEXT,
		group_title TEXT, tvg_id TEXT, tvg_name TEXT, tvg_logo TEXT
	);
	CREATE INDEX idx_streams_playlist_url ON streams(playlist_id,url);
	INSERT INTO streams(playlist_id,name,url,group_title,tvg_id,tvg_name,tvg_logo) VALUES
	(1,'Canal OK','https://example.test/live','Esportes','id1','Canal OK','https://example.test/logo.png'),
	(1,'','not-a-url','','','',''),
	(1,'Canal duplicado','https://example.test/live','Esportes','','',''),
	(1,'Rádio','rtmp://radio.example/live','Áudio','','',''),
	(2,'Outra lista','https://example.test/other','Outros','','','');`)
	if err != nil {
		t.Fatal(err)
	}

	before := int64(0)
	if err = db.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	report, err := Analyze(context.Background(), db, 1)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 4 || report.MissingName != 1 || report.MissingCategory != 1 {
		t.Fatalf("contagens básicas inesperadas: %+v", report)
	}
	if report.InvalidURL != 1 || report.NonHTTPURL != 1 {
		t.Fatalf("classificação de URLs inesperada: %+v", report)
	}
	if report.DuplicateURLGroups != 1 || report.DuplicateURLStreams != 2 {
		t.Fatalf("duplicidades inesperadas: %+v", report)
	}
	if report.IncompleteTVG != 3 || len(report.Findings) != 3 {
		t.Fatalf("metadados/amostras inesperados: %+v", report)
	}
	after := int64(0)
	if err = db.QueryRow("SELECT COUNT(*) FROM streams WHERE playlist_id=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("diagnóstico alterou os dados: antes=%d depois=%d", before, after)
	}
}
