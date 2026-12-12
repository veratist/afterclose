<script>
	import { jget, jbody } from '$lib/api.js';
import { mask } from '$lib/privacy.svelte.js';

	// Server-side ruling: entity PortfolioAnalyst reports name the entity,
	// never an account id, so the owner picks which account carries them.
	// Saving re-stamps and re-parses existing entity PA jobs server-side.
	let accounts = $state([]);
	let value = $state('');
	let saved = $state(false);
	$effect(() => {
		jget('/api/settings')
			.then((s) => (value = s.consolidated ?? ''))
			.catch(() => {});
		jget('/api/accounts')
			.then((d) => (accounts = d.accounts ?? []))
			.catch(() => {});
	});
	async function commit(e) {
		const v = e.currentTarget.value;
		try {
			await jbody('/api/settings', 'POST', { consolidated: v });
			value = v;
			saved = true;
			setTimeout(() => (saved = false), 1500);
		} catch (err) {
			console.error(err);
		}
	}
</script>

<div class="consol">
	<label>consolidated account
		<span class="selw">
			<select value={value} onchange={commit}>
				<option value="">all (default)</option>
				{#each accounts as a (a)}
					<option value={a}>{mask(a)}</option>
				{/each}
			</select>
		</span>
	</label>
	<span class="tick{saved ? ' on' : ''}" aria-live="polite">✓ Saved</span>
</div>
<p class="sub">PortfolioAnalyst entity reports are stamped to this account and their charts land there. Applies to existing imports too.</p>

<style>
	.consol {
		display: flex;
		flex-wrap: wrap;
		gap: 14px;
		align-items: end;
		margin-top: 14px;
		padding-top: 14px;
		border-top: 1px solid var(--edge);
	}
	label {
		display: grid;
		gap: 4px;
		font-size: 0.8rem;
		color: var(--text-2);
	}
	.selw select {
		min-width: 12em;
	}
	.tick {
		font-size: 0.8rem;
		color: var(--ok);
		opacity: 0;
	}
	.tick.on {
		opacity: 1;
	}
	p.sub {
		margin-top: 8px;
	}
</style>
