<script>
	import { cell, label } from '$lib/fmt.js';

	// rows: array of plain objects (or scalars under `key`); cols:
	// optional [{k, label, right?, bar?, sign?}] — default = keys of first row.
	// Values format by column key through fmt.js cell() (money/pct/ratio).
	// bar:true draws an honest diverging bar (fill |v|/max up to half the
	// track, side = sign) with the exact number printed beside it.
	// sign:true prefixes ▲/▼ tinted ok/bad; the number's ink stays text-1.
	// cap:true tightens the scroll box for tall ledger-class cards.
	// foot: optional totals row (values aligned to cols), pinned to the box bottom.
	// The row cap (max) and the box height cap are both opt-in liftable
	// ("Show all") — the page never pans sideways without them.
	let { rows = [], cols = null, max = 40, cap = false, foot = null } = $props();

	let columns = $derived(
		cols ??
			(Array.isArray(rows) && rows.length && typeof rows[0] === 'object'
				? Object.keys(rows[0]).map((k) => ({ k, label: label(k) }))
				: [])
	);
	let showAll = $state(false);
	let shown = $derived(Array.isArray(rows) ? (showAll ? rows : rows.slice(0, max)) : []);
	let maxes = $derived.by(() => {
		const m = {};
		for (const c of columns)
			if (c.bar) m[c.k] = Math.max(0, ...shown.map((r) => Math.abs(Number(r[c.k]) || 0)));
		return m;
	});

	// The pinned first column only earns its cast seam when there is
	// something scrolling under it.
	let box = $state(null);
	let hscroll = $state(false);
	$effect(() => {
		if (!box) return;
		const check = () => (hscroll = box.scrollWidth > box.clientWidth + 1);
		check();
		const ro = new ResizeObserver(check);
		ro.observe(box);
		return () => ro.disconnect();
	});

	const cls = (c) => (c.right === false ? '' : 'r');
	const num = (v) => Number(v) || 0;
</script>

{#if !shown.length}
	<div class="sub">no data in this statement set</div>
{:else}
	<div class="tbody{cap ? ' cap' : ''}{showAll ? ' all' : ''}{hscroll ? ' x' : ''}" bind:this={box}>
		<table>
			<thead>
				<tr>
					{#each columns as c}
						<th class={cls(c)}>{c.label ?? label(c.k)}</th>
					{/each}
				</tr>
			</thead>
			<tbody>
				{#each shown as row}
					<tr>
						{#each columns as c}
							<td class={cls(c)}>
								{#if c.bar}
									{@const v = num(row[c.k])}
									<span
										class="dv"
										title="share of NAV"
										role="img"
										aria-label="{v} of max {maxes[c.k]}"
									><span
											class="dvfill {v < 0 ? 'neg' : 'pos'}"
											style="width:{maxes[c.k] ? (50 * Math.abs(v)) / maxes[c.k] : 0}%"></span></span
									><span>{cell(v, c.k)}</span>
								{:else if c.sign}
									{@const v = num(row[c.k])}
									<!-- mark follows the DISPLAYED number: -0.001 prints 0.00 and gets no mark -->
									{@const d = cell(row[c.k], c.k)}
									{#if parseFloat(d.replace(/,/g, '').replace(/%$/, ''))}<span
											class="sg {v < 0 ? 'bad' : 'ok'}"
										>{v < 0 ? '▼' : '▲'}</span>
									{/if}
									{d}
								{:else}
									{cell(row[c.k], c.k)}
								{/if}
							</td>
						{/each}
					</tr>
				{/each}
			</tbody>
			{#if foot}
				<tfoot>
					<tr>
						{#each columns as c, i}<td class={cls(c)}>{cell(foot[i], c.k)}</td>{/each}
					</tr>
				</tfoot>
			{/if}
		</table>
	</div>
	<div class="rowbar">
		<span class="sub"
			>{rows.length} row{rows.length === 1 ? '' : 's'}{!showAll && rows.length > max
				? ` · first ${max}`
				: ''}</span
		>
		{#if rows.length > max}
			<button class="ctl" onclick={() => (showAll = !showAll)}>
				{showAll ? `cap at ${max}` : 'show all'}
			</button>
		{/if}
	</div>
{/if}
