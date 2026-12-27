// Mandatory offline tests: no Upwork installation, network, portal or real pixels.
'use strict';
const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {createRequire} = require('node:module');
const production = require('./prepare.js');
const {sha} = production;
// Minimal interoperability marker; the rest of the fixture is our own code.
const branch = 'if(this.c.utaNative.isWayland())return J.screenSnap={},J.activeProcessName=null,J.activeWindowTitle=null,J.processes=[],J;';
const entry = root => root.files.out.files.main.files['main.js'];

function pack(root, payload) {
  const json = Buffer.from(JSON.stringify(root));
  const aligned = (4 + json.length + 3) & ~3;
  const header = Buffer.alloc(12 + aligned);
  header.writeUInt32LE(4, 0);
  header.writeUInt32LE(4 + aligned, 4);
  header.writeUInt32LE(aligned, 8);
  header.writeUInt32LE(json.length, 12);
  json.copy(header, 16);
  return Buffer.concat([header, payload]);
}
function unpack(buf) {
  return {root: JSON.parse(buf.subarray(16, 16 + buf.readUInt32LE(12))), payload: buf.subarray(8 + buf.readUInt32LE(4))};
}
function fixture(code = branch) {
  const main = Buffer.from('function* capture(){let J={};' + code + 'throw Error("unexpected native path")} capture;');
  const before = Buffer.from('unchanged prefix'), after = Buffer.from('unchanged suffix');
  const root = {files: {
    'before.txt': {size: before.length, offset: '0'},
    out: {files: {main: {files: {'main.js': {size: main.length, offset: String(before.length), integrity: {
      algorithm: 'SHA256', hash: sha(main), blockSize: 64,
      blocks: Array.from({length: Math.ceil(main.length / 64)}, (_, i) => sha(main.subarray(i * 64, (i + 1) * 64))),
    }}}}}},
    'after.txt': {size: after.length, offset: String(before.length + main.length)},
  }};
  return pack(root, Buffer.concat([before, main, after]));
}

function patcher(buf, patchedASAR) {
  // Load the unmodified production module into an isolated VM. Substitute only
  // its reviewed-profile data for this synthetic archive. No test switch or
  // fingerprint bypass is introduced in production preparation/launch code.
  const filename = path.join(__dirname, 'prepare.js');
  const originalRequire = createRequire(filename);
  const module = {exports: {}};
  const profile = Object.freeze({version: 'synthetic-only', asar: sha(buf), patchedASAR});
  const require = name => name === './profiles.js' ? Object.freeze([profile]) : originalRequire(name);
  new vm.Script(fs.readFileSync(filename, 'utf8'), {filename}).runInNewContext({module, require, Buffer, console});
  return module.exports;
}

test('patch shifts following entries, preserves other bytes and rebuilds integrity', () => {
  const original = fixture(), patched = patcher(original).patchArchive(original);
  const a = unpack(original), b = unpack(patched), item = entry(b.root);
  const main = b.payload.subarray(Number(item.offset), Number(item.offset) + item.size);
  assert.equal(sha(main), item.integrity.hash);
  assert.deepEqual(item.integrity.blocks, Array.from({length: Math.ceil(main.length / 64)},
    (_, i) => sha(main.subarray(i * 64, (i + 1) * 64))));
  for (const name of ['before.txt', 'after.txt']) {
    const old = a.root.files[name], next = b.root.files[name];
    assert.equal(next.size, old.size);
    assert.deepEqual(b.payload.subarray(Number(next.offset), Number(next.offset) + next.size),
      a.payload.subarray(Number(old.offset), Number(old.offset) + old.size));
  }
  assert.equal(b.root.files['before.txt'].offset, a.root.files['before.txt'].offset);
  assert.equal(Number(b.root.files['after.txt'].offset) - Number(a.root.files['after.txt'].offset), item.size - entry(a.root).size);
  assert.deepEqual(patcher(original, sha(patched)).patchArchive(original), patched);
  assert.throws(() => patcher(original).patchArchive(Buffer.concat([original, Buffer.from('tampered')])), /fingerprint mismatch/);
  assert.throws(() => patcher(original, 'wrong-output-hash').patchArchive(original), /output fingerprint mismatch/);
  assert.throws(() => production.patchArchive(original), /fingerprint mismatch/);
});

test('patch refuses malformed, ambiguous and unsupported archive structures', () => {
  for (const [name, change, error] of [
    ['integrity', root => { entry(root).integrity.hash = 'invalid'; }, /integrity mismatch/],
    ['bounds', root => { entry(root).size = Number.MAX_SAFE_INTEGER; }, /main.js bounds/],
    ['overlap', root => { root.files['after.txt'].offset = '0'; }, /overlapping/],
    ['unpacked', root => { root.files['after.txt'].unpacked = true; }, /unsupported ASAR entry/],
    ['link', root => { root.files['after.txt'].link = 'before.txt'; }, /unsupported ASAR entry/],
    ['block size', root => { entry(root).integrity.blockSize = 0; }, /block size/],
  ]) {
    const {root, payload} = unpack(fixture());
    change(root);
    const buf = pack(root, payload);
    assert.throws(() => patcher(buf).patchArchive(buf), error, name);
  }
  for (const code of ['', branch + branch]) {
    const buf = fixture(code);
    assert.throws(() => patcher(buf).patchArchive(buf), /branch mismatch/);
  }
  const invalid = Buffer.from('short');
  assert.throws(() => patcher(invalid).patchArchive(invalid), /invalid ASAR header/);
  const badHeader = fixture();
  badHeader.writeUInt32LE(0xffffffff, 12);
  assert.throws(() => patcher(badHeader).patchArchive(badHeader), /header bounds/);
});

async function capture({output, failure, missingEnv = false} = {}) {
  const buf = fixture(), patched = unpack(patcher(buf).patchArchive(buf)), item = entry(patched.root);
  const main = patched.payload.subarray(Number(item.offset), Number(item.offset) + item.size).toString();
  // Marker-only local fixture. JPEG decoding belongs to the Go IPC tests.
  const snapshot = {blob: Buffer.from([255, 216, 255, 217]).toString('base64'), filename: 'fixture.jpg', width: 10, height: 8};
  const context = {
    Buffer,
    process: {env: missingEnv ? {} : {WAYUP_LAB_HELPER: '/fixture/helper', WAYUP_LAB_SOCKET: '/fixture/socket'}},
    require(name) {
      assert.equal(name, 'child_process');
      return {execFile(file, args, opts, callback) {
        assert.equal(file, '/fixture/helper');
        assert.deepEqual(Array.from(args), ['-max-age', '3000ms', '-timeout', '4000ms', '/fixture/socket']);
        assert.equal(opts.timeout, 5000);
        assert.equal(opts.maxBuffer, 134217728);
        callback(failure, output === undefined ? JSON.stringify(snapshot) : output);
      }};
    },
  };
  const fn = new vm.Script(main).runInNewContext(context);
  const generator = fn.call({c: {utaNative: {isWayland: () => true}}});
  const first = generator.next();
  assert.equal(first.done, false, 'capture must await IPC');
  const result = generator.next(await first.value);
  assert.equal(result.done, true);
  return result.value;
}

test('patched Wayland branch returns IPC screenshot fields without a native capture', async () => {
  const result = await capture();
  assert(Buffer.isBuffer(result.screenSnap.blob));
  assert.deepEqual(result.screenSnap.blob, Buffer.from([255, 216, 255, 217]));
  assert.equal(result.screenSnap.filename, 'fixture.jpg');
  assert.equal(result.screenSnap.width, 10);
  assert.equal(result.screenSnap.height, 8);
  assert.equal(result.activeProcessName, null);
  assert.equal(result.activeWindowTitle, null);
  assert.equal(result.processes.length, 0);
});

test('patched branch rejects IPC failures and invalid results without an image fallback', async () => {
  await assert.rejects(capture({failure: new Error('socket unavailable')}), /socket unavailable/);
  await assert.rejects(capture({failure: new Error('capture timed out')}), /timed out/);
  await assert.rejects(capture({missingEnv: true}), /helper\/socket missing/);
  await assert.rejects(capture({output: '{invalid'}));
  await assert.rejects(capture({output: '{}'}), /invalid wayup snapshot/);
  await assert.rejects(capture({output: JSON.stringify({blob: 'AAAA', filename: 'fixture.jpg', width: 10, height: 8})}), /invalid wayup JPEG/);
  await assert.rejects(capture({output: JSON.stringify({blob: '/9j/2Q==', filename: 'fixture.jpg', width: 0, height: 8})}), /invalid wayup snapshot/);
});
