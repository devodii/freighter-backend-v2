package services

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/xdr"

	"github.com/stellar/freighter-backend-v2/internal/types"
	"github.com/stellar/freighter-backend-v2/internal/utils"
)

func rpcWithInstance(t *testing.T, executable xdr.ContractExecutable) *utils.MockRPCService {
	instance := xdr.ScContractInstance{Executable: executable}
	data, err := xdr.MarshalBase64(xdr.LedgerEntryData{
		Type: xdr.LedgerEntryTypeContractData,
		ContractData: &xdr.ContractDataEntry{
			Contract: xdr.ScAddress{Type: xdr.ScAddressTypeScAddressTypeContract, ContractId: &xdr.ContractId{}},
			Key:      xdr.ScVal{Type: xdr.ScValTypeScvLedgerKeyContractInstance},
			Val:      xdr.ScVal{Type: xdr.ScValTypeScvContractInstance, Instance: &instance},
		},
	})
	require.NoError(t, err)
	return &utils.MockRPCService{GetLedgerEntriesXDRFunc: func(keys []string, _ string) (map[string]string, error) {
		return map[string]string{keys[0]: data}, nil
	}}
}

func wasmExecutable(hash xdr.Hash) xdr.ContractExecutable {
	return xdr.ContractExecutable{Type: xdr.ContractExecutableTypeContractExecutableWasm, WasmHash: &hash}
}

type memoryCache map[string]*types.Audits

func (c memoryCache) MGetJSON(_ context.Context, keys []string, _ func() any) (map[string]any, error) {
	out := map[string]any{}
	if v, ok := c[keys[0]]; ok {
		out[keys[0]] = v
	}
	return out, nil
}

func (c memoryCache) SetJSON(_ context.Context, key string, value any, _ time.Duration) error {
	c[key] = value.(*types.Audits)
	return nil
}

func TestGetAudits(t *testing.T) {
	t.Parallel()
	contract, err := strkey.Encode(strkey.VersionByteContract, make([]byte, 32))
	require.NoError(t, err)
	audited, other := xdr.Hash{1}, xdr.Hash{2}

	var calls atomic.Int32
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, "Bearer key", r.Header.Get("Authorization"))
		if r.URL.Query().Get("wasm") == hex.EncodeToString(audited[:]) {
			_, _ = w.Write([]byte(`{"items":[{"name":"Audit 1","date":"2025-01-01T00:00:00Z","url":"https://p/r/1","protocol":{"name":"Blend"},"auditor":{"name":"Acme"}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer portal.Close()

	cache := memoryCache{}
	service := func(executable xdr.ContractExecutable) types.AuditsService {
		return NewAuditsService(rpcWithInstance(t, executable), cache, portal.Client(), portal.URL, "key", time.Hour)
	}

	t.Run("a wasm hash an audit covers", func(t *testing.T) {
		got, err := service(wasmExecutable(audited)).GetAudits(context.Background(), contract, types.PUBLIC)
		require.NoError(t, err)
		assert.Equal(t, types.AuditStatusAudited, got.Status)
		assert.Equal(t, []types.AuditReport{{Name: "Audit 1", Protocol: "Blend", Auditor: "Acme", Date: "2025-01-01T00:00:00Z", URL: "https://p/r/1"}}, got.Reports)
	})
	t.Run("the answer is cached per hash", func(t *testing.T) {
		before := calls.Load()
		_, err := service(wasmExecutable(audited)).GetAudits(context.Background(), contract, types.PUBLIC)
		require.NoError(t, err)
		assert.Equal(t, before, calls.Load())
	})
	t.Run("a wasm hash no audit covers", func(t *testing.T) {
		got, err := service(wasmExecutable(other)).GetAudits(context.Background(), contract, types.PUBLIC)
		require.NoError(t, err)
		assert.Equal(t, types.AuditStatusNone, got.Status)
		assert.Empty(t, got.Reports)
	})
	t.Run("a contract without wasm is unknown", func(t *testing.T) {
		got, err := service(xdr.ContractExecutable{Type: xdr.ContractExecutableTypeContractExecutableStellarAsset}).GetAudits(context.Background(), contract, types.PUBLIC)
		require.NoError(t, err)
		assert.Equal(t, types.AuditStatusUnknown, got.Status)
	})
}
