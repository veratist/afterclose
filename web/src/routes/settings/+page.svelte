<script>
	import Panel from '$lib/Panel.svelte';
	import { update, checkUpdate, applyUpdate, setAuto } from '$lib/update.svelte.js';
	import { human } from '$lib/fmt.js';

	let checking = $state(false);
	const dev = $derived(!/^\d+\.\d+\.\d+$/.test(update.current));
	const busy = $derived(update.state === 'downloading' || update.state === 'restarting');

	async function check() {
		checking = true;
		await checkUpdate();
		checking = false;
	}

	function toggleAuto(e) {
		setAuto(e.currentTarget.checked);
	}
</script>

{#if update.error}<p class="err">{update.error}</p>{/if}

<Panel title="Updates" src="checked once a day">
	<div class="upd">
		<dl class="facts">
			<div><dt>Current version</dt><dd>{update.current || '—'}</dd></div>
			<div><dt>Latest release</dt><dd>{update.latest || '—'}</dd></div>
			<div><dt>Last checked</dt><dd>{update.last_check ? human(update.last_check) : 'never'}</dd></div>
		</dl>

		{#if dev}
			<p class="sub">Development builds do not update themselves.</p>
		{:else}
			<label class="auto">
				<input type="checkbox" checked={update.auto} disabled={busy} onchange={toggleAuto} />
				<span>Install updates automatically</span>
			</label>
			<p class="sub">
				On: afterclose checks once a day, installs a newer release and restarts onto it.
				Off: it still checks, but only tells you here.
			</p>
			<div class="acts">
				<button class="ctl" onclick={check} disabled={busy || checking}>
					{checking ? 'Checking…' : 'Check now'}
				</button>
				{#if update.available}
					<button class="ctl primary" onclick={applyUpdate} disabled={busy}>
						{busy ? 'Installing…' : `Update to ${update.latest}`}
					</button>
				{/if}
			</div>
			{#if update.state === 'downloading'}
				<p class="sub" role="status">Downloading {update.latest}…</p>
			{:else if update.state === 'restarting'}
				<p class="sub" role="status">Restarting onto {update.latest}…</p>
			{:else if update.available}
				<p class="sub" role="status">Update {update.latest} is available.</p>
			{:else if update.latest && update.last_check}
				<p class="sub" role="status">Up to date.</p>
			{/if}
		{/if}
	</div>
</Panel>

<style>
	.upd {
		display: grid;
		gap: 14px;
	}
	.facts {
		display: flex;
		flex-wrap: wrap;
		gap: 14px 28px;
		margin: 0;
	}
	.facts div {
		display: grid;
		gap: 3px;
	}
	.facts dt {
		font-size: 0.8rem;
		color: var(--text-2);
	}
	.facts dd {
		margin: 0;
		font-family: var(--fui);
		font-weight: 550;
		font-variant-numeric: tabular-nums;
	}
	.auto {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		cursor: pointer;
	}
	.auto input {
		width: 16px;
		height: 16px;
		accent-color: var(--accent);
		cursor: pointer;
	}
	.auto input[disabled] {
		opacity: 0.45;
		cursor: default;
	}
	.acts {
		display: flex;
		gap: 10px;
		flex-wrap: wrap;
	}
	.sub {
		margin: 0;
	}
</style>
