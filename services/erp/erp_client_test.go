package erp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchAcquisitions_ReadsTheFieldsTheSyncUses(t *testing.T) {
	var gotPath, gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"data":[
			{"name":"ACQ-1","building_project":"Kompleks Satu","workflow_state":"BAST Signed",
			 "modified":"2026-12-18 16:23:37.504011","extra":"kept in RawJSON"}
		]}`))
	}))
	defer server.Close()

	acquisitions, err := NewERPClient(server.URL, "key", "secret").FetchAcquisitions()

	require.NoError(t, err)
	assert.Equal(t, "/api/resource/Acquisition", gotPath)
	assert.Equal(t, "Token key:secret", gotAuth)
	require.Len(t, acquisitions, 1)
	assert.Equal(t, "Kompleks Satu", acquisitions[0].BuildingProject)
	assert.Equal(t, "BAST Signed", acquisitions[0].WorkflowState)
	assert.Equal(t, "2026-12-18 16:23:37.504011", acquisitions[0].Modified)
	assert.Contains(t, string(acquisitions[0].RawJSON), "kept in RawJSON")
}

func TestFetchAcquisitions_ReportsANonOKStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	_, err := NewERPClient(server.URL, "key", "secret").FetchAcquisitions()

	assert.ErrorContains(t, err, "502")
}
