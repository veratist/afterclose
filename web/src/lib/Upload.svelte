<script>
	import { importFiles } from '$lib/api.js';
	import { goto } from '$app/navigation';
	import { settings } from '$lib/settings.svelte.js';

	let files = $state([]);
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

	function add(list) {
		files = [...files, ...[...list].filter((f) => f.name.endsWith('.csv'))];
	}

	async function go() {
		busy = true;
		err = '';
		try {
			const job = await importFiles(files, {
				targets: allTargets(settings.rf, settings.alpha, settings.horizon),
				tickers: settings.tickers.trim()
			});
			goto(`/jobs/${job.id}`);
		} catch (e) {
			err = String(e.message ?? e);
			busy = false;
		}
	}
</script>

<form
	class="drop{over ? ' over' : ''}"
	on:dragover|preventDefault={() => (over = true)}
	on:dragleave={() => (over = false)}
	on:drop|preventDefault={(e) => {
		over = false;
		add(e.dataTransfer.files);
	}}
	on:submit|preventDefault={go}
>
	<div class="dz">
		<p class="big">Drop IBKR activity statement CSVs</p>
		<p class="sub">
			One import = one account family, parsed in a single local session.
			Nothing leaves this machine.
		</p>
		<input
			type="file"
			accept=".csv"
			multiple
			on:change={(e) => add(e.currentTarget.files)}
		/>
	</div>
	{#if files.length}
		<ul class="files">
			{#each files as f, i}
				<li>
					{f.name} <span class="sub">{(f.size / 1024).toFixed(0)} KB</span>
					<button type="button" class="x" on:click={() => (files = files.filter((_, j) => j !== i))}>×</button>
				</li>
			{/each}
		</ul>
	{/if}
	{#if err}<p class="err">{err}</p>{/if}
	<button class="go" type="submit" disabled={!files.length || busy}>
		{busy ? 'Parsing…' : `Parse ${files.length || ''} file${files.length === 1 ? '' : 's'}`}
	</button>
</form>

<style>
	.drop {
		display: grid;
		gap: 14px;
	}
	.dz {
		border: 1.5px dashed var(--edge);
		border-radius: 10px;
		padding: 28px;
		text-align: center;
		background: var(--inset);
	}
	.dz.over,
	.drop.over .dz {
		border-color: var(--accent);
	}
	.dz .big {
		font-size: 1.15rem;
		font-weight: 600;
	}
	.files {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		gap: 6px;
	}
	.files li {
		display: flex;
		gap: 10px;
		align-items: baseline;
		background: var(--panel);
		border-radius: 6px;
		padding: 7px 12px;
	}
	.files .x {
		margin-left: auto;
		border: 0;
		background: none;
		color: var(--text-2);
		cursor: pointer;
	}
	.err {
		color: var(--bad);
	}
	.go {
		justify-self: start;
		background: var(--accent);
		color: var(--cut);
		border: 0;
		border-radius: 8px;
		padding: 10px 22px;
		font-weight: 600;
		cursor: pointer;
	}
	.go:disabled {
		opacity: 0.5;
		cursor: default;
	}
</style>
