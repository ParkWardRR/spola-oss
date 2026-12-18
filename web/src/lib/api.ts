export interface Link {
  slug: string;
  target: string;
  status: number;
  createdAt: string;
  updatedAt: string;
  expiresAt?: string;
  hits: number;
}

export interface AuthState {
  authenticated: boolean;
  user: string;
  method: string;
  passkeys: number;
  setupRequired: boolean;
  tailnetUrl: string;
  viaTailnet: boolean;
}

export interface PasskeyInfo {
  id: string;
  name: string;
  created: string;
  lastUsed: string;
}

export interface Meta {
  version: string;
  links: number;
  linkUrl: string;
}

export interface HealthCheck {
  name: string;
  status: "pass" | "fail" | "skip";
  detail: string;
  elapsed: number;
}

const CSRF_HEADER = "X-Spola";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    headers: {
      Accept: "application/json",
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...(init?.method && init.method !== "GET" ? { [CSRF_HEADER]: "1" } : {}),
      ...(init?.headers ?? {}),
    },
  });
  if (!res.ok) {
    let detail = `HTTP ${res.status}`;
    try {
      const body = (await res.json()) as { error?: string };
      if (body?.error) detail = body.error;
    } catch {
      /* Body was not JSON */
    }
    throw new Error(detail);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

const post = <T>(path: string, body?: unknown) =>
  request<T>(path, {
    method: "POST",
    body: body === undefined ? undefined : JSON.stringify(body),
  });

const del = <T>(path: string) => request<T>(path, { method: "DELETE" });

export const fetchAuth = () => request<AuthState>("/api/v1/auth/me");
export const fetchMeta = () => request<Meta>("/api/v1/meta");
export const fetchLinks = () => request<Link[]>("/api/v1/links");

export const createLink = (data: {
  target: string;
  slug?: string;
  status?: number;
  expiresAt?: string;
  slugStyle?: "words" | "short" | "nano";
}) => post<Link>("/api/v1/links", data);

export const updateLink = (
  slug: string,
  data: { target?: string; status?: number; expiresAt?: string },
) =>
  request<Link>(`/api/v1/links/${encodeURIComponent(slug)}`, {
    method: "PUT",
    body: JSON.stringify(data),
  });

export const deleteLink = (slug: string) =>
  del<{ ok: string }>(`/api/v1/links/${encodeURIComponent(slug)}`);

export const verifyLink = (slug: string) =>
  request<HealthCheck[]>(`/api/v1/links/${encodeURIComponent(slug)}/verify`);

export const fetchPasskeys = () => request<PasskeyInfo[]>("/api/v1/auth/passkeys");
export const logout = () => post<{ ok: string }>("/api/v1/auth/logout");
export const deletePasskey = (id: string) =>
  post<{ ok: string }>("/api/v1/auth/passkeys/delete", { id });

// ---- passkey ceremonies ----

function b64urlToBuf(s: string): ArrayBuffer {
  const pad = s.length % 4 === 0 ? "" : "=".repeat(4 - (s.length % 4));
  const bin = atob(s.replace(/-/g, "+").replace(/_/g, "/") + pad);
  const buf = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) buf[i] = bin.charCodeAt(i);
  return buf.buffer;
}

function bufToB64url(b: ArrayBuffer): string {
  const bytes = new Uint8Array(b);
  let bin = "";
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

interface CeremonyResponse {
  ceremony: string;
  options: { publicKey: Record<string, unknown> };
}

function decodeCreationOptions(
  pk: Record<string, unknown>,
): PublicKeyCredentialCreationOptions {
  const opts = { ...pk } as Record<string, unknown>;
  opts.challenge = b64urlToBuf(pk.challenge as string);
  const user = { ...(pk.user as Record<string, unknown>) };
  user.id = b64urlToBuf(user.id as string);
  opts.user = user;
  if (Array.isArray(pk.excludeCredentials)) {
    opts.excludeCredentials = pk.excludeCredentials.map(
      (c: Record<string, unknown>) => ({
        ...c,
        id: b64urlToBuf(c.id as string),
      }),
    );
  }
  return opts as unknown as PublicKeyCredentialCreationOptions;
}

function decodeRequestOptions(
  pk: Record<string, unknown>,
): PublicKeyCredentialRequestOptions {
  const opts = { ...pk } as Record<string, unknown>;
  opts.challenge = b64urlToBuf(pk.challenge as string);
  if (Array.isArray(pk.allowCredentials)) {
    opts.allowCredentials = pk.allowCredentials.map(
      (c: Record<string, unknown>) => ({
        ...c,
        id: b64urlToBuf(c.id as string),
      }),
    );
  }
  return opts as unknown as PublicKeyCredentialRequestOptions;
}

export async function registerPasskey(
  name: string,
  setupCode?: string,
): Promise<void> {
  const begin = await post<CeremonyResponse>(
    "/api/v1/auth/passkey/register/begin",
    { name, setupCode },
  );
  const cred = (await navigator.credentials.create({
    publicKey: decodeCreationOptions(begin.options.publicKey),
  })) as PublicKeyCredential | null;
  if (!cred) throw new Error("the browser did not return a passkey");
  const att = cred.response as AuthenticatorAttestationResponse;
  await post(
    `/api/v1/auth/passkey/register/finish?ceremony=${encodeURIComponent(begin.ceremony)}`,
    {
      id: cred.id,
      rawId: bufToB64url(cred.rawId),
      type: cred.type,
      response: {
        attestationObject: bufToB64url(att.attestationObject),
        clientDataJSON: bufToB64url(att.clientDataJSON),
      },
    },
  );
}

export async function signInWithPasskey(): Promise<void> {
  const begin = await post<CeremonyResponse>(
    "/api/v1/auth/passkey/login/begin",
  );
  const cred = (await navigator.credentials.get({
    publicKey: decodeRequestOptions(begin.options.publicKey),
  })) as PublicKeyCredential | null;
  if (!cred) throw new Error("the browser did not return a passkey");
  const asr = cred.response as AuthenticatorAssertionResponse;
  await post(
    `/api/v1/auth/passkey/login/finish?ceremony=${encodeURIComponent(begin.ceremony)}`,
    {
      id: cred.id,
      rawId: bufToB64url(cred.rawId),
      type: cred.type,
      response: {
        authenticatorData: bufToB64url(asr.authenticatorData),
        clientDataJSON: bufToB64url(asr.clientDataJSON),
        signature: bufToB64url(asr.signature),
        userHandle: asr.userHandle ? bufToB64url(asr.userHandle) : null,
      },
    },
  );
}

export const passkeysAvailable = () =>
  typeof window !== "undefined" &&
  window.isSecureContext &&
  !!window.PublicKeyCredential;

// ---- monitoring ----

export interface SystemStats {
  links: number;
  files: number;
  totalHits: number;
  storageUsed: number;
  liveFiles: number;
  revokedFiles: number;
  dbSizeBytes: number;
  uptime: number;
  startedAt: string;
  goVersion: string;
  goOS: string;
  goArch: string;
  goroutines: number;
  memAlloc: number;
  memSys: number;
  hostname: string;
  version: string;
  bunny: boolean;
  s3: boolean;
  tailnet: boolean;
  numCPU: number;
  gcPauses: number;
  gcRuns: number;
  heapObjects: number;
  stackInUse: number;
  sseClients: number;
}

export interface RouteStats {
  count: number;
  p50: number;
  p95: number;
  p99: number;
}

export interface TimingStats {
  [route: string]: RouteStats;
}

export interface LinkHealthResult {
  slug: string;
  target: string;
  status: number;
  healthy: boolean;
  latency: number;
  checkedAt: string;
  error?: string;
}

export interface AuditEntry {
  id: number;
  at: string;
  who: string;
  action: string;
  subject?: string;
  detail?: string;
}

export interface TopLink {
  slug: string;
  target: string;
  hits: number;
}

export const fetchStats = () => request<SystemStats>("/api/v1/stats");
export const fetchAudit = (limit = 50) =>
  request<AuditEntry[]>(`/api/v1/audit?limit=${limit}`);
export const fetchTopLinks = (limit = 10) =>
  request<TopLink[]>(`/api/v1/top-links?limit=${limit}`);
export const fetchTimingStats = () => request<TimingStats>("/api/v1/timing");
export const fetchLinkHealth = () =>
  request<LinkHealthResult[]>("/api/v1/health/links");
export const fetchLinkHealthOne = (slug: string) =>
  request<LinkHealthResult>(
    `/api/v1/health/links/${encodeURIComponent(slug)}`,
  );

// ---- click analytics ----

export interface ClickEvent {
  id: number;
  slug: string;
  clickedAt: string;
  referrer?: string;
  country?: string;
  ua?: string;
  target?: string;
}

export interface ReferrerCount {
  referrer: string;
  count: number;
}

export interface CountryCount {
  country: string;
  count: number;
}

export interface DayCount {
  day: string;
  count: number;
}

export interface ClickSummary {
  totalClicks: number;
  today: number;
  thisWeek: number;
  topReferrers: ReferrerCount[];
  topCountries: CountryCount[];
  clicksByDay: DayCount[];
  uniqueVisitors: number;
}

export const fetchClickSummary = () =>
  request<ClickSummary>("/api/v1/clicks/summary");
export const fetchLinkClickStats = (slug: string) =>
  request<ClickSummary>(`/api/v1/links/${encodeURIComponent(slug)}/clicks`);
export const fetchRecentClicks = (limit = 50, slug = "") =>
  request<ClickEvent[]>(
    `/api/v1/clicks?limit=${limit}${slug ? `&slug=${encodeURIComponent(slug)}` : ""}`,
  );

// ---- files ----

export interface FileRecord {
  id: string;
  slug: string;
  name: string;
  size: number;
  contentType: string;
  storagePath: string;
  createdAt: string;
  expiresAt?: string;
  revoked: boolean;
}

export interface UploadTicket {
  id: string;
  name: string;
  size: number;
  contentType: string;
  storagePath: string;
  createdAt: string;
  slug: string;
}

interface CreateUploadResponse {
  upload: UploadTicket;
  putUrl: string;
  slug: string;
}

export const fetchFiles = () => request<FileRecord[]>("/api/v1/files");

export const createUpload = (data: {
  name: string;
  size: number;
  contentType: string;
}) => post<CreateUploadResponse>("/api/v1/uploads", data);

export const completeUpload = (id: string) =>
  post<{ file: FileRecord; upload: UploadTicket }>(
    `/api/v1/uploads/${encodeURIComponent(id)}/complete`,
  );

export const revokeFile = (id: string) =>
  post<{ ok: string }>(`/api/v1/files/${encodeURIComponent(id)}/revoke`);

export const deleteFile = (id: string) =>
  del<{ ok: string }>(`/api/v1/files/${encodeURIComponent(id)}`);

export function uploadToS3(
  putUrl: string,
  file: File,
  contentType: string,
  onProgress?: (pct: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", putUrl);
    xhr.setRequestHeader("Content-Type", contentType);
    if (onProgress) {
      xhr.upload.addEventListener("progress", (e) => {
        if (e.lengthComputable) onProgress((e.loaded / e.total) * 100);
      });
    }
    xhr.addEventListener("load", () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve();
      else reject(new Error(`S3 upload failed: HTTP ${xhr.status}`));
    });
    xhr.addEventListener("error", () => reject(new Error("Upload failed")));
    xhr.addEventListener("abort", () => reject(new Error("Upload cancelled")));
    xhr.send(file);
  });
}
