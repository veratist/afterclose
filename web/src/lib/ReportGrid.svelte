<script>
	import AnalysisCharts from '$lib/AnalysisCharts.svelte';
	import Instruments from '$lib/Instruments.svelte';
	import Panel from '$lib/Panel.svelte';
	import PnlCalendar from '$lib/PnlCalendar.svelte';
	import Skel from '$lib/Skel.svelte';
	import Table from '$lib/Table.svelte';
	import Tiles from '$lib/Tiles.svelte';
	import Fig from '$lib/Fig.svelte';
	import Seal from '$lib/Seal.svelte';
import Term from '$lib/Term.svelte';
	import { money, cell, label, pct, pctVal, litFmt, openFlag, dur } from '$lib/fmt.js';
	import { monthsOf, windowOf, per, windowSub, chrono, spanOf } from '$lib/period.js';
	import { notesOf } from '$lib/notes.js';
	import { openFlagIf, perfFlat, spRow, tradeFlat } from '$lib/instruments.js';
	import { buildAllocBand } from '$lib/alloc.js';
	import { windowLead } from '$lib/summary.js';
	import { fetchFor } from '$lib/rows.js';
	import { readSeries, lit, num, flowLit } from '$lib/series.js';
import { packLeads } from '$lib/laws.js';
	import { waterfall, hbars, hourHist, stackArea, stackLegend } from '$lib/charts.js';

	// The seven report tabs' panel grid, shared by the account overlay
	// (/view) and the job audit page. frag is the fragment dict
	// (identical shape in both: /api/accounts/{id}/report targets or
	// /api/jobs/{id}/view); sources is the overlay's per-target
	// provenance (null on a job's own report). strict keeps a job page
	// inside its own series space.
	let {
		tab, period = '', frag = {}, sources = null, seriesAccount = '', strict = true,
		jobID = 0
	} = $props();

	let months = $derived(monthsOf(frag));
	let w = $derived(windowOf(period, months));
	// Account pages page the heavy cards from the rows endpoint; job audit
	// pages keep the local lists their own view payload ships (strict).
	const srv = $derived(!strict && !!seriesAccount);

	const t = (name) => frag[name] ?? {};
	const notes = (name, pick = [], drop = []) => notesOf(frag, name, pick, drop);
	const last = (arr) => (Array.isArray(arr) && arr.length ? arr[arr.length - 1] : null);
	// recs returns a target's period-window rows (all rows when unpicked).
	const recs = (name, key = 'records') => per(t(name)[key] ?? [], w);
	// Heavy targets ship rows_count on the light account payload.
	const hasRows = (name, key = 'records') => {
		const f = t(name);
		return (f[key] ?? []).length > 0 || (f.rows_count ?? 0) > 0;
	};

	// cashRows prints the three ledgers as statementkit gives them;
	// per-record notes flatten to one column.
	function cashRows() {
		return per(t('cash-books').books ?? [], w).map((b) => ({
			as_of: b.as_of,
			base_currency: b.base_currency,
			cash_base_ccy: b.cash_base_ccy,
			cash_all_ccy: b.cash_all_ccy,
			forex_balances_usd: b.forex_balances_usd,
			note: (b.notes ?? []).join('; ')
		}));
	}

	// A window aggregate (wholeFragment) cannot be period-filtered, so
	// its card prints the window it covers instead — on the card, no
	// chips. wide=true also covers undated recordSet aggregates.
	const wsub = (name, wide = false) => windowSub(sources, name, wide);

	// Attribution buckets print in this order under plain-English names.
	const ATTR_ORDER = ['mtm', 'income', 'fees', 'tax', 'fx', 'flows'];
	const RATIO_KEYS = ['return_annualized', 'volatility_annualized', 'sharpe_annualized', 'sortino_annualized'];
	const attrRows = (attr) => {
		const b = attr?.buckets ?? {};
		const rows = ATTR_ORDER.filter((k) => k in b).map((k) => ({ bucket: label(k), usd: b[k] }));
		if (attr) rows.push({ bucket: 'Residual', usd: attr.residual });
		return rows;
	};
	const attrTotal = (attr) =>
		attr ? ATTR_ORDER.reduce((s, k) => s + (attr.buckets?.[k] ?? 0), 0) : null;

	// mergeAttr sums window-filtered attribution records so the card answers
	// the period pick; a null bucket stays null unless some record has a value.
	function mergeAttr(rs) {
		if (!rs.length) return null;
		const buckets = {};
		let residual = null;
		for (const r of rs) {
			for (const [k, v] of Object.entries(r.buckets ?? {})) {
				if (!(k in buckets)) buckets[k] = null;
				if (v != null) buckets[k] = (buckets[k] ?? 0) + v;
			}
			if (r.residual != null) residual = (residual ?? 0) + r.residual;
		}
		return { buckets, residual };
	}

	// --- charts ---
	// Series points come from /api/series (snapshot store): rec travels as
	// TEXT, so labels print stored literals (lit) while geometry floats (num).
	let ser = $state({});
	// packLeads' quiet-observer debounce (60ms) can outlast the skel window
	// on a warm local API, letting the railed rail tag AFTER the chart
	// mounted and reflow it. packLeads is idempotent and state-free, so the
	// grid calls it in its own commit (effect runs pre-paint): the rail is
	// on before the Allocation lead's first frame.
	$effect(() => {
		if (tab) packLeads();
	});
	// target -> settled (resolved or failed): cards whose primary render is
	// series-driven show a Skel until their targets settle, so the Table
	// fallback never paints first and then swaps to the chart (the
	// Allocation flicker). A failed fetch settles too — fallback still wins.
	let serReady = $state({});
	const SERIES_TARGETS = {
		summary: ['nav-series', 'twr', 'attribution', 'return-series', 'growth-series', 'holdings'],
		holdings: ['nav-series', 'allocation-series'],
		perf: ['nav-series', 'twr', 'idle-cash', 'return-series'],
		income: ['idle-cash']
	};
	let serSpace = '';
	let asked = new Set();
	$effect(() => {
		const acct = seriesAccount;
		const space = `${acct}|${strict ? 1 : 0}`;
		if (serSpace !== space) {
			serSpace = space;
			asked = new Set();
			ser = {};
			serReady = {}; // a new space must not paint the previous account's charts
		}
		const want = SERIES_TARGETS[tab] ?? [];
		if (!acct || !want.length) return;
		const todo = want.filter((tg) => !asked.has(tg));
		if (!todo.length) return;
		for (const tg of todo) asked.add(tg);
		readSeries(todo, acct, strict,
			(tg, p) => { if (serSpace === space) ser = { ...ser, [tg]: p }; },
			(tg) => { if (serSpace === space) serReady = { ...serReady, [tg]: true }; });
	});

	// On nav-series/twr/attribution the dim column carries an account
	// attribution (a spanning book's attributed copy in the consolidated
	// read — attributed copies); single-book readers drop those rows, the calendar
	// folds them per day.
	const flat = (arr) => arr.filter((p) => !p.dim);

	const navPts = $derived(
		per(flat(ser['nav-series'] ?? []), w)
			.map((p) => ({
				x: p.period_to,
				num: num(p.rec, 'closing_nav'),
				raw: lit(p.rec, 'closing_nav'),
				lab: litFmt(lit(p.rec, 'closing_nav'), 'closing_nav')
			}))
			.filter((p) => p.num != null)
	);
	// stated is null whenever the CSV lacks a TWR table; the record's own
	// fallback (nav_chain rate) is the same-unit rate — never both. A
	// fallback off a nonpositive opening NAV is seed noise, not a return.
	const twrPts = $derived(
		per(flat(ser.twr ?? []), w)
			.map((p) => {
				const raw = lit(p.rec, 'twr_stated') ?? (num(p.rec, 'opening_nav') > 0 ? lit(p.rec, 'fallback') : null);
				return { x: p.period_to, raw: raw == null ? null : pct(parseFloat(raw)), num: raw == null ? null : parseFloat(raw) };
			})
			.filter((p) => p.num != null)
	);
	const flowPts = $derived.by(() => {
		// nav-series flow key is family-specific (v0.6.0): activity statement
		// blocks carry components."Deposits & Withdrawals", portfolio points
		// carry flows_net — one record, one family, never summed.
		const rows = per(flat(ser['nav-series'] ?? []), w)
			.map((p) => {
				const raw = flowLit(p.rec);
				const n = raw == null ? null : parseFloat(raw);
				return { x: p.period_to, num: n, raw: n == null ? null : money(n) };
			})
			.concat(per(ser['idle-cash'] ?? [], w).map((p) => {
				const n = num(p.rec, 'credit_interest');
				return { x: p.period_from, num: n, raw: n == null ? null : money(n) };
			}))
			.filter((p) => Number.isFinite(p.num) && p.num !== 0);
		// One bar per day: same-day flows join their labels ('a + b'); the
		// geometry sums the parsed numbers, hover stays per money().
		const byDay = new Map();
		for (const p of rows) {
			const prev = byDay.get(p.x);
			if (prev) {
				prev.raw += ' + ' + p.raw;
				prev.num += p.num;
				prev.tip = ' flows';
			} else byDay.set(p.x, { x: p.x, raw: p.raw, num: p.num, tip: p.num < 0 ? ' withdrawal' : ' deposit' });
		}
		return [...byDay.values()];
	});
	const cashPts = $derived(
		per(ser['idle-cash'] ?? [], w)
			.map((p) => {
				const raw = lit(p.rec, 'annualized_yield');
				return { x: p.period_from, num: raw == null ? null : parseFloat(raw), raw: raw == null ? null : pct(parseFloat(raw)) };
			})
			.filter((p) => p.num != null)
	);
	// PA series feed the LWC cards; chrono sorts so headlines are the newest
	// month, and the pages fetch them via ownSeries so activity jobs stay clean.
	const retPts = $derived(chrono(per(flat(ser['return-series'] ?? []), w)));
	const retLast = $derived(retPts.at(-1));
	const groPts = $derived(chrono(per(flat(ser['growth-series'] ?? []), w)));
	// Merged canvas rows: growth grid carries the closing NAV literal so one
	// chart plots both bands; unquoted injection keeps num() parsing it.
	const cmpPts = $derived.by(() => {
		const navs = new Map(navPts.map((p) => [p.x, p.raw]));
		return groPts.map((p) => {
			const v = navs.get(p.period_from);
			return v == null || !/^-?[\d.]+$/.test(v) ? p : { ...p, rec: String(p.rec).replace('{"', `{"nav":${v},"`) };
		});
	});
	// The perf-summary components block feeds the fallback NAV waterfall.
	const psRec = $derived((t('perf-summary').records ?? [])[0] ?? null);
	const psWfRows = $derived.by(() => {
		if (!psRec?.components || psRec.opening_nav == null || psRec.closing_nav == null) return [];
		const out = [{ k: 'Opening', to: psRec.opening_nav, kind: 'anchor' }];
		let cum = psRec.opening_nav;
		for (const [k, v] of Object.entries(psRec.components)) {
			if (k === 'Change in NAV' || typeof v !== 'number' || !v) continue;
			out.push({ k, from: cum, to: cum + v, v, raw: money(v) });
			cum += v;
		}
		out.push({ k: 'Closing', to: psRec.closing_nav, kind: 'anchor' });
		return out;
	});
	// Risk measures are long (one record per measure); pivot measures ×
	// benchmarks into columns. The measure name is the field key, so cell()
	// formats each row by it (ratio 3dp, *_pct 2dp, vami 2dp…).
	const riskNames = $derived.by(() => {
		const out = [];
		for (const r of t('risk-measures').records ?? [])
			for (const b of r.benchmarks ?? []) if (!out.includes(b.name)) out.push(b.name);
		return out;
	});
	const riskRows = $derived.by(() =>
		per(t('risk-measures').records ?? [], w).map((r) => {
			const m = r.measure;
			const row = { m: label(m), p: cell(r[m], m) };
			for (const b of r.benchmarks ?? []) row[b.name] = cell(b[m], m);
			return row;
		})
	);
	const riskCols = [
		{ k: 'm', label: 'Measure', right: false },
		{ k: 'p', label: 'Portfolio' },
		...riskNames.map((n) => ({ k: n, label: n }))
	];
	const holdingsRecs = $derived(per(t('holdings').records ?? [], w));
	// Light payload: records are stripped server-side, as_of rides along.
	const holdingsAsOf = $derived(t('holdings').as_of ?? holdingsRecs[0]?.as_of ?? '');
	// Position weights: the window's newest snapshot drives table AND
	// chart (the old code paired a windowed table with the globally-last
	// snapshot's chart).
	const wsnap = $derived(last(per(t('weights').snapshots ?? [], w)));
	const allocSnap = $derived(last(per(t('allocation').snapshots ?? [], w)));
	const allocTop = $derived.by(() => {
		const rows = (allocSnap?.classes ?? []).filter((c) => (c.total ?? 0) !== 0);
		return rows.sort((a, b) => Math.abs(b.total ?? 0) - Math.abs(a.total ?? 0)).slice(0, 5);
	});
	const concRecs = $derived(
		per(t('concentration').records ?? [], w).map((r) => ({ ...r, dimension: label(r.dimension) }))
	);
	const concAsOf = $derived(t('concentration').as_of ?? concRecs[0]?.as_of ?? '');
	const windowsRecs = $derived(per(t('window-performance').records ?? [], w));
	const attrib = $derived(t('perf-attribution'));
	const spRecs = $derived(per(t('symbol-pnl').records ?? [], w));
	const contribRecs = $derived(spRecs.filter((r) => r.performance).map((r) => openFlagIf(perfFlat(r))));
	const tradeRows = $derived(spRecs.filter((r) => r.trading).map(tradeFlat));
	const retVal = $derived.by(() => {
		const r = retLast && lit(retLast.rec, 'return_pct');
		return r == null ? null : parseFloat(r);
	});
	// The band's grain rule, NAV head pairing and fold levels live in alloc.js.
	const allocBand = $derived.by(() =>
		buildAllocBand({
			pts: chrono(per(ser['allocation-series'] ?? [], w)),
			stacks: per(t('weights').snapshots ?? [], w),
			navs: per(flat(ser['nav-series'] ?? []), w),
			width: cwAlloc || 1000
		})
	);
	const allocLabel = $derived(allocBand.level === 'month' ? (x) => x.slice(0, 7) : (x) => x.slice(5));
	const allocPts = $derived(allocBand.pts);
	const allocLast = $derived(allocPts.at(-1));
	// v0.6.0: allocation-series lost its nav key — NAV ships only in
	// nav-series, so the band head pairs the same-period NAV point
	// (wfRows idiom); no pair prints n/a, never a patched number. The
	// snapshot gate keeps that pair, so the head reads the kept literal.
	const allocNav = $derived(allocLast?.nav ?? null);
	// Waterfall pairs the newest windowed attribution record with the NAV
	// record of the same period for honest opening/closing anchors.
	const bridge = $derived.by(() => {
		const attrs = recs('attribution');
		if (attrs.length) {
			const allNav = t('nav-series').records ?? [];
			const from = attrs[0].period_from;
			const to = attrs[attrs.length - 1].period_to;
			const navRows = allNav.filter((r) => r.period_to >= from && r.period_from <= to);
			const nav = last(navRows) ?? last(recs('perf-summary'));
			const lead = windowLead(allNav, navRows, nav);
			const attr = mergeAttr(attrs);
			if (attr && lead.open != null && lead.close != null) {
				const rows = [{ k: 'Opening', to: lead.open, kind: 'anchor' }];
				let cum = lead.open;
				for (const k of ATTR_ORDER) {
					const v = attr.buckets?.[k];
					if (v == null || v === 0) continue;
					rows.push({
						k: label(k),
						from: cum,
						to: cum + v,
						v,
						raw: money(v),
						kind: k === 'flows' ? 'flow' : v >= 0 ? 'up' : 'down'
					});
					cum += v;
				}
				if (attr.residual != null && attr.residual !== 0) {
					rows.push({
						k: 'Residual',
						from: cum,
						to: cum + attr.residual,
						v: attr.residual,
						raw: money(attr.residual),
						kind: attr.residual >= 0 ? 'up' : 'down'
					});
					cum += attr.residual;
				}
				rows.push({ k: 'Closing', to: lead.close, kind: 'anchor' });
				const sub = attrs.length > 1 ? spanOf(attrs) : (attrs[0].period ?? attrs[0].period_from);
				return { rows, sub, notes: notes('attribution') };
			}
			return { rows: [], sub: '', notes: notes('attribution') };
		}
		if (psWfRows.length) {
			const sub = psRec?.period_from && psRec?.period_to ? `${psRec.period_from} → ${psRec.period_to}` : '';
			return { rows: psWfRows, sub, notes: notes('perf-summary') };
		}
		return { rows: [], sub: '', notes: [] };
	});

	// as-of charts read the report fragments like every other card.
	const HOUR_CLS = ['cx-dot', 'cx-flow', 'cx-up', 'cx-anchor'];
	const hourRows = $derived.by(() => {
		const hs = per(t('trades').hours ?? [], w);
		const cls = {};
		for (const h of hs) if (!(h.class in cls)) cls[h.class] = HOUR_CLS[Object.keys(cls).length % HOUR_CLS.length];
		return hs.map((h) => ({ hour: h.hour, num: h.fills, raw: String(h.fills), kind: h.class, cls: cls[h.class] }));
	});
	const washRows = $derived(
		per(t('wash-sales').symbols ?? [], w)
			.slice()
			.sort((a, b) => Math.abs(b.loss ?? 0) - Math.abs(a.loss ?? 0))
			.slice(0, 8)
			.map((s) => ({ k: s.symbol, num: Math.abs(s.loss ?? 0), raw: money(s.loss), lab: money(Math.abs(s.loss ?? 0)), cls: 'cx-down' }))
	);
	const holdRows = $derived(
		(wsnap?.symbols ?? [])
			.slice()
			.sort((a, b) => (b.weight ?? 0) - (a.weight ?? 0))
			.slice(0, 8)
			.map((s) => ({ k: s.symbol, num: Math.abs(s.weight ?? 0), raw: pct(s.weight), lab: pct(Math.abs(s.weight ?? 0)) }))
	);
	// c-ccy: latest windowed fx month, its top currencies as ratio-of-NAV bars.
	const ccyRows = $derived.by(() => {
		const m = last(per(t('fx-exposure').months ?? [], w));
		if (!m) return [];
		return (m.top_currencies ?? []).map((c) => ({
			k: `${m.month} ${c.currency}`,
			num: Math.abs(c.net_over_nav_avg ?? 0),
			raw: cell(c.net_over_nav_avg, 'net_over_nav_avg'),
			lab: cell(Math.abs(c.net_over_nav_avg ?? 0), 'net_over_nav_avg')
		}));
	});

	// Chart text stays body-size: build each viewBox at the container's
	// measured px width so SVG user units land 1:1 on screen (fallbacks
	// cover the first paint before measurement).
	let cwWf = $state(0);
	let cwHour = $state(0), cwWash = $state(0), cwHold = $state(0), cwCcy = $state(0), cwAlloc = $state(0);
	const svgAlloc = $derived(stackArea(allocPts, cwAlloc || 1000, 260, allocLabel));
	const allocLegend = $derived(stackLegend(allocPts));
	// Hover card (no tooltip library): the bar's data-tip rect under the
	// cursor anchors a .term .tip-style card above the bar top, flipping
	// below when the bar leaves no headroom.
	let allocTip = $state(null); // {t, x, y, below} | null
	function allocChartTip(e) {
		const hit = e.target instanceof Element ? e.target.closest('rect[data-tip]') : null;
		if (!hit) {
			allocTip = null;
			return;
		}
		const hr = e.currentTarget.getBoundingClientRect();
		const rr = hit.getBoundingClientRect();
		const y = rr.top - hr.top;
		const half = 120; // half max-width: keep the card inside the slot
		allocTip = {
			t: hit.getAttribute('data-tip') ?? '',
			x: Math.min(Math.max((rr.left + rr.right) / 2 - hr.left, half), hr.width - half),
			y,
			below: y < 150,
		};
	}
	// the band pairs allocation snapshots with same-period NAV rows: it can
	// only be judged once BOTH series settled (a job page without a series
	// space has no fetches to wait for — the Table fallback is immediate)
	const allocReady = $derived(
		!seriesAccount || !!(serReady['allocation-series'] && serReady['nav-series'])
	);
	const svgWf = $derived(waterfall(bridge.rows, cwWf || 1000));
	const svgHour = $derived(hourHist(hourRows, cwHour || 1000));
	const svgWash = $derived(hbars(washRows, cwWash || 460));
	const svgHold = $derived(hbars(holdRows, cwHold || 460));
	const svgCcy = $derived(hbars(ccyRows, cwCcy || 460));
</script>

{#if tab === 'summary'}
	{@const rs = recs('nav-series')}
	{@const nav = last(rs) ?? last(recs('perf-summary'))}
	{@const attrs = recs('attribution')}
	{@const attr = mergeAttr(attrs)}
	<!-- the lead spans the whole window: chain head's opening, tail's closing -->
	{@const lead = windowLead(t('nav-series')?.records ?? [], rs, nav)}
	{@const open = lead.open}
	{@const close = lead.close}
	{@const leadSpan = lead.span}
	{@const flows = lead.flows}
	{@const pnl = lead.pnl}
	{@const pctR = lead.pct}
	<div class="grid g2">
		<Panel title="Net assets" lead notes={notes('nav-series')}>
			<div class="figrow hl">
				{#if close != null}<Seal kind="money" size="xl" />{/if}
				<Fig v={close} k="closing_nav" />
			</div>
			<div class="sub">
				{leadSpan ?? nav?.period ?? (nav ? spanOf([nav]) : 'no NAV record in this set')}
			</div>
			{#if open || pnl != null}
				<div class="grid tiles" style="margin:26px 0 0">
					{#if open}
						<div><span class="sub"><Seal kind="money" />Opening NAV</span><Fig v={open} k="opening_nav" /></div>
						<div>
							<span class="sub"><Seal kind="money" />Deposits &amp; withdrawals</span>
							<Fig v={flows} k="flows" mode="flow" />
						</div>
					{/if}
					{#if pnl != null}
						<div>
							<span class="sub"><Seal kind="money" />Change</span>
							<Fig v={pnl} k="pnl" mode="flow" />
						</div>
						<div>
							<span class="sub">Change %</span>
							<Fig v={pctR} mode="rate" fmt={pct} />
						</div>
					{/if}
				</div>
			{/if}
		</Panel>
		{#if attr}
		<Panel title="P&L attribution" notes={notes('attribution')}>
			<!-- attribution only exists where statementkit reported it;
			     show the merged records' actual span, not the pick's -->
			<div class="sub" style="margin:0 0 10px">
				{attrs.length > 1 ? spanOf(attrs) : (attrs[0]?.period ?? attrs[0]?.period_from ?? '')}
			</div>
			<Table
				rows={attrRows(attr)}
				cols={[{ k: 'bucket', label: 'Where it came from', right: false }, { k: 'usd', label: 'USD', sign: true, unit: 'money' }]}
				foot={attr ? ['Total', attrTotal(attr)] : null}
			/>
		</Panel>
		{/if}
	</div>
	{#if (ser['nav-series'] ?? []).length || (ser['return-series'] ?? []).length || (ser.twr ?? []).length}
		<Panel title="Trading calendar" klass="span">
			<PnlCalendar
				nav={ser['nav-series'] ?? []}
				ret={ser['return-series'] ?? []}
				twr={ser.twr ?? []}
				attr={ser.attribution ?? []}
				hold={ser.holdings ?? []}
			/>
		</Panel>
	{/if}
	<div class="grid g2">
		{#if groPts.length || navPts.length > 1}
		<Panel title={groPts.length ? 'Net Asset Value' : 'NAV over time'} anchor="nav-over-time" klass="span">
			{#if groPts.length}
				<AnalysisCharts points={cmpPts} mode="navgrowth" height={320} />
			{:else}
				<AnalysisCharts points={navPts} mode="value" kind="line" label="Closing NAV" dollars height={280} />
			{/if}
		</Panel>
		{/if}
		{#if twrPts.length > 1}
		<Panel title="TWR by period" notes={notes('twr', ['periods chain'])}>
			<AnalysisCharts points={twrPts} mode="value" kind="bars" label="TWR" signed height={210} />
		</Panel>
		{/if}
		{#if allocSnap && allocTop.length}
			<Panel title="Holdings snapshot" sub={allocSnap?.nav != null ? `${allocSnap.period_end} · NAV ${money(allocSnap.nav)}` : (allocSnap?.period_end ?? '')}>
				<Table
					search={false}
					rows={allocTop}
					cols={[
						{ k: 'class', label: 'Asset class', right: false },
						{ k: 'total', label: 'Total' }
					]}
				/>
			</Panel>
		{/if}
	</div>
{:else if tab === 'holdings'}
	{@const allocSnaps = per(t('allocation').snapshots ?? [], w)}
	{@const weightSnaps = per(t('weights').snapshots ?? [], w)}
	{@const lev = last(per(t('leverage').snapshots ?? [], w))}
	<div class="grid g2">
		{#if !allocReady || allocSnaps.length || weightSnaps.length || allocBand.pts.length}
		<Panel title="Allocation" lead klass="span" notes={notes('allocation')}>
			{#if !allocReady}
				<!-- .figrow present while loading too: the railed predicate is its
				     PRESENCE, so the rail tags on at mount (pre-paint) and the
				     chart measures its rail-width slot once, with no reflow when
				     the real figure and band arrive together -->
				<div class="figrow hl"><span class="big"><span class="skel" style="display:inline-block;width:5.5em;height:.85em;border-radius:5px"></span></span></div>
				<Skel rows={8} />
			{:else if svgAlloc}
				<div class="figrow hl">
					{#if allocNav != null}<Seal kind="money" size="xl" />{/if}
					<Fig v={allocNav} k="closing_nav" />
				</div>
				<div class="sub">
					{allocLabel(allocPts[0].x)} → {allocLabel(allocLast.x)}
					{#if allocBand.skipped > 0}· {allocBand.skipped} {allocBand.level}{allocBand.skipped === 1 ? '' : 's'} without a usable snapshot{/if}
				</div>
				<div class="chartwrap" bind:clientWidth={cwAlloc} onmousemove={allocChartTip} onmouseleave={() => (allocTip = null)}>
					{@html svgAlloc}
					{#if allocTip}
						<div class="chart-tip{allocTip.below ? ' below' : ''}" style={`left:${allocTip.x}px; top:${allocTip.y}px`}>{@html allocTip.t}</div>
					{/if}
				</div>
				<span class="cstrip" style="margin-left:0">
					{#each [...allocLegend].reverse() as L (L.name)}
						<span class="cs"><i class="cs-mark" style={`--cls:var(--cx-s${L.slot})`}></i>{L.name}</span>
					{/each}
				</span>
			{:else}
			<Table
				cap
				rows={per(t('allocation').snapshots ?? [], w).flatMap((s) => (s.classes ?? []).map((c) => ({ date: s.period_end, ...c })))}
				cols={[
					{ k: 'date', label: 'As of', right: false },
					{ k: 'class', label: 'Asset class', right: false },
					{ k: 'long', label: 'Long', bar: true },
					{ k: 'short', label: 'Short', bar: true },
					{ k: 'total', label: 'Total', bar: true }
				]}
			/>
			{/if}
		</Panel>
		{/if}
		{#if hasRows('holdings')}
		<Panel
			title={period || !holdingsAsOf ? 'Holdings' : `Holdings as of ${holdingsAsOf}`}
			anchor="holdings"
			klass="span"
			notes={notes('holdings')}
		>
			<Table
				rows={holdingsRecs}
				count={t('holdings').rows_count}
				fetchRows={srv ? fetchFor('holdings', seriesAccount) : null}
				win={w}
				cols={[
					{ k: 'symbol', label: 'Symbol', right: false },
					{ k: 'description', label: 'Description', right: false },
					{ k: 'sector', label: 'Sector', right: false },
					{ k: 'quantity', label: 'Qty' },
					{ k: 'close_price', label: 'Close' },
					{ k: 'market_value', label: 'Market value' },
					{ k: 'cost_basis', label: 'Cost basis' },
					{ k: 'unrealized_pnl', label: 'Unrealized P&L' },
					{ k: 'currency', label: 'Ccy', right: false }
				]}
			/>
		</Panel>
		{/if}
		{#if concRecs.length}
		<Panel title="Concentration" klass="span" notes={notes('concentration')} sub={concAsOf}>
			<Table
				rows={concRecs}
				cols={[
					{ k: 'dimension', label: 'Dimension', right: false },
					{ k: 'name', label: 'Name', right: false },
					{ k: 'net_pct', label: 'Net %' },
					{ k: 'net_amount', label: 'Net amount' },
					{ k: 'long_pct', label: 'Long %' },
					{ k: 'short_pct', label: 'Short %' },
					{ k: 'gross_pct', label: 'Gross %' }
				]}
			/>
		</Panel>
		{/if}
		{#if wsnap}
		<Panel title="Position weights" notes={notes('weights')}>
			<div class="sub">{wsnap?.date} · NAV {money(wsnap?.nav)}</div>
			<Table
				cap
				rows={wsnap?.classes ?? []}
				cols={[
					{ k: 'class', label: 'Asset class', right: false },
					{ k: 'current', label: 'Current' },
					{ k: 'weight', label: '% of NAV' }
				]}
			/>
			{#if svgHold}<div bind:clientWidth={cwHold}>{@html svgHold}</div>{/if}
		</Panel>
		{/if}
		{#if cashRows().length}
		<Panel title="Cash books">
			<Table rows={cashRows()} />
		</Panel>
		{/if}
		{#if lev}
		<Panel title="Leverage" notes={notes('leverage', [], ['no margin requirement'])}>
			<Tiles pairs={[['Gross/NAV', 'gross_over_nav', lev?.gross_over_nav], ['Net/NAV', 'net_over_nav', lev?.net_over_nav], ['Cash', 'cash_total', lev?.cash_total], ['NAV', 'nav', lev?.nav]]}/>
		</Panel>
		{/if}
		{#if (t('fx-exposure').months ?? []).length}
		<Panel title="FX exposure" notes={notes('fx-exposure')}>
			{#if svgCcy}<div bind:clientWidth={cwCcy}>{@html svgCcy}</div>{/if}
			<Table rows={per(t('fx-exposure').months ?? [], w)} />
		</Panel>
		{/if}
		{#if hasRows('symbol-pnl')}
		<Panel title="Symbol P&L" klass="span" notes={notes('symbol-pnl')} sub={wsub('symbol-pnl')}>
			<Table
				cap
				count={t('symbol-pnl').rows_count}
				rows={per(t('symbol-pnl').records ?? [], w).map((r) => openFlag(spRow(r)))}
				fetchRows={srv ? fetchFor('symbol-pnl', seriesAccount, (r) => openFlag(spRow(r))) : null}
				win={w}
			/>
		</Panel>
		{/if}
	</div>
{:else if tab === 'perf'}
	{@const chain = t('twr').chain}
	{@const x = last(recs('xirr'))}
	<div class="grid g2">
		{#if recs('twr').length || flat(ser.twr).length}
		<Panel title="Chain" lead notes={notes('twr')}>
			{#if chain?.cumulative_return != null}
			<div class="figrow hl"><Fig v={chain.cumulative_return} k="cumulative_return" /></div>
			<div class="sub">
				Cumulative ·
				<Term tip="Time-weighted return: how $1 grows across the whole import, neutral to when money moved in or out.">Time-weighted return</Term>
				— computed over the whole import, never per pick.
			</div>
			<Tiles style="margin-top:22px" pairs={[['Annualized', 'return_annualized', chain?.return_annualized], ['Periods', 'periods', chain?.periods], ['Years', 'years', chain?.years]]}/>
			{:else}
			<div class="figrow hl"><span class="big">TWR n/a</span></div>
			<div class="sub">
				{chain
					? `Chain incomplete over this import (${chain.periods ?? 0} periods).`
					: 'No TWR chain in this statement set.'}
			</div>
			<div class="sub">
				<Term tip="Time-weighted return: how $1 grows across the whole import, neutral to when money moved in or out.">Time-weighted return</Term>
				— computed over the whole import, never per pick.
			</div>
			{/if}
		</Panel>
		{/if}
		{#if recs('xirr').length}
		<Panel title="Money-weighted" notes={notes('xirr')}>
			<Tiles pairs={[['XIRR ann.', 'xirr_annualized', x?.xirr_annualized], ['P&L', 'pnl', x?.pnl], ['Flows net', 'flows_net', x?.flows_net, 'flow'], ['TWR approx', 'twr_approx', x?.twr_approx]]}/>
			<div class="sub">
				<Term tip="Money-weighted return: the annual rate that makes the actual cash flows and end value line up — sensitive to timing.">XIRR</Term>
				weights the periods by when money was actually at risk.
			</div>
		</Panel>
		{/if}
		{#if flowPts.length}
		<Panel title="Dated flows" klass="span">
			<AnalysisCharts points={flowPts} mode="value" kind="bars" label="Flow" signed dollars height={170} />
		</Panel>
		{/if}
		{#if recs('twr').length}
		<Panel title="Period returns" klass="span" notes={notes('twr', ['files whose table 2'])}>
			<Table
				rows={recs('twr')}
				cols={[
					{ k: 'period', label: 'Period', right: false },
					{ k: 'opening_nav', label: 'Opening NAV' },
					{ k: 'closing_nav', label: 'Closing NAV' },
					{ k: 'twr_stated', label: 'TWR stated' },
					{ k: 'fallback', label: 'Fallback' },
					{ k: 'source', label: 'Source', right: false }
				]}
			/>
		</Panel>
		{/if}
		{#if retPts.length}
			<Panel title="Monthly returns vs benchmarks" klass="span">
				<Fig v={retVal} mode="rate" fmt={pctVal} />
				<div class="sub">{retLast.period_from} → {retLast.period_to}</div>
				<AnalysisCharts points={retPts} mode="bars" height={320} />
			</Panel>
		{/if}
		{#if bridge.rows.length}
		<Panel title="Bridge, opening NAV to closing NAV" klass="span" notes={bridge.notes} sub={bridge.sub}>
			{#if svgWf}<div bind:clientWidth={cwWf}>{@html svgWf}</div>{:else}<p class="sub">Needs an attribution period paired with its NAV record.</p>{/if}
		</Panel>
		{/if}
		{#if per(t('risk-ratios').series ?? [], w).length}
		<Panel title="Risk ratios" klass="span" notes={notes('risk-ratios', [], ['files skipped', 'same-date points'])}>
			{@const r = last(per(t('risk-ratios').series ?? [], w))}
			<div class="grid tiles g4">
				{#each RATIO_KEYS as key}
					<div><span class="sub">{label(key)}</span><Fig v={r?.[key]} k={key} /></div>
				{/each}
			</div>
		</Panel>
		{/if}
	</div>
	{#if per(t('risk-series').series ?? [], w).length}
	<Panel title="Risk series" notes={notes('risk-series', ['files skipped', 'same-date points'])}>
		<Table
			rows={per(t('risk-series').series ?? [], w)}
			cols={[
				{ k: 'frequency', right: false },
				{ k: 'points' },
				{ k: 'from' },
				{ k: 'to' },
				{ k: 'volatility_annualized' },
				{ k: 'max_drawdown' },
				{ k: 'peak_date' },
				{ k: 'trough_date' }
			]}
		/>
	</Panel>
	{/if}
	{#if per(t('tail-risk').series ?? [], w).length}
	<Panel title="Tail risk" klass="span" notes={notes('tail-risk', [], ['files skipped', 'same-date points'])}>
		<div class="sub">
			one row per (series, confidence level); <Term tip="Conditional VaR: the average loss in the worst-confidence tail, i.e. what losing looks like once VaR is already breached.">CVaR</Term>
			 averages beyond the VaR threshold.
		</div>
		<Table
			rows={per(t('tail-risk').series ?? [], w).flatMap((s) =>
				(s.levels ?? []).map((l) => ({ frequency: s.frequency, from: s.from, to: s.to, ...l }))
			)}
			cols={[
				{ k: 'frequency', right: false },
				{ k: 'from' },
				{ k: 'to' },
				{ k: 'alpha', label: 'Confidence' },
				{ k: 'var_hist_ratio' },
				{ k: 'cvar_hist_ratio' },
				{ k: 'var_norm_ratio' },
				{ k: 'var_cf_ratio' },
				{ k: 'var_amount' },
				{ k: 'cvar_amount' }
			]}
		/>
	</Panel>
	{/if}
	{#if (t('risk-measures').records ?? []).length}
	<Panel title="Risk measures" klass="span" notes={notes('risk-measures')} sub={wsub('risk-measures', true)}>
		<Table rows={riskRows} cols={riskCols} />
	</Panel>
	{/if}
	{#if hasRows('window-performance')}
	<Panel title="Windows" klass="span" notes={notes('window-performance')} sub={wsub('window-performance', true)}>
		<Table
			rows={windowsRecs}
			count={t('window-performance').rows_count}
			fetchRows={srv ? fetchFor('window-performance', seriesAccount) : null}
			win={w}
			cols={[
				{ k: 'dimension', label: 'Dimension', right: false },
				{ k: 'name', label: 'Name', right: false },
				{ k: 'window', label: 'Window', right: false },
				{ k: 'return_pct', label: 'Return %' },
				{ k: 'pnl', label: 'P&L' }
			]}
		/>
	</Panel>
	{/if}
	{#if (attrib.effects ?? []).length || (attrib.contributions ?? []).length}
	<Panel
		title={`Attribution vs ${attrib.benchmark ?? 'benchmark'}`}
		anchor="attribution-vs-benchmark"
		klass="span"
		notes={notes('perf-attribution')}
		sub={wsub('perf-attribution')}>
		<Table
			rows={per(attrib.effects ?? [], w)}
			cols={[
				{ k: 'sector', label: 'Sector', right: false },
				{ k: 'allocation_effect_pct', label: 'Allocation %' },
				{ k: 'selection_effect_pct', label: 'Selection %' },
				{ k: 'total_effect_pct', label: 'Total %' }
			]}
		/>
		<div class="sub" style="margin:14px 0 2px">Contributions</div>
		<Table
			search={false}
			rows={per(attrib.contributions ?? [], w)}
			cols={[
				{ k: 'sector', label: 'Sector', right: false },
				{ k: 'account_contribution_pct', label: 'Portfolio %' },
				{ k: 'benchmark_contribution_pct', label: 'Benchmark %' },
				{ k: 'difference_pct', label: 'Difference %' }
			]}
		/>
	</Panel>
	{/if}
	{#if hasRows('symbol-pnl') && (srv || contribRecs.length)}
	<Panel title="Contribution by symbol" klass="span" notes={notes('symbol-pnl')} sub={wsub('symbol-pnl')}>
		<Table
			rows={contribRecs}
			count={t('symbol-pnl').rows_count}
			fetchRows={srv ? fetchFor('symbol-pnl', seriesAccount, (r) => (r.performance ? openFlagIf(perfFlat(r)) : r)) : null}
			win={w}
			cols={[
				{ k: 'symbol', label: 'Symbol', right: false },
				{ k: 'description', label: 'Description', right: false },
				{ k: 'sector', label: 'Sector', right: false },
				{ k: 'period_from' },
				{ k: 'period_to' },
				{ k: 'avg_weight' },
				{ k: 'return' },
				{ k: 'contribution' },
				{ k: 'is_open', label: 'Status', right: false }
			]}
		/>
	</Panel>
	{/if}
{:else if tab === 'income'}
	{@const dv = t('dividends')}
	{@const it = t('interest')}
	{@const ic = t('idle-cash')}
	{@const bf = t('borrow-fees')}
	{@const stlt = recs('realized-stlt', 'account_years')}
	{@const oneAcct = !!seriesAccount && seriesAccount !== 'all'}
	<!-- compact cards pack three-up; wide ledgers keep the g2 pair -->
	<div class="grid g3">
		{#if dv.net_by_pay_month?.length || dv.trailing_12m?.net != null}
		<Panel title="Dividends" lead notes={notes('dividends', [], ['Gross Rate'])}>
			{#if w}
				{@const pms = per(dv.net_by_pay_month ?? [], w).slice().sort((a, b) => (String(a.month) < String(b.month) ? -1 : 1))}
				{@const net = pms.some((r) => r.net != null) ? pms.reduce((s, r) => s + (r.net ?? 0), 0) : null}
				<div class="figrow hl">
					{#if net != null}<Seal kind="money" size="xl" />{/if}
					<Fig v={net} k="dividends" />
				</div>
				<div class="sub">{pms.length ? 'net in window · ' + spanOf(pms, 'month', 'month') : 'no pay-month rows in this window'}</div>
			{:else}
				<div class="figrow hl">
					{#if dv.trailing_12m?.net != null}<Seal kind="money" size="xl" />{/if}
					<Fig v={dv.trailing_12m?.net} k="dividends" />
				</div>
				<div class="sub">trailing {dv.trailing_12m?.months ?? 0} months net</div>
			{/if}
			<Table rows={per(dv.net_by_pay_month ?? [], w)} />
		</Panel>
		{/if}
		{#if dv.symbols?.length}
		<Panel title="Dividend symbols" notes={notes('dividends', ['Gross Rate'])} sub={wsub('dividends')}>
			<Table cap rows={per(dv.symbols ?? [], w)} />
		</Panel>
		{/if}
		{#if it.received_usd != null || it.paid_usd != null || it.net != null || it.rows != null}
		<Panel title="Interest" notes={notes('interest')} sub={wsub('interest')}>
			<Tiles pairs={[['Received', 'received_usd', it.received_usd, 'flow'], ['Paid', 'paid_usd', it.paid_usd, 'flow'], ['Net', 'net', it.net], ['Rows', 'rows', it.rows]]}/>
		</Panel>
		{/if}
		{#if ic.sweep_posted_rate || cashPts.length}
		<Panel title="Idle cash" notes={notes('idle-cash')}>
			<Tiles pairs={[['Min', 'annualized_yield', ic.sweep_posted_rate?.min], ['Median', 'annualized_yield', ic.sweep_posted_rate?.median], ['Max', 'annualized_yield', ic.sweep_posted_rate?.max], ['Banks', 'banks', (ic.sweep_posted_rate?.banks ?? []).join(' ')]]}/>
			{#if cashPts.length > 1}
				<AnalysisCharts points={cashPts} mode="value" kind="bars" label="Realized" unit=" p.a." height={220} />
			{/if}
		</Panel>
		{/if}
		{#if bf.total != null || (bf.symbols ?? []).length}
		<Panel title="Borrow fees" notes={notes('borrow-fees')} sub={wsub('borrow-fees')}>
			<Tiles pairs={[['Fee', 'fee', bf.total?.fee], ['Symbol-days', 'symbol_days', bf.total?.symbol_days], ['Symbols', 'symbols', bf.total?.symbols], ['Blocks', 'blocks', bf.blocks]]}/>
			<Table cap rows={per(bf.symbols ?? [], w)} />
		</Panel>
		{/if}
		{#if per(t('financing-legs').legs ?? [], w).length}
		<Panel title="Financing legs" notes={notes('financing-legs')} sub={wsub('financing-legs', true)}>
			<Table
				cap
				rows={per(t('financing-legs').legs ?? [], w).flatMap((l) =>
					(l.buckets ?? []).map((b) => ({ account: l.account, ...b }))
				)}
			/>
		</Panel>
		{/if}
	</div>
	<div class="grid g2">
		{#if recs('income', 'account_years').length}
		<Panel title="Cost lines by account-year" klass="span" notes={notes('income')}>
			<Table rows={recs('income', 'account_years')} />
		</Panel>
		{/if}
		{#if per(t('wash-sales').symbols ?? [], w).length}
		<Panel title="Wash sales" notes={notes('wash-sales', [], ['duplicate fills dropped'])} sub={wsub('wash-sales')}>
			{#if svgWash}<div bind:clientWidth={cwWash}>{@html svgWash}</div>{/if}
			<!-- card height rides the shared box cap; the ledger scrolls virtually: no dead half-cards -->
			<Table rows={per(t('wash-sales').symbols ?? [], w)} />
		</Panel>
		{/if}
		{#if per(t('basis-recon').symbols ?? [], w).length}
		<Panel title="Basis reconciliation" notes={notes('basis-recon')} sub={wsub('basis-recon')}>
			<Table rows={per(t('basis-recon').symbols ?? [], w)} />
		</Panel>
		{/if}
		{#if stlt.length}
		<Panel title="Realized short/long term" klass="span" notes={notes('realized-stlt')}>
			{#if oneAcct}
				<!-- one account selected: the account column is fixed, so print the year's figures as tiles -->
				{#each stlt as r (r.year)}
					<div class="figrow">
						<Seal kind="money" />
						<Fig v={r.realized_total} k="realized_total" />
					</div>
					<div class="sub">realized total · {r.year} · {r.symbol_rows} symbol rows</div>
					<Tiles style="margin-top:14px" pairs={[
						['Short-term gains', 'st_profit', r.st_profit],
						['Short-term losses', 'st_loss', r.st_loss],
						['Long-term gains', 'lt_profit', r.lt_profit],
						['Long-term losses', 'lt_loss', r.lt_loss]
					]}/>
					{#if r.unreal_st_profit != null}
						<div class="sub" style="margin-top:14px">unrealized at year end</div>
						<Tiles style="margin-top:8px" pairs={[
							['Short-term gains', 'unreal_st_profit', r.unreal_st_profit],
							['Short-term losses', 'unreal_st_loss', r.unreal_st_loss],
							['Long-term gains', 'unreal_lt_profit', r.unreal_lt_profit],
							['Long-term losses', 'unreal_lt_loss', r.unreal_lt_loss]
						]}/>
					{/if}
				{/each}
			{:else}
				<Table rows={stlt} />
			{/if}
		</Panel>
		{/if}
		{#if recs('economics').length}
		<Panel title="Economics" klass="span" notes={notes('economics')}>
			<Table
				cap
				rows={recs('economics')}
				cols={[
					{ k: 'account', right: false },
					{ k: 'year' },
					{ k: 'months' },
					{ k: 'avg_nav' },
					{ k: 'nav_min' },
					{ k: 'nav_max' },
					{ k: 'turnover_pct' },
					{ k: 'cost_ratio' },
					{ k: 'income_yield' },
					{ k: 'tax_efficiency' },
					{ k: 'effective_borrow_rate' },
					{ k: 'win_rate' },
					{ k: 'payoff_ratio' },
					{ k: 'expectancy' },
					{ k: 'non_usd_rows' }
				]}
			/>
		</Panel>
		{/if}
	</div>
{:else if tab === 'trading'}
	{@const tr = t('trades')}
	<div class="grid g2">
		{#if tr.fills != null}
		<Panel title="Fill structure" notes={notes('trades', ['open rows', 'close rows', 'duplicate fills', 'rows with unparsable'])} sub={wsub('trades')}>
			<Tiles pairs={[['Fills', 'fills', tr.fills], ['Blocks', 'blocks', tr.blocks], ['Transfers', 'transfers', tr.transfers], ['Closes matched', 'closes_matched', tr.closes_matched]]}/>
		</Panel>
		{/if}
		{#if tr.hold_seconds != null}
		{@const hs = tr.hold_seconds}
		<Panel title="Holding time" notes={notes('trades', ['holds are FIFO', 'censored closes', 'left-censored'])}>
			<div class="rail">
				<div class="rail-vals">
					{#each [['p25', 25], ['p50', 50], ['p75', 75], ['p90', 90]] as [q, pos]}
						{#if hs[q] != null}
							<span class="rv" style={`left:${pos}%`}><i>{q}</i><b>{dur(hs[q])}</b></span>
						{/if}
					{/each}
				</div>
				<div class="rail-track">
					<span class="rail-base"></span>
					{#if hs.p25 != null && hs.p75 != null}
						<span class="rail-band" style="left:25%;width:50%"></span>
					{/if}
					{#each [['p25', 25, ''], ['p50', 50, ' med'], ['p75', 75, ''], ['p90', 90, '']] as [q, pos, kls]}
						{#if hs[q] != null}<span class={`rail-vtick${kls}`} style={`left:${pos}%`}></span>{/if}
					{/each}
					{#each [0, 25, 50, 75, 100] as pos}
						<span class="rail-atick" style={`left:${pos}%`}></span>
					{/each}
				</div>
				<div class="rail-axis">
					{#each [['0%', 0, ' start'], ['25%', 25, ''], ['50%', 50, ''], ['75%', 75, ''], ['100%', 100, ' end']] as [lab, pos, kls]}
						<span class={`ra${kls}`} style={`left:${pos}%`}>{lab}</span>
					{/each}
				</div>
			</div>
			{#if hs.same_day_share != null}
				<div class="share">
					<span class="sub">Same-day closes</span>
					<span class="sbar"><i style={`width:${(Number(hs.same_day_share) * 100).toFixed(2)}%`}></i></span>
					<Fig v={hs.same_day_share} k="same_day_share" mode="pct" cls="sm" />
				</div>
			{/if}
		</Panel>
		{/if}
		{#if per(t('flow-timing').events ?? [], w).length}
		<Panel title="Flow timing" notes={notes('flow-timing')}>
			<Table rows={per(t('flow-timing').events ?? [], w)} />
		</Panel>
		{/if}
		{#if (tr.hours ?? []).length}
		<Panel title="Fills by hour" klass="span" notes={notes('trades', [], ['holds are FIFO', 'censored closes', 'left-censored', 'open rows', 'close rows', 'duplicate fills', 'rows with unparsable'])} sub={wsub('trades')}>
			{#if svgHour}<div bind:clientWidth={cwHour}>{@html svgHour}</div>{/if}
			<Table cap rows={per(tr.hours ?? [], w)} />
		</Panel>
		{/if}
		{#if hasRows('symbol-pnl') && (srv || tradeRows.length)}
		<Panel title="Trade summary" klass="span" notes={notes('symbol-pnl')} sub={wsub('symbol-pnl')}>
			<Table
				rows={tradeRows}
				count={t('symbol-pnl').rows_count}
				fetchRows={srv ? fetchFor('symbol-pnl', seriesAccount, tradeFlat) : null}
				win={w}
				cols={[
					{ k: 'symbol', label: 'Symbol', right: false },
					{ k: 'description', label: 'Description', right: false },
					{ k: 'sector', label: 'Sector', right: false },
					{ k: 'bought_qty', label: 'Bought qty' },
					{ k: 'bought_avg_price', label: 'Bought avg' },
					{ k: 'bought_proceeds', label: 'Bought proceeds' },
					{ k: 'sold_qty', label: 'Sold qty' },
					{ k: 'sold_avg_price', label: 'Sold avg' },
					{ k: 'sold_proceeds', label: 'Sold proceeds' }
				]}
			/>
		</Panel>
		{/if}
		{#if per(t('roll-yield').rolls ?? [], w).length}
		<Panel title="Futures roll cost" klass="span" notes={notes('roll-yield')}>
			<Table rows={per(t('roll-yield').rolls ?? [], w)} />
		</Panel>
		{/if}
	</div>
{:else if tab === 'instruments'}
	<Instruments {jobID} {seriesAccount} {w}/>
{/if}
