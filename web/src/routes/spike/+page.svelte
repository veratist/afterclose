<script>
	// Scratch page for the lightweight-charts control spike (ladder step 09).
	// Browser-only: the library is dynamically imported inside $effect, so
	// prerender/SSR never sees it. Reads the real series endpoints and
	// proves controls 1-6; ?synth= prepends 5 years of client-side months
	// to exercise the time axis beyond the fixture's 6.
	import { series, lit, num } from '$lib/series.js';

	let box = $state(null);
	let tip = $state('hover a bar');
	let status = $state('loading');

	$effect(() => {
		let dead = false;
		let chart = null;
		let obs = null;
		(async () => {
			const lwc = await import('lightweight-charts');
			const [rets, growth] = await Promise.all([
				series('return-series', 'all'),
				series('growth-series', 'all')
			]);
			if (dead || !box) return;
			const names = benchNames(rets[0]?.rec ?? '');
			const months = new URLSearchParams(location.search).has('synth')
				? synthPrelude(rets, names)
				: rets;
			chart = lwc.createChart(box, { autoSize: true, ...theme(lwc.ColorType) });
			const hist = chart.addSeries(lwc.HistogramSeries, {
				priceFormat: { type: 'price', precision: 2, minMove: 0.01 }
			});
			hist.setData(
				months.map((p) => ({
					time: p.period_from,
					value: num(p.rec, 'return_pct') ?? 0,
					color: num(p.rec, 'return_pct') >= 0 ? '#3E8E7E' : '#C4614F'
				}))
			);
			for (const [i, name] of names.entries()) {
				const line = chart.addSeries(lwc.LineSeries, { color: BENCH[i % BENCH.length] });
				line.setData(
					months.map((p) => {
						const b = benches(p.rec).find((x) => x.name === name);
						return b ? { time: p.period_from, value: b.value } : null;
					}).filter(Boolean)
				);
			}
			// Growth VAMI rides a second pane of the same time axis.
			if (growth.length) {
				const vami = chart.addSeries(lwc.LineSeries, { color: '#4E7FA8' }, 1);
				vami.setData(
					growth.map((p) => ({ time: p.period_from, value: num(p.rec, 'vami') ?? 0 }))
				);
			}
			const byTime = new Map(months.map((p) => [p.period_from, p.rec]));
			chart.subscribeCrosshairMove((p) => {
				const t = fmtTime(p.time);
				const rec = t && byTime.get(t);
				tip = rec ? `${t}  primary ${lit(rec, 'return_pct')}%` + benchText(rec) : tip;
			});
			chart.timeScale().fitContent();
			// Theme/scale flips land as html attribute changes (Controls.svelte).
			const apply = () => chart?.applyOptions(theme(lwc.ColorType));
			obs = new MutationObserver(() => {
				try {
					apply();
				} catch (e) {
					window.__spikeErr = String(e);
				}
			});
			obs.observe(document.documentElement, { attributes: true });
			window.__spike = { chart, hist, months, apply };
			status = `${months.length} months · ${names.join(', ')}`;
		})().catch((e) => (status = 'error: ' + e));
		return () => {
			dead = true;
			obs?.disconnect();
			chart?.remove();
		};
	});

	const BENCH = ['#7A8B3F', '#5B8C85', '#9A7BB5'];

	function theme(ColorType) {
		const cs = getComputedStyle(document.documentElement);
		const edge = cs.getPropertyValue('--edge').trim();
		return {
			layout: {
				background: { type: ColorType.Solid, color: cs.getPropertyValue('--panel').trim() },
				textColor: cs.getPropertyValue('--text-2').trim(),
				fontFamily: getComputedStyle(document.body).fontFamily,
				fontSize: parseFloat(getComputedStyle(document.body).fontSize),
				// Q3 ruling: no built-in canvas logo — the wrapper prints the credit.
				attributionLogo: false
			},
			grid: { vertLines: { color: edge }, horzLines: { color: edge } },
			rightPriceScale: { borderColor: edge },
			timeScale: { borderColor: edge }
		};
	}

	const pad = (n) => String(n).padStart(2, '0');
	const fmtTime = (t) =>
		typeof t === 'string' ? t : t ? `${t.year}-${pad(t.month)}-${pad(t.day)}` : null;

	function benchNames(rec) {
		return benches(rec).map((b) => b.name);
	}

	// Exact decimals come from the stored rec TEXT, per the series law.
	function benches(rec) {
		const m = String(rec).match(/"benchmarks":\s*\[(.*)\]/);
		const segs = m ? (m[1].match(/\{[^{}]*\}/g) ?? []) : [];
		return segs.map((s) => ({
			name: (s.match(/"name":\s*"([^"]*)"/) ?? [])[1] ?? '?',
			value: num(s, 'return_pct')
		}));
	}
	function benchLits(rec) {
		const m = String(rec).match(/"benchmarks":\s*\[(.*)\]/);
		const segs = m ? (m[1].match(/\{[^{}]*\}/g) ?? []) : [];
		return segs.map((s) => lit(s, 'return_pct'));
	}
	function benchText(rec) {
		return benches(rec)
			.map((b, i) => ` · ${b.name} ${benchLits(rec)[i]}%`)
			.join('');
	}

	// Synthetic 2021-2025 months prepended to the real 2026 range.
	function synthPrelude(rets, names) {
		const out = [];
		for (let y = 2021; y <= 2025; y++)
			for (let m = 1; m <= 12; m++) {
				const t = `${y}-${pad(m)}-01`;
				const v = (Math.sin(m * 1.7 + y) * 2).toFixed(2);
				const b = names
					.map((n, i) => `{"name":"${n}","return_pct":${(v * (0.5 + i * 0.3)).toFixed(2)}}`)
					.join(',');
				out.push({ period_from: t, rec: `{"return_pct":${v},"benchmarks":[${b}]}` });
			}
		return out.concat(rets);
	}
</script>

<h1>Spike — monthly returns vs benchmarks</h1>
<p class="sub">{status}</p>
<div class="chart" bind:this={box}></div>
<pre class="tip">{tip}</pre>
<p class="credit">Charting: lightweight-charts 5.2.1 (Apache-2.0) © TradingView</p>

<style>
	.chart {
		height: 380px;
		width: 100%;
		min-width: 0;
	}
	.tip {
		font-size: 0.82rem;
		white-space: pre-wrap;
		color: var(--text-2);
	}
	.credit {
		font-size: 0.72rem;
		color: var(--text-3);
	}
</style>
