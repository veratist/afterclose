<script>
	import { settings, loadSettings, saveSettings } from '$lib/settings.svelte.js';

	// Intent, not keystrokes: number fields reject letters at the input
	// layer (type + bounds), commit is debounced 300ms, and the tick marks
	// one save per pause. Enter never submits — there is no submit.
	$effect(() => loadSettings());

	let saved = $state(false);
	let timer = $state(null);
	function commit() {
		clearTimeout(timer);
		timer = setTimeout(() => {
			saveSettings();
			saved = true;
			timer = setTimeout(() => (saved = false), 1500);
		}, 300);
	}
</script>

<form class="opts" onsubmit={(e) => e.preventDefault()} oninput={commit}>
	<label>risk-free rate<input type="number" step="0.005" min="0" max="1" bind:value={settings.rf} placeholder="0.04" /></label>
	<label>tail confidence<input type="number" step="0.001" min="0.5" max="0.999" bind:value={settings.alpha} placeholder="0.95" /></label>
	<label>tail horizon (days)<input type="number" step="1" min="1" max="365" bind:value={settings.horizon} placeholder="10" /></label>
	<label>ticker filter<input class="wide" type="text" bind:value={settings.tickers} placeholder="blank = all" /></label>
	<label>statement parse
		<select bind:value={settings.acct}>
			<option value="auto">per account</option>
			<option value="all">all (consolidated)</option>
		</select>
	</label>
	<span class="tick{saved ? ' on' : ''}" aria-live="polite">✓ Saved</span>
</form>
<p class="sub">Knobs applied to every import (risk-free rate, tail-risk confidence and horizon, symbol filter). Leave defaults unless you know why.</p>

<style>
	.opts {
		display: flex;
		flex-wrap: wrap;
		gap: 14px;
		align-items: end;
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
	input[type='number'],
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
	.tick {
		font-size: 0.8rem;
		color: var(--ok);
		opacity: 0;
		transition: opacity 0.2s;
		white-space: nowrap;
	}
	.tick.on {
		opacity: 1;
	}
</style>
