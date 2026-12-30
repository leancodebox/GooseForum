import assert from 'node:assert/strict'
import { spawn, spawnSync } from 'node:child_process'
import { once } from 'node:events'
import { mkdtemp, rm, symlink, writeFile } from 'node:fs/promises'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { createGooseClient } from '../packages/client/dist/index.js'

const binary = resolve(process.argv[2])
const probe = createServer().listen(0, '127.0.0.1')
await once(probe, 'listening')
const { port } = probe.address()
await new Promise(done => probe.close(done))
const cwd = await mkdtemp(join(tmpdir(), 'goose-page-'))

function configure(migration) {
  return writeFile(join(cwd, 'config.toml'), `[app]
env = "local"
debug = false
[server]
port = ${port}
[db]
migration = "${migration}"
[db.default]
connection = "sqlite"
path = "forum.db"
[db.file]
connection = "sqlite"
path = "files.db"
`)
}

function check(command, code, message) {
  const result = spawnSync(binary, [command], {
    cwd, encoding: 'utf8', timeout: 30000, killSignal: 'SIGKILL',
  })
  if (result.error) throw result.error
  const output = result.stdout + result.stderr
  assert.equal(result.status, code, output)
  assert.match(output, message)
}

try {
  await symlink(new URL('../', import.meta.url), join(cwd, 'resource'), 'dir')
  await configure('off')
  check('migrate', 1, /database migration disabled/)
  check('serve', 1, /initialize file storage/)
  await configure('on')
  check('migrate', 0, /Database migrations completed/)

  const client = createGooseClient({ baseURL: `http://127.0.0.1:${port}` })
  const server = spawn(binary, ['serve'], { cwd, stdio: 'inherit', timeout: 45000, killSignal: 'SIGKILL' })
  const exited = once(server, 'exit')
  const signal = AbortSignal.timeout(30000)
  try {
    for (;;) {
      assert.equal(server.exitCode, null, 'Go process exited before readiness')
      try {
        const page = await client.pages.fetch('/', { signal })
        assert.equal(page.component, 'home.index')
        break
      } catch (error) {
        if (error.cause?.code !== 'ECONNREFUSED' && error.status !== 503) throw error
        signal.throwIfAborted()
        await delay(100)
      }
    }
  } finally {
    server.kill('SIGTERM')
    assert.deepEqual(await exited, [0, null])
  }
} finally {
  await rm(cwd, { recursive: true, force: true })
}
