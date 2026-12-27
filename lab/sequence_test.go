package lab

import (
	"testing"
)

func oneClosed(sym, entryTS, exitTS, realized string) []Fill {
	return closedFills(sym, entryTS, exitTS, "1", "-10", "20", "0", realized)
}

func evalRules(t *testing.T, fills []Fill, rules string) Answer {
	t.Helper()
	q, err := ParseQuery([]byte(`{"capital":"1000","rules":` + rules + `}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ans, err := Evaluate(fills, nil, q)
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	return ans
}

func TestSequenceMaxEntriesPerDay(t *testing.T) {
	var fills []Fill
	fills = append(fills, oneClosed("AAA", "2026-01-05T09:30:00", "2026-01-05T09:45:00", "10")...)
	fills = append(fills, oneClosed("BBB", "2026-01-05T10:00:00", "2026-01-05T10:15:00", "10")...)
	fills = append(fills, oneClosed("CCC", "2026-01-05T11:00:00", "2026-01-05T11:15:00", "10")...)
	fills = append(fills, oneClosed("DDD", "2026-01-06T09:30:00", "2026-01-06T09:45:00", "10")...)
	ans := evalRules(t, fills, `[{"op":"max_entries_per_day","n":2}]`)
	if ans.Baseline.Summary.Trades != 4 ||
		ans.Counterfactual.Summary.Trades != 3 ||
		ans.Counterfactual.Summary.Realized.Text() != "30" {
		t.Errorf("cf trades=%d realized=%s", ans.Counterfactual.Summary.Trades,
			ans.Counterfactual.Summary.Realized.Text())
	}
	if ans.Affected.TradesDropped != 1 ||
		ans.Affected.RealizedDropped.Text() != "10" ||
		ans.Delta.Realized.Text() != "-10" ||
		ans.Coverage.SequenceDropped != 1 {
		t.Errorf("affected %+v delta %s seqdropped %d",
			ans.Affected, ans.Delta.Realized.Text(), ans.Coverage.SequenceDropped)
	}
}

func TestSequenceStopAfterLossesDayAndBook(t *testing.T) {
	var fills []Fill
	fills = append(fills, oneClosed("AAA", "2026-01-05T09:30:00", "2026-01-05T09:45:00", "-5")...)
	fills = append(fills, oneClosed("BBB", "2026-01-05T10:00:00", "2026-01-05T10:15:00", "-3")...)
	fills = append(fills, oneClosed("CCC", "2026-01-05T10:30:00", "2026-01-05T10:45:00", "10")...)
	fills = append(fills, oneClosed("DDD", "2026-01-05T11:00:00", "2026-01-05T11:15:00", "7")...)
	fills = append(fills, oneClosed("EEE", "2026-01-06T09:30:00", "2026-01-06T09:45:00", "4")...)

	day := evalRules(t, fills,
		`[{"op":"stop_after_losses","n":2,"per":"day"}]`)
	if day.Counterfactual.Summary.Trades != 3 ||
		day.Counterfactual.Summary.Realized.Text() != "-4" ||
		day.Affected.TradesDropped != 2 ||
		day.Coverage.SequenceDropped != 2 {
		t.Errorf("per day cf trades=%d realized=%s dropped=%d seq=%d",
			day.Counterfactual.Summary.Trades,
			day.Counterfactual.Summary.Realized.Text(),
			day.Affected.TradesDropped, day.Coverage.SequenceDropped)
	}
	if day.Baseline.Summary.Realized.Text() != "13" ||
		day.Delta.Realized.Text() != "-17" {
		t.Errorf("per day delta %s", day.Delta.Realized.Text())
	}
	// Boundary n=1: the first loss is kept, every later entry that day drops.
	one := evalRules(t, fills,
		`[{"op":"stop_after_losses","n":1,"per":"day"}]`)
	if one.Counterfactual.Summary.Trades != 2 ||
		one.Counterfactual.Summary.Realized.Text() != "-1" {
		t.Errorf("n=1 cf trades=%d realized=%s",
			one.Counterfactual.Summary.Trades,
			one.Counterfactual.Summary.Realized.Text())
	}
	// Book scope never resets: next day's entry is dropped too.
	book := evalRules(t, fills,
		`[{"op":"stop_after_losses","n":2,"per":"book"}]`)
	if book.Counterfactual.Summary.Trades != 2 ||
		book.Counterfactual.Summary.Realized.Text() != "-8" ||
		book.Affected.TradesDropped != 3 {
		t.Errorf("per book cf trades=%d realized=%s dropped=%d",
			book.Counterfactual.Summary.Trades,
			book.Counterfactual.Summary.Realized.Text(), book.Affected.TradesDropped)
	}
}

func TestSequenceDailyLossLimitExact(t *testing.T) {
	var fills []Fill
	fills = append(fills, oneClosed("AAA", "2026-01-05T09:30:00", "2026-01-05T09:45:00", "-400.25")...)
	fills = append(fills, oneClosed("BBB", "2026-01-05T10:00:00", "2026-01-05T10:15:00", "-100.25")...)
	fills = append(fills, oneClosed("CCC", "2026-01-05T10:30:00", "2026-01-05T10:45:00", "100")...)
	fills = append(fills, oneClosed("DDD", "2026-01-05T11:00:00", "2026-01-05T11:15:00", "50")...)
	fills = append(fills, oneClosed("EEE", "2026-01-06T09:30:00", "2026-01-06T09:45:00", "10")...)

	// Sum reaches exactly -500.50 after the second loss; equal triggers stop.
	ans := evalRules(t, fills,
		`[{"op":"daily_loss_limit","amount":"-500.5"}]`)
	if ans.Counterfactual.Summary.Trades != 3 ||
		ans.Counterfactual.Summary.Realized.Text() != "-490.5" {
		t.Errorf("cf trades=%d realized=%s",
			ans.Counterfactual.Summary.Trades,
			ans.Counterfactual.Summary.Realized.Text())
	}
	if ans.Affected.TradesDropped != 2 ||
		ans.Affected.RealizedDropped.Text() != "150" ||
		ans.Delta.Realized.Text() != "-150" {
		t.Errorf("affected %+v delta %s", ans.Affected, ans.Delta.Realized.Text())
	}
	// Just past the limit: -500.51 not reached, no drop.
	loose := evalRules(t, fills,
		`[{"op":"daily_loss_limit","amount":"-500.51"}]`)
	if loose.Affected.TradesDropped != 0 ||
		loose.Counterfactual.Summary.Trades != 5 {
		t.Errorf("loose limit dropped=%d trades=%d",
			loose.Affected.TradesDropped, loose.Counterfactual.Summary.Trades)
	}
}

func TestSequenceCooldownCrossesMidnight(t *testing.T) {
	var fills []Fill
	fills = append(fills, oneClosed("AAA", "2026-01-05T22:00:00", "2026-01-05T23:00:00", "-10")...)
	fills = append(fills, oneClosed("BBB", "2026-01-06T04:59:00", "2026-01-06T05:10:00", "100")...)
	fills = append(fills, oneClosed("CCC", "2026-01-06T05:00:00", "2026-01-06T05:10:00", "5")...)
	fills = append(fills, oneClosed("DDD", "2026-01-06T06:00:00", "2026-01-06T06:10:00", "5")...)
	ans := evalRules(t, fills, `[{"op":"cooldown_after_loss","hours":6}]`)
	if ans.Counterfactual.Summary.Trades != 3 ||
		ans.Counterfactual.Summary.Realized.Text() != "0" {
		t.Errorf("cf trades=%d realized=%s",
			ans.Counterfactual.Summary.Trades,
			ans.Counterfactual.Summary.Realized.Text())
	}
	if ans.Affected.TradesDropped != 1 ||
		ans.Affected.RealizedDropped.Text() != "100" ||
		ans.Coverage.SequenceDropped != 1 {
		t.Errorf("affected %+v seq=%d", ans.Affected, ans.Coverage.SequenceDropped)
	}
	// A losing episode after the cooldown extends it from its own exit.
	fills2 := append([]Fill{}, fills...)
	fills2 = append(fills2,
		oneClosed("EEE", "2026-01-06T05:30:00", "2026-01-06T06:00:00", "-1")...)
	fills2 = append(fills2,
		oneClosed("FFF", "2026-01-06T11:59:00", "2026-01-06T12:30:00", "9")...)
	ans2 := evalRules(t, fills2, `[{"op":"cooldown_after_loss","hours":6}]`)
	// Kept: AAA, CCC, EEE; EEE exits 06:00 and extends cooldown to 12:00,
	// so DDD (06:00) and FFF (11:59) drop.
	if ans2.Affected.TradesDropped != 3 ||
		ans2.Counterfactual.Summary.Trades != 3 ||
		ans2.Counterfactual.Summary.Realized.Text() != "-6" {
		t.Errorf("extended cooldown dropped=%d trades=%d realized=%s",
			ans2.Affected.TradesDropped, ans2.Counterfactual.Summary.Trades,
			ans2.Counterfactual.Summary.Realized.Text())
	}
}

func TestSequenceQueryValidation(t *testing.T) {
	q, err := ParseQuery([]byte(`{"rules":[
		{"op":"max_entries_per_day","n":3},
		{"op":"stop_after_losses","n":2,"per":"book"},
		{"op":"daily_loss_limit","amount":"-500"},
		{"op":"cooldown_after_loss","hours":24}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if *q.Rules[0].N != 3 || q.Rules[1].Per != "book" ||
		q.Rules[2].Amount.Text() != "-500" || *q.Rules[3].Hours != 24 {
		t.Errorf("parsed rules %+v", q.Rules)
	}
	bad := []string{
		`{"rules":[{"op":"max_entries_per_day"}]}`,
		`{"rules":[{"op":"max_entries_per_day","n":0}]}`,
		`{"rules":[{"op":"max_entries_per_day","n":-1}]}`,
		`{"rules":[{"op":"max_entries_per_day","n":"2"}]}`,
		`{"rules":[{"op":"max_entries_per_day","n":2.5}]}`,
		`{"rules":[{"op":"max_entries_per_day","n":2,"where":[]}]}`,
		`{"rules":[{"op":"stop_after_losses","n":2}]}`,
		`{"rules":[{"op":"stop_after_losses","n":2,"per":"week"}]}`,
		`{"rules":[{"op":"stop_after_losses","per":"day"}]}`,
		`{"rules":[{"op":"daily_loss_limit"}]}`,
		`{"rules":[{"op":"daily_loss_limit","amount":"500"}]}`,
		`{"rules":[{"op":"daily_loss_limit","amount":"0"}]}`,
		`{"rules":[{"op":"daily_loss_limit","amount":"-500","n":1}]}`,
		`{"rules":[{"op":"cooldown_after_loss"}]}`,
		`{"rules":[{"op":"cooldown_after_loss","hours":0}]}`,
		`{"rules":[{"op":"cooldown_after_loss","hours":1.5}]}`,
		`{"rules":[{"op":"cooldown_after_loss","hours":4,"factor":"0.5"}]}`,
	}
	for _, b := range bad {
		if _, err := ParseQuery([]byte(b)); err == nil {
			t.Errorf("should reject: %s", b)
		}
	}
}
