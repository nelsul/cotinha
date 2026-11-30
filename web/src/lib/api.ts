// Thin client for the Go API. Errors carry the API's Portuguese message.

export class ApiError extends Error {
	constructor(
		public status: number,
		message: string
	) {
		super(message);
	}
}

/**
 * The account service: login, profile (name, @, photo) and friends, shared by every
 * nelsul.com app (github.com/nelsul/accounts). In development it runs on :8092
 * (accounts.dev.yml) next to this app.
 */
export function accountsURL(): string {
	const h = location.hostname;
	if (h === 'nelsul.com' || h.endsWith('.nelsul.com')) return 'https://accounts.nelsul.com';
	return `${location.protocol}//${h}:8092`;
}

async function request<T>(method: string, path: string, body?: unknown, base = ''): Promise<T> {
	const init: RequestInit = { method, credentials: base ? 'include' : 'same-origin', headers: {} };
	if (body instanceof FormData) {
		init.body = body;
	} else if (body !== undefined) {
		init.body = JSON.stringify(body);
		(init.headers as Record<string, string>)['Content-Type'] = 'application/json';
	}
	let res: Response;
	try {
		res = await fetch(base + '/api' + path, init);
	} catch {
		throw new ApiError(0, 'Sem conexão. Verifique a internet.');
	}
	const data = await res.json().catch(() => ({}));
	if (!res.ok) {
		// A session that expired mid-use goes back to login. The session check
		// itself (/me) and the login pages handle 401 on their own.
		if (res.status === 401 && !base && path !== '/me' && location.pathname !== '/login') {
			location.href = '/login';
		}
		throw new ApiError(res.status, data.error ?? 'Algo deu errado.');
	}
	return data as T;
}

export const api = {
	get: <T>(path: string) => request<T>('GET', path),
	post: <T>(path: string, body?: unknown) => request<T>('POST', path, body ?? {}),
	patch: <T>(path: string, body: unknown) => request<T>('PATCH', path, body),
	put: <T>(path: string, body: unknown) => request<T>('PUT', path, body),
	del: <T>(path: string) => request<T>('DELETE', path)
};

/** Calls to the account service, with the shared session cookie. */
export const accounts = {
	get: <T>(path: string) => request<T>('GET', path, undefined, accountsURL()),
	post: <T>(path: string, body?: unknown) => request<T>('POST', path, body ?? {}, accountsURL()),
	patch: <T>(path: string, body: unknown) => request<T>('PATCH', path, body, accountsURL()),
	del: <T>(path: string) => request<T>('DELETE', path, undefined, accountsURL())
};

export interface PublicUser {
	id: string;
	name: string;
	handle: string;
	avatar_url: string;
}

export interface Me extends PublicUser {
	email: string;
	pix_key_type: string;
	pix_key: string;
	onboarded: boolean;
}

export interface Balance {
	user: PublicUser;
	they_owe_cents: number;
	i_owe_cents: number;
	pending_in_cents: number;
	pending_out_cents: number;
}

export interface Payment {
	id: string;
	payer: PublicUser;
	payee: PublicUser;
	amount_cents: number;
	fee_cents: number;
	method: string;
	status: 'pending' | 'confirmed' | 'rejected';
	confirmed_by: string;
	receipt_url: string;
	created_at: string;
	decided_at: string | null;
	cotinhas: { cotinha_id: string; title: string; amount_cents: number }[];
}

export interface CotinhaSummary {
	id: string;
	title: string;
	total_cents: number;
	created_at: string;
	creditor: PublicUser;
	role: 'creditor' | 'debtor';
	my_share_cents: number;
	outstanding_cents: number;
	settled: boolean;
	people: number;
	photo_url: string;
	hidden_from_stats: boolean;
}

export type Relation = 'self' | 'friend' | 'request_sent' | 'request_received' | 'none';
