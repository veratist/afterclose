<script>
	// The Instruments page: vocabulary when nothing is picked, one ledger
	// for one pick, an aggregate for two or more (D10). This component
	// holds the whole page so the picker, chips and cards share one
	// window/pick state.
	import Panel from './Panel.svelte';
	import Table from './Table.svelte';
	import { symbolsOf, identityOf } from './instruments.js';
	import { per } from './period.js';

	let { syms = '', frag = {}, w = null, setsyms = null } = $props();
	const t = (n) => frag?.[n] ?? {};

	const vocab = $derived(symbolsOf(frag, w));
	const picked = $derived(syms.split(',').filter(Boolean));

	// Newest holdings record per symbol in the window: the vocab table's
	// money columns; symbols with no holdings row show n/a there.
	const holdBy = $derived.by(() => {
		const m = new Map();
		for (const r of per(t('holdings').records ?? [], w)) {
			const prev = m.get(r.symbol);
			if (r.symbol && (!prev || String(r.as_of) > String(prev.as_of))) m.set(r.symbol, r);
		}
		return m;
	});
	const asOf = $derived(
		vocab.map((s) => String(holdBy.get(s)?.as_of ?? '')).sort().pop() || ''
	);
	const rows = $derived(
		vocab.map((s) => {
			const id = identityOf(frag, s);
			const h = holdBy.get(s) ?? {};
			return {
				symbol: s,
				description: id.description,
				instrument: id.instrument,
				sector: id.sector,
				currency: id.currency,
				market_value: h.market_value ?? null,
				unrealized_pnl: h.unrealized_pnl ?? null
			};
		})
	);

	const cols = [
		{ k: 'symbol' }, { k: 'description' }, { k: 'instrument' }, { k: 'sector' },
		{ k: 'currency' },
		{ k: 'market_value', right: true }, { k: 'unrealized_pnl', right: true }
	];

	const notes = [
		'market_value is derived: Value × FXRateToBase (the export prints Value in the position’s own currency)',
		'Interest, Withholding Tax, Deposits & Withdrawals, Transfers and every NAV/TWR number carry no ticker: no selection can price financing or a return denominator',
		'total/subtotal rows are excluded upstream: nothing summed here is a report subtotal'
	];
</script>

<div class="syms">
	{#if picked.length}
		{#each picked as s (s)}
			<span class="chip">{s}
				{#if setsyms}
					<button class="chipx" aria-label={'remove ' + s}
						onclick={() => setsyms(picked.filter((x) => x !== s))}>×</button>
				{/if}
			</span>
		{/each}
		<span class="sub">picked from {vocab.length} instruments · two or more picks aggregate into one group ledger</span>
	{:else}
		<span class="chip empty">nothing picked</span>
		<span class="sub">the vocabulary below is the page until you pick</span>
	{/if}
</div>

<div class="grid g2">
	<Panel title="Instruments in this book" lead=true>
		<div class="big">{vocab.length}</div>
		<div class="sub">tickers carrying their own rows in this account’s report</div>
		<div class="sub">pick instruments — one shows its ledger, two or more aggregate</div>
		<div class="sub">the cash leg is not an instrument — no ticker carries financing</div>
	</Panel>

	<Panel title={'All instruments' + (asOf ? ' · as of ' + asOf : '')} klass="span" {notes}>
		<Table {rows} {cols}/>
	</Panel>
</div>

<style>
	.syms{ display:flex; align-items:center; gap:8px; flex-wrap:wrap; margin:0 0 16px; }
	.chip{ display:inline-flex; align-items:center; gap:6px; padding:3px 5px 3px 10px;
		border:1px solid var(--edge); border-radius:999px; background:var(--panel); font-size:.9rem; }
	.chipx{ border:0; background:transparent; color:var(--text-2); font:inherit; font-size:1rem;
		line-height:1; padding:0 4px; border-radius:6px; cursor:pointer; }
	.chipx:hover{ background:var(--groove); color:var(--text-1); }
	.chip.empty{ background:none; border-style:dashed; color:var(--text-3); font-weight:500; }
	.sub{ font-size:.86rem; color:var(--text-2); }
</style>
