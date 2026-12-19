<script>
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { areport, say } from '$lib/api.js';
	import Panel from '$lib/Panel.svelte';
	import ReportGrid from '$lib/ReportGrid.svelte';
	import Skeleton from '$lib/Skeleton.svelte';
	import SymbolPicker from '$lib/SymbolPicker.svelte';
	import Title from '$lib/Title.svelte';
	import { account } from '$lib/account.svelte.js';
	import { backfill } from '$lib/backfill.svelte.js';
	import { vocabOf } from '$lib/instruments.js';
	import { monthsOf, hasDaily, windowOf } from '$lib/period.js';
	import { viewOf } from '$lib/views.js';

	// The account report: the rail-selected account's OVERLAY (merge of
	// every import that names it), not one job's report. Same-route param
	// changes reuse this component: stay reactive to the tab.
	let cur = $derived(viewOf(page.params.tab));
	let period = $derived(page.url.searchParams.get('period') ?? '');

	let rep = $state(null); // {account, targets, sources}
	let err = $state('');

	$effect(() => {
		backfill.gen; // a completed background re-parse swaps the overlay
		const sel = account.sel;
		const tab = cur.tab;
		err = '';
		// Only the Instruments tab needs the full lists (ledgers); every
		// other tab drives heavy cards from /rows and takes the light one.
		rep = null;
		areport(sel, { full: tab === 'instruments' })
			.then((r) => {
				if (account.sel === sel && cur.tab === tab) rep = r;
			})
			.catch((e) => {
				console.error(e);
				if (account.sel === sel && cur.tab === tab) {
					rep = { targets: {}, sources: {} }; // honest empty
					err = say(e);
				}
			});
	});

	let targets = $derived(rep?.targets ?? {});
	let empty = $derived(!!rep && !Object.keys(targets).length);
	let months = $derived(monthsOf(targets));
	let w = $derived(windowOf(period, months));
	let daily = $derived(hasDaily(targets));
	let monthGroups = $derived(
		[...new Set(months.map((m) => m.slice(0, 4)))].map((y) => [
			y,
			months.filter((m) => m.startsWith(y))
		])
	);
	function setPeriod(p) {
		const q = new URLSearchParams(page.url.searchParams);
		if (p) q.set('period', p);
		else q.delete('period');
		goto(`/view/${cur.tab}?${q}`, { replaceState: true });
	}
	const monName = (m) => 'Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec'.split(' ')[m.slice(5, 7) - 1];

	// Instrument selection (Instruments page): ?syms= is the truth,
	// localStorage keeps it across plain navigation (rail links carry no
	// query, so a visit re-seeds the pick from storage).
	let syms = $derived.by(() => {
		const q = page.url.searchParams.get('syms');
		if (q != null) return q.split(',').filter(Boolean);
		try {
			return (localStorage.getItem('afterclose.syms') ?? '').split(',').filter(Boolean);
		} catch {
			return [];
		}
	});
	function setSyms(list) {
		try {
			localStorage.setItem('afterclose.syms', list.join(','));
		} catch { /* private mode: the URL still carries the pick */ }
		const q = new URLSearchParams(page.url.searchParams);
		if (list.length) q.set('syms', list.join(','));
		else q.delete('syms');
		goto(`/view/${cur.tab}?${q}`, { replaceState: true, keepFocus: true, invalidateAll: false });
	}
	let pickItems = $derived(vocabOf(targets, w));
</script>

<Title v={cur.v} label={cur.full}>
	{#if cur.tab === 'instruments' && rep && !empty}
		<SymbolPicker items={pickItems} picked={syms} onpick={setSyms}/>
	{/if}
	<span class="selw">
		{#if rep && !empty}
		<select aria-label="Report period" value={period} onchange={(e) => setPeriod(e.currentTarget.value)}>
				<option value="">All periods</option>
				<optgroup label="Reports">
					<option value="ytd">YTD</option>
					<option value="mtd">MTD</option>
					{#if daily}<option value="day">Day</option>{/if}
				</optgroup>
				{#each monthGroups as [yr, ms] (yr)}
					<optgroup label={'Months · ' + yr}>
						{#each ms as m (m)}<option value={m}>{monName(m)}</option>{/each}
					</optgroup>
				{/each}
				{#if monthGroups.length}
					<optgroup label="Years">
						{#each monthGroups as [yr] (yr)}<option value={yr}>{yr}</option>{/each}
					</optgroup>
				{/if}
			</select>
		{:else if !empty && !err}
		<span class="skel selp" aria-hidden="true"></span>
		{/if}
	</span>
</Title>
{#if err}<p class="err">{err}</p>{/if}
{#if empty && !err}
	<Panel title="No statements yet">
		<a class="slab" data-v={cur.v} href="/data">
			<span class="t">Open Your First Statement
				<span class="s">IBKR CSV → holdings, tax, trading — parsed on this machine.</span>
			</span>
			<span class="go">
				<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="17 8 12 3 7 8"></polyline><line x1="12" x2="12" y1="3" y2="15"></line></svg>
				Start
			</span>
		</a>
	</Panel>
{:else if rep}
	{#if period === 'day'}<p class="note">monthly files only — no daily breakdown.</p>{/if}
	<ReportGrid tab={cur.tab} {period} frag={targets} sources={rep.sources} seriesAccount={account.sel} strict={false}
		syms={syms.join(',')} setsyms={setSyms}/>
{:else}
	<p class="sub" aria-hidden="true"><span class="skel subln"></span></p>
	<Skeleton tab={cur.tab}/>
{/if}

<style>
	.panel {
		max-width: 620px;
	}
</style>
