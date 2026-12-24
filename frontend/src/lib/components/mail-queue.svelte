<script lang="ts">
	// Mail that Postfix has accepted but not yet passed to MXRoute.
	import type { Schemas } from '$lib/api/client';
	import { dateTime, t } from '$lib/i18n/index.svelte';

	let { queue }: { queue: Schemas['Queue'] } = $props();
</script>

<section class="my-6" aria-labelledby="queue">
	<h2 id="queue" class="font-medium">{t('queue.title')}</h2>
	{#if queue.error}
		<p class="mt-2 text-sm break-words text-destructive" role="alert">{t('queue.down', { detail: queue.error })}</p>
	{:else if !queue.messages.length}
		<p class="text-sm text-muted-foreground">{t('queue.empty')}</p>
	{:else}
		<ul class="mt-2 divide-y rounded-lg border text-sm">
			{#each queue.messages as m (m.id)}
				<li class="grid gap-1 px-4 py-2">
					<p class="flex flex-wrap justify-between gap-x-4">
						<span class="font-medium break-all">{m.sender || t('queue.bounce')}</span>
						<span class="text-muted-foreground">{dateTime(m.arrivedAt)}</span>
					</p>
					{#each m.recipients as r, i (i)}
						<p class="break-words">{r.address}{#if r.reason}<span class="block text-destructive">{r.reason}</span>{/if}</p>
					{/each}
				</li>
			{/each}
		</ul>
	{/if}
</section>
