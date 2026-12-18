import assert from 'node:assert/strict'
import {execFileSync} from 'node:child_process'
import {readFileSync} from 'node:fs'
import path from 'node:path'
import {fileURLToPath} from 'node:url'
import {sourceReference} from './source-references.mjs'

const root = fileURLToPath(new URL('../', import.meta.url))
const modulePath = sourceReference('node.module')
const component = sourceReference('component-observability-extra.module')
const runtime = sourceReference('runtime.module')
const engine = 'github.com/sagernet/sing-box'
const stable = /^v\d+\.\d+\.\d+$/
const versioned = /^v\d+\.\d+\.\d+(?:-[A-Za-z0-9]+(?:[.-][A-Za-z0-9]+)*)?$/
const checksum = /^h1:[A-Za-z0-9+/]{43}=$/
const readPin = (file) => JSON.parse(readFileSync(path.join(root, file), 'utf8'))
const go = (...args) => execFileSync('go', args, {cwd: root, encoding: 'utf8', maxBuffer: 16 * 1024 * 1024}).trim()

const commonTags = 'with_quic,with_grpc,with_utls,with_acme,with_gvisor,with_tailscale'
const sharedProviderInputs = [
  ['github.com/sagernet/sing-quic', 'github.com/AviaryDevs/sing-quic'],
  ['github.com/anytls/sing-anytls', 'github.com/AviaryDevs/sing-anytls'],
]
const providers = new Map([
  ['go.mod', {tags: commonTags, paths: new Map([
    ...sharedProviderInputs,
    [engine, 'github.com/AviaryDevs/sing-box'],
    ['github.com/quic-go/quic-go', 'github.com/quic-go/quic-go'],
  ])}],
  ['go.extended.mod', {tags: `shtorm_extended,${commonTags},with_openconnect,with_openvpn`, paths: new Map([
    ...sharedProviderInputs,
    [engine, 'github.com/AviaryDevs/sing-box-extended'],
    ['github.com/sagernet/sing', 'github.com/AviaryDevs/sing'],
    ['github.com/sagernet/wireguard-go', 'github.com/shtorm-7/wireguard-go'],
    ['github.com/sagernet/tailscale', 'github.com/shtorm-7/tailscale'],
    ['github.com/ameshkov/dnscrypt/v2', 'github.com/shtorm-7/dnscrypt/v2'],
    ['github.com/sagernet/sing-vmess', 'github.com/shtorm-7/sing-vmess'],
    ['github.com/dolonet/mtg-multi', 'github.com/shtorm-7/mtg-multi'],
    ['github.com/Diniboy1123/connect-ip-go', 'github.com/shtorm-7/connect-ip-go'],
    ['github.com/shtorm-7/go-cache/v2', 'github.com/shtorm-7/go-cache/v2'],
    ['github.com/sagernet/sing-mux', 'github.com/shtorm-7/sing-mux'],
  ])}],
])

export function validateProviderReplacements(metadata, paths) {
  const replacements = new Map()
  for (const {Old, New} of metadata.Replace ?? []) {
    assert.ok(!Old.Version && !replacements.has(Old.Path), `${Old.Path}: duplicate or conditional Replace`)
    assert.ok(paths.has(Old.Path) && paths.get(Old.Path) === New.Path, `${Old.Path}: unapproved Replace`)
    assert.match(New.Version ?? '', versioned, `${Old.Path}: provider Replace must select an immutable module`)
    replacements.set(Old.Path, New)
  }
  assert.equal(replacements.size, paths.size, 'missing canonical provider Replace directives')
  return replacements
}

export function validateModule(metadata, pins, replacements = new Map()) {
  assert.equal(metadata.Module?.Path, modulePath, 'unexpected harness module')
  assert.equal(metadata.Go, '1.26.11', 'unreviewed Go language version')
  for (const field of ['Exclude', 'Retract', 'Godebug']) {
    assert.ok(!metadata[field]?.length, `unreviewed ${field} directives`)
  }
  assert.deepEqual(new Map((metadata.Replace ?? []).map(({Old, New}) => [Old.Path, New])), replacements, 'unreviewed Replace directives')
  assert.ok(!metadata.Toolchain, 'unreviewed toolchain directive')
  const direct = new Map((metadata.Require ?? []).filter((req) => !req.Indirect).map((req) => [req.Path, req.Version]))
  assert.deepEqual([...direct.keys()].sort(), [...pins.keys()].sort(), 'unexpected direct dependency')
  for (const [name, version] of direct) {
    assert.match(version, stable, `${name}: require an immutable release`)
    if (pins.get(name)) assert.equal(version, pins.get(name), `${name}: fixture pin does not match`)
  }
  return direct
}

export function validateResolution(resolved, requirements, replacements = new Map()) {
  const selected = new Map(resolved.map((entry) => [entry.Path, entry]))
  assert.equal(selected.size, resolved.length, 'duplicate module resolution')
  for (const entry of resolved) {
    assert.ok(!entry.Error, `${entry.Path}: incomplete module`)
    const expected = replacements.get(entry.Path)
    if (expected) {
      assert.equal(entry.Replace?.Path, expected.Path, `${entry.Path}: provider source substituted`)
      assert.equal(entry.Replace.Version, expected.Version, `${entry.Path}: provider version substituted`)
      assert.match(entry.Replace.Sum ?? '', checksum, `${entry.Path}: missing replacement checksum`)
      assert.match(entry.Replace.GoModSum ?? '', checksum, `${entry.Path}: missing replacement metadata checksum`)
    } else {
      assert.ok(!entry.Replace, `${entry.Path}: substituted module`)
    }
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
  if (replacements.has(engine)) assert.ok(selected.has(engine), 'selected provider absent from resolved module graph')
  return selected.get(engine)?.Replace
}

export function validateComponentGraph(modulePaths, selected) {
  const hasComponent = modulePaths.includes(component)
  assert.equal(hasComponent, selected, `Observability Extra ${selected ? 'missing from selected' : 'linked into minimal'} composition`)
}

function verify(modfile = 'go.mod', tags = commonTags) {
  assert.equal(go('env', 'GOWORK'), 'off', 'shared-source qualification requires GOWORK=off')
  assert.ok(go('env', 'GOFLAGS').split(/\s+/).every((flag) => !flag || flag === '-mod=readonly'),
    'shared-source qualification rejects source, modfile and overlay substitution')
  const pins = new Map([
    [sourceReference('contracts.module'), readPin('contracts/PIN.json').version],
    [sourceReference('host.module'), readPin('host/PIN.json').version],
    [component, readPin('host/COMPONENT_PIN.json').version],
    [sourceReference('platform.module'), null],
    [runtime, null],
    ['github.com/robfig/cron/v3', 'v3.0.1'],
  ])
  const provider = providers.get(modfile)
  assert.ok(provider && tags === provider.tags, 'unreviewed provider and feature tags')
  const flag = `-modfile=${modfile}`
  const metadata = JSON.parse(go('mod', 'edit', '-json', flag))
  const replacements = validateProviderReplacements(metadata, provider.paths)
  const requirements = validateModule(metadata, pins, replacements)
  const rawGraph = go('list', '-mod=readonly', flag, '-m', '-json', 'all')
  // Go emits one JSON object per module, starting each at column one.
  const engineSource = validateResolution(rawGraph.split(/\r?\n(?=\{)/).map((entry) => JSON.parse(entry)), requirements, replacements)
  for (const selected of [false, true]) {
    const profileTags = selected ? `${tags},with_observability_extra` : tags
    const result = go('list', '-mod=readonly', flag, '-deps', '-test', '-race', `-tags=${profileTags}`, '-f', '{{.ImportPath}}{{with .Module}} {{.Path}}{{end}}', './...')
    const dependencies = result.split(/\r?\n/).map((line) => line.split(' '))
    const packages = new Set(dependencies.map(([name]) => name))
    for (const ownerPackage of ['config/candidate', 'config/entityprojection', 'config/protocol', 'core/configcheck', 'core/runtime', 'core/entityapply', 'core/restart', 'core/inboundshape', 'core/failover', 'network/planner', 'subscriptions/external']) {
      assert.ok(packages.has(`${runtime}/${ownerPackage}`), `missing shared Runtime implementation: ${ownerPackage}`)
    }
    assert.ok(packages.has(`${sourceReference('host.module')}/componenthost/managementevidence`), 'missing shared Host management evidence')
    for (const ownerPackage of ['capability', 'brokerstate']) {
      assert.ok(packages.has(`${sourceReference('platform.module')}/${ownerPackage}`), `missing shared Platform implementation: ${ownerPackage}`)
    }
    validateComponentGraph(dependencies.map((fields) => fields.at(-1)), selected)
  }
  console.log(JSON.stringify({status: 'PASS', modfile, tags, provider: {path: engineSource.Path, version: engineSource.Version, sum: engineSource.Sum}, selected: Object.fromEntries(requirements), compositions: ['minimal', 'observability-extra']}))
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) verify(process.argv[2], process.argv[3])
