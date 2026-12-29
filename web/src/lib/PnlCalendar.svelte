<script>
	// P&L calendar: trading days as heat cells. Teal gains, coral losses.
	// The figure is the printed dollar where statements carry daily files,
	// else the upstream-derived NAV delta (period_pnl), else the analysis
	// return; heat reads the return when it exists (flow-safe), else the
	// dollar. Nothing computed in the view is called P&L — a derived dollar
	// comes from the report, carries a † mark, and the footer note explains
	// the mark (shown only while marks are on screen).
	// Heat geometry uses a percentile scale so one
	// garbage TWR (nav-chain on a ~0 base) cannot flatten the view; the
	// printed figures stay verbatim.
	import { lit, num, flowLit, flowNum } from '$lib/series.js';
	import { money, pct, pctVal, signOf } from '$lib/fmt.js';
	import { mask } from '$lib/privacy.svelte.js';

	let { nav = [], ret = [], twr = [], attr = [], hold = [], wf = {} } = $props();

	// What-if annotation: exit-day realized changes booked over the book's calendar.
	const wfSum = (prefix) => {
		let s = 0;
		for (const [d, v] of Object.entries(wf)) if (d.startsWith(prefix)) s += Number(v) || 0;
		return s;
	};
	const wfMonths = $derived.by(() => {
		const o = {};
		for (const [d, v] of Object.entries(wf)) {
			const m = d.slice(0, 7);
			o[m] = (o[m] || 0) + (Number(v) || 0);
		}
		return o;
	});
	const wfYears = $derived.by(() => {
		const o = {};
		for (const [m, v] of Object.entries(wfMonths)) {
			const y = m.slice(0, 4);
			o[y] = (o[y] || 0) + v;
		}
		return o;
	});

	// Caps pick the deepest tint that keeps text ≥4.5:1 on each edition;
	// teal is brighter than coral, so it takes the smaller share.
	let dark = $state(true);
	$effect(() => {
		const el = document.documentElement;
		const read = () => (dark = el.getAttribute('data-theme') !== 'light');
		read();
		const mo = new MutationObserver(read);
		mo.observe(el, { attributes: true, attributeFilter: ['data-theme'] });
		return () => mo.disconnect();
	});
	const CAPS = $derived(dark ? { ok: 28, bad: 38 } : { ok: 40, bad: 50 });
	// Light heat rides the vivid siblings of the text inks (app.css token
	// pair, shared with every other signed fill); mixing the dark inks
	// deeper only muddies.
	const HEAT = $derived(dark ? { ok: 'var(--ok)', bad: 'var(--bad)' } : { ok: 'var(--ok-vivid)', bad: 'var(--bad-vivid)' });

	const LONG = ['January','February','March','April','May','June','July','August','September','October','November','December'];
	const SHORT = ['Jan','Feb','Mar','Apr','May','Jun','Jul','Aug','Sep','Oct','Nov','Dec'];
	const mkey = (y, mo) => `${y}-${String(mo).padStart(2, '0')}`;
	const shiftM = (m, n) => {
		const t = +m.slice(0, 4) * 12 + (+m.slice(5, 7) - 1) + n;
		return mkey(Math.floor(t / 12), (t % 12) + 1);
	};
	const dim = (m) => new Date(Date.UTC(+m.slice(0, 4), +m.slice(5, 7), 0)).getUTCDate();
	const pad = (n) => String(n).padStart(2, '0');

	// v0.7.9 unified nav-series P&L under period_pnl: statement blocks always
	// carry opening_nav, PA point records never do — only a point's
	// period_pnl is the derived ΔNAV figure the † mark labels.
	const periodPnl = (rec) => {
		const raw = lit(rec, 'period_pnl');
		if (raw == null) return null;
		return { raw, d: !/"opening_nav"\s*:/.test(String(rec)) };
	};

	// Robust heat scale: p75 of magnitudes; outliers clamp at 1.4x.
	const scale = (arr) => {
		const a = arr.map((v) => Math.abs(v)).filter((v) => v > 0).sort((x, y) => x - y);
		return a.length ? a[Math.floor(a.length * 0.75)] ?? a[a.length - 1] : 0;
	};

	let mode = $state('m'); // 'm' month · 'y' year · 'g' all years
	let cur = $state('');   // 'YYYY-MM' in m, 'YYYY' in y

	// Selection is a raised tile riding in the well: measured over the
	// active button, gliding between slots. Re-measured on mode, resize,
	// and the webfont swap.
	let seg = $state(null);
	let thumb = $state({ l: 0, w: 0, go: false });
	function meas() {
		if (!seg) return;
		const on = seg.querySelector('.ctl.on');
		if (!on) return;
		const a = on.getBoundingClientRect(), b = seg.getBoundingClientRect();
		thumb = { l: a.left - b.left, w: a.width, go: true };
	}
	$effect(() => {
		mode;
		meas();
		if (document.fonts) document.fonts.ready.then(() => meas());
		window.addEventListener('resize', meas);
		return () => window.removeEventListener('resize', meas);
	});
	try {
		const saved = localStorage.getItem('afterclose.cal');
		if (saved === 'y' || saved === 'g') mode = saved;
	} catch { /* private mode: default month */ }
	function setMode(m) {
		mode = m;
		try { localStorage.setItem('afterclose.cal', m); } catch {}
	}

	// --- data build: day cells, month rows, snapshot position marks ---

	const days = $derived.by(() => {
		const map = new Map();
		const books = new Map(); // date -> attributed member rows (dim = account)
		for (const p of nav) {
			if (p.frequency !== 'daily') continue;
			const pn = periodPnl(p.rec);
			const fr = flowLit(p.rec);
			if (p.dim) {
				const l = books.get(p.period_to) ?? [];
				l.push({ acct: p.dim, pnl: pn?.raw ?? null, flow: fr });
				books.set(p.period_to, l);
				continue;
			}
			map.set(p.period_to, {
				d: p.period_to,
				pnl: pn && { raw: pn.raw, n: parseFloat(pn.raw), d: pn.d },
				flow: fr == null || parseFloat(fr) === 0 ? null : { raw: fr, n: parseFloat(fr) },
				nav: lit(p.rec, 'closing_nav'),
				ret: null
			});
		}
		// Attributed books replace the date's cell: Σ dollars only (derived),
		// every book listed in the tooltip with its account.
		// No %: member books share no NAV basis, and the NAV chain breaks
		// across an attributed day.
		for (const [dte, l] of books) {
			const pnls = l.map((m) => m.pnl).filter((x) => x != null).map(parseFloat);
			const fls = l.map((m) => m.flow).filter((x) => x != null && parseFloat(x) !== 0).map(parseFloat);
			const fsum = fls.length ? fls.reduce((a, b) => a + b, 0) : null;
			map.set(dte, {
				d: dte,
				pnl: pnls.length ? { n: pnls.reduce((a, b) => a + b, 0), sum: true } : null,
				flow: fsum == null ? null : { n: fsum, raw: money(fsum) },
				nav: null,
				ret: null,
				books: l
			});
		}
		for (const p of ret) {
			if (p.frequency !== 'daily' || p.dim) continue;
			const raw = lit(p.rec, 'return_pct');
			if (raw == null) continue;
			if (map.get(p.period_to)?.books) continue; // Σ$ day carries no %
			const d = map.get(p.period_to) ?? { d: p.period_to, pnl: null, flow: null, nav: null };
			d.ret = { raw, n: parseFloat(raw) }; // percent units
			map.set(p.period_to, d);
		}
		// Daily return fallback where no P&L is printed:
		// close / (prev NAV + today's flow) - 1 — a daily-rolling rate, not a
		// dollar change. A day whose base NAV is not positive is gated null:
		// a chained rate off seeded negative NAV is not a return.
		let prevClose = null;
		for (const d of [...map.values()].sort((a, b) => (a.d < b.d ? -1 : 1))) {
			if (d.books) { prevClose = null; continue; } // Σ$ day: chain gap
			if (d.nav != null) {
				const close = parseFloat(d.nav);
				const base = prevClose == null ? null : prevClose + (d.flow?.n ?? 0);
				if (base != null && base > 0) d.frate = { n: close / base - 1 };
				prevClose = close;
			}
		}
		return map;
	});

	const months = $derived.by(() => {
		const map = new Map();
		const slot = (m) => {
			let v = map.get(m);
			if (!v)
				map.set(
					m,
					(v = { m, ret: null, pnl: null, attr: null, open: null, close: null, flows: null, src: null, sumPnl: null, sumAttr: null, sumFlows: null })
				);
			return v;
		};
		for (const p of twr) {
			if (p.frequency !== 'monthly' || p.dim) continue; // member rates aren't the entity rate
			const v = slot(p.period_from.slice(0, 7));
			const st = lit(p.rec, 'twr_stated');
			// fallback (nav-chain rate) off a nonpositive opening NAV is
			// seed noise, not a return — never printed.
			const fb = num(p.rec, 'opening_nav') > 0 ? lit(p.rec, 'fallback') : null;
			const rate = st ?? fb;
			if (rate != null) v.ret = { raw: rate, n: parseFloat(rate) }; // fraction
			v.open = num(p.rec, 'opening_nav');
			v.close = num(p.rec, 'closing_nav');
			v.src = lit(p.rec, 'source');
		}
		for (const p of nav) {
			if (p.frequency === 'daily' || !p.period_from) continue;
			const v = slot(p.period_from.slice(0, 7));
			if (p.dim) {
				const pn = periodPnl(p.rec);
				if (pn) {
					v.sumPnl = (v.sumPnl ?? 0) + parseFloat(pn.raw);
					if (pn.d) v.sumPnlDerived = true;
				}
				const f = flowNum(p.rec);
				if (f != null && f !== 0) v.sumFlows = (v.sumFlows ?? 0) + f;
				continue;
			}
			const pn = periodPnl(p.rec);
			if (pn) v.pnl = { raw: pn.raw, n: parseFloat(pn.raw), d: pn.d };
			const f = flowLit(p.rec);
			if (f != null && parseFloat(f) !== 0) v.flows = parseFloat(f);
		}
		for (const p of attr) {
			if (p.frequency !== 'monthly') continue;
			const v = slot(p.period_from.slice(0, 7));
			const parts = ['income', 'fees', 'tax', 'fx', 'mtm'].map((k) => num(p.rec, k));
			if (!parts.some((x) => x != null)) continue;
			const t = parts.reduce((s, x) => s + (x ?? 0), 0);
			// An unstamped (entity-level) attribution wins outright;
			// member attributions only ever sum among themselves.
			if (p.dim) {
				if (v.attr == null) v.sumAttr = (v.sumAttr ?? 0) + t;
			} else {
				v.attr = t;
				v.sumAttr = null;
			}
		}
		return map;
	});

	// Position opens/closes: only honest between two holdings snapshots.
	const marks = $derived.by(() => {
		const byDay = new Map();
		for (const p of hold) {
			if (p.frequency !== 'asof' || !p.dim) continue;
			if (!byDay.has(p.period_from)) byDay.set(p.period_from, new Set());
			byDay.get(p.period_from).add(p.dim);
		}
		const ds = [...byDay.keys()].sort();
		const out = new Map();
		for (let i = 1; i < ds.length; i++) {
			const prev = byDay.get(ds[i - 1]), now = byDay.get(ds[i]);
			const op = [...now].filter((s) => !prev.has(s));
			const cl = [...prev].filter((s) => !now.has(s));
			if (op.length || cl.length)
				out.set(ds[i], { op: op.length, cl: cl.length, opS: op.join(', '), clS: cl.join(', ') });
		}
		return out;
	});

	const bounds = $derived.by(() => {
		const ms = new Set();
		for (const d of days.keys()) ms.add(d.slice(0, 7));
		for (const m of months.keys()) ms.add(m);
		const list = [...ms].sort();
		return { list, min: list[0] ?? '', max: list[list.length - 1] ?? '' };
	});

	// Anchor on the newest covered period; re-anchor when the pick leaves
	// coverage (account switch, or a dropdown jump past an edge).
	$effect(() => {
		const { min, max } = bounds;
		if (!max) return;
		if (!cur || cur > (mode === 'y' ? max.slice(0, 4) + '\uffff' : max))
			cur = mode === 'y' ? max.slice(0, 4) : max;
		else if (cur < min) cur = mode === 'y' ? min.slice(0, 4) : min;
		else cur = mode === 'y' ? cur.slice(0, 4) : cur.slice(0, 7);
	});
	const years = $derived([...new Set(bounds.list.map((m) => m.slice(0, 4)))].sort().reverse());
	// One month-mode picker: every covered-range month, newest first, grouped by year.
	const monthPick = $derived.by(() => {
		if (!bounds.max) return [];
		const out = [];
		let m = bounds.max, y = '';
		while (m >= bounds.min) {
			const yy = m.slice(0, 4);
			if (yy !== y) (y = yy, out.push([yy, []]));
			out[out.length - 1][1].push(m);
			const mo = +m.slice(5, 7);
			m = (mo === 1 ? yy - 1 : +yy) + '-' + pad(mo === 1 ? 12 : mo - 1);
		}
		return out;
	});

	// --- heat: one scale per view; tint per side capped, no ink flips ---
	const heat = (v, s) => {
		if (v == null || !s) return null;
		if (v === 0) return { h: 0, hc: 'var(--text-3)' }; // a flat session stays neutral
		const t = Math.min(1.4, Math.abs(v) / s);
		const cap = v >= 0 ? CAPS.ok : CAPS.bad;
		return { h: Math.round(Math.max(4, Math.pow(t, 0.6) * cap)), hc: v >= 0 ? HEAT.ok : HEAT.bad };
	};
	const heatStyle = (c) => (c ? `--h:${c.h};--hc:${c.hc}` : '');
	const barStyle = (v, s) => {
		if (v == null || v === 0 || !s) return null;
		return { w: Math.round(Math.max(8, Math.min(1, Math.abs(v) / s) * 100)), hc: v >= 0 ? 'var(--ok)' : 'var(--bad)' };
	};
	const dayHeatVal = (d) => (d ? (d.ret ? d.ret.n : d.pnl ? d.pnl.n : d.frate ? d.frate.n * 100 : null) : null);
	const monHeatVal = (v) =>
		v ? (v.ret ? v.ret.n * 100 : v.attr ?? v.sumAttr ?? (v.pnl ? v.pnl.n : v.sumPnl)) ?? null : null;
	// Month dollars: printed period P&L (or Σ of members' printed P&L),
	// else the attribution sum (entity's, or Σ of members').
	const dlrOf = (v) => (v?.pnl ? v.pnl.n : v?.sumPnl ?? v?.attr ?? v?.sumAttr ?? null);
	// A month value whose $ is a REPORTED figure (printed P&L, Σ of
	// members' printed P&L, or attribution dollars).
	const repDlr = (v) =>
		!!((v?.pnl && !v.pnl.d) || v?.attr != null || v?.sumAttr != null ||
			(v?.sumPnl != null && !v.sumPnlDerived));
	// Months containing at least one ΔNAV-derived day cell.
	const derM = $derived(new Set([...days.values()].filter((d) => d.pnl?.d).map((d) => d.d.slice(0, 7))));
	// Last resort when no monthly record covers the month: Σ of the
	// daily cells (derived).
	const daySum = (m) => {
		let a = null;
		for (const d of days.values()) if (d.d.slice(0, 7) === m && d.pnl) a = (a ?? 0) + d.pnl.n;
		return a;
	};

	const mrows = $derived.by(() => {
		if (mode !== 'm' || !cur) return null;
		const m = cur, y = +m.slice(0, 4), mo = +m.slice(5, 7), len = dim(m);
		const prevLen = dim(shiftM(m, -1));
		const lead = (new Date(Date.UTC(y, mo - 1, 1)).getUTCDay() + 6) % 7; // Mon-first
		const ds = [];
		for (let d = 1; d <= len; d++) ds.push(days.get(`${m}-${pad(d)}`));
		const hs = ds.map(dayHeatVal);
		const s = scale(hs); // heat tint: percentile, outliers clamp
		const bmax = Math.max(1, ...hs.filter((v) => v != null).map(Math.abs)); // bars: full range
		const rows = [];
		const wfM = wfSum(`${m}-`);
		for (let i = 0; i < lead + len; i += 7) {
			const cs = [];
			let wk = null, wkHas = false, wkImp = false, wfwk = 0, wfHas = false;
			for (let j = 0; j < 7; j++) {
				const off = j >= 5;
				const dn = i + j - lead + 1;
				if (dn < 1) { cs.push({ blank: true, off, pn: dn + prevLen }); continue; }
				if (dn > len) { cs.push({ blank: true, off, pn: dn - len }); continue; }
				const d = ds[dn - 1];
				if (d?.pnl) { wk = (wk ?? 0) + d.pnl.n; wkHas = true; wkImp = wkImp || !!d.pnl.d; }
				const dv = Number(wf[`${m}-${pad(dn)}`]) || 0;
				if (dv) { wfwk += dv; wfHas = true; }
				cs.push({ dn, d, off, heat: heat(dayHeatVal(d), s), bar: barStyle(dayHeatVal(d), bmax) });
			}
			rows.push({ cs, wk: wkHas ? wk : null, wkImp, wfwk: wfHas ? wfwk : null });
		}
		const got = ds.filter(Boolean);
		// Weekend columns shrink when no weekend session landed in view.
		const wkData = [false, false]; // [sat, sun]
		for (let d = 1; d <= len; d++) {
			if (!ds[d - 1]) continue;
			const dow = (new Date(Date.UTC(y, mo - 1, d)).getUTCDay() + 6) % 7;
			if (dow >= 5) wkData[dow - 5] = true;
		}
		return {
			rows,
			wfM,
			tight: wkData.map((has) => (has ? '1fr' : '0.55fr')),
			hasDollar: got.some((d) => d.pnl),
			implied: got.some((d) => d.pnl?.d),
			hasRet: got.some((d) => d.ret || d.frate),
			ret: months.get(m)?.ret ?? null,
		chg: (() => { const v = months.get(m); return v?.open != null && v?.close != null ? v.close - v.open : null; })(),
			sum: got.reduce((a, d) => (d.pnl ? (a ?? 0) + d.pnl.n : a), null),
			printed: got.filter((d) => d.pnl).length,
			flows: got.reduce((a, d) => (d.flow ? (a ?? 0) + d.flow.n : a), null)
		};
	});

	const ymonths = $derived.by(() => {
		if (mode !== 'y' || !cur) return null;
		const list = SHORT.map((s, i) => {
			const m = cur + '-' + pad(i + 1);
			const v = months.get(m) ?? null;
			const got = [...days.values()].filter((d) => d.d.slice(0, 7) === m);
			const bs = scale(got.map(dayHeatVal));
			const bars = [];
			for (let d = 1; d <= dim(m); d++) {
				const day = days.get(`${m}-${pad(d)}`);
				const hv = dayHeatVal(day);
				bars.push(day && hv != null && bs
					? { a: Math.round((0.35 + 0.65 * Math.min(1, Math.abs(hv) / bs)) * 100), hc: hv >= 0 ? 'var(--ok)' : 'var(--bad)' }
					: null);
			}
			const chg = v?.open != null && v?.close != null ? v.close - v.open : null;
			const ds = dlrOf(v) == null && chg == null ? daySum(m) : null;
			const d = dlrOf(v) ?? chg ?? ds; // one-line tile: dollar first, then return
			// † mark: the tile's $ is not a reported figure (implied pnl,
			// NAV-change fallback, or a Σ-daily covering derived days).
			const dM = d != null && (v ? !repDlr(v) : derM.has(m));
			return { s, m, v, bars, live: !!v || got.length > 0, dlr: dlrOf(v) ?? chg ?? ds, ds, chg,
				dM,
				dS: d != null ? signOf(d, money) : null, pS: v?.ret ? signOf(v.ret.n, pct) : null };
		});
		const s = scale(list.map((x) => monHeatVal(x.v)));
		const withOpen = list.find((x) => x.v?.open != null);
		const withClose = [...list].reverse().find((x) => x.v?.close != null);
		return {
			list: list.map((x) => ({ ...x, heat: heat(monHeatVal(x.v), s) })),
			empty: !bounds.list.some((m) => m.startsWith(cur)),
			implied: list.some((x) => x.dM),
			chain: withOpen && withClose ? withClose.v.close - withOpen.v.open : null
		};
	});

	const grid = $derived.by(() => {
		if (mode !== 'g') return null;
		const years = [...new Set(bounds.list.map((m) => m.slice(0, 4)))];
		const s = scale([...months.values()].map(monHeatVal));
		return years.map((y) => {
			const ms = SHORT.map((s2, i) => months.get(y + '-' + pad(i + 1)) ?? null);
			const withOpen = ms.find((v) => v?.open != null);
			const withClose = [...ms].reverse().find((v) => v?.close != null);
			const dlrs = ms.map((v, mi) => dlrOf(v) ?? (v?.open != null && v?.close != null ? v.close - v.open : null) ?? (v ? null : daySum(y + '-' + pad(mi + 1))));
			return { y, ms, heat: ms.map((v) => heat(monHeatVal(v), s)), dlrs,
				imps: ms.map((v, mi) => dlrs[mi] != null && (v ? !repDlr(v) : derM.has(y + '-' + pad(mi + 1)))),
				chg: withOpen && withClose ? withClose.close - withOpen.open : null };
		});
	});

	// † marks exist iff a $ in view is not a reported figure: a ΔNAV
	// period_pnl point, a NAV-change fallback dollar, or a Σ covering
	// derived days. The footer explains the marks and hides with them.
	const impliedNote = $derived(
		mode === 'm' ? !!mrows && (mrows.implied || (mrows.sum == null && mrows.chg != null))
			: mode === 'y' ? !!ymonths && (ymonths.implied || ymonths.chain != null)
			: !!grid && grid.some((r) => r.chg != null || r.imps.some(Boolean))
	);

	// --- navigation ---

	const label = $derived(
		mode === 'm' && cur ? LONG[+cur.slice(5, 7) - 1] + ' ' + cur.slice(0, 4)
			: mode === 'y' ? cur
			: bounds.list.length ? bounds.min.slice(0, 4) + ' → ' + bounds.max.slice(0, 4) : ''
	);
	const atStart = $derived(mode === 'g' || (mode === 'm' ? cur <= bounds.min : cur <= bounds.min.slice(0, 4)));
	const atEnd = $derived(mode === 'g' || (mode === 'm' ? cur >= bounds.max : cur >= bounds.max.slice(0, 4)));
	function step(n) {
		if (mode === 'm') cur = shiftM(cur, n);
		else cur = String(+cur + n);
	}
	const drillM = (m) => { if (m) { cur = m; setMode('m'); } };
	const drillY = (y) => { cur = y || cur.slice(0, 4); setMode('y'); };

	const dayTip = (d) => {
		if (!d) return '';
		const p = [d.d];
		if (d.books) p.push('Σ across ' + d.books.length + ' books' + (d.pnl ? ' · ' + money(d.pnl.n) : ' · no printed P&L'));
		else if (d.pnl) p.push((d.pnl.d ? 'P&L ' + money(d.pnl.n) + ' · ΔNAV derived' : 'P&L ' + money(d.pnl.n)));
		else if (d.frate && !d.ret) p.push('return ' + pct(d.frate.n) + ' (NAV chain)');
		if (d.ret) p.push('return ' + d.ret.raw + '%');
		if (d.flow) p.push('flow ' + money(d.flow.n));
		if (d.nav) p.push('NAV close ' + money(Number(d.nav)));
		for (const m of d.books ?? []) p.push(mask(m.acct) + ' ' + (m.pnl == null ? '—' : money(parseFloat(m.pnl))));
		return p.join(' · ');
	};
	const monTip = (x) => {
		const p = [LONG[SHORT.indexOf(x.s)] + ' ' + x.m.slice(0, 4)];
		if (x.v?.ret) p.push('return ' + pct(x.v.ret.n) + (x.v.src ? ' (' + x.v.src + ')' : ''));
		if (x.v?.attr != null) p.push('P&L (attribution) ' + money(x.v.attr));
		else if (x.v?.sumAttr != null) p.push('P&L (attribution Σ books) ' + money(x.v.sumAttr));
		if (x.v?.pnl) p.push((x.v.pnl.d ? 'P&L (ΔNAV derived) ' : 'printed P&L ') + money(x.v.pnl.n));
		else if (x.v?.sumPnl != null) p.push('Σ members P&L ' + money(x.v.sumPnl));
		if (x.chg != null) p.push('NAV change ' + money(x.chg));
		else if (x.v == null && x.ds != null) p.push('Σ daily ' + money(x.ds));
		const fl = x.v?.flows ?? x.v?.sumFlows;
		if (fl) p.push('flows ' + money(fl));
		return p.join(' · ');
	};
	// Legend swatches map 1:1 to cell tints (same base, same caps).
	// No neutral swatch: "no heat" is the tile face itself.
	const legH = $derived.by(() => {
		const c = CAPS;
		return [c.bad, c.bad * 0.6, c.bad * 0.3, c.ok * 0.3, c.ok * 0.6, c.ok].map((h, i) => ({
			h, hc: i < 3 ? HEAT.bad : HEAT.ok
		}));
	});
</script>

{#snippet wfMark(v)}
	{@const s = signOf(v, money)}
	<span class="wf"><span class="wl">what-if</span> <i class="{s.cls}">{s.sign}</i>{s.text}</span>
{/snippet}

<div class="cbar">
	{#if mode !== 'g'}
		<button class="icobtn" aria-label="Previous {mode === 'm' ? 'month' : 'year'}" disabled={atStart} onclick={() => step(-1)}>
			<svg class="i" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m15 18-6-6 6-6" /></svg>
		</button>
	{/if}
	{#if mode === 'm'}
		<span class="cpick">
			<span class="pw"><select aria-label="Calendar month" value={cur}
				onchange={(e) => (cur = e.currentTarget.value)}>
				{#each monthPick as [y, ms] (y)}<optgroup label={'Months · ' + y}>
					{#each ms as m (m)}<option value={m}>{SHORT[+m.slice(5, 7) - 1]} {y}</option>{/each}
				</optgroup>{/each}
			</select></span>
		</span>
	{:else if mode === 'y'}
		<span class="cpick">
			<span class="pw"><select aria-label="Calendar year" value={cur} onchange={(e) => (cur = e.currentTarget.value)}>
				{#each years as y (y)}<option value={y}>{y}</option>{/each}
			</select></span>
		</span>
	{:else}
		<span class="clab">All years · {label}</span>
	{/if}
	{#if mode !== 'g'}
		<button class="icobtn" aria-label="Next {mode === 'm' ? 'month' : 'year'}" disabled={atEnd} onclick={() => step(1)}>
			<svg class="i" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>
		</button>
	{/if}
	<span class="grow"></span>
	<span class="seg" role="group" aria-label="Calendar span" bind:this={seg}>
		<span class="thumb{thumb.go ? ' go' : ''}" aria-hidden="true" style="left:{thumb.l}px;width:{thumb.w}px"></span>
		<button class="ctl{mode === 'm' ? ' on' : ''}" aria-pressed={mode === 'm'} onclick={() => drillM(bounds.max || cur)}>Month</button>
		<button class="ctl{mode === 'y' ? ' on' : ''}" aria-pressed={mode === 'y'} onclick={() => drillY(cur.slice(0, 4))}>Year</button>
		<button class="ctl{mode === 'g' ? ' on' : ''}" aria-pressed={mode === 'g'} onclick={() => setMode('g')}>Years</button>
	</span>
</div>

<div class="view" key={mode + cur}>
{#if mode === 'm' && mrows}
	<div class="cal{mrows.hasDollar ? ' dollar' : ''}" style="--sat:{mrows.tight[0]};--sun:{mrows.tight[1]}"
		role="group" aria-label={`${label} P&L calendar`}>
		<div class="dhead">
			{#each ['Mon','Tue','Wed','Thu','Fri','Sat','Sun'] as d}<span>{d}</span>{/each}
			{#if mrows.hasDollar}<span class="wkl">Week</span>{/if}
		</div>
		{#each mrows.rows as r, i (i)}
			<div class="crow">
				{#each r.cs as c, j (j)}
					{#if c.blank}<div class="dcell blank{c.off ? ' off' : ''}"><span class="dpad">{c.pn}</span></div>
					{:else}
						{@const date = `${cur}-${pad(c.dn)}`}
						{@const wv = Number(wf[date]) || 0}
						<div
							class="dcell{c.heat ? ' hot' : ''}{c.off ? ' off' : ''}{c.d ? ' has' : ''}"
							style={heatStyle(c.heat)}
							title={dayTip(c.d)}
							data-d={date}
						>
							<span class="dt">
								<span class="d">{c.dn}</span>
								{#if c.d?.flow}<span class="fl {c.d.flow.n < 0 ? 'bad' : 'ok'}" title="flow {money(c.d.flow.n)}">{c.d.flow.n < 0 ? '▼' : '▲'}</span>{/if}
								{#if marks.get(`${cur}-${pad(c.dn)}`)}
									{@const mk = marks.get(`${cur}-${pad(c.dn)}`)}
									<span class="pm" title="opened {mk.opS || '—'} · closed {mk.clS || '—'}">
										{#if mk.op}<span class="ok">+{mk.op}</span>{/if}
										{#if mk.cl}<span class="bad">−{mk.cl}</span>{/if}
									</span>
								{/if}
							</span>
							{#if c.d}
								{@const dl = c.d.pnl ? signOf(c.d.pnl.n, money) : null}
								{@const pc = c.d.ret ? signOf(c.d.ret.n, pctVal) : c.d.frate ? signOf(c.d.frate.n * 100, pctVal) : null}
								{#if dl || pc}<span class="v"
									>{#if dl}<i class="{dl.cls}">{dl.sign}</i>{dl.text}{#if c.d.pnl?.d}<i class="dm" aria-hidden="true">†</i>{/if}{/if}
									{#if pc}<span class="sub" class:lead={!dl}><i class="{pc.cls}">{pc.sign}</i>{pc.text}</span>{/if}</span>{/if}
							{/if}
							{#if wv}{@render wfMark(wv)}{/if}
							{#if c.bar}<i class="bar" style="width:{c.bar.w}%;background-color:{c.bar.hc}"></i>{/if}
						</div>
					{/if}
				{/each}
				{#if mrows.hasDollar || mrows.wfM}
					{@const wk = r.wk == null ? null : signOf(r.wk, money)}
					<div class="wk" class:null={wk == null && !r.wfwk}>{#if wk}<i class="{wk.cls}">{wk.sign}</i>{wk.text}{#if r.wkImp}<i class="dm" aria-hidden="true">†</i>{/if}{/if}{#if r.wfwk}{@render wfMark(r.wfwk)}{/if}</div>
				{/if}
			</div>
		{/each}
	</div>
	<p class="sub cfoot">
		<span class="ramp" aria-hidden="true">
			<span class="lgb">Loss</span>
			{#each legH as l}<i style="--h:{l.h};--hc:{l.hc}"></i>{/each}
			<span class="lgb">Gain</span>
		</span>
		{#if !mrows.hasDollar && !mrows.hasRet}<span>No daily records cover {label}.</span>{/if}
		{#if mrows.sum != null}
			{@const v = signOf(mrows.sum, money)}
			<span class="tot">Month <i class="{v.cls}">{v.sign}</i>{v.text}{#if mrows.implied}<i class="dm" aria-hidden="true">†</i>{/if}</span>
			{#if mrows.ret}
				{@const r = signOf(mrows.ret.n, pct)}
				<span class="tot">· Return <i class="{r.cls}">{r.sign}</i>{r.text}</span>
			{/if}
			· {mrows.printed} sessions printed
		{:else}
			{#if mrows.chg != null}
				{@const c = signOf(mrows.chg, money)}
				<span class="tot">Month change <i class="{c.cls}">{c.sign}</i>{c.text}<i class="dm" aria-hidden="true">†</i></span>
			{/if}
			{#if mrows.ret}
				{@const r = signOf(mrows.ret.n, pct)}
				<span class="tot">{#if mrows.chg != null}{' · '}{/if}{#if mrows.chg == null}Month {/if}Return <i class="{r.cls}">{r.sign}</i>{r.text}</span>
			{/if}
			{#if mrows.flows != null}
				{@const v = signOf(mrows.flows, money)}
				<span class="tot">{#if mrows.chg != null || mrows.ret}{' · '}{/if}flows <i class="{v.cls}">{v.sign}</i>{v.text}</span>
			{/if}
		{/if}
		{#if mrows.wfM}
			{@const wm = signOf(mrows.wfM, money)}
			<span class="tot">· <span class="wl">what-if</span> <i class="{wm.cls}">{wm.sign}</i>{wm.text}</span>
		{/if}
	</p>
{:else if mode === 'y' && ymonths}
	{#if ymonths.empty}<p class="sub">No records cover {cur}.</p>{/if}
	<div class="mgrid" role="group" aria-label={`${cur} P&L calendar`}>
		{#each ymonths.list as x (x.m)}
			<button
				class="mcell{ x.heat ? ' hot' : ''}"
				class:live={x.live}
				style={heatStyle(x.heat)}
				disabled={!x.live}
				onclick={() => drillM(x.m)}
				title={monTip(x)}
				aria-label={`${x.s} ${cur}${x.v?.ret ? ': return ' + pct(x.v.ret.n) : ''}${x.chg != null ? ', change ' + money(x.chg) : ''}`}
			>
				<span class="mn">{x.s}</span>
				{#if x.dS || x.pS}
					<span class="v">{#if x.dS}<i class="{x.dS.cls}">{x.dS.sign}</i>{x.dS.text}{#if x.dM}<i class="dm" aria-hidden="true">†</i>{/if}{/if}
						{#if x.pS}<span class="sub" class:lead={!x.dS}><i class="{x.pS.cls}">{x.pS.sign}</i>{x.pS.text}</span>{/if}</span>
				{/if}
				{#if !x.dS && !x.pS && (x.v?.flows ?? x.v?.sumFlows)}
					{@const v = signOf(x.v.flows ?? x.v.sumFlows, money)}
					<span class="v2">flows <i class="{v.cls}">{v.sign}</i>{v.text}</span>
				{/if}
				{#if wfMonths[x.m]}{@render wfMark(wfMonths[x.m])}{/if}
				<span class="strip" aria-hidden="true">
					{#each x.bars as b, di (di)}
						<i style={b ? `background-color:color-mix(in srgb, ${b.hc} ${b.a}%, transparent)` : ''}></i>
					{/each}
				</span>
			</button>
		{/each}
	</div>
	<p class="sub cfoot">
		<span class="ramp" aria-hidden="true">
			<span class="lgb">Loss</span>
			{#each legH as l}<i style="--h:{l.h};--hc:{l.hc}"></i>{/each}
			<span class="lgb">Gain</span>
		</span>
		{#if ymonths.chain != null}
			{@const v = signOf(ymonths.chain, money)}
			<span class="tot">{cur} change <i class="{v.cls}">{v.sign}</i>{v.text}<i class="dm" aria-hidden="true">†</i></span>
		{/if}
		{#if wfYears[cur]}
			{@const wy = signOf(wfYears[cur], money)}
			<span class="tot">· <span class="wl">what-if</span> <i class="{wy.cls}">{wy.sign}</i>{wy.text}</span>
		{/if}
	</p>
{:else if mode === 'g' && grid}
	<div class="ywrap">
		<div class="ygrid" role="group" aria-label="P&L calendar, all years">
			<div class="yrow yhead">
				<span></span>
				{#each SHORT as s}<span>{s}</span>{/each}
				<span class="ych">Year change</span>
			</div>
			{#each grid as r (r.y)}
				<div class="yrow">
					<button class="ylab" onclick={() => drillY(r.y)} aria-label={`Open ${r.y} in year view`}>{r.y}</button>
					{#each r.ms as v, mi (mi)}
						{#if v}
							<button
								class="ycell{ r.heat[mi] ? ' hot' : ''}"
								style={heatStyle(r.heat[mi])}
								onclick={() => drillM(r.y + '-' + pad(mi + 1))}
								title={v ? `${r.y}-${pad(mi + 1)} · ${v.ret ? 'return ' + pct(v.ret.n) : 'no return'}${(v.attr ?? v.sumAttr) != null ? ' · P&L ' + money(v.attr ?? v.sumAttr) : ''}` : ''}
								aria-label={`${SHORT[mi]} ${r.y}${v?.ret ? ': ' + pct(v.ret.n) : ': no return'}`}
							>
								{#if v?.ret}
									{@const val = signOf(v.ret.n, pct)}
									<span class="v"><i class="{val.cls}">{val.sign}</i>{val.text}</span>
								{:else}<span class="v dim-na">—</span>{/if}
								{#if r.dlrs[mi] != null}
									{@const d = signOf(r.dlrs[mi], money)}
									<span class="v2"><i class="{d.cls}">{d.sign}</i>{d.text}{#if r.imps[mi]}<i class="dm" aria-hidden="true">†</i>{/if}</span>
								{/if}
								{#if wfMonths[`${r.y}-${pad(mi + 1)}`]}{@render wfMark(wfMonths[`${r.y}-${pad(mi + 1)}`])}{/if}
							</button>
						{:else}
							<div class="ycell gap" title={`${r.y}-${pad(mi + 1)} not covered`}></div>
						{/if}
					{/each}
					<span class="ych">
						{#if r.chg != null}{@const v = signOf(r.chg, money)}<i class="{v.cls}">{v.sign}</i>{v.text}<i class="dm" aria-hidden="true">†</i>{/if}
						{#if wfYears[r.y]}{@render wfMark(wfYears[r.y])}{/if}
					</span>
				</div>
			{/each}
		</div>
	</div>
	<p class="sub cfoot">
		<span class="ramp" aria-hidden="true">
			<span class="lgb">Loss</span>
			{#each legH as l}<i style="--h:{l.h};--hc:{l.hc}"></i>{/each}
			<span class="lgb">Gain</span>
		</span>
	</p>
{/if}
{#if days.size}
	<p class="sub">Daily TWR series unavailable pending statementkit; days with no printed return chain from the prior-day NAV.</p>
{/if}
{#if impliedNote}
	<p class="sub"><i class="dm">†</i> implied from NAV change, not reported.</p>
{/if}
</div>

<style>
	.cbar { display:flex; align-items:center; gap:10px; flex-wrap:wrap; margin:0 0 14px; }
	.clab { font-family:var(--flab); font-size:1.06rem; font-weight:600; letter-spacing:-.01em; }
	/* month/year jump selects: raised-tile selects (app.css) at label weight,
	   each drawing the same masked chevron the top-bar account select wears */
	.cpick { display:inline-flex; gap:5px; align-items:center; }
	.cpick .pw { position:relative; display:inline-flex; }
	.cpick .pw::after { content:""; position:absolute; right:7px; top:50%; width:12px; height:12px;
		transform:translateY(-50%); pointer-events:none; background-color:var(--text-2);
		-webkit-mask:var(--chev) center/contain no-repeat; mask:var(--chev) center/contain no-repeat; }
	.cpick select { font-family:var(--flab); font-size:.98rem; font-weight:650; }
	.grow { flex:1 1 auto; }
	.cbar .icobtn:disabled { opacity:.45; pointer-events:none; }
	/* One carved well holding a raised selection tile — the tile rides the
	   --tile recipe like every control; elevation is the selection state.
	   The well clips the tile's cast shadow (it must not spill over the
	   lip), so focus rings here sit inside the button instead. */
	.seg { position:relative; overflow:hidden; display:inline-flex; gap:2px; padding:3px; border-radius:8px;
		background-color:var(--inset); box-shadow:inset 0 1px 3px var(--cast); }
	.seg .ctl:focus-visible { outline-offset:-2px; }
	.seg .thumb { position:absolute; top:3px; height:30px; border-radius:6px; visibility:hidden;
		background-color:color-mix(in srgb, var(--hue) 16%, var(--raise));
		box-shadow:var(--tile); pointer-events:none; }
	.seg .thumb.go { visibility:visible; transition:left .18s ease-out, width .18s ease-out; }
	@media (prefers-reduced-motion: reduce) { .seg .thumb.go { transition:none; } }
	.seg .ctl { position:relative; height:30px; padding:0 12px; background-color:transparent;
		color:var(--text-2); box-shadow:none; font-size:.84rem; }
	.seg .ctl:hover { background-color:color-mix(in srgb, var(--text-1) 7%, transparent); color:var(--text-1); }
	.seg .ctl.on { color:var(--text-1); }
	.seg .ctl.on:hover { background-color:transparent; }
	.seg .ctl:active { background-color:var(--cut); color:var(--text-1); }
	.seg:has(.ctl.on:active) .thumb { box-shadow:none; transform:translateY(1px); }

	.view { animation:calin .18s ease-out both; }
	@keyframes calin { from { opacity:0; transform:translateY(3px); } }
	@media (prefers-reduced-motion: reduce) { .view { animation:none; } }

	/* sign glyph carries state colour; the number keeps text ink */
	.cfoot i, .v i, .v2 i, .wk i, .ych i, .dcell i.bar { font-style:normal; }
	.v i.ok, .wk i.ok, .ych i.ok, .tot i.ok { color:var(--ok-vivid); }
	.v i.bad, .wk i.bad, .ych i.bad, .tot i.bad { color:var(--bad-vivid); }
	/* on heat surfaces the tint carries state; the glyph stays ink */
	.dcell .v i, .mcell .v i, .mcell .v2 i, .ycell .v i, .ycell .v2 i { color:inherit; }
	/* same-row pair: dollar leads at row size, percent rides along smaller */
	.v .sub { margin-left:3px; font-size:.66rem; font-weight:550;
		color:color-mix(in srgb, var(--text-1) 68%, transparent); }
	/* dagger on implied $: state-neutral, sits by the number */
	.dm { font-style:normal; vertical-align:super; font-size:.62em; margin-left:1px;
		color:color-mix(in srgb, var(--text-1) 55%, transparent); }
	.v .sub i { font-style:normal; color:inherit; }
	.v .sub.lead { font-size:inherit; font-weight:inherit; color:inherit; }
	.mcell .v .sub { margin-left:6px; font-size:.82rem; }
	/* years-grid stacked dollar (cells too narrow for a row) */
	.ycell .v2 { font-size:.66rem; font-weight:550; white-space:nowrap;
		color:color-mix(in srgb, var(--text-1) 68%, transparent); }

	/* month mode: heat cells carved out of the tile */
	.cal { display:flex; flex-direction:column; gap:4px; }
	.dhead, .crow { display:grid; grid-template-columns:repeat(5, 1fr) var(--sat, 1fr) var(--sun, 1fr);
		gap:4px; align-items:stretch; }
	.cal.dollar .dhead, .cal.dollar .crow { grid-template-columns:repeat(5, 1fr) var(--sat, 1fr) var(--sun, 1fr) auto; }
	.dhead span { font-family:var(--flab); font-size:.7rem; font-weight:650; letter-spacing:.06em;
		text-transform:uppercase; color:var(--text-2); padding:0 0 2px 3px;
		overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
	.dhead .wkl { text-align:right; }

	.dcell { min-height:2.55rem; border-radius:5px; padding:4px 6px 5px; display:flex; flex-direction:column;
		gap:1px; background-color:var(--panel); box-shadow:inset 0 0 0 1px var(--carve); }
	.dcell.off { background-color:color-mix(in srgb, var(--panel) 55%, var(--inset)); }
	.dcell.hot { background-color:color-mix(in srgb, var(--hc) calc(var(--h) * 1%), var(--panel)); }
	.dcell .dpad { font-size:.7rem; font-weight:500; line-height:1;
		color:color-mix(in srgb, var(--text-1) 30%, transparent); }
	.dcell .dt { display:flex; align-items:baseline; gap:5px; }
	.dcell .d { font-size:.7rem; font-weight:500; color:var(--text-2); line-height:1; }
	.dcell.has .d { color:color-mix(in srgb, var(--text-1) 62%, transparent); }
	.dcell .fl, .dcell .pm { font-size:.66rem; line-height:1; font-weight:650; }
	.dcell .fl { margin-left:auto; }
	.dcell .pm { margin-left:auto; display:inline-flex; gap:3px; }
	.dcell .ok { color:var(--ok-vivid); } .dcell .bad { color:var(--bad-vivid); }
	.dcell .v { font-size:.8rem; font-weight:550; white-space:nowrap; font-variant-numeric:tabular-nums; }
	.dcell .bar { display:block; height:3px; border-radius:2px; margin-top:auto; min-width:8%; }
	.wk { align-self:center; justify-self:end; text-align:right; min-width:6em; font-size:.85rem;
		color:var(--text-1); border-left:1px solid var(--carve); padding-left:10px; }
	.wk.null { visibility:hidden; }

	/* year mode: month tiles with a daily fingerprint strip */
	.mgrid { display:grid; grid-template-columns:repeat(auto-fit, minmax(220px, 1fr)); gap:10px; }
	.mcell { text-align:left; cursor:pointer; border:0; border-radius:8px; padding:10px 12px 10px;
		display:grid; grid-template-columns:auto 1fr; column-gap:10px; row-gap:2px;
		background-color:var(--panel); box-shadow:inset 0 0 0 1px var(--carve);
		font:inherit; color:var(--text-1); }
	.mcell.live:hover, .mcell.live:focus-visible { box-shadow:inset 0 0 0 1.5px color-mix(in srgb, var(--accent) 65%, transparent); }
	.mcell:disabled { cursor:default; }
	.mcell.hot { background-color:color-mix(in srgb, var(--hc) calc(var(--h) * 1%), var(--panel)); }
	.mcell .mn { grid-column:1; font-family:var(--flab); font-size:.95rem; font-weight:700;
		letter-spacing:.02em; text-transform:uppercase; color:color-mix(in srgb, var(--text-1) 60%, transparent); }
	.mcell .v { grid-column:2; justify-self:end; font-size:1.12rem; font-weight:600; letter-spacing:-.01em; white-space:nowrap; font-variant-numeric:tabular-nums; }
	.mcell .v2 { grid-column:2; justify-self:end; font-size:.82rem;
		color:color-mix(in srgb, var(--text-1) 80%, transparent); }
	.mcell:disabled .mn { color:var(--text-3); }
	.mcell .strip { grid-column:1/-1; display:flex; gap:1px; height:15px; margin-top:7px;
		border-bottom:1px solid var(--carve); padding-bottom:2px; }
	.mcell .strip i { flex:1; min-width:2px; border-radius:1px;
		background-color:color-mix(in srgb, var(--text-1) 12%, transparent); }

	/* years grid: one heat scale across every year */
	.ywrap { overflow-x:auto; }
	.ygrid { min-width:880px; display:flex; flex-direction:column; gap:5px; }
	.yrow { display:grid; grid-template-columns:64px repeat(12, minmax(0, 1fr)) 7.4em; gap:5px; align-items:stretch; }
	.yrow.yhead > span { font-family:var(--flab); font-size:.7rem; font-weight:650; letter-spacing:.05em;
		text-transform:uppercase; color:var(--text-2); text-align:center; }
	.ylab { border:0; background:none; cursor:pointer; font-family:var(--flab); font-size:1rem;
		font-weight:700; color:color-mix(in srgb, var(--text-1) 68%, transparent); letter-spacing:.02em;
		padding:0; text-align:left; align-self:center; }
	.ylab:hover { color:var(--text-1); }
	.ycell { border:0; border-radius:5px; min-height:2.5rem; cursor:pointer; display:flex; flex-direction:column;
		align-items:center; justify-content:center; gap:1px; background-color:var(--panel);
		box-shadow:inset 0 0 0 1px var(--carve); font:inherit; color:var(--text-1); }
	.ycell.hot { background-color:color-mix(in srgb, var(--hc) calc(var(--h) * 1%), var(--panel)); }

	/* Light edition heat: brighter, stronger tint. The semantic ok/bad are
	   dark text inks — mixing more of them darkens the face. On heat surfaces
	   only, swap them for vivid bright siblings; figures stay the standard
	   inks, so contrast holds (worst 6.0 measured at the deepest tint). */
	:global(html[data-theme='light']) .dcell.hot, :global(html[data-theme='light']) .mcell.hot,
	:global(html[data-theme='light']) .ycell.hot, :global(html[data-theme='light']) .ramp i {
		--ok:#31BFAE; --bad:#EF6A5B;
		background-color:color-mix(in srgb, var(--hc) calc(var(--h) * 1.35%), var(--panel));
	}
	/* tiny state-coloured markers keep the readable dark inks over the vivid face */
	:global(html[data-theme='light']) .dcell.hot .fl.ok, :global(html[data-theme='light']) .dcell.hot .pm .ok { color:#0F6B52; }
	:global(html[data-theme='light']) .dcell.hot .fl.bad, :global(html[data-theme='light']) .dcell.hot .pm .bad { color:#B3261E; }
	/* the smaller secondary figure rides full ink wherever there is heat */
	:global(html[data-theme='light']) .hot .v .sub, :global(html[data-theme='light']) .hot .v2 { color:inherit; }
	.ycell:hover, .ycell:focus-visible { box-shadow:inset 0 0 0 1.5px color-mix(in srgb, var(--accent) 65%, transparent); }
	.ycell.gap { box-shadow:none; background:none; cursor:default; }
	.ycell .v { font-size:.8rem; font-weight:600; }
	.ych { align-self:center; text-align:right; font-size:.86rem; color:var(--text-1);
		border-left:1px solid var(--carve); padding-left:10px; }
	.yrow.yhead .ych { font-family:var(--flab); font-size:.7rem; font-weight:650; letter-spacing:.05em;
		text-transform:uppercase; color:var(--text-2); text-align:right; }

	/* footer: legend maps 1:1 to cell tints (same base, same caps) */
	.cfoot { margin-top:12px; padding-top:10px; border-top:1px solid var(--carve);
		display:flex; align-items:center; gap:10px; flex-wrap:wrap; }
	.cfoot > span:not(.ramp) { min-width:0; }
	.ramp { display:inline-flex; align-items:center; gap:3px; }
	.ramp i { display:block; width:12px; height:12px; border-radius:3px;
		background-color:color-mix(in srgb, var(--hc) calc(var(--h, 0) * 1%), var(--panel));
		box-shadow:inset 0 0 0 1px var(--carve); }
	.ramp i:nth-child(5) { margin-left:7px; } /* split between loss and gain */
	.ramp .lgb { font-family:var(--flab); font-size:.68rem; font-weight:650; letter-spacing:.05em;
		text-transform:uppercase; color:var(--text-2); margin:0 4px; }
	.tot { color:var(--text-1); font-weight:600; }
	.wl { font-family:var(--flab); font-size:.92em; font-weight:650; letter-spacing:.05em;
		text-transform:uppercase; color:var(--hue); }
	.wf { display:block; margin-top:1px; font-size:.66rem; line-height:1.15; white-space:nowrap;
		font-variant-numeric:tabular-nums; color:var(--text-1);
		overflow:hidden; text-overflow:ellipsis; }
	.mcell .wf { grid-column:2; justify-self:end; }
	.wf i { font-style:normal; }
	.wf i.ok { color:var(--ok-vivid); } .wf i.bad { color:var(--bad-vivid); }

	@media (max-width:560px) {
		.cal.dollar .dhead, .cal.dollar .crow { grid-template-columns:repeat(5, 1fr) var(--sat, 1fr) var(--sun, 1fr); }
		.dhead .wkl, .wk { display:none; }
		.dcell { min-height:2.4rem; padding:3px 4px; }
		.dcell .v { font-size:.66rem; }
		.dcell .wf { font-size:.58rem; }
		.mgrid { grid-template-columns:repeat(auto-fit, minmax(150px, 1fr)); }
	}
</style>
