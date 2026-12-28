import { ElDrawer } from 'element-plus'

let installed = false

function disableMaskClose(prop: unknown) {
  if (prop && typeof prop === 'object' && 'default' in prop) {
    ;(prop as { default: boolean }).default = false
  }
}

// Drawers hold form input; accidental mask clicks must not discard them.
export function installOverlayDefaults() {
  if (installed) return
  installed = true
  disableMaskClose(ElDrawer.props?.closeOnClickModal)
}
