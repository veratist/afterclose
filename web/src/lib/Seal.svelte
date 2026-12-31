<script>
	// Unit seal on a field label: $ money, # count. Sizes: '' label, sm table
	// header, xl lead headline. The chip takes the destination hue.
	import Icon from '$lib/Icon.svelte';
	let { kind = 'money', size = '' } = $props();
</script>

<span class={`seal${size ? ' ' + size : ''}`} aria-hidden="true"
	><Icon name={kind === 'count' ? 'hash' : 'dollar'} /></span
>
