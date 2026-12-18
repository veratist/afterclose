<script>
	import AnalysisCharts from '$lib/AnalysisCharts.svelte';
	import Instruments from '$lib/Instruments.svelte';
	import Panel from '$lib/Panel.svelte';
	import PnlCalendar from '$lib/PnlCalendar.svelte';
	import Skel from '$lib/Skel.svelte';
	import Table from '$lib/Table.svelte';
	import Term from '$lib/Term.svelte';
	import { money, cell, label, pct, pctVal, litFmt, openFlag } from '$lib/fmt.js';
	import { monthsOf, windowOf, per, windowSub } from '$lib/period.js';
	import { mask } from '$lib/privacy.svelte.js';
	import { fetchFor } from '$lib/rows.js';
	import { series, ownSeries, lit, num, weightsPct } from '$lib/series.js';
import { packLeads } from '$lib/laws.js';
	import { waterfall, hbars, hourHist, stackArea, stackLegend } from '$lib/charts.js';

	// The seven report tabs' panel grid, shared by the account overlay
	// (/view) and the job audit page (D8). frag is the fragment dict
	// (identical shape in both: /api/accounts/{id}/report targets or
	// /api/jobs/{id}/view); sources is the overlay's per-target
	// provenance (null on a job's own report). strict keeps a job page
	// inside its own series space.
	let {
		tab, period = '', frag = {}, sources = null, seriesAccount = '', strict = true,
		syms = '', setsyms = null
	} = $props();

	let months = $derived(monthsOf(frag));
	let w = $derived(windowOf(period, months));
	// Account pages page the heavy cards from the rows endpoint; job audit
	// pages keep the local lists their own view payload ships (strict).
	const srv = $derived(!strict && !!seriesAccount);

	const t = (name) => frag[name] ?? {};
	// Notes explain the card that carries them and print once per tab: pick
	// keeps this card's lines, drop removes lines a sibling card in the tab
	// states instead (prefix match; a reworded upstream line simply reappears).
	const notes = (name, pick = [], drop = []) =>
		(t(name).notes ?? []).filter(
			(n) => (!pick.length || pick.some((p) => n.startsWith(p))) && !drop.some((d) => n.startsWith(d))
		).map(mask);
	const last = (arr) => (Array.isArray(arr) && arr.length ? arr[arr.length - 1] : null);
	// recs returns a target's period-window rows (all rows when unpicked).
	const recs = (name, key = 'records') => per(t(name)[key] ?? [], w);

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

	// A window aggregate (law wholeFragment) cannot be period-filtered, so
	// its card prints the window it covers instead (Q1: on the card, no
	// chips). wide=true also covers undated recordSet aggregates (D1).
	const wsub = (name, wide = false) => windowSub(sources, name, wide);

	// stats renders label/value pairs as raised tiles; nulls drop, values
	// format by field key through cell().
	function stats(pairs) {
		return pairs.filter((p) => p[2] != null);
	}

	// Attribution buckets print in this order under plain-English names.
	const ATTR_ORDER = ['mtm', 'income', 'fees', 'tax', 'fx', 'flows'];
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

	// Window opening NAV: the head record's own opening, else the closing of
	// the record just before the window, else the head's closing. headFlow is
	// the flow a closing-based opening already contains — P&L must not
	// subtract it twice.
	function leadOpen(all, rs) {
		if (!rs.length) return null;
		const f = rs[0];
		if (f.opening_nav != null) return { open: f.opening_nav, headFlow: 0 };
		const i = all.indexOf(f);
		if (i > 0 && all[i - 1].closing_nav != null) return { open: all[i - 1].closing_nav, headFlow: 0 };
		return f.closing_nav != null ? { open: f.closing_nav, headFlow: f.flows_net ?? 0 } : null;
	}

	// Net flows over the window's nav records. Flex days carry flows_net;
	// activity blocks carry the components figure — but a monthly block can
	// overlap flex days, so its component counts only when no daily record
	// covers its span (the day already counted the event).
	function windowFlows(rs) {
		const daily = rs.filter((r) => r.frequency === 'daily');
		let s = null;
		for (const r of rs) {
			let f = r.flows_net;
			if (f == null) {
				f = r.components?.['Deposits & Withdrawals'] ?? null;
				if (f != null && daily.some((d) => d.period_to >= r.period_from && d.period_from <= r.period_to))
					f = null;
			}
			if (f != null) s = (s ?? 0) + f;
		}
		return s;
	}

	// --- charts ---
	// Series points come from /api/series (snapshot store): rec travels as
	// TEXT, so labels print stored literals (lit) while geometry floats (num).
	let ser = $state({});
	// packLeads' quiet-observer debounce (60ms) can outlast the skel window
	// on a warm local API, letting the bandlead rail tag AFTER the chart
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
	$effect(() => {
		const acct = seriesAccount;
		if (!acct) return;
		ser = {};
		serReady = {}; // a new space must not paint the previous account's charts
		// Audit pages are strict: they show this job's own space only — the
		// 'all' fallback rows belong to other jobs (an activity job must
		// not paint the entity's portfolio rows, nor a PA job flex strays).
		// Account pages take the fallback: their series space is the pick.
		const read = strict ? ownSeries : series;
		for (const tg of ['nav-series', 'twr', 'attribution', 'idle-cash',
			'return-series', 'growth-series', 'perf-summary', 'allocation-series', 'holdings'])
			read(tg, acct)
				.then((p) => (ser = { ...ser, [tg]: p }))
				.catch(() => {})
				.finally(() => (serReady = { ...serReady, [tg]: true }));
	});

	// On nav-series/twr/attribution the dim column carries an account
	// attribution (a spanning book's attributed copy in the consolidated
	// read — P2 law); single-book readers drop those rows, the calendar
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
				const raw = lit(p.rec, 'Deposits & Withdrawals') ?? lit(p.rec, 'flows_net');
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
	const chrono = (arr) => arr.slice().sort((a, b) => (a.period_from < b.period_from ? -1 : 1));
	const retPts = $derived(chrono(per(flat(ser['return-series'] ?? []), w)));
	const retLast = $derived(retPts.at(-1));
	const groPts = $derived(chrono(per(flat(ser['growth-series'] ?? []), w)));
	const groLast = $derived(groPts.at(-1));
	// Merged canvas rows: growth grid carries the closing NAV literal so one
	// chart plots both bands; unquoted injection keeps num() parsing it.
	const cmpPts = $derived.by(() => {
		const navs = new Map(navPts.map((p) => [p.x, p.raw]));
		return groPts.map((p) => {
			const v = navs.get(p.period_from);
			return v == null || !/^-?[\d.]+$/.test(v) ? p : { ...p, rec: String(p.rec).replace('{"', `{"nav":${v},"`) };
		});
	});
	// PortfolioAnalyst report cards: activity parses ship a perf-summary
	// stub with empty records, so the gate is the records themselves.
	const isPA = $derived(!!t('perf-summary').records?.length);
	const rollupRecs = $derived(t('account-rollup').records ?? []);
	const entityName = $derived(t('account-rollup').entity ?? '');
	const psRec = $derived((t('perf-summary').records ?? [])[0] ?? null);
	// The perf-summary components block feeds the NAV waterfall.
	const psWfRows = $derived.by(() => {
		if (!psRec?.components) return [];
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
	let cwWfPa = $state(0);
	const svgWfPa = $derived(isPA ? waterfall(psWfRows, cwWfPa || 1000) : '');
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
	const concByDim = $derived.by(() => {
		const out = [];
		for (const r of per(t('concentration').records ?? [], w)) {
			const g = out.find(([d]) => d === r.dimension);
			if (g) g[1].push(r);
			else out.push([r.dimension, [r]]);
		}
		return out;
	});
	const windowsRecs = $derived(per(t('window-performance').records ?? [], w));
	const attrib = $derived(t('perf-attribution'));
	const tradeMap = (r) => ({
		symbol: r.symbol,
		description: r.description,
		sector: r.sector,
		bought_qty: r.bought?.quantity,
		bought_avg_price: r.bought?.avg_price,
		bought_proceeds: r.bought?.proceeds_base,
		sold_qty: r.sold?.quantity,
		sold_avg_price: r.sold?.avg_price,
		sold_proceeds: r.sold?.proceeds_base
	});
	const contribRecs = $derived(per(t('contribution').records ?? [], w).map(openFlag));
	const tradeRows = $derived(per(t('trade-summary').records ?? [], w).map(tradeMap));
	const retHead = $derived.by(() => {
		const r = retLast && lit(retLast.rec, 'return_pct');
		return r == null ? 'n/a' : pctVal(parseFloat(r));
	});
	const groHead = $derived.by(() => (groLast ? litFmt(lit(groLast.rec, 'vami')) : 'n/a'));
	// Grain law: the FINEST frequency the book ships is the source (flex
	// pulls stamp daily points beside the monthly ones), then fold it to
	// the finest level whose bars clear ALLOC_MIN_BAR px at the real plot
	// width — a narrow window (≤ YTD) reads weekly/daily, a 4-year window
	// still reads monthly. A fold selects a shipped literal — the LAST
	// valid snapshot in the bucket — never an averaged weight.
	const ALLOC_MIN_BAR = 6;
	const ALLOC_MAX = 200; // snapshot gross past 2x NAV: composition is undefined there
	const ymd = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
	// Monday-start week key; local parse (toISOString would shift by TZ)
	const weekKey = (s) => {
		const d = new Date(s + 'T00:00:00');
		d.setDate(d.getDate() - ((d.getDay() + 6) % 7));
		return ymd(d);
	};
	const allocBand = $derived.by(() => {
		let pts = chrono(per(ser['allocation-series'] ?? [], w)).filter(
			(p) => p.dim === 'asset_class' || p.dim === 'nav_class'
		);
		// PA buckets win any date it covers; nav_class is the XML-only tail
		const paDates = new Set(pts.filter((p) => p.dim === 'asset_class').map((p) => p.period_from));
		pts = pts.filter((p) => p.dim === 'asset_class' || !paDates.has(p.period_from));
		const navs = new Map(per(flat(ser['nav-series'] ?? []), w).map((p) => [p.period_from, p]));
		let src = [];
		for (const g of ['daily', 'weekly', 'monthly', 'quarterly', 'annual']) {
			src = pts.filter((p) => p.frequency === g);
			if (src.length) break;
		}
		const snaps = [];
		for (const p of src) {
			const buckets = weightsPct(p.rec);
			const nv = navs.get(p.period_from);
			const nav = nv && lit(nv.rec, 'closing_nav');
			// a snapshot needs its same-period NAV (head pairing) and must
			// stay within gross bounds to read as a composition
			if (!buckets.length || nav == null || parseFloat(nav) <= 0) continue;
			if (buckets.reduce((s, bu) => s + Math.abs(bu.num), 0) > ALLOC_MAX) continue;
			snaps.push({ x: p.period_from, buckets, nav });
		}
		if (!snaps.length) return { pts: [], skipped: 0, level: 'month' };
		const foldKey = { day: (x) => x, week: weekKey, month: (x) => x.slice(0, 7) };
		const srcFreq = src[0]?.frequency;
		const levels = srcFreq === 'daily' ? ['day', 'week', 'month'] : srcFreq === 'weekly' ? ['week', 'month'] : ['month'];
		const maxBars = Math.max(2, Math.floor(((cwAlloc || 1000) - 86) / ALLOC_MIN_BAR));
		const level = levels.find((L) => new Set(snaps.map((s) => foldKey[L](s.x))).size <= maxBars) ?? levels.at(-1);
		// human range a folded bar stands for (the hover card must print
		// the range, not the single snapshot date)
		const rangeOf = {
			day: (k) => [k, k],
			week: (k) => {
				const e = new Date(k + 'T00:00:00');
				e.setDate(e.getDate() + 6);
				return [k, ymd(e)];
			},
			month: (k) => {
				const [y, m] = k.split('-').map(Number);
				return [k + '-01', ymd(new Date(y, m, 0))];
			},
		};
		const byBucket = new Map();
		for (const s of snaps) {
			const k = foldKey[level](s.x);
			const [x0, x1] = rangeOf[level](k);
			byBucket.set(k, { ...s, x0, x1 }); // last valid wins
		}
		const pts2 = [...byBucket.values()];
		// expected buckets between first and last kept date (skipped alarm)
		const DAY = 86400000;
		const first = snaps[0].x, last = snaps.at(-1).x;
		const exp =
			level === 'day'
				? Math.round((+new Date(last + 'T00:00:00') - +new Date(first + 'T00:00:00')) / DAY) + 1
				: level === 'week'
					? Math.round((+new Date(last + 'T00:00:00') - +new Date(first + 'T00:00:00')) / (7 * DAY)) + 1
					: +last.slice(0, 4) * 12 + +last.slice(5, 7) - (+first.slice(0, 4) * 12 + +first.slice(5, 7)) + 1;
		return { pts: pts2, skipped: exp - pts2.length, level };
	});
	const allocLabel = $derived(allocBand.level === 'month' ? (x) => x.slice(0, 7) : (x) => x.slice(5));
	const allocPts = $derived(allocBand.pts);
	const allocLast = $derived(allocPts.at(-1));
	// v0.6.0: allocation-series lost its nav key — NAV ships only in
	// nav-series, so the band head pairs the same-period NAV point
	// (wfRows idiom); no pair prints n/a, never a patched number. The
	// snapshot gate keeps that pair, so the head reads the kept literal.
	const allocHead = $derived(allocLast ? '$' + litFmt(allocLast.nav, 'closing_nav') : 'n/a');
	// Waterfall pairs the newest windowed attribution record with the NAV
	// record of the same period for honest opening/closing anchors.
	const wfRows = $derived.by(() => {
		const a = last(per(flat(ser.attribution ?? []), w));
		const nv = a && per(flat(ser['nav-series'] ?? []), w).find((p) => p.period_from === a.period_from);
		if (!nv) return [];
		const open = num(nv.rec, 'opening_nav'),
			close = num(nv.rec, 'closing_nav');
		if (open == null || close == null) return [];
		const rows = [{ k: 'Opening', to: open, kind: 'anchor' }];
		let cum = open;
		for (const k of ATTR_ORDER) {
			const v = num(a.rec, k);
			if (v == null || v === 0) continue;
			rows.push({
				k: label(k),
				from: cum,
				to: cum + v,
				v,
				raw: litFmt(lit(a.rec, k), k),
				kind: k === 'flows' ? 'flow' : v >= 0 ? 'up' : 'down'
			});
			cum += v;
		}
		rows.push({ k: 'Closing', to: close, kind: 'anchor' });
		return rows;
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
	const svgWf = $derived(waterfall(wfRows, cwWf || 1000));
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
	{@const lo = leadOpen(t('nav-series')?.records ?? [], rs)
		?? (nav?.opening_nav != null ? { open: nav.opening_nav, headFlow: 0 } : null)}
	{@const open = lo?.open}
	{@const close = nav?.closing_nav}
	{@const leadSpan = rs.length > 1 ? rs[0].period_from + ' → ' + rs[rs.length - 1].period_to : null}
	<!-- deposits & withdrawals: net flows over the window's nav records -->
	{@const flows = windowFlows(rs)}
	<!-- Change = P&L identity: NAV change net of net flows. A close-based
	     opening already contains the head record's own flow. -->
	{@const pnl = open != null && close != null ? close - open - ((flows ?? 0) - lo.headFlow) : null}
	<!-- Change % is the TWR chain, and only when it covers the pick. -->
	{@const chain = t('twr')?.chain}
	{@const pctOk = chain?.cumulative_return != null && rs.length > 0
		&& chain.from != null && chain.from <= rs[0].period_from
		&& chain.to != null && chain.to >= rs[rs.length - 1].period_to}
	<div class="grid g2">
		<Panel title="Net assets" lead notes={notes('nav-series')}>
			<div class="big">{close != null ? '$' + money(close) : 'n/a'}</div>
			<div class="sub">
				{leadSpan ?? nav?.period ?? (nav ? nav.period_from + ' → ' + nav.period_to : 'no NAV record in this set')}
			</div>
			{#if open || pnl != null}
				<div class="grid" style="margin:30px 0 14px">
					{#if open}
						<div><span class="sub">Opening NAV</span><div class="big">${money(open)}</div></div>
						<div>
							<span class="sub">Deposits & withdrawals</span>
							<div class="big">
								{#if flows == null}
									n/a
								{:else if flows !== 0}
									<span class="sg {flows < 0 ? 'bad' : 'ok'}">{flows < 0 ? '▼' : '▲'}</span>
									{flows < 0 ? '−' : '+'}${money(Math.abs(flows))}
								{:else}
									{money(0)}
								{/if}
							</div>
						</div>
					{/if}
					{#if pnl != null}
						<div>
							<span class="sub">Change</span>
							<div class="big">
								<span class="sg {pnl < 0 ? 'bad' : 'ok'}">{pnl < 0 ? '▼' : '▲'}</span>
								{pnl < 0 ? '−' : '+'}${money(Math.abs(pnl))}
							</div>
						</div>
						{#if chain}
							<div>
								<span class="sub">Change %</span>
								<div class="big">
									{pctOk
										? (chain.cumulative_return < 0 ? '−' : '+') + pct(Math.abs(chain.cumulative_return))
										: 'n/a'}
								</div>
							</div>
						{/if}
					{/if}
				</div>
				{#if pnl != null && chain && !pctOk}
					<div class="sub" style="margin-top:8px">
						{chain.cumulative_return == null
							? `TWR chain incomplete over this import (${chain.periods ?? 0} periods)`
							: `chain covers only ${chain.from} → ${chain.to}, not this window`}
					</div>
				{/if}
			{/if}
		</Panel>
		<Panel title="P&L attribution" notes={notes('attribution')}>
			{#if attr}
				<!-- attribution only exists where statementkit reported it;
				     show the merged records' actual span, not the pick's -->
				<div class="sub" style="margin:0 0 10px">
					{attrs.length > 1 ? attrs[0].period_from + ' → ' + attrs[attrs.length - 1].period_to : (attrs[0].period ?? attrs[0].period_from)}
				</div>
			{/if}
			<Table
				rows={attrRows(attr)}
				cols={[{ k: 'bucket', label: 'Where it came from', right: false }, { k: 'usd', label: 'USD', sign: true }]}
				foot={attr ? ['Total', attrTotal(attr)] : null}
			/>
		</Panel>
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
		<Panel title={groPts.length ? 'Net Asset Value' : 'NAV over time'} klass="span">
			{#if groPts.length}
				<AnalysisCharts points={cmpPts} mode="navgrowth" height={320} />
			{:else if navPts.length > 1}
				<AnalysisCharts points={navPts} mode="value" kind="line" label="Closing NAV" dollars height={280} />
			{:else}
				<p class="sub">Charts read the snapshot store: two or more dated NAV periods needed.</p>
			{/if}
		</Panel>
		<Panel title="TWR by period" notes={notes('twr', ['periods chain'])}>
			{#if twrPts.length > 1}
				<AnalysisCharts points={twrPts} mode="value" kind="bars" label="TWR" signed height={210} />
			{:else}
				<p class="sub">No TWR periods in this window.</p>
			{/if}
		</Panel>
		<Panel title="Dated flows">
			{#if flowPts.length}
				<AnalysisCharts points={flowPts} mode="value" kind="bars" label="Flow" signed dollars height={170} />
			{:else}
				<p class="sub">No dated flows in this window.</p>
			{/if}
		</Panel>
	</div>
	<Panel title="Period returns" notes={notes('twr', ['files whose table 2'])}>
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
{:else if tab === 'holdings'}
	<div class="grid g2">
		<Panel title="Allocation" lead klass="span" notes={notes('allocation')}>
			{#if !allocReady}
				<!-- .big present while loading too: the bandlead predicate is its
				     PRESENCE, so the rail tags on at mount (pre-paint) and the
				     chart measures its rail-width slot once, with no reflow when
				     the real figure and band arrive together -->
				<div class="big"><span class="skel" style="display:inline-block;width:5.5em;height:.85em;border-radius:5px"></span></div>
				<Skel rows={8} />
			{:else if svgAlloc}
				<div class="big">{allocHead}</div>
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
					{ k: 'total', label: 'Total', bar: true },
					{ k: 'weight', label: '% of NAV' }
				]}
			/>
			{/if}
		</Panel>
		<Panel title="Position weights" notes={notes('weights')}>
			<div class="sub">{wsnap ? `${wsnap.date} · NAV ${money(wsnap.nav)}` : 'no snapshot in this window'}</div>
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
		<Panel title="Cash books">
			<Table rows={cashRows()} />
		</Panel>
		<Panel title="Leverage" notes={notes('leverage', [], ['no margin requirement'])}>
			{@const lev = last(per(t('leverage').snapshots ?? [], w))}
			<div class="grid g4">
				{#each stats([['Gross/NAV', 'gross_over_nav', lev?.gross_over_nav], ['Net/NAV', 'net_over_nav', lev?.net_over_nav], ['Cash', 'cash_total', lev?.cash_total], ['NAV', 'nav', lev?.nav]]) as [lab, k, v]}
					<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
				{/each}
			</div>
		</Panel>
		<Panel title="FX exposure" notes={notes('fx-exposure')}>
			{#if svgCcy}<div bind:clientWidth={cwCcy}>{@html svgCcy}</div>{/if}
			<Table rows={per(t('fx-exposure').months ?? [], w)} />
		</Panel>
		<Panel title="Symbol P&L" klass="span" notes={notes('symbol-pnl')}>
			{#if wsub('symbol-pnl')}<div class="sub">{wsub('symbol-pnl')}</div>{/if}
			<Table
				cap
				count={t('symbol-pnl').rows_count}
				rows={per(t('symbol-pnl').symbols ?? [], w).map(openFlag)}
				fetchRows={srv ? fetchFor('symbol-pnl', seriesAccount, openFlag) : null}
				win={w}
			/>
		</Panel>
	</div>
{:else if tab === 'perf'}
	{@const chain = t('twr').chain}
	{@const x = last(recs('xirr'))}
	<div class="grid g2">
		{#if isPA}
			<Panel title="Analysis summary" klass="span" lead notes={notes('perf-summary')}>
				{#if wsub('perf-summary')}<div class="sub" style="margin:0 0 10px">{wsub('perf-summary')}</div>{/if}
				<div class="big">{pctVal(psRec?.return_cumulative_pct)}</div>
				<div class="grid g4" style="margin:14px 0">
					<div><span class="sub">Opening NAV</span><div class="big">${money(psRec?.opening_nav)}</div></div>
					<div><span class="sub">Closing NAV</span><div class="big">${money(psRec?.closing_nav)}</div></div>
					<div>
						<span class="sub">Best {psRec?.best_return_period}</span>
						<div class="big">{pctVal(psRec?.best_return_pct)}</div>
					</div>
					<div>
						<span class="sub">Worst {psRec?.worst_return_period}</span>
						<div class="big">{pctVal(psRec?.worst_return_pct)}</div>
					</div>
				</div>
				<div bind:clientWidth={cwWfPa}>{@html svgWfPa}</div>
			</Panel>
			<Panel title="Accounts in analysis" klass="span" notes={notes('account-rollup')}>
				<div class="sub">{entityName}</div>
				{#if wsub('account-rollup')}<div class="sub">{wsub('account-rollup')}</div>{/if}
				<div class="grid g4" style="margin:10px 0 16px">
					{#each rollupRecs as r}
						<div>
							<span class="sub">{mask(r.account)}</span>
							<div class="big">${money(r.closing_nav)}</div>
						</div>
					{/each}
				</div>
				<Table
					rows={rollupRecs}
					cols={[
						{ k: 'account', label: 'Account', right: false },
						{ k: 'opening_nav', label: 'Opening NAV' },
						{ k: 'deposits', label: 'Deposits' },
						{ k: 'withdrawals', label: 'Withdrawals' },
						{ k: 'flows_net', label: 'Net flows' },
						{ k: 'fees', label: 'Fees' },
						{ k: 'dividends', label: 'Dividends' },
						{ k: 'return_pct', label: 'Return %' },
						{ k: 'closing_nav', label: 'Closing NAV' }
					]}
				/>
			</Panel>
			<Panel title="Risk measures" klass="span" notes={notes('risk-measures')}>
				{#if wsub('risk-measures', true)}<div class="sub" style="margin:0 0 10px">{wsub('risk-measures', true)}</div>{/if}
				<Table rows={riskRows} cols={riskCols} />
			</Panel>
			<Panel
				title={period || !holdingsAsOf ? 'Holdings' : `Holdings as of ${holdingsAsOf}`}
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
			<Panel title="Concentration" klass="span" notes={notes('concentration')}>
				{#if concByDim.length}
					{#each concByDim as [dim, rows]}
						<div class="sub" style="margin-top:12px">{label(dim)}</div>
						<Table
							search={false}
							rows={rows}
							cols={[
								{ k: 'name', label: 'Name', right: false },
								{ k: 'net_pct', label: 'Net %' },
								{ k: 'net_amount', label: 'Net amount' },
								{ k: 'long_pct', label: 'Long %' },
								{ k: 'short_pct', label: 'Short %' },
								{ k: 'gross_pct', label: 'Gross %' }
							]}
						/>
					{/each}
				{:else}
					<p class="sub">No data in this statement set.</p>
				{/if}
			</Panel>
			<Panel title="Windows" klass="span" notes={notes('window-performance')}>
				{#if wsub('window-performance', true)}<div class="sub" style="margin:0 0 10px">{wsub('window-performance', true)}</div>{/if}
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
			<Panel
				title={`Attribution vs ${attrib.benchmark ?? 'benchmark'}`}
				klass="span"
				notes={notes('perf-attribution')}
			>
			{#if wsub('perf-attribution')}<div class="sub">{wsub('perf-attribution')}</div>{/if}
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
			<Panel title="Contribution by symbol" klass="span" notes={notes('contribution')}>
				{#if wsub('contribution', true)}<div class="sub" style="margin:0 0 10px">{wsub('contribution', true)}</div>{/if}
				<Table
					rows={contribRecs}
					count={t('contribution').rows_count}
					fetchRows={srv ? fetchFor('contribution', seriesAccount, openFlag) : null}
					win={w}
					cols={[
						{ k: 'symbol', label: 'Symbol', right: false },
						{ k: 'description', label: 'Description', right: false },
						{ k: 'sector', label: 'Sector', right: false },
						{ k: 'avg_weight_pct', label: 'Avg weight %' },
						{ k: 'return_pct', label: 'Return %' },
						{ k: 'contribution_pct', label: 'Contribution %' },
						{ k: 'realized_pnl', label: 'Realized' },
						{ k: 'unrealized_pnl', label: 'Unrealized' },
						{ k: 'is_open', label: 'Status', right: false }
					]}
				/>
			</Panel>
			<Panel title="Trade summary" klass="span" notes={notes('trade-summary')}>
				{#if wsub('trade-summary', true)}<div class="sub" style="margin:0 0 10px">{wsub('trade-summary', true)}</div>{/if}
				<Table
					rows={tradeRows}
					count={t('trade-summary').rows_count}
					fetchRows={srv ? fetchFor('trade-summary', seriesAccount, tradeMap) : null}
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
		{#if recs('twr').length || flat(ser.twr).length}
		<Panel title="Chain" lead notes={notes('twr')}>
			{#if chain?.cumulative_return != null}
			<div class="grid g4">
				{#each stats([['Cumulative', 'cumulative_return', chain?.cumulative_return], ['Annualized', 'return_annualized', chain?.return_annualized], ['Periods', 'periods', chain?.periods], ['Years', 'years', chain?.years]]) as [lab, k, v]}
					<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
				{/each}
			</div>
			{:else}
			<div class="big">TWR n/a</div>
			<div class="sub">
				{chain
					? `Chain incomplete over this import (${chain.periods ?? 0} periods).`
					: 'No TWR chain in this statement set.'}
			</div>
			{/if}
			<div class="sub">
				<Term tip="Time-weighted return: how $1 grows across the whole import, neutral to when money moved in or out.">Time-weighted return</Term>
				— computed over the whole import, never per pick.
			</div>
		</Panel>
		{/if}
		<Panel title="Money-weighted" notes={notes('xirr')}>
			<div class="grid g4">
				{#each stats([['XIRR ann.', 'xirr_annualized', x?.xirr_annualized], ['P&L', 'pnl', x?.pnl != null ? '$' + money(x.pnl) : null], ['Flows net', 'flows_net', x?.flows_net != null ? '$' + money(x.flows_net) : null], ['TWR approx', 'twr_approx', x?.twr_approx]]) as [lab, k, v]}
					<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
				{/each}
			</div>
			<div class="sub">
				<Term tip="Money-weighted return: the annual rate that makes the actual cash flows and end value line up — sensitive to timing.">XIRR</Term>
				weights the periods by when money was actually at risk.
			</div>
		</Panel>
		{#if retPts.length}
			<Panel title="Monthly returns vs benchmarks" klass="span">
				<div class="big">{retHead}</div>
				<div class="sub">{retLast.period_from} → {retLast.period_to}</div>
				<AnalysisCharts points={retPts} mode="bars" height={320} />
			</Panel>
		{/if}
		{#if groPts.length}
			<Panel title="Growth of index (VAMI)" klass="span">
				<div class="big">{groHead}</div>
				<div class="sub">{groLast.period_from} → {groLast.period_to}</div>
				<AnalysisCharts points={groPts} mode="lines" height={320} />
			</Panel>
		{/if}
		<Panel title="Attribution bridge" klass="span" notes={notes('attribution')}>
			{#if svgWf}<div bind:clientWidth={cwWf}>{@html svgWf}</div>{:else}<p class="sub">Needs an attribution period paired with its NAV record.</p>{/if}
		</Panel>
		<Panel title="Risk ratios" klass="span" notes={notes('risk-ratios', [], ['files skipped', 'same-date points'])}>
			{@const r = last(per(t('risk-ratios').series ?? [], w))}
			<div class="grid g4">
				{#each Object.entries(r ?? {}).filter(([, v]) => typeof v === 'number').slice(0, 4) as [key, v]}
					<div><span class="sub">{label(key)}</span><div class="big">{cell(v, key)}</div></div>
				{/each}
			</div>
		</Panel>
	</div>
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
				{ k: 'alpha' },
				{ k: 'var_hist_ratio' },
				{ k: 'cvar_hist_ratio' },
				{ k: 'var_norm_ratio' },
				{ k: 'var_cf_ratio' },
				{ k: 'var_amount' },
				{ k: 'cvar_amount' }
			]}
		/>
	</Panel>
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
{:else if tab === 'income'}
	{@const dv = t('dividends')}
	{@const it = t('interest')}
	{@const ic = t('idle-cash')}
	<div class="grid g2">
		<Panel title="Dividends" lead notes={notes('dividends', [], ['Gross Rate'])}>
			{#if w}
				{@const pms = per(dv.net_by_pay_month ?? [], w).slice().sort((a, b) => (String(a.month) < String(b.month) ? -1 : 1))}
				<div class="big">{pms.some((r) => r.net != null) ? '$' + money(pms.reduce((s, r) => s + (r.net ?? 0), 0)) : 'n/a'}</div>
				<div class="sub">{pms.length ? 'net in window · ' + pms[0].month + ' → ' + pms.at(-1).month : 'no pay-month rows in this window'}</div>
			{:else}
				<div class="big">{dv.trailing_12m?.net != null ? '$' + money(dv.trailing_12m.net) : 'n/a'}</div>
				<div class="sub">trailing {dv.trailing_12m?.months ?? 0} months net</div>
			{/if}
			<Table rows={per(dv.net_by_pay_month ?? [], w)} />
		</Panel>
		<Panel title="Dividend symbols" notes={notes('dividends', ['Gross Rate'])}>
			{#if wsub('dividends')}<div class="sub">{wsub('dividends')}</div>{/if}
			<Table cap rows={per(dv.symbols ?? [], w)} />
		</Panel>
		<Panel title="Interest" notes={notes('interest')}>
			{#if wsub('interest')}<div class="sub">{wsub('interest')}</div>{/if}
			<div class="grid g4">
				{#each stats([['Received', 'received_usd', it.received_usd], ['Paid', 'paid_usd', it.paid_usd], ['Net', 'net', it.net], ['Rows', 'rows', it.rows]]) as [lab, k, v]}
					<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
				{/each}
			</div>
		</Panel>
		<Panel title="Idle cash" notes={notes('idle-cash')}>
			<div class="grid g4">
				{#each stats([['Min', 'annualized_yield', ic.sweep_posted_rate?.min], ['Median', 'annualized_yield', ic.sweep_posted_rate?.median], ['Max', 'annualized_yield', ic.sweep_posted_rate?.max], ['Banks', 'banks', (ic.sweep_posted_rate?.banks ?? []).join(' ')]]) as [lab, k, v]}
					<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
				{/each}
			</div>
			{#if cashPts.length > 1}
				<AnalysisCharts points={cashPts} mode="value" kind="bars" label="Realized" unit=" p.a." height={220} />
			{/if}
		</Panel>
		<Panel title="Income by account-year" klass="span" notes={notes('income')}>
			<Table rows={recs('income', 'account_years')} />
		</Panel>
	</div>
{:else if tab === 'costs'}
	{@const bf = t('borrow-fees')}
	<div class="grid g2">
		<Panel title="Borrow fees" notes={notes('borrow-fees')}>
			{#if wsub('borrow-fees')}<div class="sub">{wsub('borrow-fees')}</div>{/if}
			<div class="grid g4">
				{#each stats([['Fee', 'fee', bf.total?.fee], ['Symbol-days', 'symbol_days', bf.total?.symbol_days], ['Symbols', 'symbols', bf.total?.symbols], ['Blocks', 'blocks', bf.blocks]]) as [lab, k, v]}
					<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
				{/each}
			</div>
			<Table cap rows={per(bf.symbols ?? [], w)} />
		</Panel>
		<Panel title="Financing legs" notes={notes('financing-legs')}>
			{#if wsub('financing-legs', true)}<div class="sub">{wsub('financing-legs', true)}</div>{/if}
			<Table
				cap
				rows={per(t('financing-legs').legs ?? [], w).flatMap((l) =>
					(l.buckets ?? []).map((b) => ({ account: l.account, ...b }))
				)}
			/>
		</Panel>
		<Panel title="Cost lines by account-year" lead klass="span" notes={notes('income')}>
			<Table rows={recs('income', 'account_years')} />
		</Panel>
	</div>
{:else if tab === 'tax'}
	<div class="grid g2">
		<Panel title="Wash sales" lead notes={notes('wash-sales', [], ['duplicate fills dropped'])}>
			{#if wsub('wash-sales')}<div class="sub">{wsub('wash-sales')}</div>{/if}
			{#if svgWash}<div bind:clientWidth={cwWash}>{@html svgWash}</div>{/if}
			<!-- card height rides the shared box cap; the ledger scrolls virtually (owner rule: no dead half-cards) -->
			<Table rows={per(t('wash-sales').symbols ?? [], w)} />
		</Panel>
		<Panel title="Basis reconciliation" notes={notes('basis-recon')}>
			{#if wsub('basis-recon')}<div class="sub">{wsub('basis-recon')}</div>{/if}
			<Table rows={per(t('basis-recon').symbols ?? [], w)} />
		</Panel>
	</div>
	<Panel title="Realized short/long term" klass="span" notes={notes('realized-stlt')}>
		<Table rows={recs('realized-stlt', 'account_years')} />
	</Panel>
{:else if tab === 'trading'}
	{@const tr = t('trades')}
	<div class="grid g2">
		<Panel title="Fill structure" notes={notes('trades', ['open rows', 'close rows', 'duplicate fills', 'rows with unparsable'])}>
			{#if wsub('trades')}<div class="sub">{wsub('trades')}</div>{/if}
			<div class="grid g4">
				{#each stats([['Fills', 'fills', tr.fills], ['Blocks', 'blocks', tr.blocks], ['Transfers', 'transfers', tr.transfers], ['Closes matched', 'closes_matched', tr.closes_matched]]) as [lab, k, v]}
					<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
				{/each}
			</div>
		</Panel>
		<Panel title="Holding time" notes={notes('trades', ['holds are FIFO', 'censored closes', 'left-censored'])}>
			<div class="grid g4">
				{#each stats([['p25', 'p25', tr.hold_seconds?.p25], ['p50', 'p50', tr.hold_seconds?.p50], ['p75', 'p75', tr.hold_seconds?.p75], ['p90', 'p90', tr.hold_seconds?.p90]]) as [lab, k, v]}
					<div><span class="sub">{lab} s</span><div class="big">{cell(v, k)}</div></div>
				{/each}
			</div>
		</Panel>
		<Panel title="Flow timing" notes={notes('flow-timing')}>
			<Table rows={per(t('flow-timing').events ?? [], w)} />
		</Panel>
		<Panel title="Fills by hour" klass="span" notes={notes('trades', [], ['holds are FIFO', 'censored closes', 'left-censored', 'open rows', 'close rows', 'duplicate fills', 'rows with unparsable'])}>
			{#if wsub('trades')}<div class="sub">{wsub('trades')}</div>{/if}
			{#if svgHour}<div bind:clientWidth={cwHour}>{@html svgHour}</div>{/if}
			<Table cap rows={per(tr.hours ?? [], w)} />
		</Panel>
		<Panel title="Futures roll cost" klass="span" notes={notes('roll-yield')}>
			<Table rows={per(t('roll-yield').rolls ?? [], w)} />
		</Panel>
	</div>
{:else if tab === 'instruments'}
	<Instruments {syms} {frag} {sources} {w} {setsyms} {seriesAccount} {strict}/>
{/if}
