import { ElMessageBox, type ElMessageBoxOptions } from 'element-plus'

export function confirmAction(message: string, title: string, options: ElMessageBoxOptions = {}) {
  return ElMessageBox.confirm(message, title, { ...options, closeOnClickModal: false })
}
