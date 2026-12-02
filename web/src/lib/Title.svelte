<script>
	// Page caption in the mockup's .top style: glyph + name in the hue of the
	// matching nav item (shared [data-v] hue table in app.css).
	import Icon from '$lib/Icon.svelte';

	let { v, label, children } = $props();
</script>

<header class="top">
	<h1 data-v={v}><Icon name={v}/><span>{label}</span></h1>
	{#if children}<div class="tools">{@render children()}</div>{/if}
</header>
