<script>
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import Icon from './Icon.svelte';
	import Logo from './Logo.svelte';
	import Controls from './Controls.svelte';
	import PeriodPicker from './PeriodPicker.svelte';
	import { captionbar } from './captionbar.svelte.js';
	import { account, selectAccount, accountLabel } from './account.svelte.js';
	import { mask } from './privacy.svelte.js';
	import { update } from './update.svelte.js';

	let { tab, here, period } = $props();

	const famMembers = $derived(new Set(account.families.flatMap((f) => f.members)));
	const looseAccounts = $derived(account.known.filter((a) => !famMembers.has(a)));

	function acctLabel(id) {
		const name = accountLabel(id);
		return name ? `${mask(name)} · ${mask(id)}` : mask(id);
	}

	// Picking an account re-enters the current view so it resolves that
	// account's newest import (job pages have no account-specific URL).
	function pick(id) {
		selectAccount(id);
		if (page.url.pathname.startsWith('/jobs/'))
			goto(`/view/${here}${period ? '?period=' + period : ''}`);
	}
</script>

<header class="captionbar">
	<div class="mark"><a href="/data" aria-label="Afterclose"><Logo /></a></div>
	<div class="scope">
		<span class="selw">
			<svg class="scico" viewBox="0 0 24 24" aria-hidden="true">
				<circle cx="12" cy="8" r="5"></circle>
				<path d="M20 21a8 8 0 0 0-16 0"></path>
			</svg>
			<select aria-label="Account" value={account.sel}
				onchange={(e) => pick(e.currentTarget.value)}>
				<option value="all">All (consolidated)</option>
				{#each account.families as f (f.id)}
					<optgroup label={mask(f.label)}>
						<option value={f.id}>{mask(f.label)} (family)</option>
						{#each f.members as a (a)}
							<option value={a}>{acctLabel(a)}</option>
						{/each}
					</optgroup>
				{/each}
				{#each looseAccounts as a (a)}
					<option value={a}>{acctLabel(a)}</option>
				{/each}
			</select>
		</span>
		{#if captionbar.period}
			<PeriodPicker months={captionbar.period.months} daily={captionbar.period.daily}
				period={captionbar.period.period} loaded={captionbar.period.loaded}
				pending={captionbar.period.pending} onpick={captionbar.period.onpick} />
		{/if}
		<a class="dlink" data-v="data" href="/data" title="Data"
			aria-current={tab === 'data' ? 'page' : undefined}>
			<span class="dtile"><Icon name="data" /></span>
			<span class="dname">Data</span>
		</a>
		<a class="dlink" data-v="data" href="/settings" title="Settings"
			aria-current={tab === 'settings' ? 'page' : undefined}>
			<span class="dtile"><Icon name="settings" /></span>
			<span class="dname">Settings</span>
			{#if update.available}<span class="dot" title="Update available" aria-label="Update available"></span>{/if}
		</a>
	</div>
	<span class="vsep" aria-hidden="true"></span>
	<div class="tools">
		<Controls />
	</div>
</header>

<style>
	.mark a {
		color: var(--text-1);
		text-decoration: none;
	}
	.dot {
		width: 7px;
		height: 7px;
		border-radius: 50%;
		background: var(--accent);
		flex: none;
	}
</style>
