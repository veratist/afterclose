// Display formats — rounding happens only here; stored report JSON keeps
// statementkit's exact decimals. Money: |v|<10,000 2dp; >=10,000 whole
// dollars; >=1,000,000 a K/M/B/T suffix (a numeral carries one separator max).
// Counts exact integers; percents 2dp (integer-only >=100%); ratios 3dp.
// Missing prints 'n/a'; a real 0 prints 0. Tables right-align with class "r".
import { mask } from './privacy.svelte.js';

// HTML-escape for injected markup (chart labels, search highlight).
export const esc = (s) =>
	String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));

// Rounding ghost minus: -0, -0.00 and -0.00% print without the sign.
const ghost = (s) => (/^-0(\.0+)?%?$/.test(s) ? s.slice(1) : s);
// Figures print the typographic minus (U+2212), not the hyphen.
const uminus = (s) => s.replace('-', '−');

// Smallest suffix keeping the rounded numeral under 1,000,000 (one
// separator). The test rounds first, so 999,999.7 -> K, not "1,000,000".
// T is the cap: beyond 1e18 dollars the numeral may overflow.
function dollarScale(n) {
	for (const [sc, u] of [[1, ''], [1e3, 'K'], [1e6, 'M'], [1e9, 'B'], [1e12, 'T']]) {
		if (Math.abs(Math.round(n / sc)) < 1e6 || sc >= 1e12) return [sc, u];
	}
	return [1e12, 'T'];
}

export function money(v) {
	if (v == null || v === '') return 'n/a';
	const n = Number(v);
	if (Number.isNaN(n)) return 'n/a';
	if (Math.abs(n) < 1e4) return uminus(ghost(n.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })));
	const [sc, u] = dollarScale(n);
	// A tiny negative must not print "-0.00" — the minus is a rounding ghost.
	return uminus(ghost((n / sc).toLocaleString('en-US', { maximumFractionDigits: 0 }) + u));
}

// Counts print exact integers, never scaled (audit row/fill counts stay exact).
export function count(v) {
	if (v == null || v === '') return 'n/a';
	const n = Number(v);
	if (Number.isNaN(n)) return 'n/a';
	return uminus(ghost(n.toLocaleString('en-US', { maximumFractionDigits: 0 })));
}

// Seconds as a human duration: 45s, 12m, 4h 42m, 11d 6h 40m.
export function dur(sec) {
	if (sec == null || sec === '') return 'n/a';
	const n = Number(sec);
	if (Number.isNaN(n)) return 'n/a';
	const s = Math.round(n);
	if (s < 60) return `${s}s`;
	const d = Math.floor(s / 86400), h = Math.floor((s % 86400) / 3600);
	const m = Math.floor((s % 3600) / 60);
	if (d) return `${d}d ${h}h ${String(m).padStart(2, '0')}m`;
	if (h) return `${h}h ${String(m).padStart(2, '0')}m`;
	return `${m}m`;
}

// Percent from a stored FRACTION (0.0425 -> 4.25%).
export function pct(v) {
	if (v == null) return 'n/a';
	return pctVal(Number(v) * 100);
}

// Percent from a value already in PERCENT units (12.5 -> 12.50%); >=100%
// keeps only the (rounded) integer part. Ghost minus dropped like money().
export function pctVal(v) {
	if (v == null) return 'n/a';
	return uminus(ghost(Number(v).toFixed(Math.abs(Number(v)) >= 100 ? 0 : 2) + '%'));
}

function ratio(v) {
	if (v == null) return 'n/a';
	return uminus(ghost(Number(v).toFixed(3)));
}

// Sign display, one helper. signOf(text): the ▲/▼ mark for a printed
// cell. signOf(n, fmt): calendar/lead form — text = fmt(|n|), and a value
// that ROUNDS to zero prints neutral (no ghost minus on −0.00).
export const signOf = (v, fmt) => {
	if (typeof fmt === 'function') {
		const text = fmt(Math.abs(v));
		if (!v || /^0(\.0+)?(%|K|M|B)?$/.test(text)) return { mark: '', cls: '', sign: '', text };
		return { mark: v < 0 ? '▼' : '▲', cls: v < 0 ? 'bad' : 'ok', sign: v < 0 ? '−' : '+', text };
	}
	const n = parseFloat(String(v).replace(/,/g, '').replace(/%$/, '').replace('−', '-'));
	return { mark: n ? (n < 0 ? '▼' : '▲') : '', cls: n < 0 ? 'bad' : 'ok' };
};

// Field kind by statementkit key: *_pct keys carry PERCENT UNITS
// (12.5 = 12.5%); FRAC keys carry fractions (0.0175 = 1.75%); RATIO keys
// (and any *_over_nav*) print 3dp; COUNT keys print exact integers; MONEY
// keys follow the dollar rule (header). Unknown keys fall back to
// integer-ness (count vs money).
const PCTV = new Set(['avg_weight', 'contribution', 'return', 'tracking_error']);
const FRAC = new Set([
	'annualized_yield', 'annualized_yield_on_collateral', 'behavior_gap_annualized',
	'cost_ratio', 'coverage', 'cum_ratio', 'cumulative_return',
	'cvar_hist_ratio', 'downside_deviation', 'effective_borrow_rate', 'excess_return_annualized',
	'excess_return_cum', 'fallback', 'fee_pct_of_value_day', 'gap', 'gap_annualized',
	'gap_ratio', 'gross_weight', 'income_yield', 'max_drawdown', 'mwr_xirr_annualized',
	'net_weight', 'next_drift', 'prior_drift', 'rel_diff_vs_statement', 'return_annualized',
	'return_on_average_capital', 'return_on_opening_capital', 'same_day_share',
	'share', 'tax_efficiency', 'time_under_water', 'tracking_error', 'volatility_annualized',
	'cash_drag_annualized', 'var_cvar_ratio',
	'twr_approx', 'twr_stated', 'ulcer_index', 'var_cf_ratio', 'var_hist_ratio',
	'var_norm_ratio', 'weight', 'win_rate', 'worst_rel_diff', 'xirr_annualized', 'xirr_period'
]);
const RATIO = new Set([
	'alpha', 'beta', 'burke', 'calmar', 'calmar_ratio', 'correlation', 'excess_kurtosis',
	'information_ratio', 'k_ratio', 'omega', 'payoff_ratio', 'profit_factor', 'recovery',
	'sharpe_annualized', 'sharpe_ratio', 'sharpe_std_error', 'skew', 'skewness',
	'sortino_annualized', 'sortino_ratio', 'sterling', 'tail_ratio',
	'ulcer_performance_ratio'
]);
// Count and money key patterns (substring level; report keys are snake_case).
const COUNT = /rows|files|fills|blocks|legs|sections|points|months|periods|days|hour|index|snapshots|symbols|transfers|multiplier|ties|checked|passed|failed|compared|flagged|scanned|units|roots|banks|dates|members|ticker|closes|shares|with_ticker/;
const MONEY = /usd|(^|_)nav|nav_(min|max|avg)|avg_nav|proceeds|amount|price|value|(^|_)fee|commissions?|interest|dividend|(^|_)tax|flows|deposit|withdraw|pnl|cost|collateral|loan|balance|accrued|loss|profit|expectancy|realized|residual|lending|current|securities|(^|_)cash|(^|_)mtm|(^|_)net$|(^|_)total$|(^|_)long$|(^|_)short$|(^|_)income$|(^|_)hours?$|insured_deposit|(^|_)fx$/;
export function kind(k) {
	if (/(_|^)pct$/.test(k) || PCTV.has(k)) return 'pct';
	if (RATIO.has(k) || /over_nav/.test(k)) return 'ratio';
	if (FRAC.has(k)) return 'frac';
	if (COUNT.test(k)) return 'count';
	if (MONEY.test(k)) return 'money';
	return null;
}

// Display role by key, used by Table: ALLOC keys (weight/share numbers)
// draw a progress bar. NEGA keys can go negative, so their bar centres
// on 0; a column whose data shows a negative centres on 0 regardless.
// Otherwise the leftmost position is 0.
const ALLOC = /weight|(^|_)(net|long|short|gross)_pct$|(^|_)share$|coverage/;
const NEGA = new Set(['net_pct', 'net_weight', 'weight']);
export const isAlloc = (k) => ALLOC.test(k);
export const negable = (k) => NEGA.has(k);

// PNL keys carry a profit/loss direction: Table marks the displayed number
// with a tinted ▲/▼, the same rule as the sign:true column flag. Expense
// and income components are not P&L deltas and stay unmarked.
const PNL = /(^|_)(pnl|mtm|expectancy|loss|profit)$|^net$|(^|_)realized(_total|_pnl)?$|unrealized$|(^|_)(all_in|contribution|contribution_pct|difference_pct|effect_pct|fallback|twr_stated)$|return.*_pct$|(^|_)return$|(^|_)(next|prior)_drift$/;
export const isPnl = (k) => PNL.test(k);

// Figure atom roles for a tile/tile-like figure under field key k. mode: bal
// (unsigned level), flow (signed money), rate (signed return), pct (unsigned
// percent), count, name (a text, not a figure). seal: the unit chip that
// rides the field label — $ money, # count, none otherwise.
const isNum = (v) => v != null && v !== '' && typeof v !== 'boolean' && !Number.isNaN(Number(v));
const RET = /return|xirr|twr|drift/;
export function figMode(k, v) {
	if (!isNum(v)) return 'name';
	const t = kind(k);
	if (t === 'money') return isPnl(k) ? 'flow' : 'bal';
	if (t === 'count' || (t == null && Number.isInteger(Number(v)))) return 'count';
	if (t === 'frac' || t === 'pct') return RET.test(k) ? 'rate' : 'pct';
	return 'bal';
}
export function sealOf(k, v) {
	if (!isNum(v)) return '';
	const t = kind(k);
	return t === 'money' ? 'money' : t === 'count' || (t == null && Number.isInteger(Number(v))) ? 'count' : '';
}

// Previous-vs-current figure pairs: when a table shows both keys of a pair
// the previous one dims (Opening NAV beside Closing NAV, cost beside close).
const PREV = {
	cost_basis: 'market_value',
	open_price: 'close_price',
	opening_nav: 'closing_nav',
	statement_cost_price: 'in_window_avg_fill'
};
export const prevOf = (k) => PREV[k];

// cell formats a table/tile value; k is the statementkit field key.
export function cell(v, k) {
	if (v == null) return 'n/a';
	if (k === 'account' || k === 'members') return mask(String(v));
	if (Array.isArray(v)) return v.map((x) => (typeof x === 'number' ? cell(x, k) : String(x))).join(', ');
	if (typeof v !== 'number') return String(v);
	switch (k ? kind(k) : null) {
		case 'pct': return pctVal(v);
		case 'frac': return pct(v);
		case 'ratio': return ratio(v);
		case 'count': return count(v);
		case 'money': return money(v);
	}
	// Unknown key: integers are counts, anything else money (display rounding).
	return Number.isInteger(v) ? count(v) : money(v);
}

// Format a stored rec TEXT literal at render (chart labels/tooltips).
export const litFmt = (s, k) => (s == null ? 'n/a' : cell(parseFloat(s), k));

// is_open is presence-only upstream (v0.7.4): a record carries the key
// only while the position was open at period end. Normalize a row for
// display so the status column is stable across rows.
export const openFlag = (r) => ({ ...r, is_open: r.is_open ? 'open' : 'closed' });

// '2026-12-04T06:13:22Z' (or any Date/string) -> 'Dec 4, 2026 · 06:13' local.
export function human(ts) {
	const d = new Date(ts);
	if (isNaN(d)) return String(ts);
	const mo = 'Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec'.split(' ')[d.getMonth()];
	const hm = String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0');
	return `${mo} ${d.getDate()}, ${d.getFullYear()} · ${hm}`;
}

// One plain sentence per quality check key; unknown keys fall back to the
// humanized key so a new statementkit check still reads as a sentence.
const CHECKS = {
	nav_pnl_identity: 'NAV change equals the summed P&L components',
	position_value_identity: 'Position values match quantity × price',
	unrealized_identity: 'Unrealized P&L reconciles to the cost basis',
	close_identity_rate: 'Closing prices match the statement'
};

export function checkSentence(c) {
	const phrase = CHECKS[c.check] ?? label(c.check);
	return `${phrase} — ${c.failed} mismatch${c.failed === 1 ? '' : 'es'} of ${c.passed + c.failed}`;
}

// Table headers for report field keys; no card shows a raw statementkit
// name. Keys missing here fall back to the de-snaked key.
const NAMES = {
	account: 'Account',
	account_type: 'Account type',
	allocation_effect: 'Allocation effect',
	alpha: 'Alpha',
	all_in: 'All-in',
	amount_usd: 'Amount (USD)',
	as_of: 'As of',
	avg_nav: 'Avg NAV',
	avg_weight: 'Avg weight',
	avg_weight_pct: 'Avg weight',
	base_currency: 'Base ccy',
	benchmark: 'Benchmark',
	best_return_pct: 'Best month',
	best_return_period: 'Best period',
	beta: 'Beta',
	borrow_fee: 'Borrow fee',
	borrow_fee_rows: 'Borrow-fee rows',
	borrow_fees: 'Borrow fees',
	bought: 'Bought',
	bought_avg_price: 'Avg price',
	bought_proceeds: 'Proceeds',
	bought_qty: 'Qty',
	burke: 'Burke',
	calmar: 'Calmar',
	capabilities: 'Capabilities',
	cash_all_ccy: 'Cash (all ccy)',
	cash_base_ccy: 'Cash (base ccy)',
	cash_total: 'Cash',
	closing_fill: 'Closing fill',
	closing_nav: 'Closing NAV',
	close_price: 'Close',
	class: 'Class',
	collateral: 'Collateral',
	combine_reason: 'Combine reason',
	combined_nav_files: 'Combined-NAV files',
	commissions: 'Commissions',
	contribution: 'Contribution',
	contribution_pct: 'Contribution',
	coverage: 'Coverage',
	credit_interest: 'Credit interest',
	correlation: 'Correlation',
	cost_basis: 'Cost basis',
	cvar_amount: 'CVaR amount',
	cvar_hist_ratio: 'CVaR (hist.)',
	days: 'Days',
	debit_interest: 'Debit interest',
	delta_unrealized: 'Unrealized Δ',
	deposits: 'Deposits',
	description: 'Description',
	dimension: 'Dimension',
	dividends: 'Dividends',
	downside_deviation: 'Downside deviation',
	entity: 'Entity',
	effective_borrow_rate: 'Effective borrow rate',
	expectancy: 'Expectancy',
	excess_return_annualized: 'Excess return (ann.)',
	excess_return_cum: 'Excess return (cum.)',
	fallback: 'Fallback TWR',
	fee: 'Fee',
	fee_earned: 'Fee earned',
	fee_pct_of_value_day: 'Fee %/value-day',
	fee_per_share_day: 'Fee/share-day',
	fee_rate_pct: 'Fee rate',
	fees: 'Fees & financing',
	files: 'Files',
	fills: 'Fills',
	flat_date: 'Flat date',
	flagged: 'Flagged',
	flows: 'Deposits & withdrawals',
	flow_over_nav: 'Flow / NAV',
	flow_usd: 'Flow (USD)',
	flows_net: 'Net flows',
	from: 'From',
	forex_balances_usd: 'FX positions (USD)',
	frequency: 'Frequency',
	fx: 'FX translation',
	gap_annualized: 'Gap (ann.)',
	gap_ratio: 'Gap ratio',
	gross_over_nav_avg: 'Gross/NAV avg',
	gross_over_nav_max: 'Gross/NAV max',
	hour: 'Hour',
	income: 'Income',
	income_yield: 'Income yield',
	in_window_avg_fill: 'Avg fill (window)',
	information_ratio: 'Information ratio (ann.)',
	insured_deposit: 'Insured deposit',
	interest: 'Interest',
	interest_paid_to_customer: 'Interest paid',
	is_open: 'Status',
	k_ratio: 'K-ratio',
	legs: 'Legs',
	lt_loss: 'Long-term losses',
	lt_profit: 'Long-term gains',
	loss: 'Loss',
	marker: 'Marker',
	master_name: 'Master name',
	market_value: 'Market value',
	measure: 'Measure',
	max_drawdown: 'Max drawdown',
	mean_return_pct: 'Mean return',
	members: 'Members',
	multiplier: 'Mult.',
	month: 'Month',
	months: 'Months',
	mtm: 'Marked-to-market gains',
	nav: 'NAV',
	nav_files: 'NAV files',
	nav_max: 'NAV max',
	nav_min: 'NAV min',
	negative_periods_pct: 'Negative periods',
	net: 'Net',
	net_over_nav_avg: 'Net/NAV avg',
	next_contract: 'Next contract',
	next_drift: 'Next 3-period drift',
	non_usd_rows: 'Non-USD rows',
	open_price: 'Open',
	opening_nav: 'Opening NAV',
	omega: 'Omega',
	payoff_ratio: 'Payoff ratio',
	peak_date: 'Peak date',
	peak_shares: 'Peak shares',
	peak_to_valley_range: 'Peak to valley range',
	period: 'Period',
	period_end: 'Period end',
	period_from: 'From',
	period_to: 'To',
	points: 'Points',
	positive_periods_pct: 'Positive periods',
	prior_drift: 'Prior 3-period drift',
	quantity: 'Qty',
	quoted_gross_rates: 'Quoted gross rates',
	realized: 'Realized',
	realized_pnl: 'Realized P&L',
	realized_total: 'Realized total',
	recovery_range: 'Recovery range',
	rel_diff_vs_statement: 'Δ vs statement basis',
	root: 'Root',
	return_1m_pct: 'Return 1m',
	return_1m_period: '1m period',
	return_3m_pct: 'Return 3m',
	return_3m_period: '3m period',
	return_annualized: 'Return (ann.)',
	return_cumulative_pct: 'Cumulative return',
	return: 'Return',
	return_pct: 'Return',
	roll_cost: 'Roll cost',
	rows: 'Rows',
	sector: 'Sector',
	selection_effect: 'Selection effect',
	share: 'Share',
	sharpe_annualized: 'Sharpe (ann.)',
	sharpe_ratio: 'Sharpe ratio',
	sharpe_std_error: 'Sharpe std. err.',
	sold: 'Sold',
	sold_avg_price: 'Avg price',
	sold_proceeds: 'Proceeds',
	sold_qty: 'Qty',
	sortino_annualized: 'Sortino (ann.)',
	sortino_ratio: 'Sortino ratio',
	source: 'Source',
	st_loss: 'Short-term losses',
	st_profit: 'Short-term gains',
	statement_cost_price: 'Statement cost basis',
	stdev_pct: 'Stdev',
	stock_loan: 'Stock loan',
	symbol: 'Symbol',
	symbol_rows: 'Symbol rows',
	tax: 'Tax',
	tax_efficiency: 'Tax efficiency',
	time_under_water: 'Time under water',
	to: 'To',
	top_currencies: 'Top currencies',
	total: 'Total',
	total_lending_income: 'Lending income',
	tracking_error: 'Tracking error (ann.)',
	turnover_pct: 'Turnover %',
	twr_stated: 'TWR (stated)',
	ulcer_index: 'Ulcer index',
	ulcer_performance_ratio: 'Ulcer performance ratio',
	unreal_lt_loss: 'Unrealized long-term losses',
	unreal_lt_profit: 'Unrealized long-term gains',
	unreal_st_loss: 'Unrealized short-term losses',
	unreal_st_profit: 'Unrealized short-term gains',
	unrealized_pnl: 'Unrealized P&L',
	value_date: 'Value date',
	vami_end: 'VAMI end',
	var_amount: 'VaR amount',
	var_cf_ratio: 'VaR (Cornish-Fisher)',
	var_hist_ratio: 'VaR (hist.)',
	var_norm_ratio: 'VaR (normal)',
	volatility_annualized: 'Volatility (ann.)',
	win_rate: 'Win rate',
	with_ticker: 'With ticker',
	withdrawals: 'Withdrawals',
	withholding_tax: 'Withholding tax',
	window: 'Window',
	worst_return_pct: 'Worst month',
	worst_return_period: 'Worst period',
	year: 'Year'
};

export function label(k) {
	if (NAMES[k]) return NAMES[k];
	return k.charAt(0).toUpperCase() + k.slice(1).replaceAll('_', ' ');
}
