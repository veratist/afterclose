<script>
	// Glossary term: dotted, tabbable, one-sentence tip on hover/focus
	// (.term recipe in app.css). Text-only — no tooltip library.
	let { tip, children } = $props();
</script>

<span class="term" tabindex="0">{@render children()}<span class="tip">{tip}</span></span>
