import { NextResponse } from "next/server";
import { cookies } from "next/headers";
import { randomBytes, createHash } from "node:crypto";

const cookieOptions = {
  httpOnly: true,
  secure: true,
  sameSite: "lax" as const,
  path: "/auth",
  maxAge: 300,
};

export async function GET(request: Request) {
  const clientId = process.env.FAMILY_SSO_CLIENT_ID;
  const publicUrl = process.env.FAMILY_PUBLIC_URL || "https://family.erman.ai";
  const redirectUri = process.env.FAMILY_SSO_REDIRECT_URI || new URL("/auth/callback", publicUrl).toString();
  const authorizeUrl = process.env.FAMILY_SSO_AUTHORIZE_URL || "https://erman.ai/api/v1/family/sso/authorize";
  if (!clientId || !redirectUri) {
    return NextResponse.json({ error: "family_sso_not_configured" }, { status: 503 });
  }

  const state = randomBytes(32).toString("base64url");
  const verifier = randomBytes(32).toString("base64url");
  const challenge = createHash("sha256").update(verifier).digest("base64url");
  const url = new URL(authorizeUrl);
  url.searchParams.set("client_id", clientId);
  url.searchParams.set("redirect_uri", redirectUri);
  url.searchParams.set("response_type", "code");
  url.searchParams.set("scope", "openid");
  url.searchParams.set("state", state);
  url.searchParams.set("code_challenge", challenge);
  url.searchParams.set("code_challenge_method", "S256");

  const store = await cookies();
  store.set("family_sso_state", state, cookieOptions);
  store.set("family_sso_verifier", verifier, cookieOptions);
  return NextResponse.redirect(url);
}