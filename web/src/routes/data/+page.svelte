<script>
	import { jget, jsend, say, dropReport } from '$lib/api.js';
	import { human } from '$lib/fmt.js';
	import { selectAccount } from '$lib/account.svelte.js';
	import Upload from '$lib/Upload.svelte';
	import Panel from '$lib/Panel.svelte';
	import Settings from '$lib/Settings.svelte';
	import FlexSettings from '$lib/FlexSettings.svelte';
	import Skel from '$lib/Skel.svelte';
	import Title from '$lib/Title.svelte';

	let jobs = $state([]);
	let loaded = $state(false);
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
		loaded = true;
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
		dropReport(id);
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
			<Upload first={loaded && !jobs.length} />
		</Panel>
	</div>
	<div class="col">
		<Panel title="Accounts" src="parsed from statement files">
			{#if !loaded}
				<Skel rows={2}/>
			{:else if !accounts.length}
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
			{#if !loaded}
				<Skel rows={3}/>
			{:else if !jobs.length}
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
										class="ctl danger"
										aria-label="Delete import {j.id} — {j.account_id}, {j.file_count} files"
										onclick={() => del(j)}><svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 6h18"></path><path d="M19 6v14c0 1 1 2 2 2H7c-1 0-2-1-2-2V6"></path><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"></path><line x1="10" x2="10" y1="11" y2="17"></line><line x1="14" x2="14" y1="11" y2="17"></line></svg>Delete</button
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
		<Panel title="Flex reports" src="automatic hourly pull">
			<FlexSettings />
		</Panel>
	</div>
</div>

{#if pending}
	<div class="toast" role="status">
		<span>Import #{pending.id} deleted.</span>
		<button class="ctl primary" onclick={undo}>Undo</button>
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
