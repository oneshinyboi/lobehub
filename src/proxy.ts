import { defineConfig } from '@/libs/next/proxy/define-config';

const { middleware } = defineConfig();

// required to be literal
export const config = {
  matcher: [
    // NOTE: `/api`, `/trpc`, `/webapi` are intentionally NOT matched. The
    // middleware is a no-op for them — `defaultMiddleware` short-circuits the
    // rewrite half via `backendApiEndpoints`, and they're all public routes, so
    // the better-auth session lookup is skipped. Auth lives in the route
    // handlers (`checkAuth`, trpc `protectedProcedure`), which return JSON 401s
    // rather than the HTML redirect-to-signin. Skipping the matcher avoids a
    // needless middleware invocation on the hottest backend traffic. (/oidc and
    // /oauth stay matched below — their middleware pass is still load-bearing.)
    // include the /
    '/',
    '/acceptance',
    '/acceptance(.*)',
    '/apps',
    '/apps(.*)',
    // Pre-rename Marketplace URLs: the SPA redirects them to `/marketplace`.
    '/community',
    '/community(.*)',
    '/channels',
    '/channels/(.*)',
    '/dashboard',
    '/dashboard(.*)',
    '/labs',
    '/marketplace',
    '/marketplace(.*)',
    '/eval',
    '/eval(.*)',
    /** Shared-agent pages need the same SPA rewrite as the other client routes. */
    '/a',
    '/a/(.*)',
    '/agent',
    '/agent(.*)',
    '/group',
    '/group(.*)',
    '/changelog(.*)',
    '/settings(.*)',
    '/image',
    '/music',
    '/video',
    '/resource',
    '/resource(.*)',
    '/profile(.*)',
    '/invite/(.*)',
    '/projects',
    '/project',
    '/project/(.*)',
    '/page',
    '/page(.*)',
    '/tasks',
    '/tasks(.*)',
    '/task',
    '/task(.*)',
    '/goals',
    '/goals(.*)',
    '/goal',
    '/goal(.*)',
    '/me',
    '/me(.*)',
    '/share(.*)',

    '/onboarding',
    '/onboarding(.*)',

    '/signup(.*)',
    '/signin(.*)',
    '/verify-email(.*)',
    '/verify-im(.*)',
    // Retired report links: the Workbench redirects them into Acceptance.
    '/verify',
    '/verify/(.*)',
    '/reset-password(.*)',
    '/auth-error(.*)',
    '/oauth(.*)',
    '/oidc(.*)',
    '/market-auth-callback(.*)',

    // Workspace deep links: arbitrary `/{slug}` paths (e.g. `/team-a`,
    // `/team-a/agent/inbox`) are SPA routes too. Exclude backend/static prefixes
    // (including the internal `/spa*` rewrite targets) and any path carrying a
    // file extension. Reserved roots with their own literal entry above
    // (`/oidc`, `/oauth`, …) stay matched by those entries.
    '/((?!api(?:/|$)|trpc(?:/|$)|webapi(?:/|$)|oidc(?:/|$)|oauth(?:/|$)|_next(?:/|$)|_spa(?:/|$)|_spa-auth(?:/|$)|_spa-share(?:/|$)|_spa-workbench(?:/|$)|spa(?:/|$)|spa-auth(?:/|$)|spa-share(?:/|$)|spa-workbench(?:/|$)|(?:[a-z]{2}(?:-[A-Z]{2})?)__[01](?:/|$)|f/|market/|assets(?:/|$)|.*\\.[^/]+).*)',
  ],
};

export default middleware;
