<script>
	import { jget, jsend, say } from '$lib/api.js';
	import { human } from '$lib/fmt.js';
	import { selectAccount } from '$lib/account.svelte.js';
	import Upload from '$lib/Upload.svelte';
	import Panel from '$lib/Panel.svelte';
	import Settings from '$lib/Settings.svelte';
	import Title from '$lib/Title.svelte';

	let jobs = $state([]);
	let err = $state('');

	$effect(() => reload());
	async function reload() {
		try {
			jobs = (await jget('/api/jobs')).jobs ?? [];
			err = '';
		} catch (e) {
			console.error(e);
			err = say(e);
		}
	}

	let accounts = $derived(
		[...new Set(jobs.map((j) => j.account_id))].map((id) => ({
			id,
			jobs: jobs.filter((j) => j.account_id === id).length
		}))
	);

	// Undo-first delete: the row drops at once and the DELETE only fires
	// when the 8s toast drains; Undo aborts the plan and refetches.
	const DRAIN_MS = 8000;
	let pending = $state(null); // {id, account_id, file_count, timer}

	function del(j) {
		clearTimeout(pending?.timer);
		jobs = jobs.filter((x) => x.id !== j.id);
		const timer = setTimeout(finish, DRAIN_MS);
		pending = { ...j, timer };
	}

	async function finish() {
		const { id } = pending;
		pending = null;
		try {
			await jsend(`/api/jobs/${id}`, 'DELETE');
		} catch (e) {
			console.error(e);
			err = say(e);
		}
		reload();
	}

	function undo() {
		clearTimeout(pending?.timer);
		pending = null;
		reload();
	}
</script>

<svelte:window on:keydown={(e) => pending && e.key === 'Enter' && undo()} />

<Title v="data" label="Data"/>
<p class="sub">Upload IBKR activity-statement CSVs; statementkit parses them locally and every analysis tab reads from the latest import.</p>
{#if err}<p class="err">{err}</p>{/if}

<div class="cols">
	<div class="col">
		<Panel title="New import" src="one account family per import">
			<Upload first={!jobs.length} />
		</Panel>
	</div>
	<div class="col">
		<Panel title="Accounts" src="parsed from statement files">
			{#if !accounts.length}
				<div class="sub">no statements yet</div>
			{:else}
				<table>
					<thead><tr><th>Account</th><th class="r">Jobs</th></tr></thead>
					<tbody>
						{#each accounts as a}
							<tr><td><a href="/view/summary" onclick={() => selectAccount(a.id)}>{a.id}</a></td><td class="r">{a.jobs}</td></tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</Panel>
		<Panel title="Imports" src="one parsing session each">
			{#if !jobs.length}
				<div class="sub">nothing parsed yet — drop CSVs on the left</div>
			{:else}
				<table>
					<thead><tr><th>ID</th><th>Account</th><th class="r">Files</th><th>Created</th><th></th></tr></thead>
					<tbody>
						{#each jobs as j}
							<tr>
								<td><a href="/jobs/{j.id}">{j.id}</a></td>
								<td>{j.account_id}</td>
								<td class="r">{j.file_count}</td>
								<td>{human(j.created_at)}</td>
								<td>
									<button
										class="danger"
										aria-label="Delete import {j.id} — {j.account_id}, {j.file_count} files"
										onclick={() => del(j)}>Delete</button
									>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</Panel>
		<Panel title="Analysis settings" src="applied to every import">
			<Settings />
		</Panel>
	</div>
</div>

{#if pending}
	<div class="toast" role="status">
		<span>Import #{pending.id} deleted.</span>
		<button class="undo" onclick={undo}>Undo</button>
		<span class="drain" style="animation-duration:{DRAIN_MS}ms"></span>
	</div>
{/if}

<style>
	.cols {
		display: grid;
		grid-template-columns: minmax(340px, 460px) 1fr;
		gap: 18px;
		align-items: start;
		margin-top: 16px;
	}
	.cols > :global(*) {
		min-width: 0;
	}
	.err {
		color: var(--bad);
	}
	.danger {
		height: var(--ctl-h);
		border: 0;
		border-radius: 8px;
		padding: 0 14px;
		cursor: pointer;
		font: inherit;
		font-size: 0.84rem;
		font-weight: 600;
		color: var(--bg);
		background-color: var(--bad);
	}
	.toast {
		position: fixed;
		left: 50%;
		bottom: 22px;
		transform: translateX(-50%);
		z-index: 9;
		display: flex;
		align-items: center;
		gap: 14px;
		background-color: var(--panel);
		border: 1px solid var(--edge);
		border-radius: 10px;
		padding: 12px 16px;
		box-shadow: 0 10px 30px -10px var(--cast);
		overflow: hidden;
	}
	.toast .undo {
		height: var(--ctl-h);
		border: 0;
		border-radius: 8px;
		padding: 0 14px;
		cursor: pointer;
		font: inherit;
		font-weight: 650;
		color: var(--bg);
		background-color: var(--accent);
	}
	.toast .drain {
		position: absolute;
		left: 0;
		bottom: 0;
		height: 3px;
		background-color: var(--bad);
		animation: drain linear forwards;
	}
	@keyframes drain {
		from {
			width: 100%;
		}
		to {
			width: 0;
		}
	}
	@media (max-width: 900px) {
		.cols {
			grid-template-columns: 1fr;
		}
	}
</style>
