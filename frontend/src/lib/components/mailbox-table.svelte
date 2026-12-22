<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Badge } from '$lib/components/ui/badge';
	import type { Mailbox } from '$lib/api/client';
	import { statusOf } from '$lib/health';
	import { dateTime, number, size, t } from '$lib/i18n/index.svelte';

	let { mailboxes, syncing, actions }: { mailboxes: Mailbox[]; syncing: string; actions?: Snippet<[Mailbox]> } = $props();
	const MB = 1024 * 1024;
</script>

<div class="overflow-x-auto rounded-lg border">
	<table class="w-full text-left text-sm">
		<thead class="border-b text-muted-foreground">
			<tr>
				<th class="px-4 py-2 font-medium">{t('common.address')}</th>
				<th class="px-4 py-2 font-medium">{t('box.state')}</th>
				<th class="px-4 py-2 text-right font-medium">{t('box.messages')}</th>
				<th class="px-4 py-2 text-right font-medium">{t('box.size')}</th>
				<th class="px-4 py-2 text-right font-medium whitespace-nowrap">{t('box.usage')}</th>
				<th class="px-4 py-2 font-medium whitespace-nowrap">{t('box.last_sync')}</th>
				{#if actions}<th class="w-0"><span class="sr-only">{t('box.actions')}</span></th>{/if}
			</tr>
		</thead>
		<tbody class="divide-y">
			{#each mailboxes as b (b.address)}
				{const status = $derived(statusOf(b, syncing))}
				{const error = $derived(b.error || b.lastSyncError)}
				<tr>
					<td class="px-4 py-3">
						<span class="font-medium">{b.address}</span>
						{#if error}<p class="max-w-prose text-destructive">{error}</p>{/if}
					</td>
					<td class="px-4 py-3">
						<Badge variant={status === 'error' ? 'destructive' : status === 'ready' ? 'secondary' : 'outline'}>{t(`box.status.${status}`)}</Badge>
					</td>
					<td class="px-4 py-3 text-right tabular-nums">{b.messages === undefined ? '–' : number(b.messages)}</td>
					<td class="px-4 py-3 text-right whitespace-nowrap tabular-nums">{b.bytes === undefined ? '–' : size(b.bytes / MB)}</td>
					<td class="px-4 py-3 text-right whitespace-nowrap tabular-nums">
						{b.usageMb === undefined ? '–' : size(b.usageMb)}
						<span class="text-muted-foreground">/ {b.quotaMb ? size(b.quotaMb) : t('box.unlimited')}</span>
					</td>
					<td class="px-4 py-3 whitespace-nowrap">{b.lastSyncAt ? dateTime(b.lastSyncAt) : t('box.never')}
						{#if b.watching}<span class="block text-muted-foreground">{t('box.instant')}</span>{/if}
					</td>
					{#if actions}<td class="px-2">{@render actions(b)}</td>{/if}
				</tr>
			{/each}
		</tbody>
	</table>
</div>
