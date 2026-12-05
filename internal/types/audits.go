package types

import "context"

const (
	AuditStatusAudited = "audited"
	AuditStatusNone    = "none"
	AuditStatusUnknown = "unknown"
)

type AuditReport struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol,omitempty"`
	Auditor  string `json:"auditor,omitempty"`
	Date     string `json:"date"`
	URL      string `json:"url"`
}

type Audits struct {
	Status  string        `json:"status"`
	Reports []AuditReport `json:"reports"`
}

type AuditsService interface {
	Service
	GetAudits(ctx context.Context, contractID, network string) (*Audits, error)
}
