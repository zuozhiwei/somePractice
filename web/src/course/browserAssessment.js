import { unzipSync } from 'fflate'
import { parse, serialize } from 'parse5'

const utf8 = new TextDecoder('utf-8', { fatal: true })
const root = new URL('https://lesson.invalid/')
const allowedTags = new Set('html head body title style link h1 h2 h3 p img a main article section header footer nav div span strong em b i small figure figcaption ul ol li br hr'.split(' '))
const allowedAttrs = new Set(['lang', 'class', 'id', 'style', 'alt', 'width', 'height', 'role'])
const pictures = { png:'image/png', jpg:'image/jpeg', jpeg:'image/jpeg', gif:'image/gif', webp:'image/webp', avif:'image/avif' }
const limit = 16 * 1024 * 1024

function localPath(value, base) {
  try {
    const url = new URL(value, new URL(base, root))
    if (url.origin !== root.origin || url.search || url.hash) return ''
    return decodeURIComponent(url.pathname.slice(1))
  } catch { return '' }
}

function unpack(bytes, name) {
  if (name.toLowerCase() === 'index.html') return new Map([['index.html', bytes]])
  let expanded = 0
  let members = 0
  const normalized = new Set()
  const result = unzipSync(bytes, { filter: ({ name, originalSize }) => {
    const parts = name.replace(/\/$/, '').split('/')
    const key = name.replace(/\/$/, '').toLowerCase()
    if (++members > 2000 || parts.some(part => !part || part === '..' || part === '.' || /[:\\\0]/.test(part)) || normalized.has(key)) {
      throw new Error('ZIP 中有异常路径或重复文件，请重新压缩')
    }
    normalized.add(key)
    expanded += originalSize
    if (expanded > 64 * 1024 * 1024 || originalSize > limit) throw new Error('网页包解压后过大')
    return !name.endsWith('/') && !name.startsWith('__MACOSX/') && !parts.some(part => part.startsWith('.'))
  } })
  const files = new Map(Object.entries(result))
  if (files.has('index.html')) return files
  const roots = new Set([...files.keys()].map(key => key.split('/')[0]))
  if (roots.size !== 1) return files
  const prefix = [...roots][0] + '/'
  return new Map([...files].map(([key, data]) => [key.slice(prefix.length), data]))
}

function contentType(key) {
  return pictures[key.split('.').pop().toLowerCase()]
}

function previewDocument(source, file, assets, objectURLs) {
  const tree = parse(source)
  function urlFor(key, type) {
    const url = URL.createObjectURL(new Blob([assets.get(key)], { type }))
    objectURLs.push(url)
    return url
  }
  function clean(parent) {
    parent.childNodes = (parent.childNodes || []).filter(node => !node.tagName || allowedTags.has(node.tagName))
    for (const node of parent.childNodes) {
      if (!node.tagName) continue
      const attr = Object.fromEntries(node.attrs.map(({ name, value }) => [name, value]))
      node.attrs = node.attrs.filter(({ name }) => allowedAttrs.has(name))
      if (node.tagName === 'img') {
        const key = localPath(attr.src, file)
        const type = contentType(key)
        if (type && assets.has(key)) {
          node.attrs.push({ name:'src', value:urlFor(key, type) }, { name:'data-local-image', value:key })
        }
      }
      if (node.tagName === 'link' && attr.rel?.toLowerCase() === 'stylesheet') {
        const key = localPath(attr.href, file)
        if (key.endsWith('.css') && assets.has(key)) {
          node.attrs.push({ name:'rel', value:'stylesheet' }, { name:'href', value:urlFor(key,'text/css') }, { name:'data-local-style', value:key })
        }
      }
      if (node.tagName === 'a') {
        const key = localPath(attr.href, file)
        if (key && assets.has(key)) node.attrs.push({ name:'href', value:'#' }, { name:'data-local-page', value:key })
      }
      clean(node)
    }
  }
  clean(tree)
  const serialized = serialize(tree)
  const policy = "default-src 'none'; img-src blob:; style-src 'unsafe-inline' blob:; base-uri 'none'; form-action 'none'"
  // No student script can execute. The parent may inspect the layout of the isolated frame.
  return serialized.replace('<head>', '<head><meta http-equiv="Content-Security-Policy" content="' + policy + '">')
}

async function openPreview(files, file, width, run) {
  const source = files.get(file)
  if (!source) return null
  const urls = []
  const frame = document.createElement('iframe')
  frame.setAttribute('sandbox', 'allow-same-origin')
  frame.setAttribute('aria-hidden', 'true')
  frame.tabIndex = -1
  frame.style.cssText = 'border:0;pointer-events:none;position:fixed;top:0;left:-200vw;width:' + width + 'px;height:800px;'
  try {
    await new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error('网页预览没有加载完成')), 4500)
      frame.onload = () => { clearTimeout(timer); resolve() }
      frame.srcdoc = previewDocument(utf8.decode(source), file, files, urls)
      document.body.append(frame)
    })
    return await run(frame.contentDocument, frame.contentWindow)
  } finally {
    frame.remove()
    urls.forEach(url => URL.revokeObjectURL(url))
  }
}

function textMatches(el, expected) {
  return visible(el) && el.textContent.trim() === expected?.trim()
}

function visible(el) {
  if (!el) return false
  const rect = el.getBoundingClientRect()
  for (let current = el; current; current = current.parentElement) {
    const style = current.ownerDocument.defaultView.getComputedStyle(current)
    if (style.display === 'none' || style.visibility !== 'visible' || Number(style.opacity) === 0) return false
  }
  return rect.width > 0 && rect.height > 0
}

function follows(doc, label, target) {
  const link = [...doc.querySelectorAll('a')].find(a => textMatches(a,label))
  if (!link?.hasAttribute('href')) return false
  let navigates = false
  link.addEventListener('click', e => {
    navigates = !e.defaultPrevented && link.dataset.localPage === target
    e.preventDefault()
  }, { once:true })
  link.click()
  return navigates
}

const outcome = (ok, success, failure) => ({ status:ok ? 'PASSED' : 'FAILED', evidence:ok ? success : failure })
const blocked = evidence => ({ status:'PREREQUISITE_BLOCKED', evidence })

async function inspectFiles(files, number, expected) {
  const home = async callback => openPreview(files, 'index.html', 1280, callback)
  const works = async callback => openPreview(files, 'works.html', 1280, callback)
  if (!files.has('index.html')) {
    return [outcome(false,'','缺少项目入口 index.html'), blocked('先补齐首页文件'), blocked('先补齐首页文件')]
  }
  if (number === 1) {
    return home(doc => [
      outcome(doc.body, '浏览器已打开所选文件', '浏览器没有找到正文'),
      outcome(textMatches(doc.querySelector('h1'), expected.heading), '标题可见且与填写文字相同', '请核对可见的 h1 与预期标题'),
      outcome(textMatches(doc.querySelector('p'), expected.intro), '介绍段落可见且与填写文字相同', '请核对可见的 p 与预期介绍'),
    ])
  }
  if (number === 2) {
    const image = doc => [...doc.images].find(item => item.dataset.localImage === 'images/avatar.jpg') || doc.querySelector('img')
    const first = await home(doc => ({ loaded:visible(image(doc)) && image(doc).naturalWidth>0, alt:image(doc)?.alt }))
    const reopened = await home(doc => visible(image(doc)) && image(doc).dataset.localImage === 'images/avatar.jpg' && image(doc).naturalWidth>0)
    return [
      outcome(first.loaded,'所选图片实际已解码并显示','首页图片没有加载，请核对目录与扩展名'),
      outcome(first.alt?.trim() && first.alt.trim() === expected.alt?.trim(),'替代文字匹配','请核对图片的 alt 与预期文字'),
      outcome(reopened,'在新预览中仍能从 ZIP 内的 images/avatar.jpg 打开','请把图片一同打包，首页使用 images/avatar.jpg 的站内相对路径'),
    ]
  }
  if (number === 3) {
    const enter = await home(doc => follows(doc,'我的作品','works.html'))
    const show = await works(doc => ({
      content:textMatches(doc.querySelector('h1'),'我的作品') && [...doc.querySelectorAll('p')].some(p => textMatches(p,'这是我的第一个网页作品。')),
      back:follows(doc,'返回首页','index.html'),
    }))
    const heading = await home(doc => visible(doc.querySelector('h1')) && (doc.querySelector('h1').textContent.trim().length > 0))
    return [
      outcome(enter && show,'首页链接可进入包内的作品页','检查「我的作品」链接和 works.html'),
      outcome(show?.content,'作品页标题与说明正确','检查作品页 h1 与约定介绍段'),
      outcome(show?.back && heading,'可以返回带标题的首页','检查「返回首页」指向 index.html'),
    ]
  }
  if (number === 4) {
    const styleSummary = (doc, win) => {
      const header = doc.querySelector('h1')
      const paragraph = doc.querySelector('p')
      const h = header && win.getComputedStyle(header)
      const p = paragraph && win.getComputedStyle(paragraph)
      return {
        shared:[...doc.styleSheets].some(sheet => sheet.ownerNode.dataset?.localStyle === 'css/style.css'),
        title:h?.fontSize === '24px' && h.color === 'rgb(37, 99, 235)',
        body:p?.fontSize === '16px' && p.lineHeight === '24px',
      }
    }
    const results = [await home(styleSummary), await works(styleSummary)]
    return [
      outcome(results.every(r => r?.shared),'两页实际加载同一份 css/style.css','请在两个 HTML 的 head 中引入 css/style.css'),
      outcome(results.every(r => r?.title),'两页 h1 均为指定字号与蓝色','标题应为 24px 与 #2563eb'),
      outcome(results.every(r => r?.body),'两页 p 均为 16px 与 24px 行高','检查两个页面正文的字号和行高'),
    ]
  }
  const layout = (doc) => {
    const picture = doc.querySelector('img')
    const h1 = doc.querySelector('h1')
    const intro = doc.querySelector('p')
    const link = [...doc.querySelectorAll('a')].find(a => textMatches(a,'我的作品'))
    const im = picture?.getBoundingClientRect()
    const h = h1?.getBoundingClientRect()
    const width = doc.documentElement.clientWidth
    const fits = el => visible(el) && el.getBoundingClientRect().left>=-1 && el.getBoundingClientRect().right<=width+1
    return { left:im?.right<=h?.left+1, above:im?.bottom<=h?.top+1,
      visible:[picture,h1,intro,link].every(fits) && visible(picture) && picture.naturalWidth>0 &&
        follows(doc,'我的作品','works.html'), overflow:doc.documentElement.scrollWidth>width+1 }
  }
  const desktop = await home(layout)
  const mobile = await openPreview(files,'index.html',375,layout)
  return [
    outcome(desktop.left && mobile.above,'电脑图左文右，手机图上文下','检查图片与介绍的布局方向及窄屏媒体查询'),
    outcome(desktop.visible && mobile.visible && desktop.left && mobile.above,'两种宽度都能阅读介绍并访问作品','检查文字、图片以及作品链接是否可见、重叠或被裁切'),
    outcome(!mobile.overflow,'375px 的页面无横向溢出','检查固定宽度、边距和图片尺寸'),
  ]
}

export async function browserAssessment(file,spec,expected) {
  if (!file.size || file.size>limit) throw new Error('请选择不超过 16 MiB 的源码包')
  if (!crypto.subtle) throw new Error('需要通过 HTTPS 或本机地址打开平台才能自测')
  const bytes = new Uint8Array(await file.arrayBuffer())
  const digest = new Uint8Array(await crypto.subtle.digest('SHA-256',bytes))
  const sha256 = Array.from(digest, byte => byte.toString(16).padStart(2,'0')).join('')
  const files = unpack(bytes,file.name)
  const nodes = await inspectFiles(files,spec.number,expected)
  return { nodes,digest:sha256 }
}
