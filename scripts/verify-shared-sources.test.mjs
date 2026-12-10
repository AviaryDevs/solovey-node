import assert from 'node:assert/strict'
import {test} from 'node:test'
import {sourceReference} from './source-references.mjs'
import {validateComponentGraph, validateModule, validateResolution} from './verify-shared-sources.mjs'

const root = sourceReference('node.module')
const platform = sourceReference('platform.module')
const runtime = sourceReference('runtime.module')
const component = sourceReference('component-observability-extra.module')
const sum = `h1:${'A'.repeat(43)}=`
const pins = new Map([[platform, null], [runtime, null]])
const module = {Module: {Path: root}, Go: '1.26.11', Require: [
  {Path: platform, Version: 'v0.2.0'}, {Path: runtime, Version: 'v0.1.0'},
]}
const requirements = validateModule(module, pins)
const resolved = [{Path: root, Main: true}, ...[...requirements].map(([Path, Version]) => ({Path, Version, Sum: sum, GoModSum: sum}))]

test('local or indirect replacement of a required owner is rejected', () => {
  assert.throws(() => validateModule({...module, Replace: [{Old: {Path: platform}, New: {Path: '../platform'}}]}, pins), /Replace/)
  assert.throws(() => validateModule({...module, Require: [{...module.Require[0], Indirect: true}, module.Require[1]]}, pins), /direct dependency/)
  assert.doesNotThrow(() => validateResolution(resolved, requirements))
  assert.throws(() => validateResolution([...resolved, {Path: 'github.com/AviaryDevs/solovey-backend', Version: 'v0.1.6'}], requirements), /unapproved first-party/)
  assert.throws(() => validateResolution([resolved[0], {...resolved[1], Version: 'v0.3.0'}, resolved[2]], requirements), /MVS selection/)
  assert.throws(() => validateResolution([resolved[0], {...resolved[1], Sum: ''}, resolved[2]], requirements), /missing module checksum/)
})

test('component dependency must agree with the compiled profile', () => {
  assert.doesNotThrow(() => validateComponentGraph([root, platform, runtime], false))
  assert.doesNotThrow(() => validateComponentGraph([root, component, runtime], true))
  assert.throws(() => validateComponentGraph([root, component], false), /linked into minimal/)
  assert.throws(() => validateComponentGraph([root], true), /missing from selected/)
})
