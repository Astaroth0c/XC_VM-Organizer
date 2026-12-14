package panel

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Kind identifies a concrete destination. Each implementation owns its wire
// protocol; the Organizer never assumes two panels share an API.
type Kind string

const (
	OrangeXCVM Kind = "orangexcvm"
	OrangeNext Kind = "orangenext"
)

var (
	ErrNotImplemented = errors.New("panel connector is not implemented")
	ErrConfirmationRequired = errors.New("explicit publication confirmation is required")
)

// Capabilities is discovered from the destination, not inferred from its name.
type Capabilities struct {
	ReadCatalog       bool `json:"readCatalog"`
	PreviewImport     bool `json:"previewImport"`
	PublishLive       bool `json:"publishLive"`
	PublishEPG        bool `json:"publishEPG"`
	IdempotentUpsert  bool `json:"idempotentUpsert"`
	SupportsBatch     bool `json:"supportsBatch"`
	MaxBatchSize      int  `json:"maxBatchSize"`
}

// Connection contains non-secret connection metadata. Credentials must be
// supplied by an OS-backed secret store at runtime and must never be serialized
// into Organizer settings, logs, or UI diagnostics.
type Connection struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    Kind   `json:"kind"`
	BaseURL string `json:"baseUrl"`
	Enabled bool   `json:"enabled"`
}

// Stream is the normalized catalog representation produced by the Organizer.
type Stream struct {
	SourceID  string `json:"sourceId"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Category  string `json:"category"`
	TVGID     string `json:"tvgId,omitempty"`
	TVGName   string `json:"tvgName,omitempty"`
	Logo      string `json:"logo,omitempty"`
	SourceHash string `json:"sourceHash,omitempty"`
}

type Publication struct {
	ID            string    `json:"id"`
	PlaylistID    int64     `json:"playlistId"`
	TargetID      string    `json:"targetId"`
	ManifestHash  string    `json:"manifestHash"`
	Streams       []Stream  `json:"streams"`
	CreatedAt     time.Time `json:"createdAt"`
	Confirmed     bool      `json:"confirmed"`
	DryRun        bool      `json:"dryRun"`
}

type Preview struct {
	Total       int      `json:"total"`
	Create      int      `json:"create"`
	Update      int      `json:"update"`
	Unchanged   int      `json:"unchanged"`
	Conflicts   int      `json:"conflicts"`
	Warnings    []string `json:"warnings,omitempty"`
	CanPublish  bool     `json:"canPublish"`
}

type PublishResult struct {
	PublicationID string            `json:"publicationId"`
	Accepted      int               `json:"accepted"`
	Rejected      int               `json:"rejected"`
	Unchanged     int               `json:"unchanged"`
	Errors        []ItemError       `json:"errors,omitempty"`
	CompletedAt   time.Time         `json:"completedAt"`
}

type ItemError struct {
	SourceID string `json:"sourceId"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

// Connector is implemented separately by each panel adapter. Preview must be
// read-only. Publish must reject non-dry-run calls unless Confirmed is true.
type Connector interface {
	Kind() Kind
	TestConnection(context.Context, Connection) error
	Capabilities(context.Context, Connection) (Capabilities, error)
	Preview(context.Context, Connection, Publication) (Preview, error)
	Publish(context.Context, Connection, Publication) (PublishResult, error)
}

func ValidateConnection(c Connection) error {
	if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Name) == "" {
		return errors.New("connection id and name are required")
	}
	if c.Kind != OrangeXCVM && c.Kind != OrangeNext {
		return fmt.Errorf("unsupported panel kind %q", c.Kind)
	}
	u, err := url.Parse(strings.TrimSpace(c.BaseURL))
	if err != nil || u.Host == "" {
		return errors.New("panel URL is invalid")
	}
	if u.Scheme != "https" {
		return errors.New("panel connections require HTTPS")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("panel URL must not contain credentials, query parameters, or fragments")
	}
	return nil
}

func ValidatePublication(p Publication) error {
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.TargetID) == "" {
		return errors.New("publication id and target are required")
	}
	if p.PlaylistID <= 0 {
		return errors.New("a valid imported playlist is required")
	}
	if len(p.Streams) == 0 {
		return errors.New("publication has no streams")
	}
	if !p.DryRun && !p.Confirmed {
		return ErrConfirmationRequired
	}
	seen := make(map[string]struct{}, len(p.Streams))
	for i, s := range p.Streams {
		if strings.TrimSpace(s.SourceID) == "" {
			return fmt.Errorf("stream %d has no stable source id", i+1)
		}
		if _, ok := seen[s.SourceID]; ok {
			return fmt.Errorf("duplicate source id %q", s.SourceID)
		}
		seen[s.SourceID] = struct{}{}
		if strings.TrimSpace(s.Name) == "" || strings.TrimSpace(s.URL) == "" {
			return fmt.Errorf("stream %q is missing name or URL", s.SourceID)
		}
	}
	return nil
}
