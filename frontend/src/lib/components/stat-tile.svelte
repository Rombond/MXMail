<script lang="ts">
	import type { Snippet } from 'svelte';

	let { label, value, detail, children }: { label: string; value: string; detail?: string; children?: Snippet } = $props();
</script>

<div class="grid content-start gap-1 rounded-lg border p-4">
	<h2 class="text-sm text-muted-foreground">{label}</h2>
	<p class="text-2xl font-semibold">{value}</p>
	{@render children?.()}
	{#if detail}<p class="text-sm text-muted-foreground">{detail}</p>{/if}
</div>
