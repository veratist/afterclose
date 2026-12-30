<script>
	// Loading placeholder for a report tab: the tab's real panel titles,
	// grid shape and span/lead washes with skel bodies, so the page keeps
	// its vertical space while the report fetches (see jobs page +page).
	import Panel from './Panel.svelte';
	import Skel from './Skel.svelte';

	// [title, body, panel klass, grid]; body: 'big' | 'tiles' | 'rows'.
	// Titles/kinds mirror the tab trees in $lib/ReportGrid.svelte.
	const SKEL = {
		summary: [
			['Net assets', 'big', 'lead'],
			['P&L attribution', 'rows'],
			['Period returns', 'rows', 'span']
		],
		holdings: [
			['Allocation', 'rows', 'span lead'],
			['Position weights', 'rows'],
			['Cash books', 'rows'],
			['Leverage', 'tiles'],
			['FX exposure', 'rows'],
			['Symbol P&L', 'rows', 'span']
		],
		instruments: [
			['Instruments in this book', 'big', 'lead span'],
			['Instrument ledger', 'rows'],
			['Period P&L', 'rows', 'span']
		],
		perf: [
			['Chain', 'tiles', 'lead'],
			['Money-weighted', 'tiles'],
			['Risk ratios', 'tiles', 'span'],
			['Risk series', 'rows'],
			['Tail risk', 'rows', 'span'],
			['Economics', 'rows', 'span']
		],
		income: [
			['Dividends', 'big', 'lead', 'g3'],
			['Dividend symbols', 'rows', '', 'g3'],
			['Interest', 'tiles', '', 'g3'],
			['Idle cash', 'tiles', '', 'g3'],
			['Borrow fees', 'tiles', '', 'g3'],
			['Financing legs', 'rows', '', 'g3'],
			['Cost lines by account-year', 'rows', 'span'],
			['Wash sales', 'rows'],
			['Basis reconciliation', 'rows'],
			['Realized short/long term', 'rows', 'span'],
			['Economics', 'rows', 'span']
		],
		trading: [
			['Fill structure', 'tiles'],
			['Holding time', 'tiles'],
			['Flow timing', 'rows'],
			['Fills by hour', 'rows', 'span'],
			['Futures roll cost', 'rows', 'span']
		],
		data: [
			['Files', 'rows', 'span'],
			['Ticker map', 'rows'],
			['Family stated', 'rows', 'span']
		]
	};

	let { tab } = $props();
</script>

{#snippet skelPanel(title, body, klass)}
	<Panel {title} {klass}>
		<Skel rows={body === 'rows' ? 6 : 2} big={body === 'big'} tiles={body === 'tiles'} />
	</Panel>
{/snippet}

{#if (SKEL[tab] ?? []).some((x) => x[3] === 'g3')}
	<div class="grid g3">
		{#each SKEL[tab].filter((x) => x[3] === 'g3') as [title, body, klass] (title)}
			{@render skelPanel(title, body, klass)}
		{/each}
	</div>
{/if}
<div class="grid g2">
	{#each (SKEL[tab] ?? []).filter((x) => x[3] !== 'g3') as [title, body, klass] (title)}
		{@render skelPanel(title, body, klass)}
	{/each}
</div>
