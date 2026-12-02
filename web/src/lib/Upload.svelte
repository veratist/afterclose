<script>
	import { importFiles } from '$lib/api.js';
	import { goto } from '$app/navigation';

	let files = $state([]);
	let rf = $state('0.04');
	let alpha = $state('0.95');
	let horizon = $state('10');
	let tickers = $state('');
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
				targets: allTargets(rf, alpha, horizon),
				tickers: tickers.trim()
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
	<fieldset>
		<legend>Analysis options</legend>
		<label>risk-free rate<input type="text" bind:value={rf} placeholder="0.04" /></label>
		<label>tail confidence<input type="text" bind:value={alpha} placeholder="0.95" /></label>
		<label>tail horizon (days)<input type="text" bind:value={horizon} placeholder="10" /></label>
		<label>ticker filter<input type="text" bind:value={tickers} placeholder="blank = all" /></label>
	</fieldset>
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
	fieldset {
		border: 1px solid var(--edge);
		border-radius: 8px;
		display: flex;
		flex-wrap: wrap;
		gap: 14px;
	}
	legend {
		font-family: var(--flab);
		letter-spacing: 0.04em;
		text-transform: uppercase;
		font-size: 0.72rem;
		color: var(--text-2);
	}
	label {
		display: grid;
		gap: 4px;
		font-size: 0.8rem;
		color: var(--text-2);
	}
	input[type='text'] {
		width: 9ch;
		background: var(--inset);
		color: var(--text-1);
		border: 1px solid var(--edge);
		border-radius: 6px;
		padding: 6px 8px;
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
