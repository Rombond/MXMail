<script lang="ts">
	import { onMount } from 'svelte';
	import AlertIcon from '@lucide/svelte/icons/triangle-alert';
	import CheckIcon from '@lucide/svelte/icons/circle-check';
	import RefreshIcon from '@lucide/svelte/icons/refresh-cw';
	import XIcon from '@lucide/svelte/icons/circle-x';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { api, errorText, unwrap, type Schemas } from '$lib/api/client';
	import { t } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/toast.svelte';

	let domains = $state.raw<Schemas['DomainDNS'][]>();
	let busy = $state(false);

	async function load() {
		busy = true;
		try {
			domains = await unwrap(api.GET('/dns'));
		} catch (e) {
			toast.error(errorText(e));
		} finally {
			busy = false;
		}
	}
	onMount(() => void load());
</script>

<div class="mb-6 flex flex-wrap items-start justify-between gap-3">
	<div>
		<h1 class="text-xl font-semibold">{t('nav.dns')}</h1>
		<p class="text-sm text-muted-foreground">{t('dns.subtitle')}</p>
	</div>
	<Button variant="outline" disabled={busy} onclick={load}><RefreshIcon class={busy ? 'animate-spin' : ''} /> {t('dns.refresh')}</Button>
</div>

{#if !domains}
	<Skeleton class="h-72 w-full" />
{:else}
	{#each domains as d (d.domain)}
		<section class="mb-8" aria-label={d.domain}>
			<h2 class="mb-3 font-medium">{d.domain}</h2>
			{#if d.error}
				<p class="rounded-lg border border-destructive/40 p-3 text-sm text-destructive" role="alert">{t('common.upstream_down', { detail: d.error })}</p>
			{/if}
			<div class="grid gap-4 lg:grid-cols-2">
				{#each d.records as r (r.kind)}
					<article class="grid min-w-0 content-start gap-2 rounded-lg border p-4 text-sm">
						<h3 class="flex items-center gap-2 text-base font-medium">
							{#if r.status === 'ok'}<CheckIcon class="size-4 text-emerald-600 dark:text-emerald-500" />
							{:else if r.status === 'weak' || r.status === 'unknown'}<AlertIcon class="size-4 text-amber-600 dark:text-amber-500" />
							{:else}<XIcon class="size-4 text-destructive" />{/if}
							{r.kind.toUpperCase()}
							<span class="text-sm font-normal text-muted-foreground">{t(`dns.status.${r.status}`)}</span>
						</h3>
						<p class="text-muted-foreground">{t(`dns.about.${r.kind}`)}</p>
						<dl class="grid gap-2">
							<div>
								<dt class="text-muted-foreground">{t('dns.found', { name: r.name })}</dt>
								{#each r.found as value, i (i)}<dd class="font-mono text-xs break-all">{value}</dd>{:else}<dd>{t('dns.nothing')}</dd>{/each}
							</div>
							{#if r.status !== 'ok'}
								<div>
									<dt class="text-muted-foreground">{t('dns.expected')}</dt>
									{#each r.expected as value (value)}<dd class="font-mono text-xs break-all select-all">{value}</dd>{/each}
								</div>
							{/if}
						</dl>
					</article>
				{/each}
			</div>
		</section>
	{/each}
{/if}
