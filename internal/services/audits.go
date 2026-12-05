package services

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/xdr"

	"github.com/stellar/freighter-backend-v2/internal/types"
)

const auditsCachePrefix = "audits:v2:"

var ErrContractNotFound = errors.New("contract not found")

type AuditsCache interface {
	MGetJSON(ctx context.Context, keys []string, makeDest func() any) (map[string]any, error)
	SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error
}

type auditsService struct {
	rpc       types.RPCService
	cache     AuditsCache
	http      *http.Client
	portalURL string
	apiKey    string
	ttl       time.Duration
}

func NewAuditsService(rpc types.RPCService, cache AuditsCache, httpClient *http.Client, portalURL, apiKey string, ttl time.Duration) types.AuditsService {
	return &auditsService{rpc: rpc, cache: cache, http: httpClient, portalURL: strings.TrimRight(portalURL, "/"), apiKey: apiKey, ttl: ttl}
}

func (s *auditsService) Name() string { return "audits" }

func (s *auditsService) GetAudits(ctx context.Context, contractID, network string) (*types.Audits, error) {
	hash, err := s.wasmHash(ctx, contractID, network)
	if err != nil {
		return nil, err
	}
	if hash == "" {
		return &types.Audits{Status: types.AuditStatusUnknown, Reports: []types.AuditReport{}}, nil
	}

	key := auditsCachePrefix + hash
	if hit, err := s.cache.MGetJSON(ctx, []string{key}, func() any { return new(types.Audits) }); err == nil && hit[key] != nil {
		return hit[key].(*types.Audits), nil
	}
	audits, err := s.portalAudits(ctx, hash)
	if err != nil {
		return nil, err
	}
	_ = s.cache.SetJSON(ctx, key, audits, s.ttl)
	return audits, nil
}

func (s *auditsService) portalAudits(ctx context.Context, hash string) (*types.Audits, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.portalURL+"/api/public/v1/reports?pageSize=100&wasm="+url.QueryEscape(hash), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("portal request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("portal returned %d", resp.StatusCode)
	}

	var page struct {
		Items []struct {
			Name     string `json:"name"`
			Date     string `json:"date"`
			URL      string `json:"url"`
			Protocol *struct {
				Name string `json:"name"`
			} `json:"protocol"`
			Auditor *struct {
				Name string `json:"name"`
			} `json:"auditor"`
		} `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return nil, fmt.Errorf("portal response: %w", err)
	}

	audits := &types.Audits{Status: types.AuditStatusNone, Reports: []types.AuditReport{}}
	for _, item := range page.Items {
		report := types.AuditReport{Name: item.Name, Date: item.Date, URL: item.URL}
		if item.Protocol != nil {
			report.Protocol = item.Protocol.Name
		}
		if item.Auditor != nil {
			report.Auditor = item.Auditor.Name
		}
		audits.Reports = append(audits.Reports, report)
	}
	if len(audits.Reports) > 0 {
		audits.Status = types.AuditStatusAudited
	}
	return audits, nil
}

// wasmHash returns the hex SHA-256 of the contract's code, or "" for a contract with no wasm.
func (s *auditsService) wasmHash(ctx context.Context, contractID, network string) (string, error) {
	raw, err := strkey.Decode(strkey.VersionByteContract, contractID)
	if err != nil {
		return "", fmt.Errorf("invalid contract id: %w", err)
	}
	var contract xdr.ContractId
	copy(contract[:], raw)

	keyXDR, err := xdr.MarshalBase64(xdr.LedgerKey{
		Type: xdr.LedgerEntryTypeContractData,
		ContractData: &xdr.LedgerKeyContractData{
			Contract:   xdr.ScAddress{Type: xdr.ScAddressTypeScAddressTypeContract, ContractId: &contract},
			Key:        xdr.ScVal{Type: xdr.ScValTypeScvLedgerKeyContractInstance},
			Durability: xdr.ContractDataDurabilityPersistent,
		},
	})
	if err != nil {
		return "", err
	}
	entries, err := s.rpc.GetLedgerEntriesXDR(ctx, []string{keyXDR}, network)
	if err != nil {
		return "", err
	}
	data, ok := entries[keyXDR]
	if !ok {
		return "", ErrContractNotFound
	}

	var entry xdr.LedgerEntryData
	if err := xdr.SafeUnmarshalBase64(data, &entry); err != nil {
		return "", fmt.Errorf("decode ledger entry: %w", err)
	}
	instance := entry.ContractData.Val.Instance
	if instance == nil || instance.Executable.WasmHash == nil {
		return "", nil
	}
	return hex.EncodeToString(instance.Executable.WasmHash[:]), nil
}
