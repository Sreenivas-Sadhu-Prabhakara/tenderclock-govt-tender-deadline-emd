package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/tenderclock-govt-tender-deadline-emd/internal/tenders"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, os.DirFS("web"))
}

func do(t *testing.T, s *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	return rr
}

func TestPutTenderParsesMoneyStrings(t *testing.T) {
	s := testServer(t)
	// EMD amount sent as an Indian-grouped rupee string must parse to paise.
	body := `{"ref":"GEM/9","work":"supply","abc":"1,00,00,000","emd":{"required":true,"amount":"2,00,000","instrument":"dd","paidOn":"2026-01-01"},"submissionDate":"2026-02-01","submissionTime":"15:00","stage":"live"}`
	rr := do(t, s, "PUT", "/api/tender", body)
	if rr.Code != http.StatusOK {
		t.Fatalf("put failed: %d %s", rr.Code, rr.Body.String())
	}
	var saved tenders.Tender
	if err := json.Unmarshal(rr.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.ABCPaise != 1000000000 {
		t.Errorf("ABC string did not parse: got %d paise", saved.ABCPaise)
	}
	if saved.EMD.AmountPaise != 20000000 {
		t.Errorf("EMD string did not parse: got %d paise", saved.EMD.AmountPaise)
	}
}

// A malformed money string must be refused at the boundary, not stored as a
// wrong number (trap 25 end to end).
func TestPutTenderRejectsMalformedMoney(t *testing.T) {
	s := testServer(t)
	body := `{"ref":"X","work":"w","abc":"80,50","submissionDate":"2026-02-01","submissionTime":"15:00"}`
	rr := do(t, s, "PUT", "/api/tender", body)
	if rr.Code == http.StatusOK {
		t.Errorf("a malformed amount should be refused, got %d %s", rr.Code, rr.Body.String())
	}
}

func TestStateHasBoardAndWeek(t *testing.T) {
	s := testServer(t)
	do(t, s, "PUT", "/api/tender", `{"ref":"A","work":"w","submissionDate":"2026-02-01","submissionTime":"15:00"}`)
	rr := do(t, s, "GET", "/api/state", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("state failed: %d", rr.Code)
	}
	var st stateResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Board) != 1 {
		t.Errorf("want 1 board row, got %d", len(st.Board))
	}
	if len(st.Portals) == 0 || len(st.Stages) == 0 || len(st.Starter) == 0 {
		t.Error("state should carry portal, stage and starter-checklist option lists")
	}
}

func TestDeleteTender(t *testing.T) {
	s := testServer(t)
	rr := do(t, s, "PUT", "/api/tender", `{"ref":"DEL","work":"w"}`)
	var saved tenders.Tender
	json.Unmarshal(rr.Body.Bytes(), &saved)
	rr = do(t, s, "DELETE", "/api/tender?id="+saved.ID, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("delete failed: %d %s", rr.Code, rr.Body.String())
	}
	rr = do(t, s, "DELETE", "/api/tender?id=nope", "")
	if rr.Code != http.StatusNotFound {
		t.Errorf("deleting a missing id should be 404, got %d", rr.Code)
	}
}

func TestRootServesApp(t *testing.T) {
	s := testServer(t)
	rr := do(t, s, "GET", "/", "")
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "TenderClock") {
		t.Errorf("root should serve the app, got %d", rr.Code)
	}
}
