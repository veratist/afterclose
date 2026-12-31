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
			['Net asset value', 'big', 'lead span'],
			['NAV bridge', 'rows', 'span'],
			['Trading calendar', 'rows', 'span'],
			['NAV over time', 'rows', 'span']
		],
		holdings: [
			['Allocation', 'rows', 'span lead'],
			['Holdings', 'rows'],
			['Concentration', 'rows', 'span'],
			['Cash books', 'rows'],
			['Leverage', 'tiles'],
			['FX exposure', 'rows'],
			['Symbol P&L', 'rows', 'span']
		],
		instruments: [
			['All instruments', 'rows', 'lead span']
		],
		perf: [
			['Cumulative TWR', 'tiles', 'lead'],
			['Money-weighted return (XIRR)', 'tiles'],
			['Deposit & withdrawal timing', 'rows', 'span'],
			['Dated flows', 'rows', 'span'],
			['Period returns', 'rows', 'span'],
			['Monthly returns vs benchmarks', 'rows', 'span'],
			['Risk & return', 'rows', 'span'],
			['Risk measures vs benchmark', 'rows', 'span'],
			['Window performance', 'rows', 'span'],
			['Attribution vs benchmark', 'rows', 'span'],
			['Contribution to return by symbol', 'rows', 'span']
		],
		income: [
			['Dividends', 'big', 'lead'],
			['Dividend symbols', 'rows'],
			['Cash sweep yield', 'tiles'],
			['Borrow fees', 'tiles'],
			['Interest', 'rows', 'span'],
			['Income & cost lines by account-year', 'rows', 'span'],
			['Wash sales', 'rows', 'span'],
			['Realized short/long term', 'rows', 'span'],
			['Account-year ratios', 'rows', 'span']
		],
		trading: [
			['Fill structure', 'tiles'],
			['Holding period', 'tiles'],
			['Fills by hour', 'rows', 'span'],
			['Trade summary', 'rows', 'span'],
			['Futures roll cost', 'rows', 'span'],
			['Cost basis check', 'rows', 'span']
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

<div class="grid g2">
	{#each SKEL[tab] ?? [] as [title, body, klass] (title)}
		{@render skelPanel(title, body, klass)}
	{/each}
</div>
