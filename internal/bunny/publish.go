package bunny

import (
	"time"
)

// LinkRecord is the JSON object written to /_links/<slug>.json. The Edge
// Script reads it to decide how to handle the request.
type LinkRecord struct {
	Type      string    `json:"type"`
	Target    string    `json:"target,omitempty"`
	Status    int       `json:"status,omitempty"`
	Path      string    `json:"path,omitempty"`
	Name      string    `json:"name,omitempty"`
	Size      int64     `json:"size,omitempty"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	ExpiresAt string    `json:"expires_at,omitempty"`
}

// Publisher writes and purges link records on Bunny.
type Publisher struct {
	Storage    *StorageClient
	purge      *PurgeClient
	linkURL    string
	linkDomain string
}

// NewPublisher creates a publisher. linkURL is the public base URL of the
// links pull zone (e.g., "https://s.velquara.com") used to construct purge
// targets. linkDomain is the bare domain for subdomain-style links (e.g.,
// "ohto.nl"); pass "" to disable subdomain purges.
func NewPublisher(storage *StorageClient, purge *PurgeClient, linkURL, linkDomain string) *Publisher {
	return &Publisher{Storage: storage, purge: purge, linkURL: linkURL, linkDomain: linkDomain}
}

func (p *Publisher) PublishLink(rec LinkRecord) error {
	path := "_links/" + rec.Slug + ".json"
	if err := p.Storage.WriteJSON(path, rec); err != nil {
		return err
	}
	if p.purge != nil && p.linkURL != "" {
		_ = p.purge.PurgeURL(p.linkURL + "/" + rec.Slug)
		if p.linkDomain != "" {
			_ = p.purge.PurgeURL("https://" + rec.Slug + "." + p.linkDomain + "/")
		}
	}
	return nil
}

func (p *Publisher) UnpublishLink(slug string) error {
	path := "_links/" + slug + ".json"
	if err := p.Storage.DeleteObject(path); err != nil {
		return err
	}
	if p.purge != nil && p.linkURL != "" {
		_ = p.purge.PurgeURL(p.linkURL + "/" + slug)
		if p.linkDomain != "" {
			_ = p.purge.PurgeURL("https://" + slug + "." + p.linkDomain + "/")
		}
	}
	return nil
}

// PublishManifest writes the full link set to /_export/manifest.json as a
// disaster-recovery copy.
func (p *Publisher) PublishManifest(links []LinkRecord) error {
	return p.Storage.WriteJSON("_export/manifest.json", links)
}
