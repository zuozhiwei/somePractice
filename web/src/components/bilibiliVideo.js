const watchHosts = new Set(['bilibili.com', 'www.bilibili.com', 'm.bilibili.com'])
const bvNumber = /^BV[A-Za-z0-9]{10}$/
const avNumber = /^[1-9][0-9]{0,18}$/
const partNumber = /^[1-9][0-9]{0,4}$/

export function bilibiliVideo(source) {
  if (typeof source !== 'string') return null
  let link
  try { link = new URL(source.trim()) } catch { return null }
  if (link.protocol !== 'https:' || link.port || link.username || link.password) return null

  let bvid
  let aid
  if (watchHosts.has(link.hostname)) {
    const match = /^\/video\/([^/]+)\/?$/.exec(link.pathname)
    if (!match) return null
    const id = match[1]
    if (bvNumber.test(id)) bvid = id
    else if (id.startsWith('av') && avNumber.test(id.slice(2))) aid = id.slice(2)
  } else if (link.hostname === 'player.bilibili.com' && link.pathname === '/player.html') {
    const video = link.searchParams.get('bvid')
    const archive = link.searchParams.get('aid')
    if (bvNumber.test(video ?? '')) bvid = video
    else if (avNumber.test(archive ?? '')) aid = archive
  }
  if (!bvid && !aid) return null

  const watch = new URL('https://www.bilibili.com/video/' + (bvid || 'av' + aid))
  const embed = new URL('https://player.bilibili.com/player.html')
  embed.searchParams.set(bvid ? 'bvid' : 'aid', bvid || aid)
  const part = link.searchParams.get('p')
  if (partNumber.test(part ?? '')) {
    watch.searchParams.set('p', part)
    embed.searchParams.set('p', part)
  }
  embed.searchParams.set('autoplay', '0')
  embed.searchParams.set('danmaku', '0')
  return { watchUrl: watch.href, embedUrl: embed.href }
}
