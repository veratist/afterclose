<script>
	// The Instruments page: the server-paged symbol vocabulary. The
	// roster, window and filter live in store/instruments.go; Table
	// virtualizes the returned pages.
	import Panel from './Panel.svelte';
	import Table from './Table.svelte';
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
	<Panel title="All instruments" anchor="all-instruments" klass="span">
		{#snippet tag()}
			<span class="cstrip">
				{#each counts as c (c.k)}
					<span class="cs" style={`--cls:${c.ink}`}>
						<i class="cs-mark"></i>{c.band}<b>{c.count}</b></span>
				{/each}
			</span>
		{/snippet}
		{#if info && !day}
			<div class="sub">
				{info.total} {info.total === 1 ? 'instrument' : 'instruments'} carrying rows in this report{info.asOf ? ` · as of ${info.asOf}` : ''}
			</div>
		{/if}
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
