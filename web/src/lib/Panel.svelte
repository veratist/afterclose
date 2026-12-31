<script>
	// notes renders statementkit's own notes list under the card body.
	// 'panel-head' is the head-search contract: a descendant Table (the
	// one with search on) registers onq and prints its count into count;
	// the field activates whenever onq is set.
	import { setContext } from 'svelte';
	import { slugTitle } from './nav.js';
	// tag: optional snippet printed right after the card title (a legend).
// sub: window-coverage caption line rendered above the card body.
// anchor: stable panel id when the title carries live values (dates, benchmark).
let { title, anchor = '', src = '', lead = false, tile = false, klass = '', notes = [], tag = null, sub = '', children } = $props();
	const head = $state({ q: '', count: '', onq: null });
	setContext('panel-head', head);
</script>

<section id={anchor || slugTitle(title)} class="panel{tile ? ' tile' : ''}{lead ? ' lead' : ''}{klass ? ' ' + klass : ''}">
	<div class="shead">
		<h2>{title}</h2>
		{#if tag}{@render tag()}{/if}
		{#if src}<span class="src">{src}</span>{/if}
		{#if head.onq}
			<span class="hfind{head.q ? ' on' : ''}">
				<svg class="mag" viewBox="0 0 16 16" aria-hidden="true"
					><circle cx="7" cy="7" r="4.2" /><path d="m10.2 10.2 3.6 3.6" /></svg
				>
				<input
					type="search"
					placeholder="search"
					aria-label={`Search ${title} rows`}
					value={head.q}
					oninput={(e) => head.onq(e.currentTarget.value)}
				/>
				{#if head.q}<button class="hclr" aria-label="Clear search" onclick={() => head.onq('')}>×</button>{/if}
			</span>
		{/if}
		{#if head.count}<span class="hcount">{head.count}</span>{/if}
	</div>
	{#if sub}<div class="sub">{sub}</div>{/if}
	{@render children()}
	{#if notes.length}
		<ul class="notes">
			{#each notes as n}<li>{n}</li>{/each}
		</ul>
	{/if}
</section>
