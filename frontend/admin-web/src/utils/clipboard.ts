import { ElMessage } from 'element-plus'

export async function copyText(text: string, okMessage = '已复制到剪贴板') {
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(okMessage)
  } catch {
    ElMessage.error('复制失败，请手动选择内容')
  }
}