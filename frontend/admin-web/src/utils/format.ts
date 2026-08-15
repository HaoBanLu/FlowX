export const formatNumber = (value: unknown, digits = 0) =>
  Number(value || 0).toLocaleString('zh-CN', { minimumFractionDigits: digits, maximumFractionDigits: digits })
export const formatMoney = (value: unknown) => `¥${formatNumber(value, 2)}`
export const formatPercent = (value: unknown) => `${formatNumber(Number(value || 0) * 100, 2)}%`
export const formatTime = (value: unknown) =>
  value ? new Date(String(value)).toLocaleString('zh-CN', { hour12: false }) : '--'
export const formatBytes = (value: unknown) => {
  const size = Number(value || 0)
  if (!size) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(Math.floor(Math.log(size) / Math.log(1024)), units.length - 1)
  return `${(size / 1024 ** index).toFixed(index ? 2 : 0)} ${units[index]}`
}
