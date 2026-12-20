// Offline contract test. Reads the installed ASAR; never starts Upwork or sends data.
'use strict';
const assert = require('assert');
const fs = require('fs');
const vm = require('vm');
const {patchArchive, prepare, profileForArchive, checkBinaries, profiles, sha} = require('./prepare.js');
const OLD = 'if(this.c.utaNative.isWayland())return J.screenSnap={},J.activeProcessName=null,J.activeWindowTitle=null,J.processes=[],J;';

function mainFromASAR(buf) {
  const base = 8 + buf.readUInt32LE(4), size = buf.readUInt32LE(12);
  const root = JSON.parse(buf.subarray(16, 16 + size)), item = root.files.out.files.main.files['main.js'];
  const main = buf.subarray(base + Number(item.offset), base + Number(item.offset) + item.size);
  assert.equal(sha(main), item.integrity.hash);
  assert.deepEqual(item.integrity.blocks, Array.from({length: Math.ceil(main.length / item.integrity.blockSize)},
    (_, i) => sha(main.subarray(i * item.integrity.blockSize, (i + 1) * item.integrity.blockSize))));
  return main.toString();
}

function archive(buf) {
  const base = 8 + buf.readUInt32LE(4), root = JSON.parse(buf.subarray(16, 16 + buf.readUInt32LE(12)));
  return {base, root};
}
function verifyUnchangedFiles(before, after) {
  const a = archive(before), b = archive(after);
  function compare(left, right, prefix = '') {
    assert.deepEqual(Object.keys(left.files), Object.keys(right.files));
    for (const [name, entry] of Object.entries(left.files)) {
      const file = prefix + name, changed = right.files[name];
      if (entry.files) { compare(entry, changed, file + '/'); continue; }
      if (file === 'out/main/main.js') continue;
      const {offset: oldOffset, ...oldMetadata} = entry;
      const {offset: newOffset, ...newMetadata} = changed;
      assert.deepEqual(newMetadata, oldMetadata, 'metadata changed: ' + file);
      assert(before.subarray(a.base + Number(oldOffset), a.base + Number(oldOffset) + entry.size)
        .equals(after.subarray(b.base + Number(newOffset), b.base + Number(newOffset) + changed.size)), 'file changed: ' + file);
    }
  }
  compare(a.root, b.root);
}

async function run(method, profile, failure) {
  let captured = 0, inputCalls = 0;
  const execFile = (file, args, opts, cb) => {
    captured++;
    assert.equal(file, '/mock/helper');
    assert.deepEqual(args, ['-max-age', '3000ms', '-timeout', '4000ms', '/mock/socket']);
    assert.equal(opts.timeout, 5000);
    if (failure === 'ipc') return cb(new Error('offline test failure'));
    if (failure === 'json') return cb(null, '{invalid}');
    // JPEG marker fixture only; real decoding is tested by the Go IPC suite.
    cb(null, JSON.stringify({blob: Buffer.from([255, 216, 255, 217]).toString('base64'), filename: 'fixture.jpg', width: 10, height: 8}));
  };
  const J = (self, args, unused, make) => new Promise((resolve, reject) => {
    const generator = make.apply(self, args || []);
    function step(key, value) {
      let result;
      try { result = generator[key](value); } catch (error) { reject(error); return; }
      if (result.done) return resolve(result.value);
      Promise.resolve(result.value).then(v => step('next', v), e => step('throw', e));
    }
    step('next');
  });
  const context = vm.createContext({[profile.generator]: J, Buffer,
    process: {env: {WAYUP_LAB_HELPER: '/mock/helper', WAYUP_LAB_SOCKET: '/mock/socket'}},
    require: name => { assert.equal(name, 'child_process'); return {execFile}; },
  }, {codeGeneration: {strings: false, wasm: false}});
  const fn = new vm.Script('({' + method + '})').runInContext(context, {timeout: 1000}).collectUserActivity;
  const self = {keyboardActivityBase_: 0, mouseActivityBase_: 0, c: {utaNative: {
    getInputInfo: () => { inputCalls++; return {keyboardActivity: 0, mouseActivity: 0, last: {}}; },
    isWayland: () => true,
    snapScreen: () => { throw Error('native screenshot unexpectedly called'); },
  }}};
  const result = await fn.call(self, null, {});
  assert.equal(captured, 1);
  assert.equal(inputCalls, 1);
  assert(Buffer.isBuffer(result.screenSnap.blob));
  assert.equal(result.screenSnap.width, 10);
  assert.equal(result.screenSnap.height, 8);
}

(async () => {
  new vm.Script(fs.readFileSync(require('path').join(__dirname, 'verify.js'), 'utf8'));
  assert.throws(() => patchArchive(Buffer.from('invalid')), /fingerprint/);
  assert.throws(() => prepare('/not-used', 'relative'), /absolute/);
  const original = fs.readFileSync(process.argv[2] || '/opt/Upwork/resources/app.asar');
  let profile;
  try { profile = profileForArchive(original); } catch (error) { console.error(error.message); process.exitCode = 77; return; }
  const patched = patchArchive(original);
  assert.equal(sha(patched), profile.patchedASAR);
  verifyUnchangedFiles(original, patched);
  const a = mainFromASAR(original), b = mainFromASAR(patched), idx = a.indexOf(OLD);
  assert(idx >= 0 && a.indexOf(OLD, idx + 1) < 0);
  assert(b.startsWith(a.slice(0, idx)));
  assert(b.endsWith(a.slice(idx + OLD.length)));
  assert(!b.includes('WAYUP_LAB_DIAGNOSTIC_MODULE'));
  new vm.Script(b);
  assert.throws(() => patchArchive(Buffer.concat([original, Buffer.from('x')])), /fingerprint/);
  const start = b.indexOf('collectUserActivity(L,R){'), end = b.indexOf('restartApplication(', start);
  assert(start >= 0 && end > start);
  const method = b.slice(start, end);
  await run(method, profile);
  await assert.rejects(run(method, profile, 'ipc'), /offline test failure/);
  await assert.rejects(run(method, profile, 'json'), /JSON/);
  const source = require('path').dirname(require('path').dirname(process.argv[2] || '/opt/Upwork/resources/app.asar'));
  const wrong = profiles.find(p => p.version !== profile.version);
  assert.throws(() => checkBinaries(source, wrong), /fingerprint mismatch/);
  if (!process.argv[2]) {
    // A copy for another version must fail before touching its executables or
    // signed-in profile. The installed source is only read by verify.js.
    const os = require('os'), path = require('path'), {spawnSync} = require('child_process');
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'wayup-version-test-'));
    try {
      fs.mkdirSync(path.join(dir, 'profile'), {mode: 0o700});
      fs.writeFileSync(path.join(dir, 'profile', 'sentinel'), 'existing profile');
      fs.writeFileSync(path.join(dir, 'manifest.json'), JSON.stringify({originalASAR: profile.asar, version: 'unknown', connected: true, diagnostic: false}));
      const checked = spawnSync(process.execPath, [path.join(__dirname, 'verify.js'), dir], {encoding: 'utf8'});
      assert.notEqual(checked.status, 0);
      assert(checked.stderr.includes('source/copy version mismatch'));
      assert.equal(fs.readFileSync(path.join(dir, 'profile', 'sentinel'), 'utf8'), 'existing profile');
    } finally { fs.rmSync(dir, {recursive: true, force: true}); }
  }
  console.log('verified ' + profile.version + ': pinned ASAR, screenshot-only change, all other file bytes/metadata, archive integrity, method contract and IPC failure rejection (offline)');
})().catch(error => { console.error(error); process.exitCode = 1; });
