import type { Message } from '../api/types';

export type MessageStatus = NonNullable<Message['status']>;

const DELIVERY_RANK: Record<string, number> = {
  sending: 1,
  sent: 2,
  delivered: 3,
  read: 4,
};

/**
 * Mengurai field `mentions` baik dari array maupun string JSON (`"[\"uuid1\"]"`).
 */
export function parseMentions(raw: unknown): string[] | undefined {
  if (!raw) return undefined;
  if (Array.isArray(raw)) {
    const clean = raw.filter((v): v is string => typeof v === 'string' && v.trim().length > 0);
    return clean.length > 0 ? clean : undefined;
  }
  if (typeof raw === 'string') {
    const trimmed = raw.trim();
    if (!trimmed || trimmed === '[]') return undefined;
    try {
      const parsed = JSON.parse(trimmed);
      if (Array.isArray(parsed)) {
        const clean = parsed.filter((v): v is string => typeof v === 'string' && v.trim().length > 0);
        return clean.length > 0 ? clean : undefined;
      }
    } catch {
      return undefined;
    }
  }
  return undefined;
}

/**
 * Menegakkan progresi status pesan secara monotonik:
 *   sending (1) < sent (2) < delivered (3) < read (4)
 * - Status 'failed' hanya boleh menimpa 'sending' (tidak pernah menurunkan pesan yang sudah terkirim/terbaca).
 * - Tidak pernah menurunkan 'read' -> 'delivered' atau 'delivered' -> 'sent'.
 */
export function promoteMessageStatus(
  current: Message['status'] | undefined,
  incoming: Message['status'] | undefined
): Message['status'] {
  if (!incoming) return current || 'sent';
  if (incoming === 'failed') {
    if (!current || current === 'sending' || current === 'failed') {
      return 'failed';
    }
    return current;
  }
  if (!current || current === 'failed') {
    return incoming;
  }
  const curRank = DELIVERY_RANK[current] ?? 0;
  const incRank = DELIVERY_RANK[incoming] ?? 0;
  return incRank >= curRank ? incoming : current;
}

export interface AckEventPayload {
  id?: string;
  request_id?: string;
  status?: string;
}

export interface ReceiptEventPayload {
  id?: string;
  request_id?: string;
  status?: string;
}

/**
 * Menerapkan event WS `ack` ke daftar pesan pada 1 room.
 * - `ack.status === 'error'` menandai pesan 'sending' menjadi 'failed'.
 * - `ack.status === 'ok'` mempromosikan status minimal ke 'sent' tanpa menurunkan 'delivered'/'read'.
 */
export function applyAckToMessages(
  list: Message[],
  ack: AckEventPayload
): { messages: Message[]; changed: Message | null } {
  const reqId = ack.request_id || ack.id;
  if (!reqId) return { messages: list, changed: null };

  const matchIndex = list.findIndex(
    (m) => m.id === reqId || (m as any).request_id === reqId
  );
  if (matchIndex === -1) return { messages: list, changed: null };

  const target = list[matchIndex];
  const desiredStatus: Message['status'] = ack.status === 'error' ? 'failed' : 'sent';
  const nextStatus = promoteMessageStatus(target.status, desiredStatus);
  const nextId = ack.status === 'error' ? target.id : ack.id || target.id;

  if (nextStatus === target.status && nextId === target.id) {
    return { messages: list, changed: null };
  }

  const updated = [...list];
  const stableClientKey = target.client_key || (nextId !== target.id ? target.id : undefined);
  const nextMsg: Message = {
    ...target,
    id: nextId,
    status: nextStatus,
    ...(stableClientKey ? { client_key: stableClientKey } : {}),
  };
  updated[matchIndex] = nextMsg;
  return { messages: updated, changed: nextMsg };
}

/**
 * Menerapkan event WS `receipt` secara ketat & monotonik:
 * - Single-message receipt (`receipt.id` atau `receipt.request_id` terisi): HANYA mengubah pesan yang cocok.
 * - Bulk room receipt (keduanya kosong): hanya mempromosikan pesan milik `currentUserId` secara monotonik.
 */
export function applyReceiptToMessages(
  list: Message[],
  receipt: ReceiptEventPayload,
  currentUserId: string
): { messages: Message[]; changed: Message[] } {
  const incomingStatus = receipt.status as Message['status'] | undefined;
  if (incomingStatus !== 'sent' && incomingStatus !== 'delivered' && incomingStatus !== 'read') {
    return { messages: list, changed: [] };
  }

  const realMsgId = receipt.id;
  const reqId = receipt.request_id;
  const isSingleTarget = Boolean(realMsgId || reqId);

  const changed: Message[] = [];
  let anyChanged = false;

  const updated = list.map((msg) => {
    if (isSingleTarget) {
      const matchesReq = Boolean(reqId && (msg.id === reqId || (msg as any).request_id === reqId));
      const matchesId = Boolean(realMsgId && msg.id === realMsgId);
      if (!matchesReq && !matchesId) {
        return msg;
      }
      const nextStatus = promoteMessageStatus(msg.status, incomingStatus);
      const nextId = realMsgId || msg.id;
      if (nextStatus === msg.status && nextId === msg.id) {
        return msg;
      }
      const stableClientKey = msg.client_key || (nextId !== msg.id ? msg.id : undefined);
      const nextMsg: Message = {
        ...msg,
        id: nextId,
        status: nextStatus,
        ...(stableClientKey ? { client_key: stableClientKey } : {}),
      };
      changed.push(nextMsg);
      anyChanged = true;
      return nextMsg;
    }

    // Bulk room receipt: hanya berlaku untuk pesan yang dikirim oleh user saat ini
    if (incomingStatus === 'read' || incomingStatus === 'delivered') {
      const isOwnMessage =
        Boolean(currentUserId) &&
        (msg.sender_id === currentUserId || msg.from === currentUserId);
      if (!isOwnMessage) {
        return msg;
      }
      const nextStatus = promoteMessageStatus(msg.status, incomingStatus);
      if (nextStatus === msg.status) {
        return msg;
      }
      const nextMsg: Message = { ...msg, status: nextStatus };
      changed.push(nextMsg);
      anyChanged = true;
      return nextMsg;
    }

    return msg;
  });

  return { messages: anyChanged ? updated : list, changed };
}
