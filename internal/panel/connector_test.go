package panel

import (
	"errors"
	"testing"
)

func TestValidateConnectionRequiresHTTPSAndNoSecretsInURL(t *testing.T) {
	base := Connection{ID: "one", Name: "Painel", Kind: OrangeXCVM, BaseURL: "https://panel.example", Enabled: true}
	if err := ValidateConnection(base); err != nil { t.Fatalf("valid connection rejected: %v", err) }
	base.BaseURL = "http://panel.example"
	if err := ValidateConnection(base); err == nil { t.Fatal("expected HTTP URL to be rejected") }
	base.BaseURL = "https://user:secret@panel.example"
	if err := ValidateConnection(base); err == nil { t.Fatal("expected credentials in URL to be rejected") }
}

func TestValidatePublicationRequiresConfirmation(t *testing.T) {
	p := Publication{ID:"pub-1", PlaylistID:1, TargetID:"panel-1", Streams:[]Stream{{SourceID:"src-1", Name:"Canal", URL:"https://stream.example/live"}}}
	if err := ValidatePublication(p); !errors.Is(err, ErrConfirmationRequired) { t.Fatalf("expected confirmation error, got %v", err) }
	p.DryRun = true
	if err := ValidatePublication(p); err != nil { t.Fatalf("dry run should not require confirmation: %v", err) }
	p.DryRun = false
	p.Confirmed = true
	if err := ValidatePublication(p); err != nil { t.Fatalf("confirmed publication rejected: %v", err) }
}

func TestValidatePublicationRejectsDuplicateSourceIDs(t *testing.T) {
	p := Publication{ID:"pub-1", PlaylistID:1, TargetID:"panel-1", Confirmed:true, Streams:[]Stream{
		{SourceID:"same", Name:"Canal 1", URL:"https://stream.example/1"},
		{SourceID:"same", Name:"Canal 2", URL:"https://stream.example/2"},
	}}
	if err := ValidatePublication(p); err == nil { t.Fatal("expected duplicate source id to be rejected") }
}
