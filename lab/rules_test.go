package lab

import (
	"encoding/json"
	"strings"
	"testing"
)

func closedFills(sym, entryTS, exitTS, qty, entryProceeds, exitProceeds,
	comm, realized string) []Fill {
	e := mk("A", sym, entryTS, "entry", "O", qty, entryProceeds, comm, "0")
	e.OrderType = "MKT"
	x := mk("A", sym, exitTS, "exit", "C", "-"+qty, exitProceeds, comm, realized)
	x.OrderType = "MKT"
	return []Fill{e, x}
}

func TestRulesDropEpisode(t *testing.T) {
	fills := append(
		closedFills("ACME", "2026-01-05T09:30:00", "2026-01-05T10:30:00",
			"2", "-20", "30", "-1", "8"),
		closedFills("BETA", "2026-01-05T09:30:00", "2026-01-05T11:00:00",
			"1", "-10", "20", "-1", "9")...)
	q, err := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"capital":"1000","rf":"0",
		"rules":[{"op":"drop_episode","where":[{"field":"symbol","eq":"ACME"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	ans, err := Evaluate(fills, nil, q)
	if err != nil {
		t.Fatal(err)
	}
	if !ans.Answerable || len(ans.Missing) != 0 {
		t.Fatalf("answerable %v missing %v", ans.Answerable, ans.Missing)
	}
	base := ans.Baseline.Summary
	if base.Trades != 2 || base.Realized.Text() != "17" || base.Commission.Text() != "-4" {
		t.Errorf("baseline %+v", base)
	}
	cf := ans.Counterfactual.Summary
	if cf.Trades != 1 || cf.Realized.Text() != "9" {
		t.Errorf("counterfactual %+v", cf)
	}
	if ans.Delta.Realized.Text() != "-8" || ans.Delta.Trades != -1 {
		t.Errorf("delta realized=%s trades=%d", ans.Delta.Realized.Text(), ans.Delta.Trades)
	}
	if ans.Affected.TradesDropped != 1 || ans.Affected.TradesChanged != 0 ||
		ans.Affected.RealizedDropped.Text() != "8" ||
		ans.Affected.RealizedChanged.Text() != "0" {
		t.Errorf("affected %+v", ans.Affected)
	}
	if ans.Affected.ShareOfBaselineRealized == nil ||
		ans.Affected.ShareOfBaselineRealized.String() != "-0.470588" {
		t.Errorf("share %v", ans.Affected.ShareOfBaselineRealized)
	}
	if len(ans.AffectedRows) != 1 || ans.AffectedRows[0].Symbol != "ACME" ||
		ans.AffectedRows[0].CfRealized != nil ||
		ans.AffectedRows[0].Realized.Text() != "8" ||
		ans.AffectedRows[0].Change.Text() != "-8" {
		t.Errorf("affected rows %+v", ans.AffectedRows)
	}
	// Drop-all by entry_min: zero-trade counterfactual, null ratios.
	q2, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"capital":"1000","rules":[{"op":"drop_episode",
		"where":[{"field":"entry_min","lt":600}]}]}`))
	ans2, err := Evaluate(fills, nil, q2)
	if err != nil {
		t.Fatal(err)
	}
	if ans2.Counterfactual.Summary.Trades != 0 ||
		ans2.Counterfactual.Summary.Realized.Text() != "0" {
		t.Errorf("drop all cf %+v", ans2.Counterfactual.Summary)
	}
	if ans2.Delta.Realized.Text() != "-17" || ans2.Delta.WinRate != nil {
		t.Errorf("drop all delta %+v", ans2.Delta)
	}
}

func TestRulesUnderlyingField(t *testing.T) {
	a := closedFills("ACME 18SEP26 650 C", "2026-01-05T09:30:00", "2026-01-05T10:30:00",
		"1", "-20", "30", "-1", "8")
	b := closedFills("BETA 18SEP26 500 P", "2026-01-05T09:30:00", "2026-01-05T11:00:00",
		"1", "-10", "20", "-1", "9")
	for i := range a {
		a[i].Underlying, a[i].AssetCategory = "ACME", "Options"
	}
	for i := range b {
		b[i].Underlying, b[i].AssetCategory = "BETA", "Options"
	}
	fills := append(a, b...)
	q, err := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"capital":"1000","rf":"0",
		"rules":[{"op":"drop_episode","where":[{"field":"underlying","eq":"ACME"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	ans, err := Evaluate(fills, nil, q)
	if err != nil {
		t.Fatal(err)
	}
	if !ans.Answerable || ans.Counterfactual.Summary.Trades != 1 ||
		ans.Counterfactual.Summary.Realized.Text() != "9" ||
		ans.Delta.Realized.Text() != "-8" {
		t.Fatalf("answerable %v cf %+v delta %s", ans.Answerable,
			ans.Counterfactual.Summary, ans.Delta.Realized.Text())
	}
	for i := range fills {
		fills[i].Underlying = ""
	}
	q2, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"capital":"1000","rules":[{"op":"drop_episode",
		"where":[{"field":"underlying","eq":"ACME"}]}]}`))
	ans2, err := Evaluate(fills, nil, q2)
	if err != nil {
		t.Fatal(err)
	}
	if ans2.Answerable || len(ans2.Missing) != 1 || ans2.Missing[0] != "underlying" {
		t.Errorf("missing-mode answerable=%v missing=%v", ans2.Answerable, ans2.Missing)
	}
}

func TestRulesScaleFees(t *testing.T) {
	fills := closedFills("ACME", "2026-01-05T09:30:00", "2026-01-05T10:30:00",
		"2", "-20", "40", "-1", "18")
	for _, tc := range []struct {
		name, fees, realized, comm, changed string
	}{
		{"keep", "keep", "8", "-2", "-10"},
		{"scale", "scale", "9", "-1", "-9"},
	} {
		fees := ""
		if tc.fees != "keep" {
			fees = `,"fees":"` + tc.fees + `"`
		}
		q, err := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
			"capital":"1000","rules":[{"op":"scale","factor":0.5` + fees + `}]}`))
		if err != nil {
			t.Fatal(err)
		}
		ans, err := Evaluate(fills, nil, q)
		if err != nil {
			t.Fatal(err)
		}
		cf := ans.Counterfactual.Summary
		if cf.Realized.Text() != tc.realized || cf.Commission.Text() != tc.comm {
			t.Errorf("%s: realized=%s comm=%s", tc.name,
				cf.Realized.Text(), cf.Commission.Text())
		}
		if ans.Counterfactual.Summary.Realized.Text() !=
			ans.Baseline.Summary.Realized.Add(ans.Delta.Realized).Text() {
			t.Errorf("%s: delta reconciliation failed", tc.name)
		}
		if ans.Delta.Realized.Text() != tc.changed {
			t.Errorf("%s: delta realized %s", tc.name, ans.Delta.Realized.Text())
		}
		if ans.Affected.TradesChanged != 1 || ans.Affected.TradesDropped != 0 ||
			ans.Affected.RealizedChanged.Text() != tc.changed {
			t.Errorf("%s: affected %+v", tc.name, ans.Affected)
		}
		// qty and entry_notional scale with factor; exact literals survive.
		b, _ := json.Marshal(ans)
		if strings.Contains(string(b), "e-") {
			t.Errorf("%s: float exponent leaked: %.120s", tc.name, b)
		}
	}
	// Multiply exact literal: 0.3 * 0.1 = 0.03 (no float residue).
	fills2 := closedFills("ACME", "2026-01-05T09:30:00", "2026-01-05T10:30:00",
		"1", "-100", "100.3", "0", "0.3")
	q, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"rules":[{"op":"scale","factor":"0.1"}]}`))
	ans, err := Evaluate(fills2, nil, q)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Counterfactual.Summary.Realized.Text() != "0.03" ||
		ans.Delta.Realized.Text() != "-0.27" {
		t.Errorf("exact scale realized=%s delta=%s",
			ans.Counterfactual.Summary.Realized.Text(), ans.Delta.Realized.Text())
	}
}

func TestRulesScaleChangesSizedFields(t *testing.T) {
	fills := closedFills("ACME", "2026-01-05T09:30:00", "2026-01-05T10:30:00",
		"2", "-20", "40", "-1", "18")
	q, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"rules":[{"op":"scale","factor":"0.5"}]}`))
	ans, err := Evaluate(fills, nil, q)
	if err != nil {
		t.Fatal(err)
	}
	// Re-derive the scaled episode through a second report build.
	led := Build(fills)
	ep := led.Episodes[0]
	scaleEp(&ep, dec("0.5"), "keep")
	if ep.Qty.Text() != "1" || ep.EntryNotional.Text() != "10" {
		t.Errorf("scaled episode qty=%s notional=%s",
			ep.Qty.Text(), ep.EntryNotional.Text())
	}
	if ans.Counterfactual.Summary.Turnover != nil {
		t.Error("turnover should be null without capital")
	}
}

func TestRulesFlipIdentityAndChanged(t *testing.T) {
	fills := closedFills("ACME", "2026-01-05T09:30:00", "2026-01-05T10:30:00",
		"2", "-20", "40", "-1", "18")
	q, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"capital":"1000","rules":[{"op":"flip"}]}`))
	ans, err := Evaluate(fills, nil, q)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Counterfactual.Summary.Realized.Text() != "-22" {
		t.Errorf("flip realized %s", ans.Counterfactual.Summary.Realized.Text())
	}
	if ans.Counterfactual.Summary.ShortTrades != 1 ||
		ans.Counterfactual.Summary.LongTrades != 0 {
		t.Errorf("flip sides %+v", ans.Counterfactual.Summary)
	}
	if ans.Counterfactual.Summary.Commission.Text() != "-2" {
		t.Errorf("flip fees %s", ans.Counterfactual.Summary.Commission.Text())
	}
	if ans.Delta.Realized.Text() != "-40" ||
		ans.Affected.TradesChanged != 1 ||
		ans.Affected.RealizedChanged.Text() != "-40" {
		t.Errorf("flip delta/affected %s %+v", ans.Delta.Realized.Text(), ans.Affected)
	}
	// Flip twice is the identity.
	q2, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"rules":[{"op":"flip"},{"op":"flip"}]}`))
	ans2, err := Evaluate(fills, nil, q2)
	if err != nil {
		t.Fatal(err)
	}
	if ans2.Delta.Realized.Text() != "0" || ans2.Affected.TradesChanged != 0 ||
		ans2.Counterfactual.Summary.ShortTrades != 0 {
		t.Errorf("double flip %+v %+v", ans2.Delta, ans2.Affected)
	}
}

func TestRulesAnswerableAndUnknownValues(t *testing.T) {
	csv := closedFills("ACME", "2026-01-05T09:30:00", "2026-01-05T10:30:00",
		"2", "-20", "30", "-1", "8")
	for i := range csv {
		csv[i].OrderType = ""
		csv[i].Exchange = ""
	}
	q, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"rules":[{"op":"drop_episode",
		"where":[{"field":"entry_order_types","includes":"market"}]}]}`))
	ans, err := Evaluate(csv, nil, q)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Answerable || len(ans.Missing) != 1 || ans.Missing[0] != "order_type" {
		t.Errorf("order type missing %v %v", ans.Answerable, ans.Missing)
	}
	if ans.Counterfactual != nil || ans.Delta != nil || ans.Baseline == nil {
		t.Errorf("unanswerable envelope counterfactual=%v delta=%v", ans.Counterfactual, ans.Delta)
	}
	// Exchange absent across scope names the field itself.
	q2, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"rules":[{"op":"drop_episode","where":[{"field":"exchange","eq":"SMART"}]}]}`))
	ans2, _ := Evaluate(csv, nil, q2)
	if ans2.Answerable || len(ans2.Missing) != 1 || ans2.Missing[0] != "exchange" {
		t.Errorf("exchange missing %v %v", ans2.Answerable, ans2.Missing)
	}

	// Mixed book: one Flex episode has order types, a CSV episode does not.
	mixed := append([]Fill{}, closedFills("ACME", "2026-01-05T09:30:00",
		"2026-01-05T10:30:00", "2", "-20", "30", "-1", "8")...)
	csvEp := closedFills("BETA", "2026-01-05T09:31:00", "2026-01-05T10:31:00",
		"1", "-10", "20", "-1", "9")
	for i := range csvEp {
		csvEp[i].OrderType = ""
	}
	mixed = append(mixed, csvEp...)
	q3, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"rules":[{"op":"drop_episode",
		"where":[{"field":"entry_order_types","includes":"market"}]}]}`))
	ans3, err := Evaluate(mixed, nil, q3)
	if err != nil {
		t.Fatal(err)
	}
	if !ans3.Answerable || ans3.Counterfactual.Summary.Trades != 1 {
		t.Errorf("mixed answerable=%v trades=%d", ans3.Answerable,
			ans3.Counterfactual.Summary.Trades)
	}
	if ans3.Coverage.RuleUnknown != 1 || ans3.Affected.TradesDropped != 1 {
		t.Errorf("mixed coverage unknown=%d dropped=%d",
			ans3.Coverage.RuleUnknown, ans3.Affected.TradesDropped)
	}

	// Left-censored episode has no entry clock: unknown keeps it and counts.
	left := mk("A", "BETA", "2026-01-05T11:00:00", "exit", "C", "-1", "20", "-1", "9")
	left.OrderType = ""
	book := append(append([]Fill{}, closedFills("ACME", "2026-01-05T09:30:00",
		"2026-01-05T10:30:00", "2", "-20", "30", "-1", "8")...), left)
	q4, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"rules":[{"op":"drop_episode","where":[{"field":"entry_min","lt":600}]}]}`))
	ans4, err := Evaluate(book, nil, q4)
	if err != nil {
		t.Fatal(err)
	}
	if ans4.Counterfactual.Summary.Trades != 1 ||
		ans4.Coverage.RuleUnknown != 1 || ans4.Affected.TradesDropped != 1 {
		t.Errorf("left-censored rule: cf=%d unknown=%d dropped=%d",
			ans4.Counterfactual.Summary.Trades, ans4.Coverage.RuleUnknown,
			ans4.Affected.TradesDropped)
	}
}

func TestRulesOrderMatters(t *testing.T) {
	fills := closedFills("ACME", "2026-01-05T09:30:00", "2026-01-05T10:30:00",
		"2", "-20", "40", "-1", "10")
	q1, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"rules":[{"op":"scale","factor":2},
		{"op":"drop_episode","where":[{"field":"realized","gt":15}]}]}`))
	ans1, err := Evaluate(fills, nil, q1)
	if err != nil {
		t.Fatal(err)
	}
	if ans1.Counterfactual.Summary.Trades != 0 {
		t.Errorf("scale-then-drop should drop: %d trades",
			ans1.Counterfactual.Summary.Trades)
	}
	q2, _ := ParseQuery([]byte(`{"scope":{"from":"2026-01-05","to":"2026-01-05"},
		"rules":[{"op":"drop_episode","where":[{"field":"realized","gt":15}]},
		{"op":"scale","factor":2}]}`))
	ans2, err := Evaluate(fills, nil, q2)
	if err != nil {
		t.Fatal(err)
	}
	if ans2.Counterfactual.Summary.Trades != 1 ||
		ans2.Counterfactual.Summary.Realized.Text() != "22" {
		t.Errorf("drop-then-scale cf %+v", ans2.Counterfactual.Summary)
	}
}

func TestQueryStrictDecode(t *testing.T) {
	good := `{"scope":{"from":"2025-01-01","to":"2025-12-31",
		"instrument":"CL","asset_class":""},"capital":"100000","rf":"0",
		"rules":[{"op":"drop_episode","where":[{"field":"entry_min","lt":600}]},
		{"op":"scale","factor":"0.5","fees":"keep","where":[{"field":"side","in":["long"]}]},
		{"op":"flip","where":[{"field":"realized","lte":"-10"}]}]}`
	q, err := ParseQuery([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if !q.Capital.Set || q.Capital.V.Text() != "100000" ||
		!q.RF.Set || q.RF.V.Text() != "0" {
		t.Errorf("params %+v %+v", q.Capital, q.RF)
	}
	if len(q.Rules) != 3 || q.Rules[1].Factor.Text() != "0.5" {
		t.Errorf("rules %+v", q.Rules)
	}
	bad := []string{
		`{"bogus":1}`,
		`{"scope":{"bogus":"x"}}`,
		`{"scope":{"from":"2026/01/01"}}`,
		`{"scope":{"from":"2026-02-01","to":"2026-01-01"}}`,
		`{"rules":[{"op":"drop_fill","where":[]}]}`,
		`{"rules":[{"op":"drop_episode","where":[{"field":"nope","eq":1}]}]}`,
		`{"rules":[{"op":"drop_episode","where":[{"field":"entry_min","includes":"x"}]}]}`,
		`{"rules":[{"op":"drop_episode","where":[{"field":"symbol","lt":"A"}]}]}`,
		`{"rules":[{"op":"drop_episode","where":[{"field":"entry_min","op":"lt","value":3}]}]}`,
		`{"rules":[{"op":"drop_episode","where":[{"field":"entry_min","lt":3,"gt":1}]}]}`,
		`{"rules":[{"op":"drop_episode","where":[{"field":"symbol","eq":"A","extra":1}]}]}`,
		`{"rules":[{"op":"drop_episode"}]}`,
		`{"rules":[{"op":"scale","where":[{"field":"side","eq":"long"}]}]}`,
		`{"rules":[{"op":"scale","factor":"0.5","fees":"bogus"}]}`,
		`{"rules":[{"op":"scale","factor":"0.5","where":[]}],"extra":1}`,
		`{"rules":[{"op":"flip","factor":"0.5"}]}`,
		`{"rules":[{"op":"flip","where":[{"field":"side","eq":"long"}]}]} trailing`,
		`{"capital":"not-a-number"}`,
		`{"rules":[{"op":"drop_episode","where":[{"field":"entry_min","in":[]}]}]}`,
		`{"rules":[{"op":"drop_episode","where":[{"field":"symbol","eq":"` +
			strings.Repeat("A", 65) + `"}]}]}`,
	}
	for _, b := range bad {
		if _, err := ParseQuery([]byte(b)); err == nil {
			t.Errorf("should reject: %s", b)
		}
	}
	// Caps: 33 rules, 17 conditions.
	rule := `{"op":"flip"}`
	rules := make([]string, 33)
	for i := range rules {
		rules[i] = rule
	}
	if _, err := ParseQuery([]byte(`{"rules":[` + strings.Join(rules, ",") + `]}`)); err == nil {
		t.Error("33 rules should be rejected")
	}
	conds := make([]string, 17)
	for i := range conds {
		conds[i] = `{"field":"side","eq":"long"}`
	}
	if _, err := ParseQuery([]byte(`{"rules":[{"op":"drop_episode","where":[` +
		strings.Join(conds, ",") + `]}]}`)); err == nil {
		t.Error("17 conditions should be rejected")
	}
}
