package lab

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Cond is one episode-field comparison: {"field":"entry_min","lt":600}.
type Cond struct {
	Field string
	Op    string
	Raw   json.RawMessage
}

var condOps = map[string]bool{
	"eq": true, "ne": true, "in": true, "nin": true, "lt": true,
	"lte": true, "gt": true, "gte": true, "includes": true, "excludes": true,
}

func (c *Cond) UnmarshalJSON(b []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("condition: %w", err)
	}
	f, ok := m["field"]
	if !ok {
		return errors.New("condition: missing field")
	}
	if err := json.Unmarshal(f, &c.Field); err != nil {
		return fmt.Errorf("condition.field: %w", err)
	}
	c.Op, c.Raw = "", nil
	for k, v := range m {
		if k == "field" {
			continue
		}
		if !condOps[k] {
			return fmt.Errorf("condition: unknown op %q", k)
		}
		if c.Op != "" {
			return errors.New("condition: exactly one op required")
		}
		c.Op, c.Raw = k, v
	}
	if c.Op == "" {
		return errors.New("condition: missing op")
	}
	return nil
}

// Rule is one episode-level rule; strict decode rejects unknown keys and ops.
type Rule struct {
	Op     string
	Where  []Cond
	Factor *Dec
	Fees   string
}

func (r *Rule) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) == 0 || string(t) == "null" {
		return errors.New("rule: null")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(t, &m); err != nil {
		return fmt.Errorf("rule: %w", err)
	}
	opRaw, ok := m["op"]
	if !ok {
		return errors.New("rule: missing op")
	}
	var op string
	if err := json.Unmarshal(opRaw, &op); err != nil {
		return fmt.Errorf("rule.op: %w", err)
	}
	allowed := map[string]bool{"op": true}
	switch op {
	case "drop_episode", "flip":
		allowed["where"] = true
	case "scale":
		allowed["where"] = true
		allowed["factor"] = true
		allowed["fees"] = true
	default:
		return fmt.Errorf("unknown op %q", op)
	}
	for k := range m {
		if !allowed[k] {
			return fmt.Errorf("%s: unknown key %q", op, k)
		}
	}
	r.Op, r.Where, r.Factor, r.Fees = op, nil, nil, ""
	if w, ok := m["where"]; ok {
		if err := json.Unmarshal(w, &r.Where); err != nil {
			return fmt.Errorf("%s.where: %w", op, err)
		}
	}
	if f, ok := m["factor"]; ok {
		var d Dec
		if err := d.UnmarshalJSON(f); err != nil {
			return errors.New("scale.factor: bad decimal literal")
		}
		r.Factor = &d
	}
	if f, ok := m["fees"]; ok {
		if err := json.Unmarshal(f, &r.Fees); err != nil {
			return fmt.Errorf("scale.fees: %w", err)
		}
	}
	return nil
}

func (r Rule) validate() error {
	if len(r.Where) > 16 {
		return errors.New("more than 16 conditions")
	}
	for _, c := range r.Where {
		if _, err := compileCond(c); err != nil {
			return err
		}
	}
	switch r.Op {
	case "drop_episode":
		if len(r.Where) == 0 {
			return errors.New("drop_episode: where required")
		}
		if r.Factor != nil || r.Fees != "" {
			return errors.New("drop_episode: takes only where")
		}
	case "flip":
		if r.Factor != nil || r.Fees != "" {
			return errors.New("flip: takes only where")
		}
	case "scale":
		if r.Factor == nil {
			return errors.New("scale: factor required")
		}
		if r.Fees != "" && r.Fees != "keep" && r.Fees != "scale" {
			return fmt.Errorf("scale: bad fees %q", r.Fees)
		}
	default:
		return fmt.Errorf("unknown op %q", r.Op)
	}
	return nil
}

type fieldKind int

const (
	kindString fieldKind = iota
	kindNum
	kindSet
)

var fieldKinds = map[string]fieldKind{
	"symbol": kindString, "side": kindString, "asset_category": kindString,
	"exchange": kindString, "currency": kindString, "status": kindString,
	"entry_min": kindNum, "exit_min": kindNum, "entry_hour": kindNum,
	"entry_weekday": kindNum, "exit_weekday": kindNum, "hold_seconds": kindNum,
	"qty": kindNum, "entry_notional": kindNum, "realized": kindNum,
	"entry_fills": kindNum, "exit_fills": kindNum,
	"entry_order_types": kindSet, "exit_order_types": kindSet,
}

// sourceField names the statement field a rule condition depends on.
func sourceField(field string) string {
	if field == "entry_order_types" || field == "exit_order_types" {
		return "order_type"
	}
	return field
}

type compiledCond struct {
	field string
	kind  fieldKind
	op    string
	s     string
	ss    []string
	d     Dec
	ds    []Dec
}

func rawString(raw json.RawMessage) (string, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", errors.New("expected string")
	}
	if len(s) > 64 {
		return "", errors.New("string longer than 64 chars")
	}
	return s, nil
}

func rawDec(raw json.RawMessage) (Dec, error) {
	var d Dec
	if err := d.UnmarshalJSON(raw); err != nil {
		return Dec{}, errors.New("expected decimal literal")
	}
	if len(d.Text()) > 64 {
		return Dec{}, errors.New("literal longer than 64 chars")
	}
	return d, nil
}

func compileCond(c Cond) (*compiledCond, error) {
	kind, ok := fieldKinds[c.Field]
	if !ok {
		return nil, fmt.Errorf("unknown field %q", c.Field)
	}
	cc := &compiledCond{field: c.Field, kind: kind, op: c.Op}
	var err error
	switch kind {
	case kindString:
		switch c.Op {
		case "eq", "ne":
			cc.s, err = rawString(c.Raw)
		case "in", "nin":
			var arr []json.RawMessage
			if e := json.Unmarshal(c.Raw, &arr); e != nil || len(arr) == 0 {
				return nil, fmt.Errorf("%s on %s needs a non-empty array", c.Op, c.Field)
			}
			for _, r := range arr {
				s, e := rawString(r)
				if e != nil {
					return nil, e
				}
				cc.ss = append(cc.ss, s)
			}
		default:
			return nil, fmt.Errorf("op %q not valid for string field %s", c.Op, c.Field)
		}
	case kindNum:
		switch c.Op {
		case "eq", "ne", "lt", "lte", "gt", "gte":
			cc.d, err = rawDec(c.Raw)
		case "in", "nin":
			var arr []json.RawMessage
			if e := json.Unmarshal(c.Raw, &arr); e != nil || len(arr) == 0 {
				return nil, fmt.Errorf("%s on %s needs a non-empty array", c.Op, c.Field)
			}
			for _, r := range arr {
				d, e := rawDec(r)
				if e != nil {
					return nil, e
				}
				cc.ds = append(cc.ds, d)
			}
		default:
			return nil, fmt.Errorf("op %q not valid for numeric field %s", c.Op, c.Field)
		}
	case kindSet:
		switch c.Op {
		case "includes", "excludes":
			cc.s, err = rawString(c.Raw)
		default:
			return nil, fmt.Errorf("op %q not valid for order-type field %s", c.Op, c.Field)
		}
	}
	if err != nil {
		return nil, err
	}
	return cc, nil
}

func containsStr(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func stringField(ep Episode, field string) (string, bool) {
	var v string
	switch field {
	case "symbol":
		v = ep.Symbol
	case "side":
		v = ep.Side
	case "asset_category":
		v = ep.AssetCategory
	case "exchange":
		v = ep.Exchange
	case "currency":
		v = ep.Currency
	case "status":
		v = ep.Status
	default:
		return "", false
	}
	return v, v != ""
}

func numField(ep Episode, field string) (Dec, bool) {
	switch field {
	case "entry_min":
		if ep.EntryMin != nil {
			return DecFromInt(int64(*ep.EntryMin)), true
		}
	case "exit_min":
		if ep.ExitMin != nil {
			return DecFromInt(int64(*ep.ExitMin)), true
		}
	case "entry_hour":
		if ep.EntryHour != nil {
			return DecFromInt(int64(*ep.EntryHour)), true
		}
	case "entry_weekday":
		if ep.EntryWeekday != nil {
			return DecFromInt(int64(*ep.EntryWeekday)), true
		}
	case "exit_weekday":
		if ep.ExitWeekday != nil {
			return DecFromInt(int64(*ep.ExitWeekday)), true
		}
	case "hold_seconds":
		if ep.HoldSeconds != nil {
			return DecFromInt(*ep.HoldSeconds), true
		}
	case "qty":
		return ep.Qty, true
	case "entry_notional":
		return ep.EntryNotional, true
	case "realized":
		return ep.Realized, true
	case "entry_fills":
		return DecFromInt(int64(ep.EntryFills)), true
	case "exit_fills":
		return DecFromInt(int64(ep.ExitFills)), true
	}
	return Dec{}, false
}

func setField(ep Episode, field string) ([]string, bool) {
	switch field {
	case "entry_order_types":
		return ep.EntryOrderTypes, len(ep.EntryOrderTypes) > 0
	case "exit_order_types":
		return ep.ExitOrderTypes, len(ep.ExitOrderTypes) > 0
	}
	return nil, false
}

func (c *compiledCond) eval(ep Episode) (match, known bool) {
	switch c.kind {
	case kindString:
		v, ok := stringField(ep, c.field)
		if !ok {
			return false, false
		}
		switch c.op {
		case "eq":
			return v == c.s, true
		case "ne":
			return v != c.s, true
		case "in":
			return containsStr(c.ss, v), true
		default: // nin
			return !containsStr(c.ss, v), true
		}
	case kindNum:
		v, ok := numField(ep, c.field)
		if !ok {
			return false, false
		}
		switch c.op {
		case "eq":
			return v.Cmp(c.d) == 0, true
		case "ne":
			return v.Cmp(c.d) != 0, true
		case "lt":
			return v.Cmp(c.d) < 0, true
		case "lte":
			return v.Cmp(c.d) <= 0, true
		case "gt":
			return v.Cmp(c.d) > 0, true
		case "gte":
			return v.Cmp(c.d) >= 0, true
		case "in":
			for _, x := range c.ds {
				if v.Cmp(x) == 0 {
					return true, true
				}
			}
			return false, true
		default: // nin
			for _, x := range c.ds {
				if v.Cmp(x) == 0 {
					return false, true
				}
			}
			return true, true
		}
	case kindSet:
		v, ok := setField(ep, c.field)
		if !ok {
			return false, false
		}
		has := containsStr(v, c.s)
		if c.op == "includes" {
			return has, true
		}
		return !has, true
	}
	return false, false
}

// matchAll is AND: a known false condition decides false; unknown values only
// matter while every known condition holds.
func matchAll(ccs []*compiledCond, ep Episode) (match, unknown bool) {
	unknown = false
	for _, cc := range ccs {
		m, ok := cc.eval(ep)
		if !ok {
			unknown = true
			continue
		}
		if !m {
			return false, false
		}
	}
	if unknown {
		return false, true
	}
	return true, false
}

func scopeHasField(eps []Episode, field string) bool {
	if len(eps) == 0 {
		return true
	}
	kind := fieldKinds[field]
	for _, ep := range eps {
		switch kind {
		case kindString:
			if _, ok := stringField(ep, field); ok {
				return true
			}
		case kindNum:
			if _, ok := numField(ep, field); ok {
				return true
			}
		case kindSet:
			if _, ok := setField(ep, field); ok {
				return true
			}
		}
	}
	return false
}

func scaleEp(ep *Episode, factor Dec, fees string) {
	if fees == "scale" {
		ep.Realized = ep.Realized.Mul(factor)
		ep.Commission = ep.Commission.Mul(factor)
	} else {
		gross := ep.Realized.Sub(ep.Commission)
		ep.Realized = gross.Mul(factor).Add(ep.Commission)
	}
	ep.EntryNotional = ep.EntryNotional.Mul(factor)
	ep.Qty = ep.Qty.Mul(factor)
}

func flipEp(ep *Episode) {
	ep.Realized = ep.Realized.Sub(ep.Commission).Neg().Add(ep.Commission)
	if ep.Side == "long" {
		ep.Side = "short"
	} else if ep.Side == "short" {
		ep.Side = "long"
	}
}
