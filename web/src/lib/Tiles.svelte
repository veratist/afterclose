<script>
	// Label/value pairs as raised tiles: null values drop, values format
	// through cell() by field key. empty prints inside the grid when
	// every pair dropped.
	import { cell } from '$lib/fmt.js';
	let { pairs = [], klass = 'g4', style = null, empty = '' } = $props();
</script>

<div class="grid {klass}" {style}>
	{#each pairs.filter((p) => p[2] != null) as [lab, k, v]}
		<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
	{:else}
		<div class="sub">{empty}</div>
	{/each}
</div>
