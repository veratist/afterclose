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
