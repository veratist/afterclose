<script>
	import { importFiles, say, dropReportAll } from '$lib/api.js';
	import { goto } from '$app/navigation';
	import { settings } from '$lib/settings.svelte.js';

	// The upload card wears the shared shimmer-slab recipe (app.css): drop
	// CSVs or a ZIP bundle of CSVs anywhere on the band, or click it to pick
	// files — either starts the import right away. `first` re-labels the band
	// for an empty database.
	// Every dropped file reports a status row — silence on ignored files was
	// the bug. The import POST is one request, so parsing shows an
	// indeterminate bar (there is no per-file progress endpoint); Cancel
	// aborts the in-flight request.
	let { first = false } = $props();

	let busy = $state(false);
	let err = $state('');
	let over = $state(false);
	let files = $state([]); // [{name, state: ignored|parsing|cancelled|failed}]
	let ctrl = null;

	const allTargets = (rf, alpha, horizon) => [
		'nav-series', 'attribution', 'risk-series', `risk-ratios?rf=${rf}`,
		`tail-risk?rf=${rf}&alpha=${alpha}&horizon=${horizon}`, 'twr',
		`xirr?rf=${rf}`, 'interest', 'basis-recon', 'borrow-fees', 'leverage',
		'cash-books', 'allocation', 'weights', 'trades', 'quality',
		'realized-stlt', 'symbol-pnl', 'dividends', 'stock-loan', 'idle-cash',
		'fx-exposure', 'wash-sales', 'roll-yield', 'flow-timing',
		'family-stated', 'family-detected', 'subaccount-ledger',
		'capital-base', 'economics', 'financing-legs', 'ticker-map',
		'subset-ledger', 'subset-calendar', 'income',
		'perf-summary', 'account-rollup', 'return-series', 'growth-series',
		'benchmark-series',
		'risk-measures', 'allocation-series', 'holdings', 'concentration',
		'window-performance', 'perf-attribution', 'contribution',
		'trade-summary'
	];

	async function go(list) {
		if (busy) return;
		const stmt = (n) => /\.(csv|zip)$/i.test(n);
		const picked = [...list];
		const picks = picked.filter((f) => stmt(f.name));
		files = picked.map((f) => ({
			name: f.name,
			state: stmt(f.name) ? 'parsing' : 'ignored'
		}));
		if (!picks.length) return;
		busy = true;
		err = '';
		ctrl = new AbortController();
		try {
			const res = await importFiles(picks, {
				targets: allTargets(settings.rf, settings.alpha, settings.horizon),
				tickers: settings.tickers.trim(),
				account: settings.acct,
				signal: ctrl.signal
			});
			files = [];
			dropReportAll(); // this import changed every account's overlay
			goto(`/jobs/${res.jobs[0].id}`);
		} catch (e) {
			if (e?.name === 'AbortError') {
				files = files.map((f) => (f.state === 'parsing' ? { ...f, state: 'cancelled' } : f));
			} else {
				console.error(e);
				err = say(e);
				files = files.map((f) => (f.state === 'parsing' ? { ...f, state: 'failed' } : f));
			}
			busy = false;
		} finally {
			ctrl = null;
		}
	}

	function cancel() {
		ctrl?.abort();
	}
</script>

<label
	class="slab{over ? ' over' : ''}"
	data-v="data"
	ondragover={(e) => {
		e.preventDefault();
		over = true;
	}}
	ondragleave={() => (over = false)}
	ondrop={(e) => {
		e.preventDefault();
		over = false;
		go(e.dataTransfer.files);
	}}
>
	<span class="t">
		{busy ? 'Parsing…' : first ? 'Drop Your Portfolio Analyst CSV Here' : 'Drop PortfolioAnalyst CSVs or a ZIP bundle — or activity-statement CSVs'}
		<span class="s">One import = one account family, parsed in a single local session. Nothing leaves this machine.</span>
	</span>
	<span class="go">
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="17 8 12 3 7 8"></polyline><line x1="12" x2="12" y1="3" y2="15"></line></svg>
		Choose CSVs
	</span>
	<input
		type="file"
		accept=".csv,.zip"
		multiple
		hidden
		disabled={busy}
		onchange={(e) => go(e.currentTarget.files)}
	/>
</label>
<p class="how">
	Export it from Client Portal: Performance &amp; Reports → PortfolioAnalyst → Account Analysis (CSV).
	Setup guide:
	<a href="https://www.interactivebrokers.com/en/portfolioanalyst/overview.php" target="_blank" rel="noreferrer">PortfolioAnalyst overview</a>
	·
	<a href="https://www.interactivebrokers.com/en/portfolioanalyst/support.php" target="_blank" rel="noreferrer">support</a>
</p>
{#if files.length}
	<ul class="uploads">
		{#each files as f (f.name)}
			<li class={f.state}>
				<span class="nm">{f.name}</span>
				{#if f.state === 'ignored'}<span class="flag warn">ignored · not a CSV or ZIP</span>
				{:else if f.state === 'parsing'}<span class="parsing"><span class="pbar"></span>parsing…</span>
				{:else if f.state === 'cancelled'}<span class="sub">cancelled</span>
				{:else if f.state === 'failed'}<span class="flag bad">failed</span>{/if}
			</li>
		{/each}
		{#if busy}<li><button class="ctl" onclick={cancel}>Cancel import</button></li>{/if}
	</ul>
{/if}
{#if err}<p class="err">{err}</p>{/if}

<style>
	.err {
		margin-top: 10px;
	}
	.uploads {
		list-style: none;
		margin: 10px 0 0;
		padding: 0;
		font-size: 0.88rem;
	}
	.uploads li {
		display: flex;
		gap: 10px;
		align-items: center;
		padding: 4px 0;
	}
	.nm {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.uploads .ignored .nm {
		color: var(--warn);
	}
	.uploads .cancelled .nm {
		color: var(--text-2);
	}
	.parsing {
		display: inline-flex;
		gap: 8px;
		align-items: center;
		color: var(--text-2);
	}
	.pbar {
		width: 90px;
		height: 4px;
		border-radius: 2px;
		background: linear-gradient(90deg, var(--accent), transparent);
		animation: slide 1.1s linear infinite;
	}
	@keyframes slide {
		from {
			clip-path: inset(0 100% 0 0);
		}
		to {
			clip-path: inset(0 0 0 100%);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.pbar {
			animation: none;
		}
	}
</style>
