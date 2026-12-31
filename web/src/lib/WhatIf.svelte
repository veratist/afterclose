<script>
	// History Lab: whole-episode what-if presets over the account's own fills.
	// Every figure comes from the server lab engine; the view only formats.
	import { untrack } from 'svelte';
	import { jget, jbody, say } from '$lib/api.js';
	import PnlCalendar from '$lib/PnlCalendar.svelte';
	import Seal from '$lib/Seal.svelte';
	import { readSeries } from '$lib/series.js';
	import { windowOf, per } from '$lib/period.js';
	import { account } from '$lib/account.svelte.js';
	import { backfill } from '$lib/backfill.svelte.js';
	import { desk } from '$lib/desk.svelte.js';
	import { mask } from '$lib/privacy.svelte.js';
	import { money, pctVal } from '$lib/fmt.js';

	let { period = '', onperiod } = $props();

	const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
	const CUTOFFS = ['09:30', '10:00', '10:30', '11:00'];
	const DIM_LABEL = {
		entry_hour: 'Entry hour', entry_weekday: 'Entry weekday', side: 'Side',
		asset_category: 'Asset class', symbol: 'Instrument', underlying: 'Underlying',
		order_type_entry: 'Entry order', size_bucket: 'Trade size',
		hold_bucket: 'Hold time', exchange: 'Exchange'
	};

	let full = $state(null);
	let facets = $state(null);
	let sweeps = $state(null);
	let fams = $state([]);
	let selected = $state('');
	let months = $state([]);
	let loading = $state(true);
	let err = $state('');
	let curScope = {};
	const chosenSaved = {};
	let loadSeq = 0;

	let dockEl = $state(null);
	let stuck = $state(false);
	let dockH = $state(0);
	let dockSync = null;

	// Statement series for the P&L calendar card.
	let calSer = $state({});
	let calReady = $state(false);

	let acctLabel = $derived(account.sel === 'all' ? 'All accounts' : mask(account.sel));
	let empty = $derived(!!full && (full.date_range?.fills ?? 0) === 0);
	let emptyPeriod = $derived(!loading && !err && !empty && !!facets &&
		(facets.date_range?.fills ?? 0) === 0);

	let selFam = $derived(fams.find((f) => f.id === selected) ?? null);
	let ans = $derived(selFam?.answer ?? null);
	let answerable = $derived(!!(ans && ans.answerable && ans.counterfactual && ans.delta));
	let aq = $derived(answerable ? { b: ans.baseline, c: ans.counterfactual, d: ans.delta } : null);
	// Heads print bare — the $ seal on the label carries the currency.
	let baseHead = $derived(sgn(ans?.baseline?.summary?.realized, plainMoneyFmt));
	let cfHead = $derived(sgn(ans?.counterfactual?.summary?.realized, plainMoneyFmt));
	let deltaHead = $derived(sgn(ans?.delta?.realized, plainMoneyFmt));

	// ---- formatting helpers ----
	const dollarFmt = (x) => '$' + money(x);
	const plainMoneyFmt = (x) => money(x);
	const intFmt = (x) => Math.round(x).toLocaleString('en-US');
	const ratioFmt = (x) => x.toFixed(3);
	const pctFracFmt = (x) => (x * 100).toFixed(2) + '%';
	const ptsFmt = (x) => x.toFixed(2) + ' pts';

	function sgn(v, fmt) {
		if (v == null || v === '') return { mark: '', cls: '', sign: '', text: 'n/a' };
		const n = Number(v);
		if (Number.isNaN(n)) return { mark: '', cls: '', sign: '', text: 'n/a' };
		const text = fmt(Math.abs(n));
		if (!n) return { mark: '', cls: '', sign: '', text };
		return { mark: n < 0 ? '▼' : '▲', cls: n < 0 ? 'bad' : 'ok', sign: n < 0 ? '−' : '+', text };
	}
	const signedPlain = (s) => (s.text === 'n/a' ? 'n/a' : s.sign + s.text);
	const pctText = (v) => (v == null ? '—' : pctVal(Number(v) * 100));
	const ratioText = (v) => (v == null ? '—' : ratioFmt(Number(v)));
	const moneyText = (v) => (v == null ? '—' : money(Number(v)));
	const qtyText = (v) => Number(v).toLocaleString('en-US', { maximumFractionDigits: 4 });

	function dur(sec) {
		if (sec == null) return '—';
		const s = Math.round(Number(sec));
		const d = Math.floor(s / 86400), h = Math.floor((s % 86400) / 3600);
		const m = Math.floor((s % 3600) / 60);
		if (d) return `${d}d ${h}h ${String(m).padStart(2, '0')}m`;
		if (h) return `${h}h ${String(m).padStart(2, '0')}m`;
		return `${m}m`;
	}
	const dt = (s) => (s ? String(s).slice(0, 16).replace('T', ' ') : '—');
	const statusText = (s) => (s ? String(s).replaceAll('_', ' ') : '—');
	const statusOpen = (s) => s === 'open' || s === 'left_censored';
	function missingNote(miss) {
		const m = (miss || []).join(', ');
		if (m === 'order_type') return 'Order type is printed by Flex XML imports only.';
		if (m === 'underlying') return 'Underlying is printed by Flex XML imports, or derived from CSV option symbols.';
		return '';
	}

	// ---- period helpers (desk bar option -> engine date scope) ----
	function monthsBetween(first, last) {
		if (!first || !last) return [];
		const [y0, m0] = first.slice(0, 7).split('-').map(Number);
		const [y1, m1] = last.slice(0, 7).split('-').map(Number);
		const out = [];
		for (let t = y0 * 12 + (m0 - 1), end = y1 * 12 + (m1 - 1); t <= end && out.length < 600; t++)
			out.push(`${Math.floor(t / 12)}-${String((t % 12) + 1).padStart(2, '0')}`);
		return out;
	}
	function lastDay(ym) {
		const [y, m] = ym.split('-').map(Number);
		return String(new Date(Date.UTC(y, m, 0)).getUTCDate()).padStart(2, '0');
	}
	function scopeFor(p, ms) {
		if (!p) return {};
		if (/^\d{4}$/.test(p)) return { from: `${p}-01-01`, to: `${p}-12-31` };
		if (/^\d{4}-\d{2}$/.test(p)) return { from: `${p}-01`, to: `${p}-${lastDay(p)}` };
		const last = ms[ms.length - 1];
		if (p === 'ytd' && last) return { from: `${last.slice(0, 4)}-01-01`, to: `${last}-${lastDay(last)}` };
		if (p === 'mtd' && last) return { from: `${last}-01`, to: `${last}-${lastDay(last)}` };
		return {};
	}
	function periodLabel(p, ms) {
		if (!p) return 'All periods';
		if (/^\d{4}$/.test(p)) return p;
		if (/^\d{4}-\d{2}$/.test(p))
			return `${MON[Number(p.slice(5, 7)) - 1]} ${p.slice(0, 4)}`;
		const last = ms[ms.length - 1];
		if (p === 'ytd') return last ? `${last.slice(0, 4)} YTD` : 'YTD';
		if (p === 'mtd') return last ? `${MON[Number(last.slice(5, 7)) - 1]} ${last.slice(0, 4)}` : 'MTD';
		return p === 'day' ? 'Day' : p;
	}
	const qsOf = (sc) => {
		const q = new URLSearchParams();
		if (sc.from) q.set('from', sc.from);
		if (sc.to) q.set('to', sc.to);
		return q.toString();
	};
	const labUrl = (acct, tail) => `/api/accounts/${encodeURIComponent(acct)}/lab/${tail}`;

	// ---- preset families ----
	const optHas = (opts, v) => opts.some((o) => o[0] === v);
	function pickVals(sw, dim, n, fallback) {
		const rows = sw?.dimensions?.[dim]?.rows ?? [];
		const vals = rows.slice(0, n).map((r) => r.value);
		return vals.length ? vals : (fallback ?? []).slice(0, n);
	}

	function buildFamilies(sw, fac) {
		const hourVals = pickVals(sw, 'entry_hour', 5, (fac?.dimensions?.entry_hour ?? []).map((x) => x.value));
		const sideVals = pickVals(sw, 'side', 2, ['short', 'long']);
		const classVals = pickVals(sw, 'asset_category', 3, fac?.asset_classes ?? []);
		const symVals = pickVals(sw, 'symbol', 5, (fac?.instruments ?? []).map((x) => x.symbol));
		const undVals = pickVals(sw, 'underlying', 5, (fac?.dimensions?.underlying ?? []).map((x) => x.value));

		const hourOpts = (hourVals.length ? hourVals : ['09:00']).map((v) => [v, v]);
		const sideOpts = (sideVals.length ? sideVals : ['short']).map((v) => [v, `${v} side`]);
		const classOpts = (classVals.length ? classVals : ['Stocks']).map((v) => [v, v.toLowerCase()]);
		const symOpts = (symVals.length ? symVals : []).map((v) => [v, v]);
		const undOpts = undVals.map((v) => [v, v]);

		const defs = [
			{ id: 'stop_losses', dim: 'Stop rule', ctx: null,
				params: [{ key: 'n', label: 'Losses a day', opts: [['1', '1'], ['2', '2'], ['3', '3']] }],
				chosen: { n: '2' } },
			{ id: 'entry_hour', dim: 'Entry hour', ctx: 'entry_hour',
				params: [{ key: 'hour', label: 'No entries at', opts: hourOpts }],
				chosen: { hour: hourOpts[0][0] } },
			{ id: 'cutoff', dim: 'Entry cutoff', ctx: 'entry_hour',
				params: [{ key: 'cutoff', label: 'No entries before', opts: CUTOFFS.map((x) => [x, x]) }],
				chosen: { cutoff: '10:00' } },
			{ id: 'side', dim: 'Side', ctx: 'side',
				params: [{ key: 'side', label: 'No trades on the', opts: sideOpts }],
				chosen: { side: sideOpts[0][0] } },
			{ id: 'asset_class', dim: 'Asset class', ctx: 'asset_category',
				params: [{ key: 'class', label: 'No trades in', opts: classOpts }],
				chosen: { class: classOpts[0][0] } },
			{ id: 'order_market', dim: 'Order type', ctx: 'order_type_entry', params: [], chosen: {} },
			{ id: 'order_limit', dim: 'Order type', ctx: 'order_type_entry', params: [], chosen: {} },
			{ id: 'order_stop', dim: 'Order type', ctx: 'order_type_entry', params: [], chosen: {} },
			{ id: 'symbol', dim: 'Instrument', ctx: 'symbol',
				params: [{ key: 'symbol', label: 'No trades in', opts: symOpts }],
				chosen: { symbol: symOpts[0]?.[0] ?? '' } },
			...(undOpts.length ? [{ id: 'underlying', dim: 'Underlying', ctx: 'underlying',
				params: [{ key: 'underlying', label: 'No trades in', opts: undOpts }],
				chosen: { underlying: undOpts[0][0] } }] : []),
			{ id: 'size', dim: 'Size', ctx: 'size_bucket',
				params: [{ key: 'factor', label: 'Size',
					opts: [['0.25', 'Quarter (× 0.25)'], ['0.5', 'Half (× 0.50)'], ['0.75', 'Three-quarter (× 0.75)']] }],
				chosen: { factor: '0.5' } }
		];

		return defs.map((def) => {
			const prev = chosenSaved[def.id] || {};
			const chosen = {};
			let cutoffPinned = false;
			for (const p of def.params) {
				const pv = prev[p.key];
				const ok = pv !== undefined && optHas(p.opts, pv);
				chosen[p.key] = ok ? pv : def.chosen[p.key];
				if (def.id === 'cutoff' && p.key === 'cutoff') cutoffPinned = ok;
			}
			const fam = {
				...def, params: def.params.map((p) => ({ ...p })), chosen,
				answer: null, loading: true, error: '', seq: 0,
				cutoffPinned
			};
			if (def.id !== 'cutoff' || cutoffPinned) chosenSaved[def.id] = { ...chosen };
			return fam;
		});
	}

	const famTitle = (f) => {
		const c = f.chosen;
		if (f.id === 'stop_losses') return `Stop after ${c.n} loss${c.n === '1' ? '' : 'es'} a day`;
		if (f.id === 'entry_hour') return `No entries at ${c.hour}`;
		if (f.id === 'cutoff') return `No entries before ${c.cutoff}`;
		if (f.id === 'side') return `No ${c.side} trades`;
		if (f.id === 'asset_class') return `No ${c.class.toLowerCase()}`;
		if (f.id === 'order_market') return 'No market orders';
		if (f.id === 'order_limit') return 'No limit orders';
		if (f.id === 'order_stop') return 'No stop orders';
		if (f.id === 'symbol') return `No ${c.symbol}`;
		if (f.id === 'underlying') return `No ${c.underlying} trades`;
		if (f.id === 'size') {
			if (c.factor === '0.25') return 'Quarter size';
			if (c.factor === '0.75') return 'Three-quarter size';
			return 'Half size';
		}
		return '';
	};
	const questionOf = (f) => {
		const c = f.chosen;
		if (f.id === 'stop_losses') return `What if you had stopped for the day after ${c.n} loss${c.n === '1' ? '' : 'es'}?`;
		if (f.id === 'entry_hour') return `What if you had made no entries at ${c.hour}?`;
		if (f.id === 'cutoff') return `What if you had made no entries before ${c.cutoff}?`;
		if (f.id === 'side') return `What if you had taken no ${c.side} trades?`;
		if (f.id === 'asset_class') return `What if you had taken no ${c.class.toLowerCase()} trades?`;
		if (f.id === 'order_market') return 'What if you had taken no market orders?';
		if (f.id === 'order_limit') return 'What if you had taken no limit orders?';
		if (f.id === 'order_stop') return 'What if you had taken no stop orders?';
		if (f.id === 'symbol') return `What if you had taken no trades in ${c.symbol}?`;
		if (f.id === 'underlying') return `What if you had taken no trades in ${c.underlying}, across every contract?`;
		if (f.id === 'size') {
			if (c.factor === '0.25') return 'What if every trade had been quarter size?';
			if (c.factor === '0.75') return 'What if every trade had been three-quarter size?';
			return 'What if every trade had been half size?';
		}
		return '';
	};
	function ruleFor(f, c) {
		switch (f.id) {
			case 'stop_losses': return { op: 'stop_after_losses', n: Number(c.n), per: 'day' };
			case 'entry_hour': return { op: 'drop_episode', where: [{ field: 'entry_hour', eq: Number(String(c.hour).slice(0, 2)) }] };
			case 'cutoff': {
				const [hh, mm] = c.cutoff.split(':').map(Number);
				return { op: 'drop_episode', where: [{ field: 'entry_min', lt: hh * 60 + mm }] };
			}
			case 'side': return { op: 'drop_episode', where: [{ field: 'side', eq: c.side }] };
			case 'asset_class': return { op: 'drop_episode', where: [{ field: 'asset_category', eq: c.class }] };
			case 'order_market': return { op: 'drop_episode', where: [{ field: 'entry_order_types', includes: 'market' }] };
			case 'order_limit': return { op: 'drop_episode', where: [{ field: 'entry_order_types', includes: 'limit' }] };
			case 'order_stop': return { op: 'drop_episode', where: [{ field: 'entry_order_types', includes: 'stop' }] };
			case 'symbol': return { op: 'drop_episode', where: [{ field: 'symbol', eq: c.symbol }] };
			case 'underlying': return { op: 'drop_episode', where: [{ field: 'underlying', eq: c.underlying }] };
			case 'size': return { op: 'scale', where: [], factor: String(c.factor), fees: 'keep' };
		}
		return null;
	}
	function queryFor(acct, fam, sc, chosen) {
		return jbody(labUrl(acct, 'query'), 'POST', { scope: sc, rules: [ruleFor(fam, chosen)] });
	}
	function pickFam(list) {
		let best = '', bestAbs = -1;
		for (const f of list) {
			const a = f.answer;
			if (!a?.answerable || !a.delta) continue;
			const v = Math.abs(Number(a.delta.realized ?? 0));
			if (v > bestAbs) { bestAbs = v; best = f.id; }
		}
		return best || list[0]?.id || '';
	}

	// Prime every preset's selected parameter so the cards show their deltas.
	async function prime(list, sc, acct, seq) {
		const tasks = [];
		for (const f of list) {
			if (f.id === 'cutoff' && !f.cutoffPinned) continue;
			tasks.push((async () => {
				try {
					const a = await queryFor(acct, f, sc, f.chosen);
					if (seq !== loadSeq) return;
					f.answer = a;
					f.error = '';
				} catch (e) {
					if (seq !== loadSeq) return;
					f.error = say(e);
				}
				if (seq === loadSeq) f.loading = false;
			})());
		}
		const cf = list.find((f) => f.id === 'cutoff');
		if (cf && !cf.cutoffPinned) {
			tasks.push((async () => {
				try {
					const opts = cf.params[0].opts.map((o) => o[0]);
					const res = await Promise.all(opts.map(async (v) => ({
						v, a: await queryFor(acct, cf, sc, { ...cf.chosen, cutoff: v })
					})));
					if (seq !== loadSeq) return;
					let best = null, bestAbs = -1;
					for (const { v, a } of res) {
						if (!a?.answerable || !a.delta) continue;
						const x = Math.abs(Number(a.delta.realized ?? 0));
						if (x > bestAbs) { bestAbs = x; best = v; }
					}
					const pick = best ?? '10:00';
					cf.chosen = { ...cf.chosen, cutoff: pick };
					chosenSaved.cutoff = { ...cf.chosen };
					cf.answer = res.find((x) => x.v === pick)?.a ?? res[0]?.a ?? null;
					cf.error = '';
				} catch (e) {
					if (seq !== loadSeq) return;
					cf.error = say(e);
				}
				if (seq === loadSeq) cf.loading = false;
			})());
		}
		await Promise.all(tasks);
	}

	async function loadFor(acct, p) {
		const seq = ++loadSeq;
		const priorSelected = untrack(() => selected);
		loading = true;
		err = '';
		full = null;
		facets = null;
		sweeps = null;
		fams = [];
		months = [];
		stuck = false;
		dockH = 0;

		try {
			const overall = await jget(labUrl(acct, 'facets'));
			if (seq !== loadSeq) return;
			full = overall;
			const ms = monthsBetween(overall.date_range?.first, overall.date_range?.last);
			months = ms;
			if (p === 'day') {
				facets = { ...overall, date_range: { ...overall.date_range, fills: 0 } };
				sweeps = null;
				loading = false;
				return;
			}
			if ((overall.date_range?.fills ?? 0) === 0) {
				loading = false;
				return;
			}
			const sc = scopeFor(p, ms);
			curScope = sc;
			const qs = qsOf(sc);
			const suffix = qs ? '?' + qs : '';
			const [fac, sw] = await Promise.all([
				qs ? jget(labUrl(acct, 'facets' + suffix)) : Promise.resolve(overall),
				jget(labUrl(acct, 'sweeps' + (qs ? suffix + '&' : '?') + 'min_n=5'))
			]);
			if (seq !== loadSeq) return;
			facets = fac;
			sweeps = sw;
			if ((fac.date_range?.fills ?? 0) === 0) {
				loading = false;
				return;
			}
			const list = buildFamilies(sw, fac);
			fams = list;
			await prime(fams, sc, acct, seq);
			if (seq !== loadSeq) return;
			const score = (f) => (f.answer?.answerable && f.answer.delta
				? Math.abs(Number(f.answer.delta.realized ?? 0)) : -1);
			fams.sort((a, b) => score(b) - score(a));
			selected = (priorSelected && fams.some((f) => f.id === priorSelected))
				? priorSelected : pickFam(fams);
			loading = false;
			requestAnimationFrame(() => dockSync?.());
		} catch (e) {
			if (seq !== loadSeq) return;
			console.error(e);
			err = say(e);
			loading = false;
		}
	}

	async function setParam(fam, key, val) {
		if (fam.chosen[key] === val) return;
		fam.chosen = { ...fam.chosen, [key]: val };
		chosenSaved[fam.id] = { ...fam.chosen };
		const seq = ++fam.seq;
		const acct = account.sel;
		const sc = curScope;
		fam.answer = null;
		fam.loading = true;
		fam.error = '';
		try {
			const a = await queryFor(acct, fam, sc, fam.chosen);
			if (seq !== fam.seq || !fams.some((f) => f.id === fam.id)) return;
			fam.answer = a;
		} catch (e) {
			if (seq !== fam.seq) return;
			fam.error = say(e);
		}
		if (seq === fam.seq) fam.loading = false;
	}

	function pick(id) {
		if (selected === id) return;
		selected = id;
		stuck = false;
		dockH = 0;
		requestAnimationFrame(() => dockSync?.());
	}

	$effect(() => {
		const old = document.title;
		document.title = 'Afterclose · What-if';
		return () => { document.title = old; };
	});

	// Load on account, period, or backfill snapshot changes.
	$effect(() => {
		const acct = account.sel;
		const p = period;
		backfill.gen;
		loadFor(acct, p);
	});

	$effect(() => {
		const acct = account.sel;
		backfill.gen;
		calSer = {};
		calReady = false;
		let left = 5;
		readSeries(['nav-series', 'return-series', 'twr', 'attribution', 'holdings'], acct, false,
			(tg, p) => { if (account.sel === acct) calSer = { ...calSer, [tg]: p }; },
			() => { if (account.sel === acct && --left <= 0) calReady = true; });
	});

	// Publish this page's period control (the period follows the top bar).
	$effect(() => {
		const p = {
			months,
			daily: false,
			period,
			loaded: !!full && !err,
			pending: !full && !err && loading,
			onpick: onperiod
		};
		desk.period = p;
		return () => {
			if (desk.period?.onpick === onperiod) desk.period = null;
		};
	});

	// Pinned preset dock: shrink to a selected bar under the desk bar.
	$effect(() => {
		const el = dockEl;
		if (!el) return;
		let raf = 0;
		const sync = () => {
			const r = el.getBoundingClientRect();
			const on = r.top <= 56.5 && window.scrollY > 0;
			if (on === stuck) return;
			if (on) {
				dockH = r.height;
				stuck = true;
			} else {
				stuck = false;
				dockH = 0;
			}
		};
		const onscroll = () => {
			if (!raf) raf = requestAnimationFrame(() => { raf = 0; sync(); });
		};
		addEventListener('scroll', onscroll, { passive: true });
		addEventListener('resize', onscroll);
		dockSync = sync;
		sync();
		return () => {
			if (dockSync === sync) dockSync = null;
			cancelAnimationFrame(raf);
			removeEventListener('scroll', onscroll);
			removeEventListener('resize', onscroll);
		};
	});

	// ---- derived answer views ----
	let stats = $derived.by(() => {
		if (!aq) return [];
		const { b, c, d } = aq;
		const s = b.summary, cs = c.summary;
		const holdB = s.avg_hold_seconds == null ? null : Number(s.avg_hold_seconds);
		const holdC = cs.avg_hold_seconds == null ? null : Number(cs.avg_hold_seconds);
		const holdDelta = holdB == null || holdC == null ? null : holdC - holdB;
		const row = (label, bv, cv, dp) => ({ label, bv, cv, dp });
		return [
			row('Realized P&L', signedPlain(sgn(s.realized, dollarFmt)), signedPlain(sgn(cs.realized, dollarFmt)),
				sgn(d.realized, dollarFmt)),
			row('Trade count', intFmt(s.trades), intFmt(cs.trades), sgn(d.trades, intFmt)),
			row('Win rate', pctText(s.win_rate), pctText(cs.win_rate),
				d.win_rate == null ? sgn(null) : sgn(Number(d.win_rate) * 100, ptsFmt)),
			row('Profit factor', ratioText(s.profit_factor), ratioText(cs.profit_factor),
				d.profit_factor == null ? sgn(null) : sgn(d.profit_factor, ratioFmt)),
			row('Expectancy', signedPlain(sgn(s.expectancy, dollarFmt)), signedPlain(sgn(cs.expectancy, dollarFmt)),
				sgn(d.expectancy, dollarFmt)),
			row('Avg hold', dur(holdB), dur(holdC),
				holdDelta == null ? sgn(null) : sgn(holdDelta, dur)),
			row('Sharpe', ratioText(b.equity?.sharpe), ratioText(c.equity?.sharpe),
				d.sharpe == null ? sgn(null) : sgn(d.sharpe, ratioFmt)),
			row('Max drawdown', pctVal(b.equity?.drawdown?.max_pct), pctVal(c.equity?.drawdown?.max_pct),
				d.max_drawdown_pct == null ? sgn(null) : sgn(d.max_drawdown_pct, ptsFmt))
		];
	});
	let statCols = $derived([stats.slice(0, 4), stats.slice(4)]);

	function makeChart(eqB, eqC) {
		const b = eqB?.points ?? [], c = eqC?.points ?? [];
		if (Math.max(b.length, c.length) < 2) return null;
		const W = 820, H = 230, PL = 66, PR = 18, PT = 16, PB = 26;
		const all = [...b, ...c].map((p) => Number(p.equity));
		let lo = Math.min(...all), hi = Math.max(...all);
		const pad = (hi - lo || Math.abs(hi) || 1) * 0.08;
		lo -= pad; hi += pad;
		const X = (i, n) => PL + (i / Math.max(n - 1, 1)) * (W - PL - PR);
		const Y = (v) => PT + ((hi - v) / (hi - lo)) * (H - PT - PB);
		const path = (pts) => pts.map((p, i) =>
			`${i ? 'L' : 'M'}${X(i, pts.length).toFixed(1)} ${Y(Number(p.equity)).toFixed(1)}`).join(' ');
		const grid = [];
		for (let k = 0; k <= 4; k++) {
			const v = lo + ((hi - lo) * k) / 4;
			const y = Y(v);
			grid.push({ y: y.toFixed(1), label: money(v) });
		}
		const src = b.length >= c.length ? b : c;
		const xl = [0, Math.floor((src.length - 1) / 2), src.length - 1].map((i) => ({
			x: X(i, src.length).toFixed(1),
			text: src[i].date.slice(0, 7),
			anchor: i === 0 ? 'start' : i === src.length - 1 ? 'end' : 'middle'
		}));
		const ddOf = (pts) => {
			let peak = -Infinity;
			return pts.map((p) => {
				const v = Number(p.equity);
				if (v > peak) peak = v;
				return peak > 0 ? { date: p.date, dd: ((v - peak) / peak) * 100 } : { date: p.date, dd: 0 };
			});
		};
		const db = ddOf(b), dc = ddOf(c);
		const DH = 130, DPB = 18;
		const ddLo = Math.min(0, ...[...db, ...dc].map((p) => p.dd));
		const ddHi = 0;
		const ddPad = (ddLo || 1) * 0.08;
		const dlo = ddLo - ddPad;
		const DY = (v) => PT + ((ddHi - v) / (ddHi - dlo)) * (DH - PT - DPB);
		const ddPath = (pts) => pts.map((p, i) =>
			`${i ? 'L' : 'M'}${X(i, pts.length).toFixed(1)} ${DY(p.dd).toFixed(1)}`).join(' ');
		let ddArea = '';
		if (db.length > 1) {
			ddArea = ddPath(db) +
				` L${X(db.length - 1, db.length).toFixed(1)} ${DY(0).toFixed(1)} L${X(0, db.length).toFixed(1)} ${DY(0).toFixed(1)} Z`;
		}
		return {
			W, H, DH, PL, PR,
			grid, xl,
			eb: path(b), ec: path(c),
			ddb: ddPath(db), ddc: ddPath(dc), ddArea,
			ddGrid: [dlo, dlo / 2].map((v) => ({ y: DY(v).toFixed(1), label: v.toFixed(1) + '%' }))
				.concat([{ y: DY(0).toFixed(1), label: '0%' }])
		};
	}
	let chart = $derived(aq ? makeChart(aq.b.equity, aq.c.equity) : null);

	let bins = $derived.by(() => {
		if (!aq) return [];
		const bb = aq.b.per_trade_returns?.bins ?? [];
		const cc = aq.c.per_trade_returns?.bins ?? [];
		const max = Math.max(1, ...bb.map((x) => x.count || 0), ...cc.map((x) => x.count || 0));
		return bb.map((x, i) => {
			const y = cc[i];
			const lab = typeof x.lo === 'string' ? x.lo
				: typeof x.hi === 'string' ? x.hi
				: `${x.lo} to ${x.hi}%`;
			return {
				label: lab, b: x.count || 0, c: y?.count || 0,
				bw: Math.round(((x.count || 0) / max) * 100),
				cw: Math.round(((y?.count || 0) / max) * 100)
			};
		});
	});

	let calWin = $derived(windowOf(period, months));
	let affRows = $derived(ans?.affected_rows ?? []);
	let calNav = $derived(per(calSer['nav-series'] ?? [], calWin));
	let calRet = $derived(per(calSer['return-series'] ?? [], calWin));
	let calTwr = $derived(per(calSer.twr ?? [], calWin));
	let calAttr = $derived(per(calSer.attribution ?? [], calWin));
	let calHold = $derived(per(calSer.holdings ?? [], calWin));
	let wfDays = $derived.by(() => {
		const out = {};
		const cents = {};
		for (const r of affRows) {
			const d = r.exit_ts ? String(r.exit_ts).slice(0, 10) : '';
			if (!d || r.change == null) continue;
			const c = Math.round(Number(r.change) * 100);
			if (!c) continue;
			cents[d] = (cents[d] || 0) + c;
		}
		for (const [d, c] of Object.entries(cents)) out[d] = c / 100;
		return out;
	});
	let calHas = $derived(Object.keys(wfDays).length > 0 &&
		calNav.length + calRet.length + calTwr.length > 0);

	let findCtx = $derived(selFam?.ctx ?? null);
	let dimOpts = $derived(Object.keys(aq?.b.by_dimension ?? {}));
	let dimShow = $derived(findCtx && dimOpts.includes(findCtx) ? findCtx : '');
	let dimRows = $derived.by(() => {
		if (!aq || !dimShow) return [];
		const br = aq.b.by_dimension?.[dimShow];
		if (!br || br.missing) return [];
		const cm = new Map((aq.c.by_dimension?.[dimShow]?.rows ?? []).map((r) => [r.name, r]));
		return (br.rows ?? []).slice(0, 12).map((r) => ({ name: r.name, b: r, c: cm.get(r.name) ?? null }));
	});
	let findRows = $derived.by(() => {
		if (!findCtx || !sweeps) return [];
		const d = sweeps.dimensions?.[findCtx];
		if (!d || d.missing) return [];
		return (d.rows ?? []).slice(0, 5);
	});
	let findSub = $derived(findCtx && sweeps
		? `leave-one-out · ${sweeps.baseline_trades ?? 0} trades · ${DIM_LABEL[findCtx] || findCtx} slices · sorted by |realized|`
		: '');
	let basisLine = $derived.by(() => {
		const b = ans?.baseline;
		if (!b) return '';
		const cap = b.equity?.capital_base;
		const parts = [
			'Realized-PnL basis, no mark-to-market',
			'commissions included in realized',
			'timestamps on the printed exchange clock',
			'annualization 252'
		];
		if (cap?.value != null) {
			const src = cap.source === 'nav' ? 'statement NAV' : cap.source === 'capital' ? 'capital' : 'capital';
			parts.push(`capital ${dollarFmt(Number(cap.value))}${cap.as_of ? ` — ${src} at ${cap.as_of}` : ''}`);
		}
		return parts.join(' · ');
	});
	let coverageLine = $derived.by(() => {
		const cov = ans?.coverage;
		if (!cov) return '';
		const f = facets?.fields ?? {};
		const of = f.order_type ?? { known: 0, total: cov.fills_total ?? 0 };
		const ex = f.exchange ?? of;
		const pr = f.price ?? of;
		const un = f.underlying ?? of;
		return `${cov.fills_total ?? 0} fills in scope · ${cov.forex_no_pnl ?? 0} forex fills excluded (no realized P&L)`
			+ ` · order type printed on ${of.known} of ${of.total} fills`
			+ ` · exchange/exchange multiplier printed on ${ex.known} of ${ex.total}`
			+ ` · price printed on ${pr.known} of ${pr.total}`
			+ ` · underlying known on ${un.known} of ${un.total} fills`
			+ ` · left-censored ${cov.left_censored ?? 0} · open ${cov.open_episodes ?? 0}.`;
	});
	let queryText = $derived.by(() => {
		if (!selFam || !ans) return '';
		return JSON.stringify({ scope: curScope, rules: [ruleFor(selFam, selFam.chosen)] });
	});
	function affTitle(a) {
		if (!a?.baseline) return '';
		const d = a.affected?.trades_dropped ?? 0, c = a.affected?.trades_changed ?? 0;
		const n = a.baseline.summary?.trades ?? 0;
		if (!d && !c) return `No trades affected`;
		if (d && !c) return `${d} of ${n} trades removed`;
		if (!d && c) return `${c} of ${n} trades changed`;
		return `${d} removed · ${c} changed of ${n} trades`;
	}
</script>

{#snippet deltaMark(p)}
	<span class="sg {p.cls}">{p.mark}</span> {p.sign}{p.text}
{/snippet}
{#snippet bigMark(p)}
	<div class="big"><span class="sg {p.cls}">{p.mark}</span>{p.sign}{p.text}</div>
{/snippet}

<span id="reading-your-fills" aria-hidden="true"></span>
{#if empty}
	<section class="panel lead" data-v="lab">
		<div class="shead"><h2>No statements yet</h2></div>
		<a class="slab" data-v="lab" href="/data">
			<span class="t">Open Your First Statement
				<span class="s">IBKR CSV → holdings, tax, trading — parsed on this machine.</span>
			</span>
			<span class="go">
				<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="17 8 12 3 7 8"></polyline><line x1="12" x2="12" y1="3" y2="15"></line></svg>
				Start
			</span>
		</a>
	</section>
{:else if err}
	<p class="err">{err}</p>
{:else if loading && !fams.length}
	<p class="sub" aria-hidden="true"><span class="skel subln"></span></p>
	<section class="panel"><div class="shead"><h2>Reading your fills</h2></div><p class="sub">What-if answers stay on this machine.</p></section>
{:else if emptyPeriod}
	<section class="panel">
		<div class="shead"><h2>No fills in this period</h2><span class="src">{periodLabel(period, months)}</span></div>
		<p class="note">Choose another period in the top bar.</p>
	</section>
{:else if fams.length}
	<div class="pbody">
		<section class="psdock" class:stuck={stuck} bind:this={dockEl}
			style={stuck ? `height:${dockH}px` : ''}>
			<div class="panel presets pspin">
				<div class="shead">
					<h2>Presets</h2>
					<span class="src">what your fills say · the period follows the top bar</span>
				</div>
				<div class="ptabs" role="tablist" aria-label="Presets">
					{#each fams as f (f.id)}
						<div class="ptab" role="tab" tabindex="0" aria-selected={selected === f.id ? 'true' : 'false'}
							onclick={() => pick(f.id)}
							onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); pick(f.id); } }}>
							<span class="ptdim">{f.dim}</span>
							<span class="ptv">{famTitle(f)}</span>
							{#if f.params.length}
								<div class="pbar">
									<span class="plab">Parameters</span>
									{#each f.params as p (p.key)}
										<span class="pparam">
											<span class="pk">{p.label}</span>
											<span class="pcw" role="group" aria-label={p.label}>
												{#each p.opts as [val, lab] (val)}
													<button type="button" class="pc" aria-pressed={f.chosen[p.key] === val ? 'true' : 'false'}
														onclick={(e) => { e.stopPropagation(); setParam(f, p.key, val); }}>
														{lab}
													</button>
												{/each}
											</span>
										</span>
									{/each}
								</div>
							{/if}
							<span class="ptd">
								{#if f.loading}
									<span class="skel ptdsk" aria-hidden="true"></span>
								{:else if f.error}
									<span class="mut">error</span>
								{:else if !f.answer}
									<span class="mut">—</span>
								{:else if !f.answer.answerable}
									<span class="mut">not answerable</span>
								{:else}
									<span class="vh">change </span>{@render deltaMark(sgn(f.answer.delta?.realized, dollarFmt))}
								{/if}
							</span>
						</div>
					{/each}
				</div>
				<p class="cap">Built from your fills. The selected preset's answer is below; scroll to pin its bar and change its parameters. Slice presets start from the heaviest slice in this period; stop-after and size start from a neutral value. Entry-order presets use order type, printed by Flex XML imports only. Underlying presets use the underlying printed by Flex, or derived from CSV option symbols.</p>
			</div>
		</section>

		{#if selFam}
			<section class="panel ans pcard">
				<div class="shead">
					<h2>{questionOf(selFam)}</h2>
					<span class="src">scope {periodLabel(period, months)} · account <span class="acct">{acctLabel}</span></span>
				</div>

				{#if selFam.loading}
					<p class="sub" aria-hidden="true"><span class="skel subln"></span></p>
				{:else if selFam.error}
					<p class="err">{selFam.error}</p>
				{:else if !ans}
					<p class="note">No answer for these fills.</p>
				{:else if !ans.answerable}
					<div class="notans">
						<b>Not answerable</b>
						<span>These fills don't carry {ans.missing?.join(', ') || 'the required field'}. {missingNote(ans.missing)}</span>
					</div>
					<div class="grid ansfigs">
						<div>
							<span class="sub"><Seal kind="money" />Your book · realized P&amp;L</span>
							{@render bigMark(baseHead)}
						</div>
						<div><span class="sub"><Seal kind="money" />What-if</span><div class="big mut">—</div></div>
						<div><span class="sub"><Seal kind="money" />Change</span><div class="big mut">—</div></div>
					</div>
					<details class="prov">
						<summary>Provenance, basis &amp; coverage</summary>
						<p><b>Query</b> <code>{queryText}</code></p>
						<p><b>Coverage</b> {coverageLine}</p>
						{#if ans.basis?.length}
							<p><b>Basis</b></p>
							<ul class="basislist">{#each ans.basis as line}<li>{line}</li>{/each}</ul>
						{/if}
					</details>
				{:else}
					<div class="grid ansfigs">
						<div>
							<span class="sub"><Seal kind="money" />Your book · realized P&amp;L</span>
							{@render bigMark(baseHead)}
						</div>
						<div>
							<span class="sub"><Seal kind="money" />What-if</span>
							{@render bigMark(cfHead)}
						</div>
						<div>
							<span class="sub"><Seal kind="money" />Change</span>
							{@render bigMark(deltaHead)}
						</div>
					</div>

					<section class="panel inner">
						<div class="shead">
							<h2>Affected trades</h2>
							<span class="src">scope {periodLabel(period, months)} · account <span class="acct">{acctLabel}</span></span>
						</div>
						<div class="affbar">
							<h3>{affTitle(ans)}</h3>
							<span class="src">
								your book {@render deltaMark(baseHead)}
								→ what-if {@render deltaMark(cfHead)}
								· change {@render deltaMark(deltaHead)}
							</span>
						</div>
						{#if affRows.length}
							<div class="tbody">
								<table class="afft">
									<thead>
										<tr>
											<th>Entry</th><th>Symbol</th><th>Class</th><th>Side</th>
											<th class="r">Qty</th><th class="r">Entry notional · USD</th>
											<th class="r">Hold</th><th class="r">Your book · USD</th>
											<th class="r">What-if · USD</th><th class="r">Change · USD</th><th>Status</th>
										</tr>
									</thead>
									<tbody>
										{#each affRows.slice(0, 12) as row, i (i)}
											<tr>
												<td class="dt">{dt(row.entry_ts)}</td>
												<td class="symcell" title={row.symbol}>{row.symbol}</td>
												<td class="mut">{row.asset_category}</td>
												<td>{row.side}</td>
												<td class="r">{qtyText(row.qty)}</td>
												<td class="r">{moneyText(row.entry_notional)}</td>
												<td class="r">{dur(row.hold_seconds)}</td>
												<td class="r">{@render deltaMark(sgn(row.realized, plainMoneyFmt))}</td>
												<td class="r">
													{#if row.cf_realized != null}{@render deltaMark(sgn(row.cf_realized, plainMoneyFmt))}
													{:else}<span class="mut">removed</span>{/if}
												</td>
												<td class="r chg">{@render deltaMark(sgn(row.change, plainMoneyFmt))}</td>
												<td><span class="st" class:stw={statusOpen(row.status)}>{statusText(row.status)}</span></td>
											</tr>
										{/each}
									</tbody>
								</table>
							</div>
							<p class="cap">
								{#if affRows.length > 12}Showing the 12 largest of {affRows.length} affected trades{:else}{affRows.length} affected trades{/if} in this view · Change = what-if minus your book.
							</p>
						{:else}
							<p class="note">No trades were affected by this preset.</p>
						{/if}
					</section>

					<p class="basisline">{basisLine}</p>
					<details class="prov">
						<summary>Provenance, basis &amp; coverage</summary>
						<p><b>Query</b> <code>{queryText}</code></p>
						<p><b>Coverage</b> {coverageLine}</p>
						{#if ans.basis?.length}
							<p><b>Basis</b></p>
							<ul class="basislist">{#each ans.basis as line}<li>{line}</li>{/each}</ul>
						{/if}
						{#if ans.notes?.length}
							<p><b>Notes</b> {ans.notes.join(' · ')}</p>
						{/if}
					</details>
				{/if}
			</section>

				{#if findCtx}
					<section class="panel findpanel">
						<div class="shead"><h2>What your history shows</h2><span class="src">{findSub}</span></div>
						{#if findRows.length}
							<div class="tbody">
								<table class="ftab">
									<thead>
										<tr>
											<th>Slice</th><th class="r">Trades</th><th class="r">Realized · USD</th>
											<th class="r">If dropped Δ · USD</th><th class="r">Win rate Δ</th><th class="r">Max DD Δ</th>
										</tr>
									</thead>
									<tbody>
										{#each findRows as r (r.value)}
											<tr>
												<td><b>{r.value}</b></td>
												<td class="r">{r.trades}</td>
												<td class="r">{@render deltaMark(sgn(r.realized, plainMoneyFmt))}</td>
												<td class="r">{@render deltaMark(sgn(r.delta?.realized, plainMoneyFmt))}</td>
												<td class="r">{@render deltaMark(r.delta?.win_rate == null ? sgn(null) : sgn(Number(r.delta.win_rate) * 100, ptsFmt))}</td>
												<td class="r">{@render deltaMark(r.delta?.max_drawdown_pct == null ? sgn(null) : sgn(r.delta.max_drawdown_pct, ptsFmt))}</td>
											</tr>
										{/each}
									</tbody>
								</table>
							</div>
							<p class="cap">Sorted by |realized|. Leave-one-out drops every trade in a slice (≥ 5 trades) and recomputes the book; Δ = what-if minus your book, in percentage points for rates.</p>
						{:else}
							<p class="note">No leave-one-out slices for {DIM_LABEL[findCtx] || findCtx} in this period — a slice needs 5 or more trades.</p>
						{/if}
					</section>
				{/if}

				{#if aq}
				<div class="band">
					<b>Your book vs what-if</b>
					<span class="src">{periodLabel(period, months)} · {famTitle(selFam)}</span>
				</div>
				<div class="qcards">
					<section class="panel">
						<div class="shead"><h2>Key statistics</h2><span class="src">your book vs what-if · realized P&amp;L basis</span></div>
						<div class="cmpcols">
							{#each statCols as col (col[0]?.label)}
								<table class="cmp">
									<thead><tr><th>Metric</th><th class="r">Your book</th><th class="r">What-if</th><th class="r">Change</th></tr></thead>
									<tbody>
										{#each col as row (row.label)}
											<tr>
												<td>{row.label}</td>
												<td class="r">{row.bv}</td>
												<td class="r">{row.cv}</td>
												<td class="r chg">{@render deltaMark(row.dp)}</td>
											</tr>
										{/each}
									</tbody>
								</table>
							{/each}
						</div>
					</section>

					<section class="panel">
						<div class="shead"><h2>Equity &amp; drawdown</h2><span class="src">your book vs what-if</span></div>
						{#if chart}
							<div class="legend"><span class="lg"><i class="sw b"></i>Your book</span><span class="lg"><i class="sw c"></i>What-if</span></div>
							<svg class="lab labchart" viewBox="0 0 {chart.W} {chart.H}" role="img" aria-label="Equity curves">
								{#each chart.grid as g}
									<line class="gl" x1={chart.PL} x2={chart.W - chart.PR} y1={g.y} y2={g.y}/>
									<text x={chart.PL - 8} y={Number(g.y) + 4} text-anchor="end">{g.label}</text>
								{/each}
								<path class="ln-b" d={chart.eb}></path>
								<path class="ln-c" d={chart.ec}></path>
								{#each chart.xl as l}
									<text x={l.x} y={chart.H - 6} text-anchor={l.anchor}>{l.text}</text>
								{/each}
							</svg>
							<div class="legend"><span class="lg"><i class="sw dd"></i>Your drawdown</span><span class="lg"><i class="sw dd c"></i>What-if drawdown</span></div>
							<svg class="lab labchart" viewBox="0 0 {chart.W} {chart.DH}" role="img" aria-label="Drawdown curves">
								{#each chart.ddGrid as g}
									<line class="gl" x1={chart.PL} x2={chart.W - chart.PR} y1={g.y} y2={g.y}/>
									<text x={chart.PL - 8} y={Number(g.y) + 4} text-anchor="end">{g.label}</text>
								{/each}
								<path class="ddarea" d={chart.ddArea}></path>
								<path class="ddline" d={chart.ddb}></path>
								<path class="ddline-c" d={chart.ddc}></path>
							</svg>
						{:else}
							<p class="sub">Not enough closed trades to plot an equity curve.</p>
						{/if}
					</section>

					<section class="panel">
						<div class="shead"><h2>Per-trade returns</h2><span class="src">your book vs what-if</span></div>
						{#if bins.length}
							<div class="legend"><span class="lg"><i class="sw bar b"></i>Your book</span><span class="lg"><i class="sw bar c"></i>What-if</span></div>
							<div class="bins">
								{#each bins as x (x.label)}
									<div class="brow">
										<span class="blab">{x.label}</span>
										<span class="bbars">
											<i class="bb" style="width:{x.bw}%"></i>
											<i class="bc" style="width:{x.cw}%"></i>
										</span>
										<span class="bnum">{x.b}</span>
										<span class="bnum mut">{x.c}</span>
									</div>
								{/each}
							</div>
							<p class="cap">Bins count closed round trips by return; what-if counts follow the preset.</p>
						{:else}
							<p class="sub">No closed trades in this view.</p>
						{/if}
					</section>

					{#if dimShow}
						<section class="panel">
							<div class="shead">
								<h2>By {DIM_LABEL[dimShow] || dimShow}</h2>
								<span class="src">your book vs what-if</span>
							</div>
						{#if dimRows.length}
							<div class="tbody">
								<table>
									<thead><tr><th>Slice</th><th class="r">Trades</th><th class="r">Your book · USD</th><th class="r">What-if · USD</th><th class="r">What-if trades</th></tr></thead>
									<tbody>
										{#each dimRows as r (r.name)}
											<tr>
												<td>{r.name}</td>
												<td class="r">{r.b.trades}</td>
												<td class="r">{signedPlain(sgn(r.b.realized, plainMoneyFmt))}</td>
												<td class="r">{#if r.c}{signedPlain(sgn(r.c.realized, plainMoneyFmt))}{:else}<span class="mut">—</span>{/if}</td>
												<td class="r">{r.c ? r.c.trades : '—'}</td>
											</tr>
										{/each}
									</tbody>
								</table>
							</div>
							<p class="cap">Top {dimRows.length} slices in this view; your book vs what-if.</p>
						{:else}
							<p class="sub">No dimension slices in this view.</p>
						{/if}
						</section>
					{/if}
				</div>
				{#if calHas}
					<div class="band">
						<b>Calendar · what-if</b>
						<span class="src">{periodLabel(period, months)} · statement days + each affected trade's realized change on its exit date</span>
					</div>
					<section class="panel calpanel">
						<div class="shead">
							<h2>P&amp;L calendar</h2>
							<span class="src">what-if approximation · statement NAV basis · {periodLabel(period, months)}</span>
						</div>
						<PnlCalendar nav={calNav} ret={calRet} twr={calTwr} attr={calAttr} hold={calHold} wf={wfDays}/>
					</section>
				{/if}
			{/if}

			{/if}
			</div>
{:else if !loading}
	<section class="panel">
		<div class="shead"><h2>No closed trades yet</h2></div>
		<p class="note">What-if needs closed round trips from your fills.</p>
	</section>
{/if}

<style>
	.pbody { padding-bottom: 16px; }
	.psdock { position: sticky; top: 112px; z-index: 6; margin: 0 0 14px; pointer-events: none; }
	@media (max-width: 960px) { .psdock { top: 52px; } }
	.pspin { pointer-events: auto; margin: 0; }
	.ptabs { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; align-items: stretch; }
	.ptab { --c: var(--hue); position: relative; display: flex; flex-direction: column; align-items: flex-start;
		gap: 2px; min-width: 0; padding: 10px 13px 11px; border-radius: 9px; cursor: pointer;
		text-align: left; color: var(--text-1); background-color: var(--raise); box-shadow: var(--tile);
		user-select: none; }
	.ptab:hover { background-color: var(--hov); box-shadow: var(--tile-hi); }
	.ptab:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
	.ptab .pbar { display: none; }
	.ptab[aria-selected='true'] { background-color: color-mix(in srgb, var(--c) 14%, var(--panel));
		box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--c) 70%, transparent),
			0 10px 22px -18px color-mix(in srgb, var(--c) 70%, transparent); }
	.ptab[aria-selected='true']:hover { background-color: color-mix(in srgb, var(--c) 17%, var(--panel)); }
	.ptab[aria-selected='true']::before { content: 'Selected'; position: absolute; top: 8px; right: 10px;
		font-family: var(--flab); font-size: 0.6rem; font-weight: 700; letter-spacing: 0.08em;
		text-transform: uppercase; color: color-mix(in srgb, var(--hue) 48%, var(--text-1));
		padding: 2px 6px 3px; border-radius: 5px;
		background-color: color-mix(in srgb, var(--hue) 16%, transparent); }
	.ptab[aria-selected='true']::after { content: ''; position: absolute; left: 13px; right: 13px; bottom: 0;
		height: 2px; border-radius: 2px 2px 0 0; background-color: var(--c); }
	.ptdim { font-family: var(--flab); font-size: 0.7rem; font-weight: 650; letter-spacing: 0.07em;
		text-transform: uppercase; color: var(--text-3); white-space: nowrap; }
	.ptv { font-size: 0.9rem; font-weight: 600; line-height: 1.25; letter-spacing: -0.005em; }
	.ptd { font-family: var(--flab); font-size: 1.04rem; font-weight: 700; line-height: 1.2; margin-top: 2px;
		font-variant-numeric: tabular-nums; color: var(--text-2); white-space: nowrap; }
	.ptab[aria-selected='true'] .ptdim { color: color-mix(in srgb, var(--c) 68%, var(--text-1)); }
	.ptab[aria-selected='true'] .ptv { font-weight: 650; }
	.ptab[aria-selected='true'] .ptd { color: var(--text-1); }
	:global(html[data-theme='light']) .ptab[aria-selected='true'] { background-color: color-mix(in srgb, var(--c) 13%, var(--panel)); }
	:global(html[data-theme='light']) .ptab[aria-selected='true']::before { color: var(--ink);
		background-color: color-mix(in srgb, var(--hue) 13%, transparent); }
	.psdock.stuck .pspin { padding: 6px 12px 7px; border-radius: 0 0 8px 8px; border-top-color: transparent; }
	.psdock.stuck .shead, .psdock.stuck .cap { display: none; }
	.psdock.stuck .ptabs { gap: 6px; }
	.psdock.stuck .ptab:not([aria-selected='true']) { flex-direction: row; align-items: baseline; gap: 6px;
		padding: 4px 10px 5px; border-radius: 7px; }
	.psdock.stuck .ptab:not([aria-selected='true']) .ptdim { display: none; }
	.psdock.stuck .ptab:not([aria-selected='true']) .ptv { font-size: 0.78rem; font-weight: 550;
		white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
	.psdock.stuck .ptab:not([aria-selected='true']) .ptd { margin: 0 0 0 auto; font-size: 0.78rem;
		font-weight: 650; color: var(--text-1); }
	.psdock.stuck .ptab[aria-selected='true'] { grid-column: 1 / -1; order: -1; flex-direction: row;
		flex-wrap: wrap; align-items: center; gap: 6px 10px; padding: 5px 12px 6px; border-radius: 9px;
		background-color: color-mix(in srgb, var(--c) 17%, var(--panel));
		box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--c) 70%, transparent),
			0 10px 22px -16px color-mix(in srgb, var(--c) 70%, transparent); }
	.psdock.stuck .ptab[aria-selected='true']::before { content: 'Selected preset'; position: static;
		font-size: 0.6rem; padding: 2px 6px 3px; }
	.psdock.stuck .ptab[aria-selected='true']::after { left: 12px; right: 12px; }
	.psdock.stuck .ptab[aria-selected='true'] .ptv { font-size: 1rem; white-space: nowrap;
		overflow: hidden; text-overflow: ellipsis; max-width: 100%; }
	.psdock.stuck .ptab[aria-selected='true'] .ptd { margin: 0 0 0 auto; font-size: 1.1rem; }
	.psdock.stuck .ptab[aria-selected='true'] .pbar { display: inline-flex; flex: 1 1 0; min-width: 0;
		gap: 9px; padding-left: 12px;
		border-left: 1px solid color-mix(in srgb, var(--hue) 32%, transparent); }
	.psdock.stuck .pbar .plab, .psdock.stuck .pbar .pk { font-size: 0.7rem; }
	.psdock.stuck .pc { height: 24px; padding: 0 9px; font-size: 0.76rem; }
	.pbar { display: inline-flex; align-items: center; gap: 14px; flex-wrap: wrap; }
	.pbar .plab { font-family: var(--flab); font-size: 0.68rem; font-weight: 650; letter-spacing: 0.06em;
		text-transform: uppercase; color: var(--text-3); }
	.ptab[aria-selected='true'] .pbar .plab { color: color-mix(in srgb, var(--hue) 45%, var(--text-1)); }
	.ptab[aria-selected='true'] .pbar .pk { color: var(--text-1); }
	:global(html[data-theme='light']) .ptab[aria-selected='true'] .pbar .plab { color: var(--ink); }
	.pparam { display: inline-flex; align-items: center; gap: 7px; }
	.pparam + .pparam { padding-left: 12px;
		border-left: 1px solid color-mix(in srgb, var(--hue) 25%, transparent); }
	.pbar .pk { font-size: 0.78rem; color: var(--text-2); }
	.pcw { display: inline-flex; gap: 4px; }
	.pc { height: 26px; padding: 0 9px; border: 0; border-radius: 7px; cursor: pointer; font: inherit;
		font-size: 0.78rem; font-weight: 550; line-height: 1; color: var(--text-2);
		background-color: var(--inset); }
	.pc:hover { background-color: var(--hov); color: var(--text-1); }
	.pc:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
	.pc[aria-pressed='true'] { --c: var(--hue);
		background-color: color-mix(in srgb, var(--c) 26%, var(--panel));
		color: color-mix(in srgb, var(--c) 50%, var(--text-1));
		box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--c) 70%, transparent); font-weight: 650; }
	:global(html[data-theme='light']) .pc[aria-pressed='true'] {
		color: color-mix(in srgb, var(--c) 55%, #141210);
		background-color: color-mix(in srgb, var(--c) 28%, var(--panel)); }
	.cap { font-size: 0.8rem; color: var(--text-2); margin: 8px 0 0; max-width: 100ch; }
	.ptdsk { width: 4.5rem; height: 1rem; display: inline-block; }
	.acct { font-variant-numeric: tabular-nums; }
	.sg { font-size: 0.82em; }
	.sg.ok { color: var(--ok-vivid); }
	.sg.bad { color: var(--bad-vivid); }
	.mut { color: var(--text-2); }
	.err { color: var(--bad); }
	.ans { scroll-margin-top: 214px; }
	.ansfigs { margin: 6px 0 16px; }
	.ansfigs > div > .sub { color: var(--ink, var(--hue)); }
	.ansfigs .big { font-size: 1.9rem; }
	.inner { margin: 0 0 4px; }
	.notans { display: flex; flex-direction: column; gap: 3px; border-radius: 8px;
		padding: 12px 14px; background-color: var(--fill-warn); color: var(--text-1); font-size: 0.9rem; }
	.notans b { font-family: var(--flab); font-size: 0.95rem; letter-spacing: 0.04em; text-transform: uppercase; color: var(--warn); }
	.affbar { display: flex; align-items: baseline; gap: 12px; flex-wrap: wrap; margin: 14px 0 8px; }
	.affbar h3 { margin: 0; font-family: var(--flab); font-size: 1.02rem; font-weight: 600; letter-spacing: -0.01em; }
	.tbody { overflow: auto; max-height: calc(100dvh - 240px); }
	.tbody table { min-width: 100%; }
	.tbody td, .tbody th { white-space: nowrap; }
	.afft td, .afft th { padding-right: 8px; }
	.symcell { max-width: 150px; overflow: hidden; text-overflow: ellipsis; }
	.dt { font-variant-numeric: tabular-nums; }
	.st { font-family: var(--flab); font-size: 0.76rem; font-weight: 650; letter-spacing: 0.05em;
		text-transform: uppercase; color: var(--text-2); }
	.st.stw { color: var(--warn); }
	.tbody td.chg { font-weight: 600; white-space: nowrap; }
	.basisline { font-size: 0.8rem; color: var(--text-2); margin: 14px 0 0; }
	.prov { margin: 22px 0 0; font-size: 0.84rem; color: var(--text-2); }
	.prov summary { cursor: pointer; }
	.prov p { margin: 6px 0 0; max-width: 92ch; }
	.prov code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.76rem;
		background-color: var(--inset); padding: 2px 5px; border-radius: 4px; color: var(--text-2);
		word-break: break-word; }
	.prov ul.basislist { margin: 6px 0 0; padding-left: 18px; }
	.band { display: flex; align-items: baseline; gap: 12px; flex-wrap: wrap; margin: 24px 0 12px;
		padding-top: 12px; border-top: 1px solid var(--edge); }
	.band b { font-family: var(--flab); font-weight: 700; font-size: 0.86rem; letter-spacing: 0.08em;
		text-transform: uppercase; color: var(--hue); }
	:global(html[data-theme='light']) .band b { color: var(--ink); }
	.qcards { display: grid; gap: 14px; grid-template-columns: 1fr; }
	.qcards > .panel { min-width: 0; }
	.calpanel { min-width: 0; overflow-x: auto; }
	@media (max-width: 560px) { .ptabs { grid-template-columns: 1fr; } }
	.cmpcols { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(320px, 100%), 1fr)); gap: 2px 30px; align-items: start; }
	.cmp { margin-top: 4px; }
	.cmp td, .cmp th { padding-right: 8px; }
	.cmp td:first-child { color: var(--text-2); }
	.cmp td { padding-top: 6px; padding-bottom: 6px; }
	.cmp .chg { font-weight: 600; }
	.cmpcols .cmp td { padding-top: 5px; padding-bottom: 5px; font-size: 0.86rem; }
	.cmpcols .cmp th { font-size: 0.74rem; }
	.legend { display: flex; gap: 14px; align-items: center; margin: 2px 0 6px; font-size: 0.8rem; color: var(--text-2); }
	.lg { display: inline-flex; align-items: center; gap: 6px; }
	.sw { display: inline-block; width: 20px; height: 0; border-top: 2px solid var(--accent); }
	.sw.c { border-top: 2px dashed var(--hue); }
	.sw.dd { border-top-color: var(--bad-vivid); }
	.sw.bar { border: 0; width: 12px; height: 10px; border-radius: 2px; }
	.sw.bar.b { background: var(--accent); }
	.sw.bar.c { background: var(--hue); }
	svg.lab { width: 100%; height: auto; display: block; }
	svg.lab text { font-size: 12px; fill: var(--text-3); font-variant-numeric: tabular-nums; }
	svg.lab .gl { stroke: var(--rule); stroke-width: 1; }
	.labchart .ln-b { fill: none; stroke: var(--accent); stroke-width: 1.8; }
	.labchart .ln-c { fill: none; stroke: var(--hue); stroke-width: 1.8; stroke-dasharray: 5 4; }
	.labchart .ddarea { fill: var(--bad-vivid); fill-opacity: 0.26; stroke: none; }
	.labchart .ddline { fill: none; stroke: var(--bad-vivid); stroke-width: 1; }
	.labchart .ddline-c { fill: none; stroke: var(--hue); stroke-width: 1.4; stroke-dasharray: 4 3; }
	.bins { display: flex; flex-direction: column; gap: 5px; margin-top: 8px; }
	.brow { display: grid; grid-template-columns: 100px 1fr 42px 42px; gap: 8px; align-items: center;
		font-size: 0.8rem; }
	.blab { color: var(--text-2); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.bbars { display: flex; flex-direction: column; gap: 2px; }
	.bb, .bc { display: block; height: 5px; min-width: 1px; border-radius: 2px; }
	.bb { background: var(--accent); }
	.bc { background: var(--hue); }
	.bnum { text-align: right; font-variant-numeric: tabular-nums; }
	.capr { max-height: 300px; }
	.neg { color: var(--bad-vivid); }
	.pos { color: var(--ok-vivid); }
	.vh { position: absolute; width: 1px; height: 1px; margin: -1px; padding: 0; overflow: hidden;
		clip-path: inset(50%); white-space: nowrap; border: 0; }
	.findpanel .tbody { max-height: 320px; }
	@media (max-width: 560px) {
		.brow { grid-template-columns: 70px 1fr 34px 34px; }
	}
</style>