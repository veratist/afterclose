<script>
	// Browser-only lightweight-charts wrapper for time-axis series
	// (ladder steps 10-12 engine; step-09 spike verdict; steps 15-16
	// legacy mounts). Colors/fonts/sizes are read from the app's CSS
	// tokens and re-applied live when html[data-theme]/[data-scale] flip.
	// Tooltips print stored literals — never float-reformatted numbers.
	import { lit, num } from '$lib/series.js';

	let { points = [], mode = 'bars', kind = 'line', label = '', unit = '', signed = false, height = 300 } = $props();

	let box = $state(null);
	let tip = $state('');
	let legend = $state([]);

	const SPECS = {
		bars: { pkey: 'return_pct', bkey: 'return_pct', type: 'HistogramSeries', unit: '%' },
		lines: { pkey: 'vami', bkey: 'level', type: 'LineSeries', unit: '' },
		nav: { pkey: 'closing_nav', bkey: null, type: 'AreaSeries', unit: '' }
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
		const u = generic ? unit : spec.unit;
		(async () => {
			const lwc = await import('lightweight-charts');
			if (dead) return;
			const c = inks();
			chart = lwc.createChart(box, {
				autoSize: true,
				...chrome(c),
				height
			});
			const primary = chart.addSeries(
				lwc[type],
				type === 'AreaSeries' ? { lineColor: c.accent, topColor: c.accent + '55', bottomColor: c.accent + '00' } : {}
			);
			// Signed bars keep the honesty of the old .dv cells and flow
			// ticks: sign colors per datum, from theme tokens.
			const genData = (cc) =>
				pts.map((p) => ({
					time: T(p),
					value: p.num,
					...(signed ? { color: p.num >= 0 ? cc.ok : cc.bad } : {})
				}));
			const barData = (cc) =>
				pts.map((p) => {
					const v = num(p.rec, spec.pkey) ?? 0;
					return { time: p.period_from, value: v, color: v >= 0 ? cc.ok : cc.bad };
				});
			if (generic) {
				primary.setData(genData(c));
				if (!signed) primary.applyOptions({ color: c.accent });
			} else if (mode === 'bars') {
				primary.setData(barData(c));
			} else {
				primary.setData(pts.map((p) => ({ time: p.period_from, value: num(p.rec, spec.pkey) ?? 0 })));
				if (type !== 'AreaSeries') primary.applyOptions({ color: c.accent });
			}
			const names = [];
			if (!generic)
				for (const p of pts) for (const b of benches(p.rec, spec)) if (!names.includes(b.name)) names.push(b.name);
			const lines = names.map((name, i) => {
				const s = chart.addSeries(lwc.LineSeries, { color: [c.ink2, c.ink3, c.ink1][i % 3] });
				s.setData(
					pts
						.map((p) => {
							const b = benches(p.rec, spec).find((x) => x.name === name);
							return b ? { time: p.period_from, value: b.value } : null;
						})
						.filter(Boolean)
				);
				return s;
			});
			legend = generic
				? [{ name: label, color: signed ? c.text : c.accent }]
				: [{ name: 'Portfolio', color: c.accent }, ...names.map((n, i) => ({ name: n, color: [c.ink2, c.ink3, c.ink1][i % 3] }))];
			const byTime = new Map(pts.map((p) => [T(p), p]));
			chart.subscribeCrosshairMove((e) => {
				const t = fmtTime(e.time);
				const p = t && byTime.get(t);
				if (!p) return;
				if (generic) {
					tip = `${t} · ${label} ${p.raw ?? p.num}${u}${p.tip ?? ''}`;
					return;
				}
				const raw = lit(p.rec, spec.pkey);
				tip =
					(mode === 'nav' ? `${p.period_from} → ${p.period_to}` : t) +
					` · ${mode === 'nav' ? '' : 'portfolio '}${raw ?? '—'}${u}` +
					benches(p.rec, spec)
						.map((b) => ` · ${b.name} ${lit(segOf(p.rec, b.name), spec.bkey) ?? '—'}${u}`)
						.join('');
			});
			chart.timeScale().fitContent();
			const repaint = () => {
				if (!chart || dead) return;
				const c = inks();
				chart.applyOptions(chrome(c));
				if ((generic && signed) || mode === 'bars') primary.setData(generic ? genData(c) : barData(c));
				else if (type === 'AreaSeries') primary.applyOptions({ lineColor: c.accent, topColor: c.accent + '55', bottomColor: c.accent + '00' });
				else primary.applyOptions({ color: c.accent });
				names.forEach((_, i) => lines[i].applyOptions({ color: [c.ink2, c.ink3, c.ink1][i % 3] }));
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
	function inks() {
		const cs = getComputedStyle(document.documentElement);
		const hex = (v) => cs.getPropertyValue(v).trim();
		return {
			panel: hex('--panel'), text: hex('--text-2'), edge: hex('--edge'),
			accent: hex('--accent'), ok: hex('--ok'), bad: hex('--bad'),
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

	const T = (p) => p.x ?? p.period_from;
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
