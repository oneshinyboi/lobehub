package sessiontest

import (
	"net/http"
)

// This file holds the stub's answer for the composer's Vault submenu: the
// saved credentials the signed-in account can use, as
// market.creds.listForContext returns them ({data: [...]}), with its failure
// and in-flight controls.

// Cred is one saved credential market.creds.listForContext answers with: its
// key, the name the composer's vault lists it under, its description and,
// when another scope owns it, the workspace or the member that shares it
// ("organization", or a member's display name).
type Cred struct {
	Key              string
	Name             string
	Description      string
	OwnerType        string
	OwnerDisplayName string
}

// credsControls holds the market.creds.listForContext query's controls;
// Server.mu protects them and Server.applyCredsControls reads them under it.
type credsControls struct {
	creds []Cred

	failCreds        int
	failCredsMessage string

	credsGate chan struct{}
}

// applyCredsControls sets serveTRPC's failure and gate rules for
// market.creds.listForContext; it leaves every other procedure's untouched.
// The caller holds s.mu.
func (s *Server) applyCredsControls(procedure string, fail *int, failMessage *string, gate *chan struct{}) {
	if procedure != "market.creds.listForContext" {
		return
	}
	if s.creds == nil {
		s.creds = &credsControls{}
	}
	*fail = s.creds.failCreds
	*failMessage = s.creds.failCredsMessage
	*gate = s.creds.credsGate
}

// SetCreds sets the credentials market.creds.listForContext answers with.
func (s *Server) SetCreds(creds ...Cred) {
	s.mu.Lock()
	if s.creds == nil {
		s.creds = &credsControls{}
	}
	s.creds.creds = append([]Cred(nil), creds...)
	s.mu.Unlock()
}

// FailCreds makes market.creds.listForContext answer status with a tRPC
// error message; status 0 makes it succeed again.
func (s *Server) FailCreds(status int, message string) {
	s.mu.Lock()
	if s.creds == nil {
		s.creds = &credsControls{}
	}
	s.creds.failCreds, s.creds.failCredsMessage = status, message
	s.mu.Unlock()
}

// HoldCreds makes market.creds.listForContext wait to answer until
// ReleaseCreds is called, so a test can see the Vault submenu loading.
func (s *Server) HoldCreds() {
	s.mu.Lock()
	if s.creds == nil {
		s.creds = &credsControls{}
	}
	s.creds.credsGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseCreds lets held market.creds.listForContext answers through.
func (s *Server) ReleaseCreds() {
	s.mu.Lock()
	gate := s.creds
	if gate != nil && gate.credsGate != nil {
		close(gate.credsGate)
		gate.credsGate = nil
	}
	s.mu.Unlock()
}

// serveCreds answers market.creds.listForContext with the credentials set, as
// {data: [...]} — each credential's key, name, description and, when set, its
// ownerType and ownerDisplayName.
func (s *Server) serveCreds(w http.ResponseWriter) {
	s.mu.Lock()
	var creds []Cred
	if s.creds != nil {
		creds = append([]Cred(nil), s.creds.creds...)
	}
	s.mu.Unlock()
	items := make([]map[string]any, 0, len(creds))
	for _, c := range creds {
		item := map[string]any{"key": c.Key}
		if c.Name != "" {
			item["name"] = c.Name
		}
		if c.Description != "" {
			item["description"] = c.Description
		}
		if c.OwnerType != "" {
			item["ownerType"] = c.OwnerType
		}
		if c.OwnerDisplayName != "" {
			item["ownerDisplayName"] = c.OwnerDisplayName
		}
		items = append(items, item)
	}
	writeSuperJSONResult(w, map[string]any{"data": items}, nil)
}
