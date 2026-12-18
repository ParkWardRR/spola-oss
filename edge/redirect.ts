// Bunny Edge Script — standalone mode (this script IS the origin).
// Deployed to the links pull zone. Runs on every request.

import * as BunnySDK from "https://esm.sh/@bunny.net/edgescript-sdk@0.13.0";

const STORAGE_ZONE = process.env.STORAGE_ZONE_NAME ?? "";
const STORAGE_KEY = process.env.STORAGE_ZONE_PASSWORD ?? "";
const STORAGE_HOST = process.env.STORAGE_ZONE_STORAGE_HOSTNAME ?? "la.storage.bunnycdn.com";
const TOKEN_AUTH_KEY = process.env.TOKEN_AUTH_KEY ?? "";
const FILES_HOSTNAME = process.env.FILES_HOSTNAME ?? "";

interface LinkRecord {
  type: "link" | "file";
  target?: string;
  status?: number;
  path?: string;
  name?: string;
  expires_at?: string;
}

async function readLinkRecord(slug: string): Promise<LinkRecord | null> {
  const url = `https://${STORAGE_HOST}/${STORAGE_ZONE}/_links/${encodeURIComponent(slug)}.json`;
  const res = await fetch(url, {
    headers: { AccessKey: STORAGE_KEY, Accept: "application/json" },
  });
  if (!res.ok) return null;
  return res.json();
}

async function signURL(path: string, expireSeconds: number): Promise<string> {
  if (!TOKEN_AUTH_KEY) throw new Error("TOKEN_AUTH_KEY not configured");
  const expires = Math.floor(Date.now() / 1000) + expireSeconds;
  const enc = new TextEncoder();
  const hash = await crypto.subtle.digest(
    "SHA-256",
    enc.encode(TOKEN_AUTH_KEY + path + expires.toString()),
  );
  const token = btoa(String.fromCharCode(...new Uint8Array(hash)))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
  return `https://${FILES_HOSTNAME}${path}?token=${token}&expires=${expires}`;
}

const HIT_ENDPOINT = process.env.HIT_ENDPOINT ?? "";
const LINK_DOMAIN = process.env.LINK_DOMAIN ?? "";
const RESERVED_SUBDOMAINS = new Set([
  "www", "mail", "smtp", "imap", "pop", "ftp", "ns1", "ns2",
  "api", "cdn", "admin", "app", "staging", "dev",
]);

function extractSlug(url: URL, host: string): string {
  if (LINK_DOMAIN && host.endsWith("." + LINK_DOMAIN) && host !== LINK_DOMAIN) {
    const sub = host.slice(0, host.length - LINK_DOMAIN.length - 1);
    if (sub && !sub.includes(".") && !RESERVED_SUBDOMAINS.has(sub)) {
      return sub;
    }
  }
  return url.pathname.slice(1);
}

function trackHit(slug: string, request: Request): void {
  if (!HIT_ENDPOINT) return;
  const ref = request.headers.get("referer") ?? "";
  const ua = request.headers.get("user-agent") ?? "";
  const cc = request.headers.get("CDN-CountryCode") ?? "";
  const ip = request.headers.get("X-Forwarded-For")?.split(",")[0]?.trim() ?? "";
  const url = `${HIT_ENDPOINT}/${encodeURIComponent(slug)}?ref=${encodeURIComponent(ref)}&ua=${encodeURIComponent(ua.slice(0, 200))}&cc=${encodeURIComponent(cc)}`;
  fetch(url, {
    method: "POST",
    headers: ip ? { "X-Forwarded-For": ip } : {},
  }).catch(() => {});
}

BunnySDK.net.http.serve(async (request: Request): Promise<Response> => {
  const url = new URL(request.url.replace("http://", "https://"));
  const host = (request.headers.get("host") ?? url.hostname).split(":")[0];
  const slug = extractSlug(url, host);

  if (!slug) {
    return new Response(null, { status: 204 });
  }
  if (slug === "favicon.ico" || slug === "favicon.svg") {
    const faviconURL = `https://${STORAGE_HOST}/${STORAGE_ZONE}/_static/${slug}`;
    const res = await fetch(faviconURL, {
      headers: { AccessKey: STORAGE_KEY },
    });
    if (res.ok) {
      return new Response(res.body, {
        headers: {
          "Content-Type": slug.endsWith(".svg") ? "image/svg+xml" : "image/x-icon",
          "Cache-Control": "public, max-age=86400",
          "X-Served-By": "spola-edge",
        },
      });
    }
    return new Response(null, { status: 204 });
  }
  if (slug === "robots.txt") {
    return new Response("User-agent: *\nDisallow: /\n", {
      headers: { "Content-Type": "text/plain", "Cache-Control": "public, max-age=86400" },
    });
  }

  const record = await readLinkRecord(slug);

  if (!record) {
    return new Response("Not found\n", {
      status: 404,
      headers: {
        "Content-Type": "text/plain",
        "Cache-Control": "public, max-age=60",
        "X-Served-By": "spola-edge",
      },
    });
  }

  if (record.type === "link" && record.target) {
    if (record.expires_at) {
      const exp = new Date(record.expires_at).getTime();
      if (!isNaN(exp) && Date.now() > exp) {
        return new Response("This link has expired.\n", {
          status: 410,
          headers: {
            "Content-Type": "text/plain",
            "Cache-Control": "public, max-age=60",
            "X-Served-By": "spola-edge",
          },
        });
      }
    }
    trackHit(slug, request);
    return new Response(null, {
      status: record.status || 302,
      headers: {
        Location: record.target,
        "Cache-Control": "private, no-store",
        "X-Served-By": "spola-edge",
      },
    });
  }

  if (record.type === "file" && record.path) {
    try {
      const signed = await signURL(record.path, 60);
      trackHit(slug, request);
      return new Response(null, {
        status: 302,
        headers: {
          Location: signed,
          "Cache-Control": "no-store",
          "X-Served-By": "spola-edge",
        },
      });
    } catch {
      return new Response("File signing unavailable\n", {
        status: 502,
        headers: { "Content-Type": "text/plain", "X-Served-By": "spola-edge" },
      });
    }
  }

  return new Response("Bad record\n", {
    status: 500,
    headers: { "Content-Type": "text/plain", "X-Served-By": "spola-edge" },
  });
});
