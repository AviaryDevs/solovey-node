import assert from 'node:assert/strict'
import {execFileSync} from 'node:child_process'
import {readFileSync} from 'node:fs'
import path from 'node:path'
import {fileURLToPath} from 'node:url'
import {sourceReference} from './source-references.mjs'

const root = fileURLToPath(new URL('../', import.meta.url))
const modulePath = sourceReference('node.module')
const component = sourceReference('component-observability-extra.module')
const stable = /^v\d+\.\d+\.\d+$/
const checksum = /^h1:[A-Za-z0-9+/]{43}=$/
const readPin = (file) => JSON.parse(readFileSync(path.join(root, file), 'utf8'))
const go = (...args) => execFileSync('go', args, {cwd: root, encoding: 'utf8', maxBuffer: 16 * 1024 * 1024}).trim()

export function validateModule(metadata, pins) {
  assert.equal(metadata.Module?.Path, modulePath, 'unexpected harness module')
  assert.equal(metadata.Go, '1.26.11', 'unreviewed Go language version')
  for (const field of ['Replace', 'Exclude', 'Retract', 'Godebug']) {
    assert.ok(!metadata[field]?.length, `unreviewed ${field} directives`)
  }
  assert.ok(!metadata.Toolchain, 'unreviewed toolchain directive')
  const direct = new Map((metadata.Require ?? []).filter((req) => !req.Indirect).map((req) => [req.Path, req.Version]))
  assert.deepEqual([...direct.keys()].sort(), [...pins.keys()].sort(), 'unexpected direct dependency')
  for (const [name, version] of direct) {
    assert.match(version, stable, `${name}: require an immutable release`)
    if (pins.get(name)) assert.equal(version, pins.get(name), `${name}: fixture pin does not match`)
  }
  return direct
}

export function validateResolution(resolved, requirements) {
  const selected = new Map(resolved.map((entry) => [entry.Path, entry]))
  assert.equal(selected.size, resolved.length, 'duplicate module resolution')
  for (const entry of resolved) {
    assert.ok(!entry.Error && !entry.Replace, `${entry.Path}: incomplete or substituted module`)
    if (entry.Main) assert.equal(entry.Path, modulePath, 'unexpected workspace module')
    else if (/^github\.com\/(aviarydevs|malenkiysolovey)\/solovey-/i.test(entry.Path)) {
      assert.ok(requirements.has(entry.Path), `${entry.Path}: unapproved first-party module in resolved graph`)
    }
  }
  assert.equal(selected.get(modulePath)?.Main, true, 'missing harness module')
  for (const [name, version] of requirements) {
    const entry = selected.get(name)
    assert.equal(entry?.Version, version, `${name}: MVS selection differs from declared pin`)
    assert.match(entry.Sum ?? '', checksum, `${name}: missing module checksum`)
    assert.match(entry.GoModSum ?? '', checksum, `${name}: missing module metadata checksum`)
  }
}

export function validateComponentGraph(modulePaths, selected) {
  const hasComponent = modulePaths.includes(component)
  assert.equal(hasComponent, selected, `Observability Extra ${selected ? 'missing from selected' : 'linked into minimal'} composition`)
}

function verify() {
  assert.equal(go('env', 'GOWORK'), 'off', 'shared-source qualification requires GOWORK=off')
  assert.ok(go('env', 'GOFLAGS').split(/\s+/).every((flag) => !flag || flag === '-mod=readonly'),
    'shared-source qualification rejects source, modfile and overlay substitution')
  const pins = new Map([
    [sourceReference('contracts.module'), readPin('contracts/PIN.json').version],
    [sourceReference('host.module'), readPin('host/PIN.json').version],
    [component, readPin('host/COMPONENT_PIN.json').version],
    [sourceReference('platform.module'), null],
    [sourceReference('runtime.module'), null],
    ['github.com/robfig/cron/v3', 'v3.0.1'],
  ])
  const requirements = validateModule(JSON.parse(go('mod', 'edit', '-json')), pins)
  const rawGraph = go('list', '-mod=readonly', '-m', '-json', 'all')
  // Go emits one JSON object per module, starting each at column one.
  validateResolution(rawGraph.split(/\r?\n(?=\{)/).map((entry) => JSON.parse(entry)), requirements)
  for (const [selected, tags] of [[false, ''], [true, 'with_observability_extra']]) {
    const packageOwners = go('list', '-mod=readonly', '-deps', '-test', `-tags=${tags}`, '-f', '{{if .Module}}{{.Module.Path}}{{end}}', './...')
    validateComponentGraph(packageOwners.split(/\r?\n/), selected)
  }
  console.log(JSON.stringify({status: 'PASS', selected: Object.fromEntries(requirements), compositions: ['minimal', 'observability-extra']}))
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) verify()
