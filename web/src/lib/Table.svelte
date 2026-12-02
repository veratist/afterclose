<script>
	import { cell } from '$lib/fmt.js';

	// rows: array of plain objects (or scalars under `key`); cols:
	// optional [{k, label, right?}] — default = keys of first row.
	let { rows = [], cols = null, max = 40 } = $props();

	let columns = $derived(
		cols ??
			(Array.isArray(rows) && rows.length && typeof rows[0] === 'object'
				? Object.keys(rows[0]).map((k) => ({ k, label: k }))
				: [])
	);
	let shown = $derived(Array.isArray(rows) ? rows.slice(0, max) : []);
</script>

{#if !shown.length}
	<div class="sub">no data in this statement set</div>
{:else}
	<table>
		<thead>
			<tr>
				{#each columns as c}
					<th class={c.right === false ? '' : 'r'}>{c.label ?? c.k}</th>
				{/each}
			</tr>
		</thead>
		<tbody>
			{#each shown as row}
				<tr>
					{#each columns as c}
						<td class={c.right === false ? '' : 'r'}>{cell(row[c.k])}</td>
					{/each}
				</tr>
			{/each}
		</tbody>
	</table>
	{#if Array.isArray(rows) && rows.length > max}<div class="sub">first {max} of {rows.length}</div>{/if}
{/if}
