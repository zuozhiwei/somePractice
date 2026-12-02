import assert from 'node:assert/strict'
import { test } from 'node:test'
import { bilibiliVideo } from '../src/components/bilibiliVideo.js'

test('Bilibili watch URLs become official opt-in players at the same part', () => {
  assert.deepEqual(bilibiliVideo('https://m.bilibili.com/video/BV1B7411m7LV/?spm_id_from=share&p=2'), {
    watchUrl: 'https://www.bilibili.com/video/BV1B7411m7LV?p=2',
    embedUrl: 'https://player.bilibili.com/player.html?bvid=BV1B7411m7LV&p=2&autoplay=0&danmaku=0'
  })
  assert.equal(bilibiliVideo('https://www.bilibili.com/video/av12345').embedUrl,
    'https://player.bilibili.com/player.html?aid=12345&autoplay=0&danmaku=0')
})

test('Bilibili player URLs are normalized without carrying unknown parameters', () => {
  assert.deepEqual(bilibiliVideo('https://player.bilibili.com/player.html?aid=12345&autoplay=1&p=-1'), {
    watchUrl: 'https://www.bilibili.com/video/av12345',
    embedUrl: 'https://player.bilibili.com/player.html?aid=12345&autoplay=0&danmaku=0'
  })
})

test('non-video links and forged hosts are left to normal Markdown handling', () => {
  for (const url of [
    'https://b23.tv/AbCdE12',
    'https://www.bilibili.com/read/cv12345',
    'https://www.bilibili.com/video/BVbad',
    'https://www.bilibili.com/video/BV1B7411m7LV/unrelated',
    'https://bilibili.com.example.org/video/BV1B7411m7LV',
    'https://www.bilibili.com@example.org/video/BV1B7411m7LV',
    'https://www.bilibili.com:1870/video/BV1B7411m7LV',
    'https://player.bilibili.com/other?bvid=BV1B7411m7LV',
    'http://www.bilibili.com/video/BV1B7411m7LV',
    'javascript:console.log(1)',
    undefined
  ]) {
    assert.equal(bilibiliVideo(url), null, url)
  }
})
