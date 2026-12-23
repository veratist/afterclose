<script>
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { areport, areportPeek, say } from '$lib/api.js';
	import Panel from '$lib/Panel.svelte';
	import ReportGrid from '$lib/ReportGrid.svelte';
	import Skeleton from '$lib/Skeleton.svelte';
	import { account } from '$lib/account.svelte.js';
	import { backfill } from '$lib/backfill.svelte.js';
	import { desk } from '$lib/desk.svelte.js';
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
	let repKey = '';
	let seenGen = -1;

	const INSTRUMENTS_TARGETS = 'holdings,weights,symbol-pnl,trades,dividends,borrow-fees,stock-loan,wash-sales,basis-recon,ledger,roll-yield';

	$effect(() => {
		const gen = backfill.gen; // a completed background re-parse swaps the overlay
		const sel = account.sel;
		const tab = cur.tab;
		const full = tab === 'instruments';
		const opts = full ? { full, targets: INSTRUMENTS_TARGETS } : { full };
		const k = `${sel}|${full ? 1 : 0}`;
		err = '';
		if (gen !== seenGen) {
			seenGen = gen;
			rep = null;
			repKey = '';
		}
		// Only the Instruments tab needs the full lists (ledgers); every
		// other tab drives heavy cards from /rows and takes the light one.
		const hit = areportPeek(sel, opts);
		if (hit) {
			rep = hit;
			repKey = k;
		} else if (repKey !== k) {
			rep = null;
		}
		areport(sel, opts)
			.then((r) => {
				if (account.sel === sel && cur.tab === tab) {
					rep = r;
					repKey = k;
				}
			})
			.catch((e) => {
				console.error(e);
				if (account.sel === sel && cur.tab === tab) {
					rep = { targets: {}, sources: {} }; // honest empty
					repKey = k;
					err = say(e);
				}
			});
	});

	let targets = $derived(rep?.targets ?? {});
	let empty = $derived(!!rep && !Object.keys(targets).length);
	let months = $derived(monthsOf(targets));
	let w = $derived(windowOf(period, months));
	let daily = $derived(hasDaily(targets));
	function setPeriod(p) {
		const q = new URLSearchParams(page.url.searchParams);
		if (p) q.set('period', p);
		else q.delete('period');
		goto(`/view/${cur.tab}?${q}`, { replaceState: true });
	}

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

	// Publish the desk-bar controls: period on every tab, symbol picker on
	// Instruments. Cleanup clears only this page's own objects.
	$effect(() => {
		const p = { months, daily, period, loaded: !!rep && !empty, pending: !empty && !err, onpick: setPeriod };
		const s = cur.tab === 'instruments' && rep && !empty
			? { items: pickItems, picked: syms, onpick: setSyms }
			: null;
		desk.period = p;
		desk.syms = s;
		return () => {
			// $state proxies the stored record; handler identity tells
			// whether this page still owns the slot.
			if (desk.period?.onpick === setPeriod) desk.period = null;
			if (desk.syms?.onpick === setSyms) desk.syms = null;
		};
	});
</script>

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
