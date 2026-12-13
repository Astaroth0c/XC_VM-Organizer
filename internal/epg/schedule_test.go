package epg

import (
	"testing"
	"time"
)

func TestParseXMLTVTimeWithOffset(t *testing.T) {
	got,err:=ParseXMLTVTime("20261211180000 -0300")
	if err!=nil{t.Fatal(err)}
	if got.UTC().Format(time.RFC3339)!="2026-12-11T21:00:00Z"{t.Fatalf("unexpected UTC time: %s",got.UTC().Format(time.RFC3339))}
}

func TestParseXMLTVTimeWithoutOffset(t *testing.T) {
	got,err:=ParseXMLTVTime("20261211180000")
	if err!=nil{t.Fatal(err)}
	if got.Hour()!=18{t.Fatalf("expected local wall clock 18:00, got %s",got)}
}
