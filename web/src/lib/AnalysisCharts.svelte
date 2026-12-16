<script>
	// Browser-only lightweight-charts wrapper for time-axis series
	// (ladder steps 10-12 engine; step-09 spike verdict; steps 15-16
	// legacy mounts). Colors/fonts/sizes are read from the app's CSS
	// tokens and re-applied live when html[data-theme]/[data-scale] flip.
	// Tooltips print stored literals run through the fmt.js display rules.
	import { lit, num } from '$lib/series.js';
	import { litFmt, money } from '$lib/fmt.js';

	let { points = [], mode = 'bars', kind = 'line', label = '', unit = '', signed = false, height = 300, dollars = false } = $props();

	let box = $state(null);
	let tip = $state('');
	let legend = $state([]);

	const SPECS = {
		bars: { pkey: 'return_pct', bkey: 'return_pct', type: 'HistogramSeries' },
		lines: { pkey: 'vami', bkey: 'level', type: 'LineSeries' },
		navgrowth: { pkey: 'vami', bkey: 'level', nkey: 'nav', type: 'LineSeries' },
		nav: { pkey: 'closing_nav', bkey: null, type: 'AreaSeries' }
	};
	const KINDS = { line: 'LineSeries', area: 'AreaSeries', bars: 'HistogramSeries' };

	$effect(() => {
		if (!points.length || !box) return;
		let dead = false;
		let chart = null;
		let obs = null;
		// Axis-reversal law: newest-job-wins rows arrive date-descending;
		// the canvas needs them chronological.
		const pts = chrono(points);
		const generic = mode === 'value';
		const spec = generic ? null : SPECS[mode];
		const type = generic ? KINDS[kind] : spec.type;
		const u = unit;
	// Portfolio line yields the accent to the NAV line when both share a canvas.
	const pc = (cc) => (spec?.nkey ? cc.ink1 : cc.accent);
		(async () => {
			const lwc = await import('lightweight-charts');
			if (dead) return;
			const c = inks();
			chart = lwc.createChart(box, {
				autoSize: true,
				...chrome(c),
				height
			});
			// Dollar charts print their price axis under the fmt.js dollar
			// law (K/M/B numerals, dp by magnitude); v5 has no chart-level
			// series default, so the format rides every addSeries call.
			const pfOpts = mode === 'navgrowth' || dollars ? { priceFormat: { type: 'custom', formatter: money, minMove: 1 } } : {};
			// null pkey is absence, not zero: IB nulls the Growth-of-$100
			// portfolio cell and marks out-of-range cells "< -N" (both parse
			// to null) once cash flows break the index — often because the
			// statement period starts before first funding. A line mode
			// series carrying values on fewer than half the chart's points is
			// treated as absent: the fragment would spike the y-scale and
			// flatten everything else into a lie.
			const linewise = !generic && mode !== 'bars';
			const valsFor = (get) =>
				pts
					.map((p) => {
						const v = get(p);
						return v == null ? null : { time: p.period_from, value: v };
					})
					.filter(Boolean);
			const lineVals = linewise ? valsFor((p) => num(p.rec, spec.pkey)) : [];
			// IB's out-of-range marker ("< -1000000") is printed only on some
			// pre-funding days; printed ±hundred-thousand-percent values on the
			// tiny-positive-NAV rest are the same state. Once the growth index
			// crosses ±1e5 the whole series is broken — a filtered remainder
			// would rebase onto a seed-noise anchor, which lies. Portfolio
			// line absent, benchmarks keep their own sane scale.
			const indexed = linewise && (mode === 'lines' || mode === 'navgrowth');
			const primary = !linewise ||
				(lineVals.length * 2 >= pts.length && (!indexed || lineVals.every((o) => Math.abs(o.value) <= 1e5)))
				? chart.addSeries(
						lwc[type],
						{
							...(type === 'AreaSeries' ? { lineColor: c.accent, topColor: c.accent + '55', bottomColor: c.accent + '00' } : {}),
							...pfOpts
						}
				  )
				: null;
			// Signed bars keep the honesty of the old .dv cells and flow
			// ticks: sign colors per datum, from theme tokens.
			const genData = (cc) =>
				pts.map((p) => ({
					time: T(p),
					value: p.num,
					...(signed ? { color: p.num >= 0 ? cc.ok : cc.bad } : {})
				}));
			const barData = (cc) =>
				pts
					.map((p) => {
						const v = num(p.rec, spec.pkey);
						return v == null ? null : { time: p.period_from, value: v, color: v >= 0 ? cc.ok : cc.bad };
					})
					.filter(Boolean);
			// Comparison law (owner ruling): NAV plots raw dollars — the $1
			// start and negative stretches show as they are. Index series are
			// chained from the first positive NAV through their own
			// day-to-day ratios, so every line starts at that NAV number and
			// shares its dollar units. Geometry only; tooltips print literals.
			const navAnchor =
				mode === 'navgrowth'
					? (valsFor((p) => num(p.rec, spec.nkey)).find((o) => o.value > 0)?.value ?? null)
					: null;
			const chain = (v) => {
				if (navAnchor == null) return v;
				let prev = null, acc = navAnchor;
				return v.map((o) => {
					if (prev != null && prev !== 0) acc *= o.value / prev;
					prev = o.value;
					return { time: o.time, value: acc };
				});
			};
			if (generic) {
				primary.setData(genData(c));
				if (!signed) primary.applyOptions({ color: c.accent });
			} else if (mode === 'bars') {
				primary.setData(barData(c));
			} else if (primary) {
				primary.setData(mode === 'navgrowth' ? chain(lineVals) : lineVals);
				if (type !== 'AreaSeries') primary.applyOptions({ color: pc(c) });
			}
			// NAV raw on the shared dollar scale, negatives included.
			let navS = null;
			if (spec?.nkey) {
				const navVals = valsFor((p) => num(p.rec, spec.nkey));
				if (navVals.length * 2 >= pts.length) {
					navS = chart.addSeries(lwc.LineSeries, { color: c.accent, ...pfOpts });
					navS.setData(navVals);
				}
			}
			const names = [];
			if (!generic)
				for (const p of pts) for (const b of benches(p.rec, spec)) if (!names.includes(b.name)) names.push(b.name);
			const named = names
				.map((name) => ({ name, vals: valsFor((p) => benches(p.rec, spec).find((x) => x.name === name)?.value) }))
				.filter((b) => !linewise || b.vals.length * 2 >= pts.length)
				.map((b) => (navAnchor != null ? { ...b, vals: chain(b.vals) } : b));
			const lines = named.map((b, i) => {
				const s = chart.addSeries(lwc.LineSeries, { color: [c.ink2, c.ink3, c.ink1][i % 3], ...pfOpts });
				s.setData(b.vals);
				return s;
			});
			legend = generic
				? [{ name: label, color: signed ? c.text : c.accent }]
				: [
						...(navS ? [{ name: 'Closing NAV', color: c.accent }] : []),
						...(primary ? [{ name: 'Portfolio', color: pc(c) }] : []),
						...named.map((b, i) => ({ name: b.name, color: [c.ink2, c.ink3, c.ink1][i % 3] }))
					];
			const byTime = new Map(pts.map((p) => [T(p), p]));
			chart.subscribeCrosshairMove((e) => {
				const t = fmtTime(e.time);
				const p = t && byTime.get(t);
				if (!p) return;
				if (generic) {
					tip = `${t} · ${label} ${p.lab ?? p.raw ?? p.num}${u}${p.tip ?? ''}`;
					return;
				}
				// Tooltips print the stored literal run through the same
				// cell() rules (money dollar law, *_pct percent, ratio 3dp).
				const lf = (raw, key) => (raw == null ? '—' : litFmt(raw, key));
				const raw = lit(p.rec, spec.pkey);
				tip =
					(mode === 'nav' ? `${p.period_from} → ${p.period_to}` : t) +
					(spec?.nkey ? ` · NAV ${lf(lit(p.rec, spec.nkey), spec.nkey)}` : '') +
					` · ${mode === 'nav' ? '' : 'portfolio '}${lf(raw, spec.pkey)}` +
					benches(p.rec, spec)
						.map((b) => ` · ${b.name} ${lf(lit(segOf(p.rec, b.name), spec.bkey), spec.bkey)}`)
						.join('');
			});
			chart.timeScale().fitContent();
			const repaint = () => {
				if (!chart || dead) return;
				const c = inks();
				chart.applyOptions(chrome(c));
				if (primary) {
					if ((generic && signed) || mode === 'bars') primary.setData(generic ? genData(c) : barData(c));
					else if (type === 'AreaSeries') primary.applyOptions({ lineColor: c.accent, topColor: c.accent + '55', bottomColor: c.accent + '00' });
					else primary.applyOptions({ color: pc(c) });
				}
				navS?.applyOptions({ color: c.accent });
				named.forEach((_, i) => lines[i].applyOptions({ color: [c.ink2, c.ink3, c.ink1][i % 3] }));
				legend = [...legend];
			};
			obs = new MutationObserver(repaint);
			obs.observe(document.documentElement, { attributes: true });
		})().catch((e) => (tip = 'chart error: ' + e));
		return () => {
			dead = true;
			obs?.disconnect();
			chart?.remove();
		};
	});

	// Token reads must be real hexes: the canvas never resolves var().
	// Signed bars/ticks are fills, so they read the vivid state pair.
	function inks() {
		const cs = getComputedStyle(document.documentElement);
		const hex = (v) => cs.getPropertyValue(v).trim();
		return {
			panel: hex('--panel'), text: hex('--text-2'), edge: hex('--edge'),
			accent: hex('--accent'), ok: hex('--ok-vivid'), bad: hex('--bad-vivid'),
			ink1: hex('--text-1'), ink2: hex('--text-2'), ink3: hex('--text-3')
		};
	}

	function chrome(c) {
		return {
			layout: {
				background: { type: 'solid', color: c.panel },
				textColor: c.text,
				fontFamily: getComputedStyle(document.body).fontFamily,
				fontSize: parseFloat(getComputedStyle(document.body).fontSize),
				attributionLogo: false // Q3: credit is the wrapper's footer line
			},
			grid: { vertLines: { color: c.edge }, horzLines: { color: c.edge } },
			rightPriceScale: { borderColor: c.edge },
			timeScale: { borderColor: c.edge }
		};
	}

	// LWC string times are strictly yyyy-mm-dd; coarse grain keys
	// (idle-cash 'month', income 'year') anchor to day 1 of their period.
	const T = (p) => {
		const t = p.x ?? p.period_from;
		if (/^\d{4}-\d{2}$/.test(t)) return t + '-01';
		if (/^\d{4}$/.test(t)) return t + '-01-01';
		return t;
	};
	// Chronological, one row per time (later rows win) — the canvas rejects
	// duplicate times and the snapshot store's own law is newest-job-wins.
	const chrono = (arr) => {
		const m = new Map();
		for (const p of [...arr].sort((a, b) => (T(a) < T(b) ? -1 : 1))) m.set(T(p), p);
		return [...m.values()];
	};
	const pad = (n) => String(n).padStart(2, '0');
	const fmtTime = (t) => (typeof t === 'string' ? t : t ? `${t.year}-${pad(t.month)}-${pad(t.day)}` : null);

	// Benchmarks come from the rec TEXT so literals stay exact; geometry
	// parses to floats only for the canvas.
	function benches(rec, spec) {
		if (spec.bkey == null) return [];
		const m = String(rec).match(/"benchmarks":\s*\[(.*)\]/);
		const segs = m ? (m[1].match(/\{[^{}]*\}/g) ?? []) : [];
		return segs.map((s) => ({
			name: (s.match(/"name":\s*"([^"]*)"/) ?? [])[1] ?? '?',
			value: num(s, spec.bkey)
		}));
	}
	function segOf(rec, name) {
		const m = String(rec).match(/"benchmarks":\s*\[(.*)\]/);
		return (m ? (m[1].match(/\{[^{}]*\}/g) ?? []) : []).find((s) => s.includes(`"${name}"`)) ?? '';
	}
</script>

<div class="lwc" style:height="{height}px" bind:this={box}></div>
<div class="foot">
	<ol class="legend">
		{#each legend as l (l.name)}
			<li><span style:background={l.color}></span>{l.name}</li>
		{/each}
	</ol>
	<span class="readout" aria-live="polite">{tip}</span>
</div>
<p class="credit">lightweight-charts (Apache-2.0) © TradingView</p>

<style>
	.lwc {
		width: 100%;
		min-width: 0;
	}
	.foot {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 4px 16px;
		align-items: baseline;
		margin-top: 6px;
		font-size: 0.82rem;
		color: var(--text-2);
	}
	.legend {
		list-style: none;
		display: flex;
		flex-wrap: wrap;
		gap: 4px 14px;
		margin: 0;
		padding: 0;
	}
	.legend li {
		display: inline-flex;
		align-items: center;
		gap: 6px;
	}
	.legend span {
		width: 10px;
		height: 10px;
		display: inline-block;
	}
	.credit {
		font-size: 0.72rem;
		color: var(--text-3);
		margin: 6px 0 0;
	}
</style>
