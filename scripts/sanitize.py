#!/usr/bin/env python3
"""Sanitize IBKR activity-statement CSVs into public testdata fixtures.

Replaces account ids, customer names, wallet hashes and masked tokens;
scales every money column by an exact factor; shifts all dates by whole
years. Multiplying by a power-of-two factor keeps decimal arithmetic
exact, so statement identities (and statementkit's quality checks) hold.

Run once per import family with one factor; the script itself stores no
real values. Usage:

  python3 scripts/sanitize.py --out testdata [--factor 2] [--years 4] FILES...
"""
import argparse
import csv
import hashlib
import io
import re
import sys
from datetime import date
from decimal import Decimal

# Money columns; everything else (quantities, counts, rates, identifiers,
# dates) stays untouched. Names verified against real statement headers.
SCALE = {
    "Amount", "Balance", "Basis", "Borrow Fee", "C. Price", "Cash Amount",
    "Change", "Close Price", "Collateral Amount", "Comm in USD",
    "Comm/Fee", "Cost Adj.", "Cost Basis", "Cost Basis in USD",
    "Cost Price", "Fee", "Gross Amount", "Interest Accrual", "Market Value", "Mark-to-Market P/L Commissions",
    "Mark-to-Market P/L Other", "Mark-to-Market P/L Position",
    "Mark-to-Market P/L Total", "Mark-to-Market P/L Transaction",
    "MTM P/L", "MTM in USD", "Net Amount", "Notional Value", "Price",
    "Prior Price", "Prior Total", "Proceeds", "Realized L/T Loss",
    "Realized L/T Profit", "Realized P/L", "Realized S/T Loss",
    "Realized S/T Profit", "Realized Total", "Strike",
    "SYEP Fee Earned by Customer", "Tax", "Total", "T. Price",
    "Unrealized L/T Loss", "Unrealized L/T Profit", "Unrealized P/L",
    "Unrealized P/L in USD", "Unrealized S/T Loss", "Unrealized S/T Profit",
    "Unrealized Total", "Value", "Value in USD", "Xfer Price",
}
# Same column names mean counts elsewhere; only here they are money.
SECTION_SCALE = {"Cash Report": {"Total", "Securities", "Futures", "Paxos"}}

DATE_COL = re.compile(r"\b(date|basis|expiry)\b", re.I)
NUM = re.compile(r"^-?\d+(\.\d+)?$")
ACCT = re.compile(r"(?<![A-Za-z0-9])U\d{6,10}")
MASKED = re.compile(r"\d\*{4,}\d+")
ISO = re.compile(r"\b(20\d\d)-(\d\d)-(\d\d)\b")
YM = re.compile(r"^20(\d\d)-(\d\d)$")
YMD = re.compile(r"(?<!\d)(20\d\d)(\d\d)(\d\d)(?!\d)")
HEX = re.compile(r"\b(?=[0-9a-f]*[a-f])[0-9a-f]{16,}\b")
FULLMONTH = re.compile(
    r"\b(January|February|March|April|May|June|July|August|September|"
    r"October|November|December) (\d{1,2}), (20\d\d)\b")
MONTHYY = re.compile(
    r"\b(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) (20\d\d)\b")
MONTHS = "Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec".split()


def shift_year(y: int, dy: int, m: int, d: int) -> tuple[int, int, int]:
    try:
        date(y - dy, m, d)
        return y - dy, m, d
    except ValueError:  # Feb 29 across a leap boundary: clamp
        return y - dy, m, d - 1


def shift_dates(cell: str, dy: int, date_col: bool) -> str:
    def iso(m):
        y, mo, d = int(m[1]), int(m[2]), int(m[3])
        return "%04d-%02d-%02d" % shift_year(y, dy, mo, d)
    cell = ISO.sub(iso, cell)
    if ym := YM.match(cell):  # whole-cell year-month only
        cell = "%04d-%02d" % (int(ym[1]) - dy, int(ym[2]))
    if date_col:
        def ymd(m):
            y, mo, d = int(m[1]), int(m[2]), int(m[3])
            if not 1 <= mo <= 12 or not 1 <= d <= 31:
                return m[0]
            return "%04d%02d%02d" % shift_year(y, dy, mo, d)
        cell = YMD.sub(ymd, cell)
    def full(m):
        y, mo, d = int(m[3]), MONTHS.index(m[1][:3]) + 1, int(m[2])
        y2, mo2, d2 = shift_year(y, dy, mo, d)
        return "%s %d, %04d" % (m[1], d2, y2)
    cell = FULLMONTH.sub(full, cell)
    def myy(m):
        return "%s %04d" % (m[1], int(m[2]) - dy)
    return MONTHYY.sub(myy, cell)


def fake_acct(m):
    # hash-derived: stable per real id across runs, no real value stored
    h = int(hashlib.sha1(m[0].encode()).hexdigest()[:8], 16) % 100_000_000
    return "U%08d" % h


def sanitize_text(s: str, names: dict, dy: int) -> str:
    s = ACCT.sub(fake_acct, s)
    for real, fake in names.items():
        s = s.replace(real, fake)
    s = HEX.sub(lambda m: hashlib.sha1(m[0].encode()).hexdigest()[:len(m[0])], s)
    s = MASKED.sub("0********0", s)
    # whole-cell patterns only; 8-digit shifts happen per date column
    return shift_dates(s, dy, date_col=False) if re.search(r"20\d\d", s) else s


def sanitize(rows, factor, names, dy):
    """rows: list of csv rows; returns sanitized rows (per-file state)."""
    headers, scaled = {}, set()
    # pass 1: collect customer names from Account Information
    for r in rows:
        if len(r) >= 4 and r[:2] == ["Account Information", "Data"] \
                and r[2] == "Name" and r[3].strip():
            names.setdefault(r[3].strip(), "Demo %s LLC" % (
                "Master" if len(names) == 0 else "Member%d" % len(names)))
    out = []
    for r in rows:
        r = list(r)
        if len(r) > 2 and r[1] == "Header":
            headers[r[0]] = [c.strip() for c in r[2:]]
            scaled.add(r[0])
        elif len(r) > 2 and r[1] == "Data":
            hdr = headers.get(r[0])
            money = SCALE | SECTION_SCALE.get(r[0], set())
            if hdr is not None and len(hdr) != len(r) - 2:
                hdr = None  # shape mismatch (e.g. rate rows): no scaling
            for i, cell in enumerate(r):
                cell = sanitize_text(cell, names, dy)
                col = hdr[i - 2] if hdr and i >= 2 and i - 2 < len(hdr) else ""
                if hdr is not None and col in money and NUM.match(cell.strip()):
                    cell = str(Decimal(cell.strip()) * factor)
                elif col and DATE_COL.search(col):
                    cell = shift_dates(cell, dy, date_col=True)
                r[i] = cell
        else:
            r = [sanitize_text(c, names, dy) for c in r]
        out.append(r)
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--out", required=True)
    ap.add_argument("--factor", default="2")
    ap.add_argument("--years", type=int, default=4)
    ap.add_argument("files", nargs="+")
    args = ap.parse_args()
    import os
    factor, names = Decimal(args.factor), {}
    os.makedirs(args.out, exist_ok=True)
    for path in args.files:
        with open(path, newline="", encoding="utf-8-sig") as fh:
            rows = list(csv.reader(fh))
        buf = io.StringIO()
        csv.writer(buf, lineterminator="\r\n").writerows(
            sanitize(rows, factor, names, args.years))
        name = sanitize_text(os.path.basename(path), names, args.years)
        # shift dates only after the account token: fake ids are hash
        # digits and must never look like shift-eligible dates
        if (i := name.find("_")) > 0:
            rest = re.sub(r"(?<!\d)(20\d\d)(\d\d)(\d\d)(?!\d)",
                          lambda m: "%04d%02d%02d" % shift_year(
                              int(m[1]), args.years, int(m[2]), int(m[3])),
                          name[i:])
            rest = re.sub(r"(?<!\d)(20\d\d)(0\d|1[0-2])(?!\d)",
                          lambda m: "%s%02d" % (int(m[1]) - args.years,
                                                int(m[2])), rest)
            name = name[:i] + rest
        with open(os.path.join(args.out, name), "w", encoding="utf-8-sig",
                  newline="") as fh:
            fh.write(buf.getvalue())
        print("wrote", name)


if __name__ == "__main__":
    sys.exit(main())
