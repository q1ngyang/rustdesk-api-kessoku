import assert from 'node:assert/strict'
import test from 'node:test'
import { toFlutterColor } from '../src/views/tag/color.js'

test('opaque and translucent tag picker values map to unsigned Flutter ARGB', () => {
  assert.equal(toFlutterColor('rgb(128, 64, 64)'), 0xff804040)
  assert.equal(toFlutterColor('rgba(255,255,255,1)'), 0xffffffff)
  assert.equal(toFlutterColor('rgba(0, 1, 2, 0.5)'), 0x80000102)
  assert.equal(toFlutterColor('rgba(0, 0, 0, 0)'), 0)
  for (const value of ['', null, 'rgb(256,0,0)', 'rgba(0,0,0,1.2)']) {
    assert.equal(toFlutterColor(value), null)
  }
})
