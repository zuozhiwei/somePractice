import request from '../api/request'

const attemptPath = id => '/course/attempts/' + encodeURIComponent(id)

export const courseApi = {
  drafts: id => request.get('/course/tasks/' + id + '/attempts'),
  create: (id, delivery, file) => {
    const form = new FormData()
    form.append('delivery', JSON.stringify(delivery))
    if (file) form.append('artifact', file)
    return request.post('/course/tasks/' + id + '/attempts', form, { timeout: 120000 })
  },
  attempt: id => request.get(attemptPath(id)),
  discard: id => request.delete(attemptPath(id)),
  retry: id => request.post(attemptPath(id) + '/retry', {}),
  submit: (id, manual) => request.post(attemptPath(id) + '/submit', { submitForManual: manual }),
  evidence: id => request.get('/submissions/' + id + '/assessment'),
  download: id => request.get(attemptPath(id) + '/artifact', { responseType: 'blob', timeout: 120000 }),
  starter: name => request.get('/course/starters/' + name, { responseType: 'blob' }),
}

export const modeName = { browser: '浏览器自测', script: '后台脚本验收', manual: '教师现场验收' }

export function versionCode(number) { return 'T' + String(number).padStart(2, '0') }

export function downloadBlob(blob, name) {
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = name
  anchor.click()
  setTimeout(() => URL.revokeObjectURL(url), 30000)
}
