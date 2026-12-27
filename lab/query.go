package lab

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// Scope narrows fills before the ledger is built.
type Scope struct {
	From       string `json:"from,omitempty"`
	To         string `json:"to,omitempty"`
	Instrument string `json:"instrument,omitempty"`
	AssetClass string `json:"asset_class,omitempty"`
}

func (s *Scope) UnmarshalJSON(b []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("scope: %w", err)
	}
	allowed := map[string]bool{
		"from": true, "to": true, "instrument": true, "asset_class": true,
	}
	for k := range m {
		if !allowed[k] {
			return fmt.Errorf("scope: unknown key %q", k)
		}
	}
	for _, dst := range []struct {
		key string
		p   *string
	}{{"from", &s.From}, {"to", &s.To},
		{"instrument", &s.Instrument}, {"asset_class", &s.AssetClass}} {
		if v, ok := m[dst.key]; ok {
			if err := json.Unmarshal(v, dst.p); err != nil {
				return fmt.Errorf("scope.%s: %w", dst.key, err)
			}
		}
	}
	return nil
}

// OptDec is an optional exact-decimal query parameter: JSON string or
// number, null/absent = unset.
type OptDec struct {
	Set bool
	V   Dec
}

func (o *OptDec) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) == 0 || string(t) == "null" {
		o.Set = false
		return nil
	}
	var v Dec
	if err := v.UnmarshalJSON(t); err != nil {
		return err
	}
	o.Set, o.V = true, v
	return nil
}

// Query is the what-if request body; strict decode rejects unknown keys.
type Query struct {
	Scope   Scope  `json:"scope"`
	Capital OptDec `json:"capital"`
	RF      OptDec `json:"rf"`
	Rules   []Rule `json:"rules"`
}

// ParseQuery strictly decodes and validates one query.
func ParseQuery(b []byte) (Query, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var q Query
	if err := dec.Decode(&q); err != nil {
		return Query{}, fmt.Errorf("query: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return Query{}, errors.New("query: trailing data")
	}
	if err := q.Validate(); err != nil {
		return Query{}, err
	}
	return q, nil
}

// Validate checks query caps, dates, fields, ops and condition shapes.
func (q Query) Validate() error {
	s := q.Scope
	if err := checkDate(s.From); err != nil {
		return fmt.Errorf("scope.from: %w", err)
	}
	if err := checkDate(s.To); err != nil {
		return fmt.Errorf("scope.to: %w", err)
	}
	if s.From != "" && s.To != "" && s.From > s.To {
		return errors.New("scope: from after to")
	}
	if len(s.Instrument) > 64 || len(s.AssetClass) > 64 {
		return errors.New("scope: value longer than 64 chars")
	}
	if q.Capital.Set && len(q.Capital.V.Text()) > 64 {
		return errors.New("capital: literal longer than 64 chars")
	}
	if q.RF.Set && len(q.RF.V.Text()) > 64 {
		return errors.New("rf: literal longer than 64 chars")
	}
	if len(q.Rules) > 32 {
		return errors.New("rules: more than 32")
	}
	for i := range q.Rules {
		if err := q.Rules[i].validate(); err != nil {
			return fmt.Errorf("rules[%d]: %w", i, err)
		}
	}
	return nil
}

func checkDate(s string) error {
	if s == "" {
		return nil
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return fmt.Errorf("bad date %q", s)
	}
	return nil
}
