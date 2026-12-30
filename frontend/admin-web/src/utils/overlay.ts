import { ElDrawer } from 'element-plus'

let installed = false

// 点击遮罩关闭抽屉，减少多余点击；确认框仍禁止遮罩关闭。
export function installOverlayDefaults() {
  if (installed) return
  installed = true
  const prop = ElDrawer.props?.closeOnClickModal
  if (prop && typeof prop === 'object' && 'default' in prop) {
    ;(prop as { default: boolean }).default = true
  }
}