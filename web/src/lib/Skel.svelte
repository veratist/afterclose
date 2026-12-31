<script>
	// Shimmer line stack reserving vertical space while data loads.
	// The .skel visual recipe is global (app.css), shared with the colophon
	// coverage line; sizes here are layout-local.
	let { rows = 4, big = false, tiles = false } = $props();
	// Uneven widths read as text; equal widths read as a progress bar.
	const W = ['62%', '88%', '74%', '95%', '58%', '81%', '68%', '90%'];
</script>

{#if tiles}
	<div class="grid tiles g4">
		{#each [0, 1, 2, 3] as i (i)}
			<div>
				<div class="skel lb"></div>
				<div class="skel lg" style="width:{62 + i * 9}%"></div>
			</div>
		{/each}
	</div>
{:else}
	{#if big}<div class="skel lg" style="width:46%"></div>{/if}
	{#each Array(rows) as _, i (i)}
		<div class="skel ln" style="width:{W[i % W.length]}"></div>
	{/each}
{/if}

<style>
	.ln {
		height: 12px;
		margin-top: 10px;
	}
	.lg {
		height: 26px;
		margin-top: 2px;
	}
	.lb {
		width: 44%;
		height: 10px;
		margin-bottom: 8px;
	}
</style>
