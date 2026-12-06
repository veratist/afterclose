<script>
	// notes renders statementkit's own notes list under the card body
	// (the mockup's ul.notes provenance lines).
	let { title, src = '', lead = false, tile = false, klass = '', notes = [], children } = $props();
</script>

<section class="panel{tile ? ' tile' : ''}{lead ? ' lead' : ''}{klass ? ' ' + klass : ''}">
	<div class="shead">
		<h2>{title}</h2>
		{#if src}<span class="src">{src}</span>{/if}
	</div>
	{@render children()}
	{#if notes.length}
		<ul class="notes">
			{#each notes as n}<li>{n}</li>{/each}
		</ul>
	{/if}
</section>
