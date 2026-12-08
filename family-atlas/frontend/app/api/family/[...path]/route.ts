import { NextRequest, NextResponse } from "next/server";

const backendUrl = () =>
  (process.env.FAMILY_API_URL || "http://family-backend:8080").replace(/\/$/, "");

async function proxy(request: NextRequest, path: string[]) {
  const target = `${backendUrl()}/api/v1/family/${path.join("/")}${request.nextUrl.search}`;
  const headers = new Headers();
  const authorization = request.headers.get("authorization");
  if (authorization) headers.set("authorization", authorization);
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("cookie", cookie);

  try {
    const response = await fetch(target, {
      method: request.method,
      headers,
      cache: "no-store",
      body: request.method === "GET" || request.method === "HEAD" ? undefined : request.body,
      // Required by Node fetch when forwarding a streaming request body.
      duplex: "half",
    } as RequestInit);
    return new NextResponse(response.body, {
      status: response.status,
      headers: {
        "content-type": response.headers.get("content-type") || "application/json",
        "cache-control": "no-store",
      },
    });
  } catch {
    return NextResponse.json({ error: "family_api_unavailable" }, { status: 503 });
  }
}

type RouteContext = { params: Promise<{ path: string[] }> };

export async function GET(request: NextRequest, context: RouteContext) {
  return proxy(request, (await context.params).path);
}

export async function POST(request: NextRequest, context: RouteContext) {
  return proxy(request, (await context.params).path);
}
