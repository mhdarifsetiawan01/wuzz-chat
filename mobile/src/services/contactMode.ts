/** Config menentukan UI. Server tetap menentukan izin dan memvalidasi setiap operasi kontak. */
export type ContactMode = 'legacy' | 'follow' | 'recovery';

export function readContactMode(payload: Record<string, unknown>): ContactMode | undefined {
  if (payload.contact_policy_enforced === true) {
    return payload.follow_contact_enabled === true ? 'follow' : 'recovery';
  }
  if (payload.contact_policy_enforced === false && payload.follow_contact_enabled === false) return 'legacy';
  return undefined;
}
