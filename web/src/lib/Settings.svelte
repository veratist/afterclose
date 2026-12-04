<script>
	import { settings, loadSettings, saveSettings } from '$lib/settings.svelte.js';

	$effect(() => loadSettings());
</script>

<form class="opts" on:input={saveSettings}>
	<label>risk-free rate<input type="text" bind:value={settings.rf} placeholder="0.04" /></label>
	<label>tail confidence<input type="text" bind:value={settings.alpha} placeholder="0.95" /></label>
	<label>tail horizon (days)<input type="text" bind:value={settings.horizon} placeholder="10" /></label>
	<label>ticker filter<input class="wide" type="text" bind:value={settings.tickers} placeholder="blank = all" /></label>
	<label>statement parse
		<select bind:value={settings.acct}>
			<option value="auto">per account</option>
			<option value="all">all (consolidated)</option>
		</select>
	</label>
</form>
<p class="sub">Knobs applied to every import (risk-free rate, tail-risk confidence and horizon, symbol filter). Leave defaults unless you know why.</p>

<style>
	.opts {
		display: flex;
		flex-wrap: wrap;
		gap: 14px;
	}
	label {
		display: grid;
		gap: 4px;
		font-size: 0.8rem;
		color: var(--text-2);
	}
	select {
		background: var(--inset);
		color: var(--text-1);
		border: 1px solid var(--edge);
		border-radius: 6px;
		padding: 6px 8px;
		font: inherit;
	}
	input[type='text'] {
		width: 9ch;
		background: var(--inset);
		color: var(--text-1);
		border: 1px solid var(--edge);
		border-radius: 6px;
		padding: 6px 8px;
	}
	input.wide {
		width: 24ch;
	}
</style>
