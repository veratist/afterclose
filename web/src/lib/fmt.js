// Display formats. Values arrive as JSON numbers; statementkit already
// standardizes rounding. Tables right-align with class "r".
export function money(v, dp = 0) {
	if (v == null || v === '') return '—';
	return Number(v).toLocaleString('en-US', {
		minimumFractionDigits: dp, maximumFractionDigits: dp
	});
}

export function pct(v, dp = 2) {
	if (v == null) return '—';
	return (Number(v) * 100).toFixed(dp) + '%';
}

export function num(v) {
	if (v == null) return '—';
	return String(v);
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
	if (v == null) return '—';
	if (typeof v === 'number') {
		return Math.abs(v) >= 1000
			? money(v, Number.isInteger(v) ? 0 : 2)
			: String(Math.round(v * 1e6) / 1e6);
	}
	return String(v);
}

// Table headers for report field keys; no card shows a raw statementkit
// name. Keys missing here fall back to the de-snaked key.
const NAMES = {
	account: 'Account',
	account_type: 'Account type',
	alpha: 'Confidence',
	all_in: 'All-in',
	amount_usd: 'USD',
	avg_nav: 'Avg NAV',
	borrow_fee: 'Borrow fee',
	borrow_fee_rows: 'Borrow-fee rows',
	borrow_fees: 'Borrow fees',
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
	coverage: 'Coverage',
	credit_interest: 'Credit interest',
	cvar_amount: 'CVaR amount',
	cvar_hist_ratio: 'CVaR (hist.)',
	debit_interest: 'Debit interest',
	delta_unrealized: 'Unrealized Δ',
	dividends: 'Dividends',
	effective_borrow_rate: 'Effective borrow rate',
	expectancy: 'Expectancy',
	excess_return_annualized: 'Excess return (ann.)',
	excess_return_cum: 'Excess return (cum.)',
	fallback: 'Fallback',
	fee: 'Fee',
	fee_pct_of_value_day: 'Fee %/value-day',
	fee_per_share_day: 'Fee/share-day',
	files: 'Files',
	fills: 'Fills',
	flat_date: 'Flat date',
	flagged: 'Flagged',
	flow_over_nav: 'Flow/NAV',
	flow_usd: 'Flow USD',
	from: 'From',
	forex_balances_usd: 'FX balances USD',
	gap_annualized: 'Gap (ann.)',
	gap_ratio: 'Gap ratio',
	grain: 'Grain',
	gross_over_nav_avg: 'Gross/NAV avg',
	gross_over_nav_max: 'Gross/NAV max',
	hour: 'Hour',
	income_yield: 'Income yield',
	in_window_avg_fill: 'Avg fill (window)',
	insured_deposit: 'Insured deposit',
	k_ratio: 'K-ratio',
	lt_loss: 'LT loss',
	lt_profit: 'LT profit',
	loss: 'Loss',
	marker: 'Marker',
	max_drawdown: 'Max drawdown',
	members: 'Members',
	multiplier: 'Mult.',
	month: 'Month',
	months: 'Months',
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
	realized_total: 'Realized total',
	rel_diff_vs_statement: 'Δ vs statement',
	return_annualized: 'Return (ann.)',
	roll_cost: 'Roll cost',
	rows: 'Rows',
	share: 'Share',
	sharpe_annualized: 'Sharpe (ann.)',
	sharpe_std_error: 'Sharpe std. err.',
	sortino_annualized: 'Sortino (ann.)',
	source: 'Source',
	st_loss: 'ST loss',
	st_profit: 'ST profit',
	statement_cost_price: 'Statement cost',
	stock_loan: 'Stock loan',
	symbol: 'Symbol',
	symbol_rows: 'Symbol rows',
	tax_efficiency: 'Tax efficiency',
	time_under_water: 'Time under water',
	to: 'To',
	top_currencies: 'Top currencies',
	turnover_pct: 'Turnover %',
	twr_stated: 'TWR stated',
	ulcer_index: 'Ulcer index',
	ulcer_performance_ratio: 'Ulcer perf. ratio',
	unreal_lt_loss: 'Unreal. LT loss',
	unreal_lt_profit: 'Unreal. LT profit',
	unreal_st_loss: 'Unreal. ST loss',
	unreal_st_profit: 'Unreal. ST profit',
	var_amount: 'VaR amount',
	var_cf_ratio: 'VaR (C-F)',
	var_hist_ratio: 'VaR (hist.)',
	var_norm_ratio: 'VaR (normal)',
	volatility_annualized: 'Volatility (ann.)',
	win_rate: 'Win rate',
	with_ticker: 'With ticker',
	withholding_tax: 'Withholding tax',
	year: 'Year'
};

export function label(k) {
	if (NAMES[k]) return NAMES[k];
	return k.charAt(0).toUpperCase() + k.slice(1).replaceAll('_', ' ');
}
