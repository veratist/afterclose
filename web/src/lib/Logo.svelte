<!-- "Afterclose" wordmark: art lives in logo.svg, inlined at build via ?raw so
     its fill=currentColor still themes with the rail token --text-1.
     {@html} content carries no scope hash, hence the :global(svg) sizing. -->
<script>
	import art from './logo.svg?raw';
</script>

<span class="wrap">{@html art}</span>

<style>
	/* rem height so the large-type (data-scale) toggle scales it like text. */
	.wrap :global(svg){ display:block; height:1.625rem; width:auto; }
</style>
