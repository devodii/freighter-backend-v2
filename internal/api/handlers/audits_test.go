package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stellar/go-stellar-sdk/strkey"

	"github.com/stellar/freighter-backend-v2/internal/services"
	"github.com/stellar/freighter-backend-v2/internal/types"
)

type fakeAudits struct{ err error }

func (fakeAudits) Name() string { return "fake" }
func (f fakeAudits) GetAudits(context.Context, string, string) (*types.Audits, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &types.Audits{Status: types.AuditStatusUnknown, Reports: []types.AuditReport{}}, nil
}

func TestGetAudits(t *testing.T) {
	t.Parallel()
	contract, err := strkey.Encode(strkey.VersionByteContract, make([]byte, 32))
	require.NoError(t, err)

	get := func(svc types.AuditsService, query string) (int, error) {
		rr := httptest.NewRecorder()
		err := NewAuditsHandler(svc).GetAudits(rr, httptest.NewRequest(http.MethodGet, "/api/v1/audits?"+query, nil))
		return rr.Code, err
	}

	code, err := get(fakeAudits{}, "contract="+contract+"&network=PUBLIC")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, code)

	_, err = get(fakeAudits{}, "contract=nope&network=PUBLIC")
	assert.Error(t, err)
	_, err = get(fakeAudits{}, "contract="+contract+"&network=nope")
	assert.Error(t, err)
	_, err = get(fakeAudits{err: services.ErrContractNotFound}, "contract="+contract+"&network=PUBLIC")
	assert.Error(t, err)
}
