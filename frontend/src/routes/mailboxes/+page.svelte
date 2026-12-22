<script lang="ts">
	import { onMount } from 'svelte';
	import EllipsisIcon from '@lucide/svelte/icons/ellipsis';
	import PlusIcon from '@lucide/svelte/icons/plus';
	import AddressField from '$lib/components/address-field.svelte';
	import AppPasswords from '$lib/components/app-passwords.svelte';
	import ClientSettings from '$lib/components/client-settings.svelte';
	import FormDialog from '$lib/components/form-dialog.svelte';
	import MailboxTable from '$lib/components/mailbox-table.svelte';
	import PasswordField from '$lib/components/password-field.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as Menu from '$lib/components/ui/dropdown-menu';
	import { Input } from '$lib/components/ui/input';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { api, errorText, expectOk, unwrap, type Mailbox, type Schemas } from '$lib/api/client';
	import { t } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/toast.svelte';

	type Dialog = { kind: 'create' } | { kind: 'import'; address: string } | { kind: 'edit' | 'disable' | 'pause' | 'resume' | 'delete'; box: Mailbox };

	let list = $state.raw<Schemas['MailboxList']>();
	let overview = $state.raw<Schemas['Overview']>();
	const domains = $derived(overview?.domains ?? []);
	let appPasswords = $state('');
	let client = $state.raw<{ address: string; password?: string }>();
	let dialog = $state.raw<Dialog>();

	// form fields, reset by open()
	let local = $state('');
	let domain = $state('');
	let password = $state('');
	let upstreamPassword = $state('');
	let quota = $state<number>(1024);
	let upstream = $state(false);

	function open(d: Dialog) {
		local = password = upstreamPassword = '';
		domain = domains[0] ?? '';
		upstream = false;
		quota = d.kind === 'edit' ? d.box.quotaMb : 1024;
		dialog = d;
	}
	const close = () => (dialog = undefined);

	async function load() {
		list = await unwrap(api.GET('/mailboxes'));
	}
	const refresh = () => load().catch((e) => toast.error(errorText(e)));

	onMount(() => {
		refresh();
		unwrap(api.GET('/overview'))
			.then((o) => (overview = o))
			.catch((e) => toast.error(errorText(e)));
		const timer = setInterval(() => document.visibilityState === 'visible' && load().catch(() => {}), 15_000);
		return () => clearInterval(timer);
	});

	const at = (address: string) => ({ params: { path: { address } } });

	async function create() {
		const address = `${local.trim().toLowerCase()}@${domain}`;
		try {
			await expectOk(api.POST('/mailboxes', { body: { address, password, quotaMb: quota } }));
		} finally {
			refresh(); // a failed creation leaves a line with a Retry action
		}
		toast.success(t('box.created', { address }));
		client = { address, password };
	}

	async function importBox(address: string) {
		await expectOk(api.POST('/mailbox-imports', { body: { address, upstreamPassword, password } }));
		toast.success(t('box.saved', { address }));
		refresh();
	}

	async function update(address: string, body: { password?: string; quotaMb?: number; active?: boolean; sync?: boolean }) {
		await expectOk(api.PATCH('/mailboxes/{address}', { ...at(address), body }));
		toast.success(t('box.saved', { address }));
		refresh();
	}

	async function remove(address: string) {
		await expectOk(api.DELETE('/mailboxes/{address}', { params: { path: { address }, query: { upstream } } }));
		toast.success(t('box.deleted', { address }));
		refresh();
	}

	async function run(job: Promise<void>, done = '') {
		try {
			await job;
			if (done) toast.success(done);
		} catch (e) {
			toast.error(errorText(e));
		}
		refresh();
	}
	const sync = (address: string) => run(expectOk(api.POST('/mailboxes/{address}/sync', at(address))), t('box.sync_started', { address }));
	const retry = (address: string) => run(expectOk(api.POST('/mailboxes/{address}/retry', at(address))));
</script>

<div class="mb-6 flex flex-wrap items-start justify-between gap-3">
	<div>
		<h1 class="text-xl font-semibold">{t('box.title')}</h1>
		<p class="text-sm text-muted-foreground">{t('box.subtitle')}</p>
	</div>
	<Button disabled={!domains.length} onclick={() => open({ kind: 'create' })}><PlusIcon /> {t('box.new')}</Button>
</div>

{#if !list}
	<Skeleton class="h-40 w-full" />
{:else}
	{#if list.upstreamError}
		<p class="mb-4 rounded-lg border border-destructive/40 p-3 text-sm text-destructive" role="alert">{t('common.upstream_down', { detail: list.upstreamError })}</p>
	{/if}
	{#if !list.mailboxes.length}
		<p class="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">{t('box.empty')}</p>
	{:else}
		<MailboxTable mailboxes={list.mailboxes} syncing={list.syncing}>
			{#snippet actions(b)}
				<Menu.Root>
					<Menu.Trigger>
						{#snippet child({ props })}
							<Button {...props} variant="ghost" size="icon" aria-label={t('common.actions', { name: b.address })}><EllipsisIcon /></Button>
						{/snippet}
					</Menu.Trigger>
					<Menu.Content align="end" class="w-60">
						{#if b.status !== 'ready'}
							<Menu.Item onSelect={() => retry(b.address)}>{t('box.retry')}</Menu.Item>
						{:else}
							{#if b.active && b.sync}<Menu.Item onSelect={() => sync(b.address)}>{t('box.sync_now')}</Menu.Item>{/if}
							<Menu.Item onSelect={() => (client = { address: b.address })}>{t('client.menu')}</Menu.Item>
							<Menu.Item onSelect={() => (appPasswords = b.address)}>{t('app.title')}</Menu.Item>
							<Menu.Item onSelect={() => open({ kind: b.sync ? 'pause' : 'resume', box: b })}>{t(b.sync ? 'box.pause' : 'box.resume')}</Menu.Item>
							<Menu.Item onSelect={() => open({ kind: 'edit', box: b })}>{t('box.edit')}</Menu.Item>
							{#if b.active}
								<Menu.Item onSelect={() => open({ kind: 'disable', box: b })}>{t('box.disable')}</Menu.Item>
							{:else}
								<Menu.Item onSelect={() => run(update(b.address, { active: true }))}>{t('box.enable')}</Menu.Item>
							{/if}
						{/if}
						<Menu.Separator />
						<Menu.Item variant="destructive" onSelect={() => open({ kind: 'delete', box: b })}>{t('common.delete')}</Menu.Item>
					</Menu.Content>
				</Menu.Root>
			{/snippet}
		</MailboxTable>
	{/if}

	{#if list.unmanaged.length}
		<h2 class="mt-8 font-medium">{t('box.unmanaged')}</h2>
		<p class="mb-3 text-sm text-muted-foreground">{t('box.unmanaged_help')}</p>
		<ul class="divide-y rounded-lg border">
			{#each list.unmanaged as address (address)}
				<li class="flex items-center justify-between gap-4 px-4 py-2 text-sm">
					<span class="break-all">{address}</span>
					<Button variant="outline" size="sm" onclick={() => open({ kind: 'import', address })}>{t('box.import')}</Button>
				</li>
			{/each}
		</ul>
	{/if}
{/if}

{#snippet quotaField()}
	<label class="grid gap-1.5 text-sm">
		{t('box.quota')}
		<Input type="number" required min={0} max={999999} step={1} bind:value={quota} />
		<span class="text-xs text-muted-foreground">{t('box.quota_help')}</span>
	</label>
{/snippet}

{#if appPasswords}
	<AppPasswords address={appPasswords} onclose={() => (appPasswords = '')} />
{/if}
{#if client && overview}
	<ClientSettings {...client} settings={overview.client} onclose={() => (client = undefined)} />
{/if}

{#if dialog?.kind === 'create'}
	<FormDialog title={t('box.new')} description={t('box.create_help')} submit={t('common.create')} action={create} onclose={close}>
		<AddressField {domains} bind:local bind:domain />
		<PasswordField label={t('common.password')} bind:value={password} />
		{@render quotaField()}
	</FormDialog>
{:else if dialog?.kind === 'import'}
	{const address = $derived(dialog.address)}
	<FormDialog title={t('box.import_title', { address })} submit={t('box.import')} action={() => importBox(address)} onclose={close}>
		<p class="rounded-lg border border-destructive/40 p-3 text-sm">{t('box.import_warning')}</p>
		<label class="grid gap-1.5 text-sm">
			{t('box.import_upstream')}
			<Input type="password" required autocomplete="off" bind:value={upstreamPassword} />
		</label>
		<PasswordField label={t('box.import_local')} bind:value={password} />
	</FormDialog>
{:else if dialog?.kind === 'edit'}
	{const box = $derived(dialog.box)}
	<FormDialog
		title={box.address}
		submit={t('common.save')}
		action={() => update(box.address, { password: password || undefined, quotaMb: quota === box.quotaMb ? undefined : quota })}
		onclose={close}
	>
		<PasswordField label={t('box.new_password')} required={false} bind:value={password} />
		{@render quotaField()}
	</FormDialog>
{:else if dialog?.kind === 'disable'}
	{const { address } = $derived(dialog.box)}
	<FormDialog title={t('box.disable')} description={t('box.disable_confirm', { address })} submit={t('box.disable')} action={() => update(address, { active: false })} onclose={close} />
{:else if dialog?.kind === 'pause' || dialog?.kind === 'resume'}
	{const { address, sync: on } = $derived(dialog.box)}
	<FormDialog
		title={t(on ? 'box.pause' : 'box.resume')}
		description={t(on ? 'box.pause_confirm' : 'box.resume_confirm', { address })}
		submit={t(on ? 'box.pause' : 'box.resume')}
		action={() => update(address, { sync: !on })}
		onclose={close}
	/>
{:else if dialog?.kind === 'delete'}
	{const { address } = $derived(dialog.box)}
	<FormDialog title={t('box.delete_title', { address })} description={t('box.delete_help')} submit={t('common.delete')} destructive action={() => remove(address)} onclose={close}>
		<label class="flex items-start gap-2 text-sm">
			<input type="checkbox" class="mt-0.5 size-4 accent-destructive" bind:checked={upstream} />
			{t('box.delete_upstream')}
		</label>
	</FormDialog>
{/if}
