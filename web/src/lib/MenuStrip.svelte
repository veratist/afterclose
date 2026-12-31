<script>
	import { page } from '$app/state';
	import Icon from './Icon.svelte';
	import { navViews, boardCards } from './nav.js';

	let { cur, sections } = $props();

	// The period pick rides along on report-tab navigation (Data has no
	// period, so its link stays bare).
	let period = $derived(page.url.searchParams.get('period') || '');
	const navHref = (x) =>
		period && x.href.startsWith('/view/') ? `${x.href}?period=${period}` : x.href;

	let base = $derived(page.url.pathname + page.url.search);
	let hash = $derived(page.url.hash.replace(/^#/, ''));
	let activeSec = $derived(
		sections.some((s) => s.slug === hash) ? hash : (sections[0]?.slug ?? '')
	);

	let menuOpen = $state(false);
	const close = () => (menuOpen = false);
	function outsideClick(e) {
		if (!menuOpen) return;
		const t = e.target;
		if (t instanceof Element && t.closest('.menustrip')) return;
		close();
	}
	$effect(() => {
		page.url.href;
		menuOpen = false;
	});
</script>

<svelte:window on:keydown={(e) => e.key === 'Escape' && close()} onclick={outsideClick} />

<div class="menustrip" data-v={cur.v}>
	<div class="msbar">
		<button type="button" class="mstrig" aria-expanded={menuOpen} aria-controls="nav-menu"
			title="Open navigation" onclick={() => (menuOpen = !menuOpen)}>
			<span class="msview">{cur.full}</span>
			<span class="mschev" aria-hidden="true">
				<svg viewBox="0 0 16 16" fill="none" stroke="currentColor"
					stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
					<path d="m4 6 4 4 4-4"></path>
				</svg>
			</span>
		</button>
		<nav class="mssecs" aria-label="Sections on this page">
			{#each sections as s, i (s.slug)}
				<a class="mssec" class:on={activeSec === s.slug}
					href={`${base}#${s.slug}`}
					aria-current={activeSec === s.slug ? 'true' : undefined} onclick={close}>
					<span class="msnum">{i + 1}</span>
					<span class="mslab">{s.title}</span>
				</a>
			{/each}
		</nav>
	</div>
	<nav class="msmenu" class:open={menuOpen} id="nav-menu" aria-label="Navigation">
		<div class="msbody">
			<div class="mscols">
				{#each navViews as x, i (x.v)}
					{@const cards = boardCards(x.v)}
					<div class="msgrp" class:on={cur.tab === x.tab} data-v={x.v}>
						<a class="msghead" href={navHref(x)} title={x.full}
							aria-current={cur.tab === x.tab ? 'true' : undefined} onclick={close}>
							<span class="msgnum">{String(i + 1).padStart(2, '0')}</span>
							<span class="msgicon" aria-hidden="true"><Icon name={x.v} /></span>
							<span class="msglab">{x.full}</span>
							<span class="mscount">{cards.total}</span>
						</a>
						<div class="mscards">
							{#each cards.sigs as c (c.title)}
								<a class="mscard" href={`${navHref(x)}#${c.slug}`} title={c.title}
									onclick={close}>
									<span class="msmark" aria-hidden="true"><Icon name={c.mark} /></span>
									<span class="mscname">{c.title}</span>
								</a>
							{/each}
						</div>
						{#if cards.rest.length}
							<div class="msmore">
								{#each cards.rest as c (c.title)}
									<a href={`${navHref(x)}#${c.slug}`} title={c.title}
										onclick={close}>{c.title}</a>
								{/each}
							</div>
						{/if}
					</div>
				{/each}
			</div>
		</div>
	</nav>
</div>
<div class="mscrim" class:open={menuOpen} aria-hidden="true" onclick={close}></div>
