package lab

import "fmt"

// FillRow is one snapshot row's literal text as stored: numeric fields are
// the report's exact JSON literals ("" = unprinted), never floats.
type FillRow struct {
	Account, Key  string
	JobID, Seq    int64
	ExecTS, Date  string
	Symbol        string
	AssetCategory string
	Exchange      string
	Currency      string
	Role          string
	Forex         bool
	Side          string
	OrderType     string
	TradeID       string
	ExecID        string
	OrderID       string
	Model         string
	Underlying    string
	Code          string
	Qty           string
	Price         string
	ClosePrice    string
	Proceeds      string
	Comm          string
	Basis         string
	Realized      string
	Multiplier    string
}

// Fill is one statement fill: identity and attributes in plain text,
// numeric fields exact with presence flags (absent is not zero).
type Fill struct {
	Account, Key  string
	JobID, Seq    int64
	ExecTS, Date  string
	Symbol        string
	AssetCategory string
	Exchange      string
	Currency      string
	Role          string
	Forex         bool
	Side          string
	OrderType     string
	TradeID       string
	ExecID        string
	OrderID       string
	Model         string
	Underlying    string
	Code          string

	Qty        Dec
	Price      Dec
	ClosePrice Dec
	Proceeds   Dec
	Comm       Dec
	Basis      Dec
	Realized   Dec
	Mult       Dec

	HasQty, HasPrice, HasClosePrice, HasProceeds bool
	HasComm, HasBasis, HasRealized, HasMult      bool
}

// ParseFill turns a snapshot row into a Fill, parsing every non-empty
// numeric literal into an exact Dec.
func ParseFill(r FillRow) (Fill, error) {
	f := Fill{
		Account: r.Account, Key: r.Key, JobID: r.JobID, Seq: r.Seq,
		ExecTS: r.ExecTS, Date: r.Date, Symbol: r.Symbol,
		AssetCategory: r.AssetCategory, Exchange: r.Exchange,
		Currency: r.Currency, Role: r.Role, Forex: r.Forex,
		Side: r.Side, OrderType: r.OrderType, TradeID: r.TradeID,
		ExecID: r.ExecID, OrderID: r.OrderID, Model: r.Model,
		Underlying: r.Underlying, Code: r.Code,
	}
	var err error
	if f.Qty, f.HasQty, err = optDec(r.Qty, "quantity"); err != nil {
		return Fill{}, err
	}
	if f.Price, f.HasPrice, err = optDec(r.Price, "price"); err != nil {
		return Fill{}, err
	}
	if f.ClosePrice, f.HasClosePrice, err = optDec(r.ClosePrice, "close_price"); err != nil {
		return Fill{}, err
	}
	if f.Proceeds, f.HasProceeds, err = optDec(r.Proceeds, "proceeds"); err != nil {
		return Fill{}, err
	}
	if f.Comm, f.HasComm, err = optDec(r.Comm, "comm"); err != nil {
		return Fill{}, err
	}
	if f.Basis, f.HasBasis, err = optDec(r.Basis, "basis"); err != nil {
		return Fill{}, err
	}
	if f.Realized, f.HasRealized, err = optDec(r.Realized, "realized"); err != nil {
		return Fill{}, err
	}
	if f.Mult, f.HasMult, err = optDec(r.Multiplier, "multiplier"); err != nil {
		return Fill{}, err
	}
	return f, nil
}

func optDec(lit, name string) (Dec, bool, error) {
	if lit == "" {
		return Dec{}, false, nil
	}
	d, err := ParseDec(lit)
	if err != nil {
		return Dec{}, false, fmt.Errorf("%s: %w", name, err)
	}
	return d, true, nil
}
