<script>
	import '../app.css';
	import { page } from '$app/state';
	import CaptionBar from '$lib/CaptionBar.svelte';
	import MenuStrip from '$lib/MenuStrip.svelte';
	import { packLeads } from '$lib/laws.js';
	import { resolveTab, views, viewOf } from '$lib/views.js';
	import { pageSections } from '$lib/nav.js';
	import { account, refreshAccount } from '$lib/account.svelte.js';
	import { backfill, watchBackfill } from '$lib/backfill.svelte.js';
	import { startUpdateWatch, stopUpdateWatch } from '$lib/update.svelte.js';

	let { children } = $props();

	// Account list and coverage refresh on mount; mutations and backfill
	// swaps call refreshAccount explicitly instead of every navigation.
	$effect(() => {
		refreshAccount();
	});

	// Background re-parse (statementkit re-pin): poll its status; the footer
	// strip and cached-report refetches follow $lib/backfill.svelte.js.
	$effect(() => watchBackfill());

	// Daily update state: an automatic install restarts the server; the
	// watcher reloads the page once the new build answers.
	$effect(() => {
		startUpdateWatch();
		return () => stopUpdateWatch();
	});
	const bfPct = $derived(
		backfill.total ? Math.round((100 * backfill.done) / backfill.total) : 0
	);

	// The laws.js layout effects (railed tagging, tile packing): run on mount, after
	// fonts settle, on resize, and once the DOM quiets after any Svelte update.
	$effect(() => {
		packLeads();
		(window.fonts?.ready ?? Promise.resolve()).then(packLeads);
		let queued = 0;
		const rerun = () => {
			if (queued) return;
			queued = 1;
			setTimeout(() => {
				queued = 0;
				packLeads();
			}, 60);
		};
		addEventListener('resize', rerun);
		const mo = new MutationObserver(rerun);
		mo.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['class', 'style'] });
		return () => {
			mo.disconnect();
			removeEventListener('resize', rerun);
		};
	});

	let period = $derived(page.url.searchParams.get('period') || '');

	// Route key the URL belongs to; job reports map through their ?tab= param.
	let here = $derived.by(() => {
		const p = page.url.pathname;
		if (p === '/data') return 'data';
		if (p === '/settings') return 'settings';
		if (p.startsWith('/jobs/')) return resolveTab(page.url.searchParams.get('tab') || 'summary');
		const m = /^\/view\/([\w-]+)(?:\/|$)/.exec(p);
		return m ? resolveTab(m[1]) : '';
	});

	let cur = $derived(viewOf(here) || views[0]);

	// Section links mirror the cards mounted in <main> (every card, not the
	// marked subset the Contents menu carries).
	let mainEl = $state();
	let deckSecs = $state([]);
	$effect(() => {
		if (!mainEl) return;
		let timer = 0;
		let sig = '';
		const scan = () => {
			timer = 0;
			const next = pageSections(mainEl);
			const s = next.map((x) => x.slug + '\t' + x.title).join('\n');
			if (s !== sig) {
				sig = s;
				deckSecs = next;
			}
		};
		const kick = () => {
			if (!timer) timer = setTimeout(scan, 60);
		};
		scan();
		const mo = new MutationObserver(kick);
		mo.observe(mainEl, { subtree: true, childList: true, characterData: true });
		return () => {
			clearTimeout(timer);
			mo.disconnect();
		};
	});
</script>

<div class="shell">
	<CaptionBar tab={cur.tab} {here} {period} />

	<MenuStrip {cur} sections={deckSecs} />

	<main class="content" bind:this={mainEl} data-v={viewOf(here)?.v || undefined}>
		<h1 class="vh">{viewOf(here)?.full || 'Afterclose'}</h1>
		{@render children()}
	</main>

	<footer class="colophon">
		{#if backfill.running}
			<div class="reparse" role="status">
				Re-parsing <b>{backfill.done}</b> of {backfill.total}<br />
				statementkit {backfill.version}
				<span class="bar" aria-hidden="true"><i style="width:{bfPct}%"></i></span>
			</div>
		{/if}
		<div class="cin">
			{#if account.cov}
				<span><b>{account.cov.files}</b> file{account.cov.files === 1 ? '' : 's'} read</span>
				<span><b>{account.cov.accounts}</b> account{account.cov.accounts === 1 ? '' : 's'}</span>
				{#if account.cov.through}<span>through <b>{account.cov.through}</b></span>{/if}
			{:else}
				<span class="skel"></span>
				<span class="skel"></span>
			{/if}
		</div>
	</footer>
</div>

<style>
	/* .shell/.captionbar/.mark/.menustrip hues come from app.css (design tokens). */
	.cin .skel {
		width: 110px;
		height: 11px;
	}
	.reparse {
		padding: 12px 22px 14px;
		border-bottom: 1px solid var(--edge);
		font-size: 0.84rem;
		line-height: 1.85;
		color: var(--text-2);
	}
	.reparse b {
		color: var(--text-1);
		font-weight: 500;
	}
	.reparse .bar {
		display: block;
		height: 3px;
		margin-top: 6px;
		background: color-mix(in srgb, var(--text-2) 25%, transparent);
	}
	.reparse .bar i {
		display: block;
		height: 100%;
		background: var(--accent);
		transition: width 0.4s;
	}
</style>
