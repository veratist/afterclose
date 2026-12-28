package lab

import (
	"testing"
)

func TestSweepsRowsOrderAndDelta(t *testing.T) {
	var fills []Fill
	fills = append(fills, oneClosed("AAA", "2026-01-05T09:30:00", "2026-01-05T09:45:00", "10")...)
	fills = append(fills, oneClosed("AAA", "2026-01-05T10:00:00", "2026-01-05T10:15:00", "5")...)
	fills = append(fills, oneClosed("AAA", "2026-01-05T11:00:00", "2026-01-05T11:15:00", "-2")...)
	fills = append(fills, oneClosed("BBB", "2026-01-05T12:00:00", "2026-01-05T12:15:00", "4")...)
	fills = append(fills, oneClosed("BBB", "2026-01-05T13:00:00", "2026-01-05T13:15:00", "4")...)
	fills = append(fills, oneClosed("CCC", "2026-01-05T14:00:00", "2026-01-05T14:15:00", "100")...)

	sw, err := Sweep(fills, nil, Query{}, []string{"symbol"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if sw.MinN != 2 || sw.BaselineTrades != 6 ||
		sw.BaselineRealized.Text() != "121" {
		t.Errorf("baseline minN=%d trades=%d realized=%s",
			sw.MinN, sw.BaselineTrades, sw.BaselineRealized.Text())
	}
	rows := sw.Rows
	if len(rows) != 2 || rows[0].Value != "AAA" || rows[1].Value != "BBB" {
		t.Fatalf("rows %+v", rows)
	}
	a := rows[0]
	if a.Dim != "symbol" || a.Trades != 3 || a.Realized.Text() != "13" ||
		a.RealizedShare == nil || a.RealizedShare.String() != "0.107438" {
		t.Errorf("AAA row %+v share %v", a, a.RealizedShare)
	}
	if a.Delta.Realized.Text() != "-13" ||
		a.Delta.WinRate == nil || a.Delta.WinRate.String() != "0.166667" ||
		a.Delta.ProfitFactor != nil {
		t.Errorf("AAA delta %+v", a.Delta)
	}
	if rows[1].Realized.Text() != "8" ||
		rows[1].Delta.Realized.Text() != "-8" ||
		sw.Dimensions["symbol"].Missing {
		t.Errorf("BBB row %+v", rows[1])
	}
	// minN boundary: >= minN included.
	sw3, err := Sweep(fills, nil, Query{}, []string{"symbol"}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(sw3.Rows) != 1 || sw3.Rows[0].Value != "AAA" {
		t.Errorf("minN=3 rows %+v", sw3.Rows)
	}
	// Default minN is 5 when not positive.
	swDef, err := Sweep(fills, nil, Query{}, []string{"symbol"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if swDef.MinN != 5 || len(swDef.Rows) != 0 {
		t.Errorf("default minN=%d rows=%d", swDef.MinN, len(swDef.Rows))
	}
}

func TestSweepsMissingDimensionAndErrors(t *testing.T) {
	var fills []Fill
	fills = append(fills, oneClosed("AAA", "2026-01-05T09:30:00", "2026-01-05T09:45:00", "10")...)
	for i := range fills {
		fills[i].Exchange = ""
		fills[i].OrderType = ""
	}
	sw, err := Sweep(fills, nil, Query{}, []string{"symbol", "exchange"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !sw.Dimensions["exchange"].Missing ||
		len(sw.Dimensions["exchange"].Rows) != 0 {
		t.Errorf("exchange dim %+v", sw.Dimensions["exchange"])
	}
	if sw.Dimensions["symbol"].Missing || len(sw.Dimensions["symbol"].Rows) != 1 {
		t.Errorf("symbol dim %+v", sw.Dimensions["symbol"])
	}
	if len(sw.Rows) != 1 || sw.Rows[0].Dim != "symbol" {
		t.Errorf("rows %+v", sw.Rows)
	}
	// Default dims cover all ten names; missing ones stay missing.
	swAll, err := Sweep(fills, nil, Query{}, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(swAll.Dimensions) != len(dimNames) {
		t.Errorf("dims %d", len(swAll.Dimensions))
	}
	if !swAll.Dimensions["exchange"].Missing ||
		!swAll.Dimensions["order_type_entry"].Missing {
		t.Errorf("expected exchange/order_type missing: %+v", swAll.Dimensions)
	}
	if _, err := Sweep(fills, nil, Query{}, []string{"bogus"}, 1); err == nil {
		t.Error("unknown dimension should error")
	}
	if _, err := Sweep(fills, nil, Query{}, []string{"symbol"}, 1); err != nil {
		t.Errorf("valid sweep errored: %v", err)
	}
}

func TestSweepsUnderlyingDimension(t *testing.T) {
	var fills []Fill
	fills = append(fills, oneClosed("AAA 18SEP26 650 C", "2026-01-05T09:30:00", "2026-01-05T09:45:00", "10")...)
	fills = append(fills, oneClosed("BBB 18SEP26 650 C", "2026-01-05T10:00:00", "2026-01-05T10:15:00", "5")...)
	fills = append(fills, oneClosed("CCC", "2026-01-05T11:00:00", "2026-01-05T11:15:00", "100")...)
	for i := range fills {
		if fills[i].Symbol != "CCC" {
			fills[i].Underlying = "ROOT"
		}
	}
	sw, err := Sweep(fills, nil, Query{}, []string{"underlying"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	rows := sw.Rows
	if len(rows) != 1 || rows[0].Dim != "underlying" || rows[0].Value != "ROOT" ||
		rows[0].Trades != 2 || rows[0].Realized.Text() != "15" ||
		rows[0].Delta.Realized.Text() != "-15" {
		t.Fatalf("rows %+v", rows)
	}
	if d := sw.Dimensions["underlying"]; d.Missing || len(d.Rows) != 1 {
		t.Errorf("underlying dim %+v", d)
	}
}

func TestSweepsFragilityShares(t *testing.T) {
	mkEp := func(sym, realized string) Episode {
		ep := newEp(sym, "long", "closed", realized, "100", "0")
		return ep
	}
	eps := []Episode{
		mkEp("A", "50"), mkEp("B", "30"), mkEp("C", "-20"),
		mkEp("D", "10"), mkEp("E", "-40"), mkEp("F", "5"),
	}
	f := Fragility(eps)
	if f.Total.Text() != "35" || len(f.Rows) != 3 {
		t.Fatalf("fragility total=%s rows=%d", f.Total.Text(), len(f.Rows))
	}
	r1, r5, r10 := f.Rows[0], f.Rows[1], f.Rows[2]
	if r1.N != 1 || r1.Realized.Text() != "50" ||
		r1.SignedShare.String() != "1.428571" ||
		r1.AbsShare.String() != "0.322581" ||
		r1.Delta.Realized.Text() != "-50" ||
		r1.Delta.WinRate.String() != "-0.066667" ||
		r1.Delta.ProfitFactor.String() != "-0.833333" {
		t.Errorf("top1 %+v share=%v/%v", r1, r1.SignedShare, r1.AbsShare)
	}
	if r5.N != 5 || r5.Realized.Text() != "30" ||
		r5.SignedShare.String() != "0.857143" ||
		r5.AbsShare.String() != "0.967742" ||
		r5.Delta.Realized.Text() != "-30" ||
		r5.Delta.ProfitFactor != nil {
		t.Errorf("top5 %+v", r5)
	}
	if r10.N != 10 || r10.Realized.Text() != "35" ||
		r10.SignedShare.String() != "1" ||
		r10.AbsShare.String() != "1" ||
		r10.Delta.Realized.Text() != "-35" ||
		r10.Delta.WinRate != nil {
		t.Errorf("top10 %+v", r10)
	}
	if empty := Fragility(nil); len(empty.Rows) != 0 || empty.Total.Sign() != 0 {
		t.Errorf("empty fragility %+v", empty)
	}
}
