// Display formats. Values arrive as JSON numbers; rounding happens only
// here, at render — stored report JSON keeps statementkit's exact decimals.
// Tables right-align with class "r". Money prints 2dp; integers (counts) 0.
// Missing values print a single muted 'n/a'; a real 0 prints as 0.
export function money(v, dp = 2) {
	if (v == null || v === '') return 'n/a';
	const s = Number(v).toLocaleString('en-US', {
		minimumFractionDigits: dp, maximumFractionDigits: dp
	});
	// A tiny negative must not print "-0.00" — the minus is a rounding ghost.
	return s.replace(/^-0\.?0*$/, s.slice(1));
}

// Thousands-grouping that keeps a stored literal's decimals untouched
// (money() would round-trip through a float).
export function groupLit(s) {
	if (s == null) return 'n/a';
	const [i, d] = String(s).split('.');
	return i.replace(/\B(?=(\d{3})+(?!\d))/g, ',') + (d ? '.' + d : '');
}

export function pct(v, dp = 1) {
	if (v == null) return 'n/a';
	return (Number(v) * 100).toFixed(dp) + '%';
}

export function num(v) {
	if (v == null) return 'n/a';
	return String(v);
}

// '2026-12-04T06:13:22Z' (or any Date/string) -> 'Dec 4, 2026 · 06:13' local.
export function human(ts) {
	const d = new Date(ts);
	if (isNaN(d)) return String(ts);
	const mo = 'Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec'.split(' ')[d.getMonth()];
	const hm = String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0');
	return `${mo} ${d.getDate()}, ${d.getFullYear()} · ${hm}`;
}

// pick reads a dotted path, used by column specs on report objects.
export function pick(obj, path) {
	let cur = obj;
	for (const k of path.split('.')) {
		if (cur == null) return null;
		cur = cur[k];
	}
	return cur;
}

export function cell(v) {
	if (v == null) return 'n/a';
	if (typeof v === 'number') {
		// Integers are counts; anything else is money or a ratio — both
		// print to 2dp at most (display rounding only, see file head).
		return Number.isInteger(v) ? money(v, 0) : money(v, 2);
	}
	return String(v);
}

// One plain sentence per quality check key; unknown keys fall back to the
// humanized key so a new statementkit check still reads as a sentence.
export const CHECKS = {
	nav_pnl_identity: 'NAV change equals the summed P&L components',
	position_value_identity: 'Position values match quantity × price',
	unrealized_identity: 'Unrealized P&L reconciles to the cost basis',
	close_identity_rate: 'Closing prices match the statement'
};

export function checkSentence(c) {
	const phrase = CHECKS[c.check] ?? label(c.check);
	const passed = c.passed ?? 0;
	const failed = c.failed ?? 0;
	if (!passed && !failed) return `${phrase} — no rows to test`;
	if (!failed) return `${phrase} — all ${passed} passed`;
	return `${phrase} — ${failed} mismatch${failed === 1 ? '' : 'es'} of ${passed + failed}`;
}

// Table headers for report field keys; no card shows a raw statementkit
// name. Keys missing here fall back to the de-snaked key.
const NAMES = {
	account: 'Account',
	account_type: 'Account type',
	allocation_effect: 'Allocation effect',
	alpha: 'Confidence',
	all_in: 'All-in',
	amount_usd: 'USD',
	as_of: 'As of',
	avg_nav: 'Avg NAV',
	avg_weight_pct: 'Avg weight',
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
	cash_total: 'Cash',
	closing_fill: 'Closing fill',
	closing_nav: 'Closing NAV',
	close_price: 'Close',
	class: 'Class',
	combined_nav_files: 'Combined-NAV files',
	commissions: 'Commissions',
	contribution_pct: 'Contribution',
	coverage: 'Coverage',
	credit_interest: 'Credit interest',
	cost_basis: 'Cost basis',
	cvar_amount: 'CVaR amount',
	cvar_hist_ratio: 'CVaR (hist.)',
	debit_interest: 'Debit interest',
	delta_unrealized: 'Unrealized Δ',
	deposits: 'Deposits',
	description: 'Description',
	dimension: 'Dimension',
	dividends: 'Dividends',
	entity: 'Entity',
	effective_borrow_rate: 'Effective borrow rate',
	expectancy: 'Expectancy',
	excess_return_annualized: 'Excess return (ann.)',
	excess_return_cum: 'Excess return (cum.)',
	fallback: 'Fallback',
	fee: 'Fee',
	fee_pct_of_value_day: 'Fee %/value-day',
	fee_per_share_day: 'Fee/share-day',
	fees: 'Fees & financing',
	files: 'Files',
	fills: 'Fills',
	flat_date: 'Flat date',
	flagged: 'Flagged',
	flows: 'Deposits & withdrawals',
	flow_over_nav: 'Flow/NAV',
	flow_usd: 'Flow USD',
	flows_net: 'Net flows',
	from: 'From',
	forex_balances_usd: 'FX balances USD',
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
	information_ratio: 'Info ratio (ann.)',
	insured_deposit: 'Insured deposit',
	k_ratio: 'K-ratio',
	lt_loss: 'LT loss',
	lt_profit: 'LT profit',
	loss: 'Loss',
	marker: 'Marker',
	market_value: 'Market value',
	measure: 'Measure',
	max_drawdown: 'Max drawdown',
	members: 'Members',
	multiplier: 'Mult.',
	month: 'Month',
	months: 'Months',
	mtm: 'Marked-to-market gains',
	nav: 'NAV',
	nav_files: 'NAV files',
	nav_max: 'NAV max',
	nav_min: 'NAV min',
	net: 'Net',
	net_over_nav_avg: 'Net/NAV avg',
	next_contract: 'Next contract',
	next_drift: 'Next drift',
	non_usd_rows: 'Non-USD rows',
	open_price: 'Open',
	opening_nav: 'Opening NAV',
	omega: 'Omega',
	payoff_ratio: 'Payoff ratio',
	peak_date: 'Peak date',
	peak_shares: 'Peak shares',
	period: 'Period',
	period_end: 'Period end',
	period_from: 'From',
	period_to: 'To',
	points: 'Points',
	prior_drift: 'Prior drift',
	quantity: 'Qty',
	quoted_gross_rates: 'Quoted gross rates',
	realized: 'Realized',
	realized_pnl: 'Realized P&L',
	realized_total: 'Realized total',
	rel_diff_vs_statement: 'Δ vs statement',
	return_1m_pct: 'Return 1m',
	return_1m_period: '1m period',
	return_3m_pct: 'Return 3m',
	return_3m_period: '3m period',
	return_annualized: 'Return (ann.)',
	return_cumulative_pct: 'Cumulative return',
	return_pct: 'Return',
	roll_cost: 'Roll cost',
	rows: 'Rows',
	sector: 'Sector',
	selection_effect: 'Selection effect',
	share: 'Share',
	sharpe_annualized: 'Sharpe (ann.)',
	sharpe_std_error: 'Sharpe std. err.',
	sold: 'Sold',
	sold_avg_price: 'Avg price',
	sold_proceeds: 'Proceeds',
	sold_qty: 'Qty',
	sortino_annualized: 'Sortino (ann.)',
	source: 'Source',
	st_loss: 'ST loss',
	st_profit: 'ST profit',
	statement_cost_price: 'Statement cost',
	still_open: 'Still open',
	stock_loan: 'Stock loan',
	symbol: 'Symbol',
	symbol_rows: 'Symbol rows',
	tax: 'Tax',
	tax_efficiency: 'Tax efficiency',
	time_under_water: 'Time under water',
	to: 'To',
	top_currencies: 'Top currencies',
	tracking_error: 'Tracking error (ann.)',
	turnover_pct: 'Turnover %',
	twr_stated: 'TWR stated',
	ulcer_index: 'Ulcer index',
	ulcer_performance_ratio: 'Ulcer perf. ratio',
	unreal_lt_loss: 'Unreal. LT loss',
	unreal_lt_profit: 'Unreal. LT profit',
	unreal_st_loss: 'Unreal. ST loss',
	unreal_st_profit: 'Unreal. ST profit',
	unrealized_pnl: 'Unrealized P&L',
	vami_end: 'VAMI end',
	var_amount: 'VaR amount',
	var_cf_ratio: 'VaR (C-F)',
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
