package lab

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

const decScale = 1_000_000_000

// Dec is an exact fixed-point decimal scaled by 1e9 (statementkit's scale):
// money literals stay exact and arithmetic rounds half away from zero at
// 1e-9. The zero value is 0; operands are never mutated.
type Dec struct{ v big.Int }

// ParseDec parses a plain decimal literal: optional sign, digits, at most
// 9 fraction digits. No commas, exponents or currency affixes.
func ParseDec(s string) (Dec, error) {
	t := strings.TrimSpace(s)
	if t == "" {
		return Dec{}, errors.New("empty decimal")
	}
	neg := false
	switch t[0] {
	case '-':
		neg, t = true, t[1:]
	case '+':
		t = t[1:]
	}
	whole, frac := t, ""
	if i := strings.IndexByte(t, '.'); i >= 0 {
		whole, frac = t[:i], t[i+1:]
	}
	if whole == "" && frac == "" {
		return Dec{}, fmt.Errorf("bad decimal %q", s)
	}
	if !allDigits(whole) || !allDigits(frac) || len(frac) > 9 {
		return Dec{}, fmt.Errorf("bad decimal %q", s)
	}
	for len(frac) < 9 {
		frac += "0"
	}
	if whole == "" {
		whole = "0"
	}
	var v big.Int
	if _, ok := v.SetString(whole+frac, 10); !ok {
		return Dec{}, fmt.Errorf("bad decimal %q", s)
	}
	if neg {
		v.Neg(&v)
	}
	return Dec{v: v}, nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// DecFromInt is exact integer conversion.
func DecFromInt(n int64) Dec {
	var v big.Int
	v.SetInt64(n)
	v.Mul(&v, big.NewInt(decScale))
	return Dec{v: v}
}

func (d Dec) Sign() int { return d.v.Sign() }

func (d Dec) IsZero() bool { return d.v.Sign() == 0 }

func (d Dec) Cmp(o Dec) int { return d.v.Cmp(&o.v) }

func (d Dec) Neg() Dec {
	var v big.Int
	v.Neg(&d.v)
	return Dec{v: v}
}

func (d Dec) Abs() Dec {
	var v big.Int
	v.Abs(&d.v)
	return Dec{v: v}
}

func (d Dec) Add(o Dec) Dec {
	var v big.Int
	v.Add(&d.v, &o.v)
	return Dec{v: v}
}

func (d Dec) Sub(o Dec) Dec {
	var v big.Int
	v.Sub(&d.v, &o.v)
	return Dec{v: v}
}

// Mul rounds the product half away from zero at the 1e-9 scale.
func (d Dec) Mul(o Dec) Dec {
	var a, b, p big.Int
	a.Abs(&d.v)
	b.Abs(&o.v)
	p.Mul(&a, &b)
	p.Add(&p, big.NewInt(decScale/2))
	p.Quo(&p, big.NewInt(decScale))
	if d.v.Sign()*o.v.Sign() < 0 {
		p.Neg(&p)
	}
	return Dec{v: p}
}

// Div rounds the quotient half away from zero at the 1e-9 scale.
func (d Dec) Div(o Dec) (Dec, error) {
	if o.v.Sign() == 0 {
		return Dec{}, errors.New("division by zero")
	}
	var a, b big.Int
	a.Abs(&d.v)
	b.Abs(&o.v)
	a.Mul(&a, big.NewInt(decScale))
	q, r := new(big.Int).QuoRem(&a, &b, new(big.Int))
	if new(big.Int).Lsh(r, 1).Cmp(&b) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if d.v.Sign()*o.v.Sign() < 0 {
		q.Neg(q)
	}
	return Dec{v: *q}, nil
}

// Float is a lossy conversion for ratio math only.
func (d Dec) Float() float64 {
	f, _ := new(big.Rat).SetFrac(&d.v, big.NewInt(decScale)).Float64()
	return f
}

// Text is the canonical numeric text: no trailing zeros, no separators.
func (d Dec) Text() string {
	if d.v.Sign() == 0 {
		return "0"
	}
	neg := d.v.Sign() < 0
	var mag big.Int
	mag.Abs(&d.v)
	q, r := new(big.Int).QuoRem(&mag, big.NewInt(decScale), new(big.Int))
	s := q.String()
	if r.Sign() != 0 {
		f := r.String()
		if len(f) < 9 {
			f = strings.Repeat("0", 9-len(f)) + f
		}
		s += "." + strings.TrimRight(f, "0")
	}
	if neg {
		return "-" + s
	}
	return s
}

// MarshalJSON emits the exact decimal as a raw JSON number literal.
func (d Dec) MarshalJSON() ([]byte, error) {
	return []byte(d.Text()), nil
}

// UnmarshalJSON accepts a raw number literal or a quoted decimal string.
func (d *Dec) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return errors.New("decimal: null")
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		v, err := ParseDec(s)
		if err != nil {
			return err
		}
		*d = v
		return nil
	}
	v, err := ParseDec(string(b))
	if err != nil {
		return err
	}
	*d = v
	return nil
}

// RatioText formats a ratio as %.6f with trailing zeros and dot trimmed
// (statementkit json::ratio_text).
func RatioText(v float64) string {
	t := strconv.FormatFloat(v, 'f', 6, 64)
	t = strings.TrimRight(t, "0")
	return strings.TrimRight(t, ".")
}
