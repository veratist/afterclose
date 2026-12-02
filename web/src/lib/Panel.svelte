<script>
	let { title, src = '', lead = false, tile = false, children } = $props();
</script>

<section class="panel{tile ? ' tile' : ''}{lead ? ' lead' : ''}">
	<div class="shead">
		<h2>{title}</h2>
		{#if src}<span class="src">{src}</span>{/if}
	</div>
	{@render children()}
</section>
