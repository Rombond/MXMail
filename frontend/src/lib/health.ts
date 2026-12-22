import type { Mailbox, Schemas } from '$lib/api/client';
import { t } from '$lib/i18n/index.svelte';

export type Status = 'syncing' | 'disabled' | Mailbox['status'];

export const statusOf = (b: Mailbox, syncing = ''): Status =>
	syncing === b.address ? 'syncing' : b.status === 'ready' && !b.active ? 'disabled' : b.status;

/** What needs a human, most serious first. */
export function problems(list: Schemas['MailboxList'], overview: Schemas['Overview'], now = Date.now() / 1000): string[] {
	const out: string[] = [];
	if (list.upstreamError) out.push(t('common.upstream_down', { detail: list.upstreamError }));
	for (const b of list.mailboxes) {
		const address = b.address;
		if (b.status === 'error') out.push(t('health.not_created', { address, detail: b.error }));
		if (!b.active) continue;
		if (b.lastSyncError) out.push(t('health.sync_failed', { address, detail: b.lastSyncError }));
		else if (overview.syncInterval && now - Math.max(b.lastSyncAt, b.createdAt) > 3 * overview.syncInterval + 60) out.push(t('health.sync_late', { address }));
		if (b.usageMb !== undefined && b.quotaMb && b.usageMb > 0.8 * b.quotaMb) out.push(t('health.quota', { address }));
	}
	return out;
}
