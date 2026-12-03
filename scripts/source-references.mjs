import assert from 'node:assert/strict'
import {createHash} from 'node:crypto'
import {readFileSync} from 'node:fs'

const {version,references,registryProjectionSHA256}=JSON.parse(readFileSync(new URL('../.github/solovey-sources.json',import.meta.url)))
assert.equal(version,1)
assert.equal(createHash('sha256').update(JSON.stringify({version,references})).digest('hex'),registryProjectionSHA256)

export function sourceReference(role) {
  const value=references[role]
  assert.equal(typeof value,'string',`missing source role: ${role}`)
  return value
}
