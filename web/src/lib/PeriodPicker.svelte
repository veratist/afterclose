<script>
	// The report-period select shared by the account and job pages, rendered
	// in the layout's caption bar: All periods / Reports (YTD · MTD · Day) /
	// Months by year / Years. loaded shows the select; pending shows the
	// placeholder skeleton.
	let { months = [], daily = false, period = '', loaded = false, pending = false, onpick } = $props();

	const monthGroups = $derived(
		[...new Set(months.map((m) => m.slice(0, 4)))].map((y) => [
			y,
			months.filter((m) => m.startsWith(y))
		])
	);
	const monName = (m) => 'Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec'.split(' ')[m.slice(5, 7) - 1];
</script>

<span class="selw">
	{#if loaded}
		<svg class="scico" viewBox="0 0 24 24" aria-hidden="true">
			<path d="M8 2v4"></path>
			<path d="M16 2v4"></path>
			<rect width="18" height="18" x="3" y="4" rx="2"></rect>
			<path d="M3 10h18"></path>
		</svg>
		<select aria-label="Report period" value={period} onchange={(e) => onpick(e.currentTarget.value)}>
			<option value="">All periods</option>
			<optgroup label="Reports">
				<option value="ytd">YTD</option>
				<option value="mtd">MTD</option>
				{#if daily}<option value="day">Day</option>{/if}
			</optgroup>
			{#each monthGroups as [yr, ms] (yr)}
				<optgroup label={'Months · ' + yr}>
					{#each ms as m (m)}<option value={m}>{monName(m)}</option>{/each}
				</optgroup>
			{/each}
			{#if monthGroups.length}
				<optgroup label="Years">
					{#each monthGroups as [yr] (yr)}<option value={yr}>{yr}</option>{/each}
				</optgroup>
			{/if}
		</select>
	{:else if pending}
		<span class="skel selp" aria-hidden="true"></span>
	{/if}
</span>
