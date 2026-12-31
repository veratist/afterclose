<script>
	import '../app.css';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import Icon from '$lib/Icon.svelte';
	import Logo from '$lib/Logo.svelte';
	import Controls from '$lib/Controls.svelte';
	import PeriodPicker from '$lib/PeriodPicker.svelte';
	import { desk } from '$lib/desk.svelte.js';
	import { packLeads } from '$lib/laws.js';
	import { resolveTab, views, viewOf } from '$lib/views.js';
	import { navViews, boardCards, pageSections } from '$lib/nav.js';
	import { account, selectAccount, refreshAccount, accountLabel } from '$lib/account.svelte.js';
	import { mask } from '$lib/privacy.svelte.js';
	import { backfill, watchBackfill } from '$lib/backfill.svelte.js';

	let { children } = $props();

	// Account list and coverage refresh on mount; mutations and backfill
	// swaps call refreshAccount explicitly instead of every navigation.
	$effect(() => {
		refreshAccount();
	});

	// Background re-parse (statementkit re-pin): poll its status; the footer
	// strip and cached-report refetches follow $lib/backfill.svelte.js.
	$effect(() => watchBackfill());
	const bfPct = $derived(
		backfill.total ? Math.round((100 * backfill.done) / backfill.total) : 0
	);

	// The laws.js layout effects (railed tagging, tile packing): run on mount, after
	// fonts settle, on resize, and once the DOM quiets after any Svelte update.
	const famMembers = $derived(new Set(account.families.flatMap((f) => f.members)));
	const looseAccounts = $derived(account.known.filter((a) => !famMembers.has(a)));

	function acctLabel(id) {
		const name = accountLabel(id);
		return name ? `${mask(name)} · ${mask(id)}` : mask(id);
	}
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

	// Picking an account re-enters the current view so it resolves that
	// account's newest import (job pages have no account-specific URL).
	function pick(id) {
		selectAccount(id);
		if (page.url.pathname.startsWith('/jobs/'))
			goto(`/view/${here}${period ? '?period=' + period : ''}`);
	}

	// The period pick rides along on report-tab navigation (Data has no
	// period, so its link stays bare).
	let period = $derived(page.url.searchParams.get('period') || '');
	const navHref = (x) =>
		period && x.href.startsWith('/view/') ? `${x.href}?period=${period}` : x.href;

	// Route key the URL belongs to; job reports map through their ?tab= param.
	let here = $derived.by(() => {
		const p = page.url.pathname;
		if (p === '/data') return 'data';
		if (p.startsWith('/jobs/')) return resolveTab(page.url.searchParams.get('tab') || 'summary');
		const m = /^\/view\/([\w-]+)(?:\/|$)/.exec(p);
		return m ? resolveTab(m[1]) : '';
	});

	let cur = $derived(viewOf(here) || views[0]);
	let deckBase = $derived(page.url.pathname + page.url.search);
	let hash = $derived(page.url.hash.replace(/^#/, ''));
	let activeSec = $derived(
		deckSecs.some((s) => s.slug === hash) ? hash : (deckSecs[0]?.slug ?? '')
	);

	// Deck section links mirror the cards mounted in <main> (the Deck lists
	// every card, not the marked subset the Contents board carries).
	let mainEl = $state();
	let deckSecs = $state([]);
	$effect(() => {
		if (!mainEl) return;
		let timer = 0;
		let sig = '';
		const scan = () => {
			timer = 0;
			const next = pageSections(mainEl);
			const s = next.map((x) => x.slug + '	' + x.title).join('\n');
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

	let menuOpen = $state(false);
	const closeMenu = () => (menuOpen = false);
	function outsideClick(e) {
		if (!menuOpen) return;
		const t = e.target;
		if (t instanceof Element && t.closest('.gwrap')) return;
		closeMenu();
	}
	$effect(() => {
		page.url.href;
		menuOpen = false;
	});
</script>

<svelte:window on:keydown={(e) => e.key === 'Escape' && closeMenu()} onclick={outsideClick} />

<div class="shell">
	<header class="deskbar">
		<div class="mark"><a href="/data" aria-label="Afterclose"><Logo /></a></div>
		<div class="scope">
			<span class="selw">
				<svg class="scico" viewBox="0 0 24 24" aria-hidden="true">
					<circle cx="12" cy="8" r="5"></circle>
					<path d="M20 21a8 8 0 0 0-16 0"></path>
				</svg>
				<select aria-label="Account" value={account.sel}
					onchange={(e) => pick(e.currentTarget.value)}>
					<option value="all">All (consolidated)</option>
					{#each account.families as f (f.id)}
						<optgroup label={mask(f.label)}>
							<option value={f.id}>{mask(f.label)} (family)</option>
							{#each f.members as a (a)}
								<option value={a}>{acctLabel(a)}</option>
							{/each}
						</optgroup>
					{/each}
					{#each looseAccounts as a (a)}
						<option value={a}>{acctLabel(a)}</option>
					{/each}
				</select>
			</span>
			{#if desk.period}
				<PeriodPicker months={desk.period.months} daily={desk.period.daily}
					period={desk.period.period} loaded={desk.period.loaded}
					pending={desk.period.pending} onpick={desk.period.onpick} />
			{/if}
			<a class="dlink" data-v="data" href="/data" title="Data"
				aria-current={cur.tab === 'data' ? 'page' : undefined} onclick={closeMenu}>
				<span class="dtile"><Icon name="data" /></span>
				<span class="dname">Data</span>
			</a>
		</div>
		<span class="vsep" aria-hidden="true"></span>
		<div class="tools">
			<Controls />
		</div>
	</header>

	<div class="gwrap">
		<div class="ldeck" data-v={cur.v}>
			<button type="button" class="ltrig" aria-expanded={menuOpen} aria-controls="nav-menu"
				title="Open navigation" onclick={() => (menuOpen = !menuOpen)}>
				<span class="lword">{cur.full}</span>
				<span class="lchev" aria-hidden="true">
					<svg class="lche" viewBox="0 0 16 16" fill="none" stroke="currentColor"
						stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
						<path d="m4 6 4 4 4-4"></path>
					</svg>
				</span>
			</button>
			<nav class="lsecs" aria-label="Sections on this page">
				{#each deckSecs as s, i (s.slug)}
					<a class="lsec" class:on={activeSec === s.slug}
						href={`${deckBase}#${s.slug}`}
						aria-current={activeSec === s.slug ? 'true' : undefined} onclick={closeMenu}>
						<span class="lnum">{i + 1}</span>
						<span class="llab">{s.title}</span>
					</a>
				{/each}
			</nav>
		</div>
		<nav class="gboard" class:open={menuOpen} id="nav-menu" aria-label="Navigation">
			<div class="gbin">
				<div class="ggrid">
					{#each navViews as x, i (x.v)}
						{@const cards = boardCards(x.v)}
						<div class="ggrp" class:on={cur.tab === x.tab} data-v={x.v}>
							<a class="ggh" href={navHref(x)} title={x.full}
								aria-current={cur.tab === x.tab ? 'true' : undefined} onclick={closeMenu}>
								<span class="gn">{String(i + 1).padStart(2, '0')}</span>
								<span class="ggl" aria-hidden="true"><Icon name={x.v} /></span>
								<span class="gl">{x.full}</span>
								<span class="gc">{cards.total}</span>
							</a>
							<div class="gsigs">
								{#each cards.sigs as c (c.title)}
									<a class="gsig" href={`${navHref(x)}#${c.slug}`} title={c.title}
										onclick={closeMenu}>
										<span class="gmk" aria-hidden="true"><Icon name={c.mark} /></span>
										<span class="gsl">{c.title}</span>
									</a>
								{/each}
							</div>
							{#if cards.rest.length}
								<div class="gsub">
									{#each cards.rest as c (c.title)}
										<a href={`${navHref(x)}#${c.slug}`} title={c.title}
											onclick={closeMenu}>{c.title}</a>
									{/each}
								</div>
							{/if}
						</div>
					{/each}
				</div>
			</div>
		</nav>
	</div>
	<div class="gscrim" class:open={menuOpen} aria-hidden="true" onclick={closeMenu}></div>
	<main bind:this={mainEl} data-v={viewOf(here)?.v || undefined}>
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
	/* .shell/.deskbar/.mark/.ldeck hues come from app.css (design tokens). */
	.mark a {
		color: var(--text-1);
		text-decoration: none;
	}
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
