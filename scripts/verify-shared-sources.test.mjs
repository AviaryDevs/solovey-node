import assert from 'node:assert/strict'
import {test} from 'node:test'
import {sourceReference} from './source-references.mjs'
import {validateComponentGraph, validateModule, validateProviderReplacements, validateResolution} from './verify-shared-sources.mjs'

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

test('only the selected provider and immutable replacement sources can resolve', () => {
  const Path = 'github.com/sagernet/sing-box'
  const New = {Path: 'github.com/AviaryDevs/sing-box', Version: 'v1.14.3-0.20261126015043-d127962a18c5'}
  const paths = new Map([[Path, New.Path]])
  const proof = {...module, Replace: [{Old: {Path}, New}]}
  const pins = validateProviderReplacements(proof, paths)
  assert.doesNotThrow(() => validateModule(proof, requirements, pins))
  assert.throws(() => validateProviderReplacements(module, paths), /missing/)
  assert.throws(() => validateProviderReplacements({...proof, Replace: [{Old: {Path}, New: {Path: '../engine'}}]}, paths), /unapproved/)
  assert.throws(() => validateProviderReplacements({...proof, Replace: [{Old: {Path}, New: {...New, Version: 'main'}}]}, paths), /immutable/)
  const engine = {Path, Version: 'v1.14.2', Replace: {...New, Sum: sum, GoModSum: sum}}
  assert.equal(validateResolution([...resolved, engine], requirements, pins).Sum, sum)
  assert.throws(() => validateResolution([...resolved, {...engine, Replace: {...engine.Replace, Path: 'github.com/AviaryDevs/sing-box-extended'}}], requirements, pins), /source substituted/)
  assert.throws(() => validateResolution([...resolved, {...engine, Replace: {...engine.Replace, Sum: ''}}], requirements, pins), /replacement checksum/)
})
