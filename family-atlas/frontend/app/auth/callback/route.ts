import { NextRequest, NextResponse } from "next/server";
import { cookies } from "next/headers";

export async function GET(request: NextRequest) {
  const params = request.nextUrl.searchParams;
  const code = params.get("code");
  const state = params.get("state");
  const store = await cookies();
  const expectedState = store.get("family_sso_state")?.value;
  const verifier = store.get("family_sso_verifier")?.value;
  const clientId = process.env.FAMILY_SSO_CLIENT_ID;
  const clientSecret = process.env.FAMILY_SSO_CLIENT_SECRET;
  const publicUrl = process.env.FAMILY_PUBLIC_URL || "https://family.erman.ai";
  const redirectUri = process.env.FAMILY_SSO_REDIRECT_URI || new URL("/auth/callback", publicUrl).toString();
  const tokenUrl = process.env.FAMILY_SSO_TOKEN_URL || "https://erman.ai/api/v1/family/sso/token";

  if (!code || !state || !expectedState || state !== expectedState || !verifier || !clientId || !clientSecret) {
    return NextResponse.json({ error: "invalid_family_sso_callback" }, { status: 400 });
  }

  const body = new URLSearchParams({
    grant_type: "authorization_code",
    code,
    redirect_uri: redirectUri,
    code_verifier: verifier,
  });
  const basic = Buffer.from(`${clientId}:${clientSecret}`).toString("base64");
  let response: Response;
  try {
    response = await fetch(tokenUrl, {
      method: "POST",
      headers: { authorization: `Basic ${basic}`, "content-type": "application/x-www-form-urlencoded" },
      body,
      cache: "no-store",
    });
  } catch {
    return NextResponse.json({ error: "family_sso_exchange_unavailable" }, { status: 502 });
  }
  if (!response.ok) {
    return NextResponse.json({ error: "family_sso_exchange_failed" }, { status: 401 });
  }
  const payload = await response.json() as { access_token?: string; expires_in?: number };
  if (!payload.access_token) {
    return NextResponse.json({ error: "family_sso_token_missing" }, { status: 502 });
  }

  const result = NextResponse.redirect(new URL("/", publicUrl));
  result.cookies.set("family_session", payload.access_token, {
    httpOnly: true,
    secure: true,
    sameSite: "lax",
    path: "/",
    maxAge: Math.min(payload.expires_in || 900, 900),
  });
  result.cookies.set("family_sso_state", "", { ...cookieClearOptions, path: "/auth" });
  result.cookies.set("family_sso_verifier", "", { ...cookieClearOptions, path: "/auth" });
  return result;
}

const cookieClearOptions = { httpOnly: true, secure: true, sameSite: "lax" as const, maxAge: 0 };