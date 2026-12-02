<script>
	// Page caption in the mockup's .top style: glyph + name in the hue of the
	// matching nav item (shared [data-v] hue table in app.css).
	import Icon from '$lib/Icon.svelte';
	import Controls from '$lib/Controls.svelte';

	let { v, label, children } = $props();
</script>

<header class="top">
	<h1 data-v={v}><Icon name={v}/><span>{label}</span></h1>
	<div class="tools">
		{#if children}{@render children()}{/if}
		<Controls />
	</div>
</header>
