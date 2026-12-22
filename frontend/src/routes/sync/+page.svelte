<script lang="ts">
	import { onMount } from 'svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { api, errorText, unwrap, type Schemas } from '$lib/api/client';
	import { dateTime, size, t } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/toast.svelte';

	const MB = 1024 * 1024;
	let runs = $state.raw<Schemas['SyncRun'][]>();
	let overview = $state.raw<Schemas['Overview']>();

	onMount(async () => {
		try {
			[runs, overview] = await Promise.all([unwrap(api.GET('/sync-runs')), unwrap(api.GET('/overview'))]);
		} catch (e) {
			toast.error(errorText(e));
		}
	});
</script>

<h1 class="text-xl font-semibold">{t('sync.title')}</h1>
{#if !runs || !overview}
	<Skeleton class="mt-6 h-40 w-full" />
{:else}
	<p class="text-sm text-muted-foreground">
		{overview.syncInterval ? t('sync.every', { minutes: Math.round(overview.syncInterval / 6) / 10 }) : t('sync.manual')}
	</p>
	{#if overview.quotaLimit}
		<p class="text-sm text-muted-foreground">{t('sync.quota', { used: size(overview.quotaUsed / MB), limit: size(overview.quotaLimit / MB) })}</p>
	{/if}
	{#if !runs.length}
		<p class="mt-6 rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">{t('sync.empty')}</p>
	{:else}
		<div class="mt-6 overflow-x-auto rounded-lg border">
			<table class="w-full text-left text-sm">
				<thead class="border-b text-muted-foreground">
					<tr>
						<th class="px-4 py-2 font-medium">{t('sync.when')}</th>
						<th class="px-4 py-2 font-medium">{t('sync.mailbox')}</th>
						<th class="px-4 py-2 text-right font-medium">{t('sync.moved')}</th>
						<th class="px-4 py-2 text-right font-medium">{t('sync.duration')}</th>
						<th class="px-4 py-2 font-medium">{t('sync.result')}</th>
					</tr>
				</thead>
				<tbody class="divide-y">
					{#each runs as r (r.id)}
						<tr>
							<td class="px-4 py-2 whitespace-nowrap">{dateTime(r.startedAt)}</td>
							<td class="px-4 py-2">{r.mailbox}</td>
							<td class="px-4 py-2 text-right tabular-nums">{r.moved}</td>
							<td class="px-4 py-2 text-right tabular-nums">{r.duration} s</td>
							<td class={['px-4 py-2', r.error && 'text-destructive']}>{r.error || t('sync.ok')}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
{/if}
