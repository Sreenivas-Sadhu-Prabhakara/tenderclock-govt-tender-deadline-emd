package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/tenderclock-govt-tender-deadline-emd/internal/tenders"
)

const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. No outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/register.csv", s.handleExport)

	s.mux.HandleFunc("PUT /api/tender", s.handlePutTender)
	s.mux.HandleFunc("DELETE /api/tender", s.handleDeleteTender)
	s.mux.HandleFunc("PUT /api/checklist", s.handlePutChecklist)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("POST /api/register.csv", s.handleImport)
}

// ---------- reads ----------

type meta struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type stateResponse struct {
	Now         string             `json:"now"`
	Today       tenders.Date       `json:"today"`
	DataFile    string             `json:"dataFile"`
	Business    tenders.Business   `json:"business"`
	Settings    tenders.Settings   `json:"settings"`
	Defaults    tenders.Settings   `json:"defaults"`
	Week        tenders.WeekView   `json:"week"`
	Board       []tenders.BoardRow `json:"board"`
	Portals     []meta             `json:"portals"`
	Instruments []meta             `json:"instruments"`
	Stages      []meta             `json:"stages"`
	Starter     []string           `json:"starterChecklist"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	out := stateResponse{
		Now:      now.Format(time.RFC3339),
		Today:    tenders.DateOf(now),
		DataFile: s.store.Path(),
		Defaults: tenders.DefaultSettings(),
		Board:    []tenders.BoardRow{},
		Starter:  tenders.StarterChecklist(),
	}
	for _, p := range tenders.AllPortals() {
		out.Portals = append(out.Portals, meta{Code: string(p), Label: tenders.PortalLabel(p)})
	}
	for _, i := range tenders.AllInstruments() {
		out.Instruments = append(out.Instruments, meta{Code: string(i), Label: tenders.InstrumentLabel(i)})
	}
	for _, st := range tenders.AllStages() {
		out.Stages = append(out.Stages, meta{Code: string(st), Label: tenders.StageLabel(st)})
	}
	s.store.Read(func(reg *tenders.Register) {
		out.Business = reg.Business
		out.Settings = reg.Settings
		out.Week = reg.Week(now)
		out.Board = append(out.Board, reg.Board(now)...)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="tender-register.csv"`)
	s.store.Read(func(reg *tenders.Register) {
		_ = tenders.WriteRegisterCSV(w, reg)
	})
}

// ---------- writes ----------

// emdInput and tenderInput carry money as rupee strings and dates as ISO
// strings, so every value is parsed through the one money/date parser in the
// domain package rather than arriving as a binary float.
type emdInput struct {
	Required      bool   `json:"required"`
	Exempt        bool   `json:"exempt"`
	ExemptBasis   string `json:"exemptBasis"`
	Amount        string `json:"amount"`
	Instrument    string `json:"instrument"`
	InstrumentRef string `json:"instrumentRef"`
	PaidOn        string `json:"paidOn"`
	ReleasedOn    string `json:"releasedOn"`
	ReleaseRef    string `json:"releaseRef"`
}

type tenderInput struct {
	ID             string                  `json:"id"`
	Ref            string                  `json:"ref"`
	Portal         string                  `json:"portal"`
	Department     string                  `json:"department"`
	Work           string                  `json:"work"`
	ABC            string                  `json:"abc"`
	EMD            emdInput                `json:"emd"`
	PreBidDate     string                  `json:"preBidDate"`
	PreBidTime     string                  `json:"preBidTime"`
	SubmissionDate string                  `json:"submissionDate"`
	SubmissionTime string                  `json:"submissionTime"`
	Stage          string                  `json:"stage"`
	DecidedOn      string                  `json:"decidedOn"`
	Notes          string                  `json:"notes"`
	Checklist      []tenders.ChecklistItem `json:"checklist"`
}

func (in tenderInput) toTender() (tenders.Tender, error) {
	portal, err := tenders.ParsePortal(in.Portal)
	if err != nil {
		return tenders.Tender{}, err
	}
	stage, err := tenders.ParseStage(in.Stage)
	if err != nil {
		return tenders.Tender{}, err
	}
	instrument, err := tenders.ParseInstrument(in.EMD.Instrument)
	if err != nil {
		return tenders.Tender{}, err
	}
	abc, err := tenders.ParseRupees(in.ABC)
	if err != nil {
		return tenders.Tender{}, fmt.Errorf("estimated cost: %w", err)
	}
	emdAmount, err := tenders.ParseRupees(in.EMD.Amount)
	if err != nil {
		return tenders.Tender{}, fmt.Errorf("EMD amount: %w", err)
	}
	preBid, err := tenders.ParseDeadline(in.PreBidDate, in.PreBidTime)
	if err != nil {
		return tenders.Tender{}, fmt.Errorf("pre-bid: %w", err)
	}
	submission, err := tenders.ParseDeadline(in.SubmissionDate, in.SubmissionTime)
	if err != nil {
		return tenders.Tender{}, fmt.Errorf("submission: %w", err)
	}
	paidOn, err := tenders.ParseDate(in.EMD.PaidOn)
	if err != nil {
		return tenders.Tender{}, fmt.Errorf("EMD paid date: %w", err)
	}
	releasedOn, err := tenders.ParseDate(in.EMD.ReleasedOn)
	if err != nil {
		return tenders.Tender{}, fmt.Errorf("EMD release date: %w", err)
	}
	decidedOn, err := tenders.ParseDate(in.DecidedOn)
	if err != nil {
		return tenders.Tender{}, fmt.Errorf("result date: %w", err)
	}
	return tenders.Tender{
		ID:         in.ID,
		Ref:        in.Ref,
		Portal:     portal,
		Department: in.Department,
		Work:       in.Work,
		ABCPaise:   abc,
		EMD: tenders.EMD{
			Required:      in.EMD.Required,
			Exempt:        in.EMD.Exempt,
			ExemptBasis:   in.EMD.ExemptBasis,
			AmountPaise:   emdAmount,
			Instrument:    instrument,
			InstrumentRef: in.EMD.InstrumentRef,
			PaidOn:        paidOn,
			ReleasedOn:    releasedOn,
			ReleaseRef:    in.EMD.ReleaseRef,
		},
		PreBid:     preBid,
		Submission: submission,
		Stage:      stage,
		DecidedOn:  decidedOn,
		Notes:      in.Notes,
		Checklist:  in.Checklist,
	}, nil
}

func (s *Server) handlePutTender(w http.ResponseWriter, r *http.Request) {
	var in tenderInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tn, err := in.toTender()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved tenders.Tender
	if err := s.store.Write(func(reg *tenders.Register) error {
		var err error
		saved, err = reg.Put(tn)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteTender(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which tender? an id is needed"))
		return
	}
	if err := s.store.Write(func(reg *tenders.Register) error {
		if !reg.Remove(id) {
			return fmt.Errorf("no tender with id %q is on the register", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

type checklistRequest struct {
	ID    string `json:"id"`
	Index int    `json:"index"`
	Done  bool   `json:"done"`
}

func (s *Server) handlePutChecklist(w http.ResponseWriter, r *http.Request) {
	var in checklistRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved tenders.Tender
	if err := s.store.Write(func(reg *tenders.Register) error {
		if err := reg.SetChecklistItem(in.ID, in.Index, in.Done); err != nil {
			return err
		}
		saved, _ = reg.Find(in.ID)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type settingsRequest struct {
	Business *tenders.Business `json:"business"`
	Tiers    *tenders.Tiers    `json:"tiers"`
	// Statutory/convention figures, kept as plain integers.
	RefundDays    *int    `json:"refundDays"`
	EMDMinBasisPt *int    `json:"emdMinBasisPoints"`
	EMDMaxBasisPt *int    `json:"emdMaxBasisPoints"`
	Currency      *string `json:"currency"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *tenders.Register) error {
		set := reg.Settings
		if in.Tiers != nil {
			set.Tiers = *in.Tiers
		}
		if in.RefundDays != nil {
			set.RefundDays = *in.RefundDays
		}
		if in.EMDMinBasisPt != nil {
			set.EMDMinBasisPt = *in.EMDMinBasisPt
		}
		if in.EMDMaxBasisPt != nil {
			set.EMDMaxBasisPt = *in.EMDMaxBasisPt
		}
		if in.Currency != nil {
			set.Currency = *in.Currency
		}
		reg.Settings = set.Normalise()
		if in.Business != nil {
			in.Business.Name = strings.TrimSpace(in.Business.Name)
			reg.Business = *in.Business
		}
		reg.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type importResponse struct {
	Mode     string   `json:"mode"`
	Tenders  int      `json:"tenders"`
	Warnings []string `json:"warnings"`
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to import: %w", err))
		return
	}
	imported, warnings, err := tenders.ReadRegisterCSV(strings.NewReader(string(body)))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "" {
		mode = "merge"
	}
	out := importResponse{Mode: mode, Warnings: warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}

	switch mode {
	case "replace":
		if err := s.store.ReplaceTenders(imported); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	case "merge":
		if err := s.store.Write(func(reg *tenders.Register) error {
			for _, tn := range imported {
				if _, err := reg.Put(tn); err != nil {
					out.Warnings = append(out.Warnings, err.Error())
				}
			}
			return nil
		}); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("mode %q is not \"merge\" or \"replace\"", mode))
		return
	}

	s.store.Read(func(reg *tenders.Register) { out.Tenders = len(reg.Tenders) })
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
