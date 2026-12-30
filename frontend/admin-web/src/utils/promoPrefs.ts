export type PromoPrefs = {
  channel_id?: string
  domain_id?: string
  port?: number
  path_mode?: string
}

const KEY = 'flowx_promo_prefs'

export function loadPromoPrefs(): PromoPrefs {
  try {
    const raw = localStorage.getItem(KEY)
    return raw ? (JSON.parse(raw) as PromoPrefs) : {}
  } catch {
    return {}
  }
}

export function savePromoPrefs(prefs: PromoPrefs) {
  localStorage.setItem(KEY, JSON.stringify({ ...loadPromoPrefs(), ...prefs }))
}