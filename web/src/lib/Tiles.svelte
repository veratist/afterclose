<script>
	// Label/value pairs as raised tiles: null values drop, values format
	// through cell() by field key. The unit seal rides the label, Fig the
	// figure kind. pairs: [label, key, value, mode?]. empty prints inside
	// the grid when every pair dropped.
	import { sealOf } from '$lib/fmt.js';
	import Fig from '$lib/Fig.svelte';
	import Seal from '$lib/Seal.svelte';
	let { pairs = [], klass = 'g4', style = null, empty = '' } = $props();
</script>

<div class="grid tiles {klass}" {style}>
	{#each pairs.filter((p) => p[2] != null) as [lab, k, v, mode]}
		<div>
			<span class="sub">{#if sealOf(k, v)}<Seal kind={sealOf(k, v)} />{/if}{lab}</span>
			<Fig {v} {k} {mode} />
		</div>
	{:else}
		<div class="sub">{empty}</div>
	{/each}
</div>
