<script>
	import { jget, jsend } from '$lib/api.js';
	import Upload from '$lib/Upload.svelte';
	import Panel from '$lib/Panel.svelte';

	let jobs = $state([]);
	let err = $state('');

	$effect(() => reload());
	async function reload() {
		try {
			jobs = (await jget('/api/jobs')).jobs ?? [];
			err = '';
		} catch (e) {
			err = String(e.message ?? e);
		}
	}

	let accounts = $derived(
		[...new Set(jobs.map((j) => j.account_id))].map((id) => ({
			id,
			jobs: jobs.filter((j) => j.account_id === id).length
		}))
	);

	async function del(id) {
		await jsend(`/api/jobs/${id}`, 'DELETE');
		reload();
	}
</script>

<h1>Statements</h1>
<p class="sub">Parse IBKR activity-statement CSVs with statementkit; browse the reports. Everything stays on this machine.</p>
{#if err}<p class="err">{err}</p>{/if}

<div class="cols">
	<div class="col">
		<Panel title="New import" src="one account family per import">
			<Upload />
		</Panel>
	</div>
	<div class="col">
		<Panel title="Accounts" src="parsed from statement files">
			{#if !accounts.length}
				<div class="sub">no statements yet</div>
			{:else}
				<table>
					<thead><tr><th class="r" right={false}>Account</th><th class="r">Jobs</th></tr></thead>
					<tbody>
						{#each accounts as a}
							<tr><td>{a.id}</td><td>{a.jobs}</td></tr>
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
					<thead><tr><th>ID</th><th>Account</th><th>Files</th><th>Created</th><th></th></tr></thead>
					<tbody>
						{#each jobs as j}
							<tr>
								<td><a href="/jobs/{j.id}">{j.id}</a></td>
								<td>{j.account_id}</td>
								<td>{j.file_count}</td>
								<td>{j.created_at.slice(0, 16)}</td>
								<td><button class="x" on:click={() => del(j.id)}>delete</button></td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</Panel>
	</div>
</div>

<style>
	h1 {
		font-size: 1.3rem;
		margin: 0 0 4px;
	}
	.cols {
		display: grid;
		grid-template-columns: minmax(340px, 460px) 1fr;
		gap: 18px;
		align-items: start;
		margin-top: 16px;
	}
	.err {
		color: var(--bad);
	}
	.x {
		border: 0;
		background: none;
		color: var(--text-2);
		cursor: pointer;
	}
	@media (max-width: 900px) {
		.cols {
			grid-template-columns: 1fr;
		}
	}
</style>
