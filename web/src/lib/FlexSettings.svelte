<script>
	import { jget, jbody, say } from '$lib/api.js';
	import { human } from '$lib/fmt.js';

	let rows = $state([]);
	let err = $state('');
	let add = $state({ token: '', query: '' });
	let edits = $state({}); // id -> {token, query}
	let timer = $state(null);

	$effect(() => {
		reload();
		return () => clearInterval(timer);
	});

	const pending = () =>
		rows.some((r) => ['queued', 'sent', 'generating'].includes(r.last_status));

	async function reload() {
		try {
			rows = (await jget('/api/flex')).reports ?? [];
			err = '';
		} catch (e) {
			err = say(e);
		}
		clearInterval(timer);
		timer = pending() ? setInterval(reload, 15000) : null;
	}

	async function act(fn) {
		try {
			await fn();
			await reload();
		} catch (e) {
			err = say(e);
		}
	}

	function addRow() {
		const t = add.token.trim();
		const q = add.query.trim();
		if (!t || !q) return;
		act(async () => {
			await jbody('/api/flex', 'POST', { token: t, query_id: q });
			add = { token: '', query: '' };
		});
	}

	function save(r) {
		const e = edits[r.id] ?? {};
		act(async () => {
			await jbody(`/api/flex/${r.id}`, 'PATCH', {
				token: (e.token ?? '').trim(),
				query_id: (e.query ?? r.query_id).trim()
			});
			edits[r.id] = { token: '', query: r.query_id };
		});
	}

	function pull(r) {
		act(() => jbody(`/api/flex/${r.id}/pull`, 'POST', {}));
	}

	function toggle(r) {
		act(() => jbody(`/api/flex/${r.id}`, 'PATCH', { enabled: !r.enabled }));
	}

	function del(r) {
		act(() => jbody(`/api/flex/${r.id}`, 'DELETE', {}));
	}

	function stat(r) {
		if (r.last_status === 'ok')
			return { t: r.last_ok_at ? 'ok · ' + human(r.last_ok_at) : 'ok', tone: 'ok' };
		if (r.last_error) return { t: r.last_error, tone: 'bad' };
		return { t: r.last_status || 'never', tone: '' };
	}
</script>

{#if err}<p class="err">{err}</p>{/if}
<p class="sub">Flex keeps the record current; the PortfolioAnalyst CSV backfilled the history.</p>
<ol class="how setup">
	<li>Create an Activity Flex Query (include Trades, Cash Report, Change in NAV, Open Positions) —
		<a href="https://www.interactivebrokers.com/docs/web-api/flex-web-service/client-portal-configuration/create-a-flex-query"
			target="_blank" rel="noreferrer">Create a Flex Query</a></li>
	<li>Enable Flex Web Service and generate a token —
		<a href="https://www.interactivebrokers.com/docs/web-api/flex-web-service/client-portal-configuration/enable-and-create-access-token"
			target="_blank" rel="noreferrer">Enable + token</a></li>
	<li>Paste the token and Query ID here; afterclose pulls hourly and parses each statement into a job.</li>
</ol>
<div class="fx">
<table class="flex">
	<tbody>
		{#each rows as r (r.id)}
			<tr>
				<td class="q">
					<input
						class="well"
						type="text"
						inputmode="numeric"
						value={(edits[r.id]?.query ?? r.query_id)}
						aria-label="Query id for report {r.id}"
						oninput={(e) => (edits[r.id] = { ...edits[r.id], query: e.target.value })}
					/>
				</td>
				<td class="tk">
					<input
						class="well"
						type="password"
						placeholder={r.token_hint}
						autocomplete="off"
						value={edits[r.id]?.token ?? ''}
						aria-label="Token for report {r.id} (blank keeps the stored token)"
						oninput={(e) => (edits[r.id] = { ...edits[r.id], token: e.target.value })}
					/>
				</td>
				<td class="st" data-tone={stat(r).tone}>{stat(r).t}</td>
				<td class="btns">
					<button class="ctl" aria-label="Save report {r.id}" onclick={() => save(r)}>Save</button>
					<button class="ctl" aria-label="Pull report {r.id} now" onclick={() => pull(r)}>Pull now</button>
					<button class="ctl" aria-label={r.enabled ? 'Pause report ' + r.id : 'Resume report ' + r.id}
						onclick={() => toggle(r)}>{r.enabled ? 'Pause' : 'Resume'}</button>
					<button class="ctl danger" aria-label="Delete report {r.id}" onclick={() => del(r)}>Delete</button>
				</td>
			</tr>
		{/each}
		<tr>
			<td class="q">
				<input class="well" type="text" inputmode="numeric" placeholder="query id"
					aria-label="New report query id"
					oninput={(e) => (add = { ...add, query: e.target.value })} />
			</td>
			<td class="tk">
				<input class="well" type="password" placeholder="Flex Web Service token"
					autocomplete="off" aria-label="New report token"
					oninput={(e) => (add = { ...add, token: e.target.value })} />
			</td>
			<td class="st"></td>
			<td class="btns">
				<button class="ctl primary" disabled={!add.token.trim() || !/^\d+$/.test(add.query.trim())}
					onclick={addRow}>Add report</button>
			</td>
		</tr>
	</tbody>
</table>
</div>
<p class="sub">Polling: automatic (hourly). One token and query id per Flex report; requests go only to Interactive Brokers.</p>

<style>
	ol.how {
		padding-left: 1.2em;
		margin-bottom: 4px;
	}
	.fx {
		overflow-x: auto;
	}
	table.flex {
		width: 100%;
		/* 50rem floor keeps the card scroll-free down to a 1280px window */
		min-width: 50rem;
		table-layout: fixed;
		border-collapse: collapse;
	}
	table.flex td {
		padding: 6px 8px 6px 0;
		vertical-align: middle;
	}
	.well {
		width: 100%;
	}
	.q {
		width: 7.5rem;
	}
	/* token is the slack column: it absorbs the row width above the 50rem floor */
	.tk {
		width: auto;
	}
	.st {
		width: 12.5rem;
		font-size: 0.8rem;
		color: var(--text-2);
		white-space: normal;
	}
	.st[data-tone='ok'] {
		color: var(--ok);
		white-space: nowrap;
	}
	.st[data-tone='bad'] {
		color: var(--bad);
	}
	.btns {
		width: 21rem;
		text-align: right;
		white-space: nowrap;
	}
	.btns .ctl + .ctl {
		margin-left: 6px;
	}
</style>
