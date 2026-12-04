<script>
	import { importFiles } from '$lib/api.js';
	import { goto } from '$app/navigation';
	import { settings } from '$lib/settings.svelte.js';

	// The upload card wears the shared shimmer-slab recipe (app.css): drop
	// CSVs anywhere on the band, or click it to pick files — either starts
	// the import right away. `first` re-labels the band for an empty database.
	let { first = false } = $props();

	let busy = $state(false);
	let err = $state('');
	let over = $state(false);

	const allTargets = (rf, alpha, horizon) => [
		'nav-series', 'attribution', 'risk-series', `risk-ratios?rf=${rf}`,
		`tail-risk?rf=${rf}&alpha=${alpha}&horizon=${horizon}`, 'twr',
		`xirr?rf=${rf}`, 'interest', 'basis-recon', 'borrow-fees', 'leverage',
		'cash-coverage', 'allocation', 'weights', 'trades', 'quality',
		'realized-stlt', 'symbol-pnl', 'dividends', 'stock-loan', 'idle-cash',
		'fx-exposure', 'wash-sales', 'roll-yield', 'flow-timing',
		'family-stated', 'family-detected', 'subaccount-ledger',
		'capital-base', 'economics', 'financing-legs', 'ticker-map',
		'subset-ledger', 'subset-calendar', 'income'
	];

	async function go(list) {
		const csvs = [...list].filter((f) => f.name.endsWith('.csv'));
		if (!csvs.length || busy) return;
		busy = true;
		err = '';
		try {
			const res = await importFiles(csvs, {
				targets: allTargets(settings.rf, settings.alpha, settings.horizon),
				tickers: settings.tickers.trim(),
				account: settings.acct
			});
			goto(`/jobs/${res.jobs[0].id}`);
		} catch (e) {
			err = String(e.message ?? e);
			busy = false;
		}
	}
</script>

<label
	class="slab{over ? ' over' : ''}"
	data-v="data"
	on:dragover|preventDefault={() => (over = true)}
	on:dragleave={() => (over = false)}
	on:drop|preventDefault={(e) => {
		over = false;
		go(e.dataTransfer.files);
	}}
>
	<span class="t">
		{busy ? 'Parsing…' : first ? 'Drop Your First IBKR Activity Statement CSV Here' : 'Drop IBKR Activity Statement CSVs'}
		<span class="s">One import = one account family, parsed in a single local session. Nothing leaves this machine.</span>
	</span>
	<span class="go">
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="17 8 12 3 7 8"></polyline><line x1="12" x2="12" y1="3" y2="15"></line></svg>
		Choose CSVs
	</span>
	<input
		type="file"
		accept=".csv"
		multiple
		hidden
		disabled={busy}
		on:change={(e) => go(e.currentTarget.files)}
	/>
</label>
{#if err}<p class="err">{err}</p>{/if}

<style>
	.err {
		color: var(--bad);
		margin-top: 10px;
	}
</style>
