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
	import { account, selectAccount, refreshAccount, accountLabel } from '$lib/account.svelte.js';
	import { mask } from '$lib/privacy.svelte.js';
	import { backfill, watchBackfill } from '$lib/backfill.svelte.js';

	// The rail's rainbow: every destination owns a
	// hue via [data-v] (tables in app.css); links, not buttons.
	let { children } = $props();

	// Account list and coverage refresh on mount; mutations and backfill
	// swaps call refreshAccount explicitly instead of every navigation.
	$effect(() => {
		refreshAccount();
	});

	// Background re-parse (statementkit re-pin): poll its status; the rail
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

	// Draggable rail width (vertical mode only; top mode overrides the grid).
	// The saved px is pre-applied to --rail-w by the boot script in app.html.
	const RAIL_MIN = 180, RAIL_MAX = 480, RAIL_DEF = 236, RAIL_KEY = 'afterclose.railw';
	let railW = $state(RAIL_DEF);
	let dragging = $state(false);

	$effect(() => {
		railW = parseFloat(getComputedStyle(document.documentElement)
			.getPropertyValue('--rail-w')) || RAIL_DEF;
	});

	function setRail(px, save) {
		railW = Math.round(Math.min(RAIL_MAX, Math.max(RAIL_MIN, px)));
		document.documentElement.style.setProperty('--rail-w', railW + 'px');
		if (save) localStorage.setItem(RAIL_KEY, railW);
	}

	function grab(e) {
		e.preventDefault();
		dragging = true;
		document.body.style.userSelect = 'none';
		const move = (ev) => setRail(ev.clientX);
		const up = (ev) => {
			setRail(ev.clientX, true);
			dragging = false;
			document.body.style.userSelect = '';
			removeEventListener('pointermove', move);
			removeEventListener('pointerup', up);
		};
		addEventListener('pointermove', move);
		addEventListener('pointerup', up);
	}

	function nudge(e) {
		if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
		e.preventDefault();
		setRail(railW + (e.key === 'ArrowLeft' ? -16 : 16), true);
	}

	// Double-click restores the design default and forgets the saved width.
	function reset() {
		localStorage.removeItem(RAIL_KEY);
		document.documentElement.style.removeProperty('--rail-w');
		railW = RAIL_DEF;
	}
</script>

<div class="shell">
	<header class="deskbar">
		<div class="mark"><a href="/data"><Logo/></a></div>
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
					pending={desk.period.pending} onpick={desk.period.onpick}/>
			{/if}
		</div>
		<span class="vsep" aria-hidden="true"></span>
		<div class="tools">
			<Controls/>
		</div>
	</header>
	<aside class="rail">
		<nav class="nav">
			{#each views as x (x.v)}
				<a data-v={x.v} href={navHref(x)} title={x.short ? x.full : undefined}
					aria-current={here === x.tab ? 'true' : undefined}>
					<Icon name={x.v}/>
					{#if x.short}
						<span class="lb lb-full">{x.full}</span><span class="lb lb-short">{x.short}</span>
					{:else}
						{x.full}
					{/if}
				</a>
			{/each}
		</nav>
		{#if backfill.running}
		<div class="reparse" role="status">
			Re-parsing <b>{backfill.done}</b> of {backfill.total}<br />
			statementkit {backfill.version}
			<span class="bar" aria-hidden="true"><i style="width:{bfPct}%"></i></span>
		</div>
		{/if}
		<div class="cov">
			{#if account.cov}
				<b>{account.cov.files}</b> file{account.cov.files === 1 ? '' : 's'} read<br />
				<b>{account.cov.accounts}</b> account{account.cov.accounts === 1 ? '' : 's'}
				{#if account.cov.through}<br />through <b>{account.cov.through}</b>{/if}
			{:else}
				<div class="skel"></div>
				<div class="skel narrow"></div>
			{/if}
		</div>
		<div class="railgrip" class:drag={dragging} role="separator" aria-orientation="vertical"
			aria-label="Resize navigation" tabindex="0"
			aria-valuenow={railW} aria-valuemin={RAIL_MIN} aria-valuemax={RAIL_MAX}
			onpointerdown={grab} onkeydown={nudge} ondblclick={reset}></div>
	</aside>
	<main data-v={viewOf(here)?.v || undefined}>
		<h1 class="vh">{viewOf(here)?.full || 'Afterclose'}</h1>
		{@render children()}
	</main>
</div>

<style>
	/* .shell/.rail/.mark/.nav hues come from app.css (design tokens). */
	.mark a {
		color: var(--text-1);
		text-decoration: none;
	}
	/* Coverage-line placeholder before the first read: two lines of .cov text height. */
	.cov .skel {
		height: 11px;
		margin: 7px 0;
	}
	.cov .skel.narrow {
		width: 70%;
	}
	/* Re-parse band: same foot-block voice as .cov, pinned above it. */
	.reparse {
		padding: 12px 20px 14px;
		border-top: 1px solid var(--edge);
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
