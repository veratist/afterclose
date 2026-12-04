<script>
	import { cell, label } from '$lib/fmt.js';

	// rows: array of plain objects (or scalars under `key`); cols:
	// optional [{k, label, right?, bar?}] — default = keys of first row.
	// bar:true draws the value as a .bar normalized to the column max.
	let { rows = [], cols = null, max = 40 } = $props();

	let columns = $derived(
		cols ??
			(Array.isArray(rows) && rows.length && typeof rows[0] === 'object'
				? Object.keys(rows[0]).map((k) => ({ k, label: label(k) }))
				: [])
	);
	let shown = $derived(Array.isArray(rows) ? rows.slice(0, max) : []);
	let maxes = $derived.by(() => {
		const m = {};
		for (const c of columns)
			if (c.bar) m[c.k] = Math.max(0, ...shown.map((r) => Number(r[c.k]) || 0));
		return m;
	});
</script>

{#if !shown.length}
	<div class="sub">no data in this statement set</div>
{:else}
	<table>
		<thead>
			<tr>
				{#each columns as c}
					<th class={c.right === false ? '' : 'r'}>{c.label ?? label(c.k)}</th>
				{/each}
			</tr>
		</thead>
		<tbody>
			{#each shown as row}
				<tr>
					{#each columns as c}
						<td class={c.right === false ? '' : 'r'}>
							{#if c.bar}
								<span class="barwrap" title={cell(row[c.k])}
									><span class="bar" style="width:{maxes[c.k]
										? (100 * (Number(row[c.k]) || 0)) / maxes[c.k]
										: 0}%"></span></span
								>
							{:else}
								{cell(row[c.k])}
							{/if}
						</td>
					{/each}
				</tr>
			{/each}
		</tbody>
	</table>
	{#if Array.isArray(rows) && rows.length > max}<div class="sub">first {max} of {rows.length}</div>{/if}
{/if}
