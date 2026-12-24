// 未声明独立检查入口的服务只能由用户直接发起查询。
function updateProbe() {
  const selected = document.querySelector('select[name=service] option:checked')
  // 切换连接后隐藏旧候选，避免对先前服务误发查询。
  const result = document.getElementById('result')
  if (selected && result.dataset.service) result.hidden = selected.value !== result.dataset.service
  const button = document.querySelector('button[value=probe]')
  if (button) button.hidden = selected?.dataset.probe !== 'true'
}
document.addEventListener('change', updateProbe)
window.addEventListener('pageshow', updateProbe)
// 表单使用浏览器原生导航，仅在提交后显示等待状态，避免重复操作。
document.addEventListener('submit', function showProgress(event) {
  if (document.body.hasAttribute('aria-busy')) {
    event.preventDefault()
    return
  }
  document.body.setAttribute('aria-busy', 'true')
  document.getElementById('loading').hidden = false
})
// 后退恢复浏览器页面缓存时清理等待状态。
window.addEventListener('pageshow', function resetProgress() {
  document.body.removeAttribute('aria-busy')
  document.getElementById('loading').hidden = true
})
