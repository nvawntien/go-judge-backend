import { apiRequest, authApi, type CredentialScopeInvalidation } from '@/lib/api';

export interface Receipt {
  id: string;
  created_at: string;
  premium_until: string;
}

export interface Membership {
  receipts?: Receipt[];
  user_id: string;
  premium_until: string | null;
  active: boolean;
}

export interface CheckoutResult {
  receipt?: Receipt;
  membership: Membership;
  credentials: {
    access_token: string;
    access_expire: number;
    refresh_token: string;
    refresh_expire: number;
  };
}

export const membershipApi = {
  me: async (
    signal?: AbortSignal,
    expectedActorId?: string,
    scopeOptions?: {
      credentialScope?: () => boolean;
      credentialInvalidation?: CredentialScopeInvalidation;
    },
  ) => {
    const result = await apiRequest<Membership>('/api/v1/me/membership', {
      signal,
      ...scopeOptions,
    });
    if (expectedActorId && result.user_id !== expectedActorId)
      throw new Error('Session changed; reload membership');
    return result;
  },
  checkout: async (requestId: string, signal?: AbortSignal, expectedActorId?: string) => {
    const result = await authApi.mockCheckout<CheckoutResult>(requestId, signal, expectedActorId);
    if (expectedActorId && result.membership.user_id !== expectedActorId)
      throw new Error('Session changed; reload membership');
    return result;
  },
  lookup: (userId: string, signal?: AbortSignal) =>
    apiRequest<Membership>(`/api/v1/admin/users/${encodeURIComponent(userId)}/membership`, {
      signal,
    }),
  change: (
    userId: string,
    action: 'grant' | 'revoke',
    requestId: string,
    signal?: AbortSignal,
    expectedActorId?: string,
  ) =>
    apiRequest<Membership>(`/api/v1/admin/users/${encodeURIComponent(userId)}/membership`, {
      method: action === 'grant' ? 'POST' : 'DELETE',
      body: { request_id: requestId, expected_actor_id: expectedActorId },
      noRetry: true,
      signal,
    }),
};
