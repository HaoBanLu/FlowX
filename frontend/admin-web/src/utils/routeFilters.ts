import type { LocationQueryRaw, RouteLocationNormalizedLoaded, Router } from 'vue-router'

export function readQueryString(route: RouteLocationNormalizedLoaded, key: string): string {
  const raw = route.query[key]
  if (typeof raw === 'string') return raw
  if (Array.isArray(raw) && typeof raw[0] === 'string') return raw[0]
  return ''
}

/** Replace query keys; empty values remove the key. Skips navigation when unchanged. */
export function replaceRouteQuery(router: Router, route: RouteLocationNormalizedLoaded, patch: Record<string, string>) {
  const next: LocationQueryRaw = { ...route.query }
  for (const [key, value] of Object.entries(patch)) {
    if (value) next[key] = value
    else delete next[key]
  }
  const same =
    Object.keys(next).length === Object.keys(route.query).length &&
    Object.entries(next).every(([k, v]) => route.query[k] === v)
  if (!same) router.replace({ query: next })
}