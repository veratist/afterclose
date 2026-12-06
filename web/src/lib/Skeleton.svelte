<script>
	// Loading placeholder for a report tab: the tab's real panel titles,
	// grid shape and span/lead washes with skel bodies, so the page keeps
	// its vertical space while the report fetches (see jobs page +page).
	import Panel from './Panel.svelte';
	import Skel from './Skel.svelte';

	// [title, body, panel klass]; body: 'big' | 'tiles' | 'rows'.
	// Titles/kinds mirror the tab trees in routes/jobs/[id]/+page.svelte.
	const SKEL = {
		summary: [
			['Net assets', 'big', 'lead'],
			['P&L attribution', 'rows'],
			['Data checks', 'rows', 'span'],
			['Period returns', 'rows', 'span']
		],
		holdings: [
			['Allocation', 'rows', 'span lead'],
			['Position weights', 'rows'],
			['Cash coverage', 'rows'],
			['Leverage', 'tiles'],
			['FX exposure', 'rows'],
			['Symbol P&L', 'rows', 'span']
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
			['Dividends', 'big', 'lead'],
			['Dividend symbols', 'rows'],
			['Interest', 'tiles'],
			['Idle cash', 'tiles'],
			['Income by account-year', 'rows', 'span']
		],
		costs: [
			['Borrow fees', 'tiles'],
			['Financing legs', 'rows'],
			['Cost lines by account-year', 'rows', 'span lead']
		],
		tax: [
			['Wash sales', 'rows', 'lead'],
			['Basis reconciliation', 'rows'],
			['Realized short/long term', 'rows', 'span']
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

<div class="grid g2">
	{#each SKEL[tab] ?? [] as [title, body, klass] (title)}
		<Panel {title} {klass}>
			<Skel rows={body === 'rows' ? 6 : 2} big={body === 'big'} tiles={body === 'tiles'} />
		</Panel>
	{/each}
</div>

<style>
	/* mirrors the jobs page grid so the placeholder occupies the same tracks */
	.grid {
		display: grid;
		gap: 14px;
		margin-bottom: 14px;
	}
	.g2 {
		grid-template-columns: repeat(auto-fit, minmax(480px, 1fr));
	}
	.grid > :global(*) {
		min-width: 0;
	}
	@media (max-width: 560px) {
		.g2 {
			grid-template-columns: 1fr;
		}
	}
</style>
