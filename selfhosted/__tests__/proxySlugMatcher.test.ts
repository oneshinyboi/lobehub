/**
 * @vitest-environment node
 */
import { NextRequest } from 'next/server';
import { parse, tokensToRegexp } from 'path-to-regexp';
import { describe, expect, it, vi } from 'vitest';

import { config as proxyConfig, default as middleware } from '@/proxy';

vi.mock('@/auth', () => ({
  auth: { api: { getSession: vi.fn().mockResolvedValue({ user: { id: 'user-1' } }) } },
}));

vi.mock('@/envs/auth', async (importOriginal) => {
  const { authEnv } = await importOriginal<{ authEnv: Record<string, unknown> }>();
  return { authEnv: { ...authEnv, AUTH_SECRET: 'test-auth-secret' } };
});

/** Compile a Next.js matcher source the way Next does (path-to-regexp parse + tokensToRegexp). */
const compileMatcher = (pattern: string): RegExp => tokensToRegexp(parse(pattern));

const matchesProxyMatcher = (pathname: string): boolean =>
  proxyConfig.matcher.some((pattern) => compileMatcher(pattern).test(pathname));

const slugPattern = proxyConfig.matcher.find((pattern) => compileMatcher(pattern).test('/team-a'));
const slugMatcher = slugPattern ? compileMatcher(slugPattern) : undefined;

const rewritePathname = async (url: string): Promise<string> => {
  const response = await middleware(new NextRequest(url));
  const rewrite = response?.headers.get('x-middleware-rewrite');
  expect(rewrite).toBeTruthy();
  return new URL(rewrite!).pathname;
};

describe('proxy matcher — workspace slug deep links', () => {
  it.each(['/team-a', '/team-a/agent/inbox', '/team-a/settings/members'])(
    'matches %s through the configured matcher',
    (pathname) => {
      expect(matchesProxyMatcher(pathname)).toBe(true);
    },
  );

  it.each(['/team-a', '/team-a/agent/inbox', '/team-a/settings/members'])(
    'rewrites %s into the SPA instead of falling through to not-found',
    async (pathname) => {
      const rewrite = await rewritePathname(`http://localhost:3010${pathname}?hl=en-US`);

      expect(rewrite).toMatch(new RegExp(`^/spa/[^/]+${pathname}$`));
    },
  );
});

describe('proxy matcher — reserved prefixes and file extensions', () => {
  const reservedByCatchAll = [
    '/api/chat',
    '/trpc/lambda/workspace.list',
    '/webapi/chat',
    '/oidc/auth',
    '/oauth/callback',
    '/_next/static/chunks/main.js',
    '/_spa/en-US__0/agent',
    '/_spa-auth/en-US__0/signin',
    '/_spa-share/en-US__0/share/t/topic-1',
    '/_spa-workbench/en-US__0/verify/run-1',
    '/f/asset-123',
    '/market/plugin',
    '/assets/logo.svg',
    '/favicon.ico',
    '/robots.txt',
    '/sitemap.xml',
    '/team-a/logo.png',
  ];

  it.each(reservedByCatchAll)('the slug catch-all does not match %s', (pathname) => {
    expect(slugMatcher, 'no matcher entry covers workspace slug paths').toBeDefined();
    expect(slugMatcher!.test(pathname)).toBe(false);
  });

  const unmatchedByFullConfig = [
    '/api/chat',
    '/trpc/lambda/workspace.list',
    '/webapi/chat',
    '/_next/static/chunks/main.js',
    '/_spa/en-US__0/agent',
    '/_spa-auth/en-US__0/signin',
    '/_spa-share/en-US__0/share/t/topic-1',
    '/_spa-workbench/en-US__0/verify/run-1',
    '/f/asset-123',
    '/market/plugin',
    '/assets/logo.svg',
    '/favicon.ico',
    '/robots.txt',
    '/sitemap.xml',
  ];

  it.each(unmatchedByFullConfig)('leaves %s unmatched by the full matcher', (pathname) => {
    expect(matchesProxyMatcher(pathname)).toBe(false);
  });

  it('keeps the load-bearing /oidc and /oauth literal entries while the catch-all ignores them', () => {
    // These roots have their own explicit matcher entries upstream; the slug
    // catch-all must not add a second way for arbitrary /oidc or /oauth paths
    // to reach the middleware.
    expect(slugMatcher!.test('/oidc/auth')).toBe(false);
    expect(slugMatcher!.test('/oauth/consent')).toBe(false);
    expect(matchesProxyMatcher('/oidc/auth')).toBe(true);
    expect(matchesProxyMatcher('/oauth/consent')).toBe(true);
  });
});

describe('proxy matcher — internal SPA rewrite targets and variant prefixes', () => {
  const internalSpaPaths = [
    '/spa',
    '/spa/en-US__0',
    '/spa/en-US__0/agent/agt_1',
    '/spa-auth/en-US/signin',
    '/spa-share/en-US/share/t/topic-1',
    '/spa-workbench/en-US/verify/run-1',
  ];

  const variantPrefixedPaths = ['/en-US__0/signin', '/zh-CN__1/agent/x', '/ar__0/x'];

  it.each(internalSpaPaths)('the slug catch-all does not match %s', (pathname) => {
    expect(slugMatcher, 'no matcher entry covers workspace slug paths').toBeDefined();
    expect(slugMatcher!.test(pathname)).toBe(false);
  });

  it.each(internalSpaPaths)('leaves %s unmatched by the full matcher', (pathname) => {
    expect(matchesProxyMatcher(pathname)).toBe(false);
  });

  it.each(variantPrefixedPaths)('the slug catch-all does not match variant path %s', (pathname) => {
    expect(slugMatcher, 'no matcher entry covers workspace slug paths').toBeDefined();
    expect(slugMatcher!.test(pathname)).toBe(false);
  });

  it.each(variantPrefixedPaths)(
    'leaves variant path %s unmatched by the full matcher',
    (pathname) => {
      expect(matchesProxyMatcher(pathname)).toBe(false);
    },
  );

  it.each(['/spa-team', '/spartan'])(
    'keeps slug-shaped %s matched so the exclusion only applies at a path boundary',
    (pathname) => {
      expect(matchesProxyMatcher(pathname)).toBe(true);
    },
  );
});

describe('proxy matcher — middleware rewrite targets do not re-enter the middleware', () => {
  const rewrittenPaths = [
    '/',
    '/agent/agt_1',
    '/team-a',
    '/team-a/agent/inbox',
    '/signin',
    '/share/t/topic-1',
    '/verify/run-1',
  ];

  it.each(rewrittenPaths)(
    'the rewrite target for %s is not matched by the configured matcher',
    async (pathname) => {
      const response = await middleware(
        new NextRequest(`http://localhost:3010${pathname}?hl=en-US`),
      );
      const rewrite = response?.headers.get('x-middleware-rewrite');
      expect(rewrite).toBeTruthy();

      const target = new URL(rewrite!);
      expect(target.pathname).toMatch(/^\/(?:spa|spa-auth|spa-share|spa-workbench)\//);
      expect(matchesProxyMatcher(target.pathname)).toBe(false);
    },
  );
});
