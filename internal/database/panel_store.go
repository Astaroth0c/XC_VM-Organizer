package database

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type PanelConnection struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	BaseURL   string `json:"baseUrl"`
	SecretRef string `json:"secretRef,omitempty"`
	Enabled   bool   `json:"enabled"`
}

type PanelPublication struct {
	ID             string `json:"id"`
	PlaylistID     int64  `json:"playlistId"`
	TargetID       string `json:"targetId"`
	ManifestHash   string `json:"manifestHash"`
	Status         string `json:"status"`
	DryRun         bool   `json:"dryRun"`
	Confirmed      bool   `json:"confirmed"`
	TotalItems     int    `json:"totalItems"`
	AcceptedItems  int    `json:"acceptedItems"`
	RejectedItems  int    `json:"rejectedItems"`
	Error          string `json:"error,omitempty"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

var ErrPanelConfirmationRequired = errors.New("publication confirmation required")

func (s *Store) SavePanelConnection(c PanelConnection) error {
	c.ID = strings.TrimSpace(c.ID)
	c.Name = strings.TrimSpace(c.Name)
	c.Kind = strings.ToLower(strings.TrimSpace(c.Kind))
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if c.ID == "" || c.Name == "" || c.BaseURL == "" {
		return errors.New("connection id, name and base URL are required")
	}
	if c.Kind != "orangexcvm" && c.Kind != "orangenext" {
		return fmt.Errorf("unsupported panel kind %q", c.Kind)
	}
	parsed, err := url.Parse(c.BaseURL)
	if err != nil || parsed.Host == "" || !strings.EqualFold(parsed.Scheme, "https") {
		return errors.New("panel connection must use a valid HTTPS URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("panel URL must not contain credentials, query parameters, or fragments")
	}
	if strings.ContainsAny(c.SecretRef, "\\r\\n") {
		return errors.New("secret reference contains invalid characters")
	}
	_, err = s.DB.Exec(`INSERT INTO panel_connections(id,name,kind,base_url,secret_ref,enabled)
		VALUES(?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name,kind=excluded.kind,base_url=excluded.base_url,
		secret_ref=excluded.secret_ref,enabled=excluded.enabled,updated_at=CURRENT_TIMESTAMP`,
		c.ID,c.Name,c.Kind,c.BaseURL,c.SecretRef,c.Enabled)
	return err
}

func (s *Store) PanelConnections() ([]PanelConnection,error) {
	rows,err:=s.DB.Query(`SELECT id,name,kind,base_url,secret_ref,enabled FROM panel_connections ORDER BY name COLLATE NOCASE`)
	if err!=nil{return nil,err};defer rows.Close()
	out:=[]PanelConnection{}
	for rows.Next(){var c PanelConnection;var enabled int
		if err=rows.Scan(&c.ID,&c.Name,&c.Kind,&c.BaseURL,&c.SecretRef,&enabled);err!=nil{return nil,err}
		c.Enabled=enabled!=0;out=append(out,c)
	}
	return out,rows.Err()
}

func (s *Store) CreatePanelPublication(p PanelPublication) error {
	if strings.TrimSpace(p.ID)=="" || strings.TrimSpace(p.TargetID)=="" || p.PlaylistID<=0 || strings.TrimSpace(p.ManifestHash)=="" {
		return errors.New("publication id, target, playlist and manifest hash are required")
	}
	if !p.DryRun && !p.Confirmed { return ErrPanelConfirmationRequired }
	status:=p.Status
	if status=="" { if p.DryRun { status="preview" } else { status="queued" } }
	_,err:=s.DB.Exec(`INSERT INTO panel_publications(id,playlist_id,target_id,manifest_hash,status,dry_run,confirmed,total_items)
		VALUES(?,?,?,?,?,?,?,?)`,p.ID,p.PlaylistID,p.TargetID,p.ManifestHash,status,p.DryRun,p.Confirmed,p.TotalItems)
	return err
}

func (s *Store) UpdatePanelPublication(id,status string,accepted,rejected int,message string) error {
	if strings.TrimSpace(id)=="" { return errors.New("publication id is required") }
	allowed:=map[string]bool{"preview":true,"queued":true,"running":true,"completed":true,"partial":true,"failed":true,"canceled":true}
	if !allowed[status] { return fmt.Errorf("invalid publication status %q",status) }
	_,err:=s.DB.Exec(`UPDATE panel_publications SET status=?,accepted_items=?,rejected_items=?,error=?,updated_at=CURRENT_TIMESTAMP WHERE id=?`,status,accepted,rejected,message,id)
	return err
}

func (s *Store) PanelPublications(playlistID int64) ([]PanelPublication,error) {
	q:=`SELECT id,playlist_id,target_id,manifest_hash,status,dry_run,confirmed,total_items,accepted_items,rejected_items,error,created_at,updated_at FROM panel_publications`
	args:=[]any{}
	if playlistID>0 { q+=` WHERE playlist_id=?`;args=append(args,playlistID) }
	q+=` ORDER BY created_at DESC LIMIT 200`
	rows,err:=s.DB.Query(q,args...);if err!=nil{return nil,err};defer rows.Close()
	out:=[]PanelPublication{}
	for rows.Next(){var p PanelPublication;var dry,confirmed int
		if err=rows.Scan(&p.ID,&p.PlaylistID,&p.TargetID,&p.ManifestHash,&p.Status,&dry,&confirmed,&p.TotalItems,&p.AcceptedItems,&p.RejectedItems,&p.Error,&p.CreatedAt,&p.UpdatedAt);err!=nil{return nil,err}
		p.DryRun=dry!=0;p.Confirmed=confirmed!=0;out=append(out,p)
	}
	return out,rows.Err()
}

func (s *Store) AddPublicationItem(publicationID,sourceID,status,destinationID,code,message string) error {
	if strings.TrimSpace(publicationID)=="" || strings.TrimSpace(sourceID)=="" { return errors.New("publication and source IDs are required") }
	if status=="" { status="pending" }
	_,err:=s.DB.Exec(`INSERT INTO panel_publication_items(publication_id,source_id,status,destination_id,error_code,error_message)
		VALUES(?,?,?,?,?,?) ON CONFLICT(publication_id,source_id) DO UPDATE SET status=excluded.status,
		destination_id=excluded.destination_id,error_code=excluded.error_code,error_message=excluded.error_message,updated_at=CURRENT_TIMESTAMP`,
		publicationID,sourceID,status,destinationID,code,message)
	return err
}

