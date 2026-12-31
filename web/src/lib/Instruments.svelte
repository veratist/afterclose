<script>
	// The Instruments page: the server-paged symbol vocabulary. The
	// roster, window and filter live in store/instruments.go; Table
	// virtualizes the returned pages.
	import Panel from './Panel.svelte';
	import Table from './Table.svelte';
	import Fig from './Fig.svelte';
	import Seal from './Seal.svelte';
	import { instrumentsPage, instrumentValues } from './api.js';
	import { classOf } from './instruments.js';
	import { dayOnly } from './period.js';

	let { seriesAccount = '', jobID = 0, w = null } = $props();

	const day = $derived(dayOnly(w));
	const bounds = $derived(day ? 'day' : w ? `${w.from ?? ''}|${w.to ?? ''}` : '');
	const space = $derived(`${jobID ? 'job' + jobID : 'acct' + seriesAccount}|${bounds}`);
	let meta = $state(null);
	const info = $derived(meta && meta.space === space ? meta : null);
	const counts = $derived(
		(info?.counts ?? []).map((c) => ({ ...classOf(c.instrument), count: c.count }))
	);

	const fetcher = $derived.by(() => {
		const acct = seriesAccount;
		const job = jobID;
		const key = space;
		if (!acct && !job) return null;
		const page = async (p) => {
			const r = await instrumentsPage(acct, job, p);
			if (key === space) {
				meta = {
					space: key,
					total: r.total ?? 0,
					counts: r.counts ?? [],
					allTotal: r.all_total ?? 0,
					asOf: r.as_of ?? ''
				};
			}
			return { rows: r.rows ?? [], total: r.total ?? 0, matched: r.matched ?? 0 };
		};
		page.values = (col, q, from, to) => instrumentValues(acct, job, { col, q, from, to });
		return page;
	});

	const cols = [
		{ k: 'symbol' }, { k: 'description' }, { k: 'sector' },
		{ k: 'currency' }, { k: 'is_open', label: 'Status', right: false },
		{ k: 'market_value', right: true }, { k: 'unrealized_pnl', right: true }
	];
</script>

<div class="grid g2">
	<Panel title="Instruments in this book" lead=true>
		<div class="figrow hl">
			<Seal kind="count" size="xl" />
			<Fig v={day ? 0 : info ? info.total : '…'} k="count" mode="count" />
		</div>
		<div class="sub">tickers carrying their own rows in this account’s report</div>
		<div class="sub">the cash leg is not an instrument — no ticker carries financing</div>
	</Panel>
	<Panel title={'All instruments' + (info?.asOf ? ' · as of ' + info.asOf : '')} anchor="all-instruments" klass="span">
		{#snippet tag()}
			<span class="cstrip">
				{#each counts as c (c.k)}
					<span class="cs" style={`--cls:${c.ink}`}>
						<i class="cs-mark"></i>{c.band}<b>{c.count}</b></span>
				{/each}
			</span>
		{/snippet}
		{#if day}
			<div class="sub">no dated per-symbol rows in this window</div>
		{:else if w && info && info.total === 0 && info.allTotal}
			<div class="sub">no dated per-symbol rows in this window — this book’s {info.allTotal}
				instruments show under a wider window or ‘All periods’</div>
		{:else if w && info && info.total === 0}
			<div class="sub">no position snapshot in this window</div>
		{:else if fetcher}
			{#key space}
				<Table rows={[]} {cols} fetchRows={fetcher} count={info?.total ?? null}
					win={w} classOf={(v) => classOf(v.instrument)} banded/>
			{/key}
		{/if}
	</Panel>
</div>

<style>
	.sub{ font-size:.86rem; color:var(--text-2); }
</style>
