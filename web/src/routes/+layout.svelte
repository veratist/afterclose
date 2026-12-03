<script>
	import '../app.css';
	import { page } from '$app/state';
	import Icon from '$lib/Icon.svelte';
	import Logo from '$lib/Logo.svelte';
	import { views } from '$lib/views.js';

	// Rail shell mirrors the mockup's rainbow rail: every destination owns a
	// hue via [data-v] (tables in app.css); links, not buttons.
	let { children } = $props();

	// Route key the URL belongs to; job reports map through their ?tab= param.
	let here = $derived.by(() => {
		const p = page.url.pathname;
		if (p === '/data') return 'data';
		if (p.startsWith('/jobs/')) return page.url.searchParams.get('tab') || 'summary';
		const m = /^\/view\/([\w-]+)(?:\/|$)/.exec(p);
		return m ? m[1] : '';
	});

	// Draggable rail width (vertical mode only; top mode overrides the grid).
	// The saved px is pre-applied to --rail-w by the boot script in app.html.
	const RAIL_MIN = 180, RAIL_MAX = 480, RAIL_DEF = 236, RAIL_KEY = 'tapehouse.railw';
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
	<aside class="rail">
		<div class="mark"><a href="/data"><Logo/></a></div>
		<nav class="nav">
			{#each views as x (x.v)}
				<a data-v={x.v} href={x.href} title={x.short ? x.full : undefined}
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
		<div class="railfoot">
			<span class="sub">IBKR CSV → reports, locally</span>
		</div>
		<div class="railgrip" class:drag={dragging} role="separator" aria-orientation="vertical"
			aria-label="Resize navigation" tabindex="0"
			aria-valuenow={railW} aria-valuemin={RAIL_MIN} aria-valuemax={RAIL_MAX}
			onpointerdown={grab} onkeydown={nudge} ondblclick={reset}></div>
	</aside>
	<main>
		{@render children()}
	</main>
</div>

<style>
	/* .shell/.rail/.mark/.nav hues come from app.css (design tokens). */
	.mark a {
		color: var(--text-1);
		text-decoration: none;
	}
	.railfoot {
		margin-top: auto;
		padding: 14px 20px 18px;
		border-top: 1px solid var(--edge);
		font-size: 0.84rem;
	}
</style>
