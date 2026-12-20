// Creates an isolated copy. The installed application is opened read-only.
'use strict';
const fs = require('fs');
const path = require('path');
const crypto = require('crypto');

const profiles = require('./profiles.js');
const OLD = 'if(this.c.utaNative.isWayland())return J.screenSnap={},J.activeProcessName=null,J.activeWindowTitle=null,J.processes=[],J;';
// Keep this expression byte-for-byte compatible with already prepared copies.
// A failed request rejects; there is no fallback image or activity substitution.
const CAPTURE = '(function(){return new Promise(function(resolve,reject){try{var h=process.env.WAYUP_LAB_HELPER,s=process.env.WAYUP_LAB_SOCKET;if(!h||!s)throw new Error("wayup lab helper/socket missing");require("child_process").execFile(h,["-max-age","3000ms","-timeout","4000ms",s],{timeout:5000,maxBuffer:134217728,encoding:"utf8"},function(e,o){try{if(e)throw e;var x=JSON.parse(o);if(typeof x.blob!=="string"||typeof x.filename!=="string"||!Number.isInteger(x.width)||!Number.isInteger(x.height)||x.width<=0||x.height<=0)throw new Error("invalid wayup snapshot");var b=Buffer.from(x.blob,"base64");if(b.length<4||b[0]!==255||b[1]!==216||b[b.length-2]!==255||b[b.length-1]!==217)throw new Error("invalid wayup JPEG");resolve({blob:b,filename:x.filename,width:x.width,height:x.height});}catch(err){reject(err)}})}catch(err){reject(err)}})})()';
const NEW = 'if(this.c.utaNative.isWayland())return J.screenSnap=yield ' + CAPTURE + ',J.activeProcessName=null,J.activeWindowTitle=null,J.processes=[],J;';
const sha = buf => crypto.createHash('sha256').update(buf).digest('hex');
const hashFile = file => sha(fs.readFileSync(file));

function profileForArchive(buf) {
  const fingerprint = sha(buf), profile = profiles.find(p => p.asar === fingerprint);
  if (!profile) throw new Error('ASAR fingerprint mismatch: unsupported build; reviewed versions: ' + profiles.map(p => p.version).join(', '));
  return profile;
}

function checkBinaries(source, profile) {
  if (hashFile(path.join(source, 'upwork')) !== profile.executable ||
      hashFile(path.join(source, 'uta_native.node')) !== profile.native) {
    throw new Error('Upwork binary or native module fingerprint mismatch for ' + profile.version + '; do not mix versions or replace an existing profile');
  }
  const sandbox = path.join(source, 'chrome-sandbox');
  const stat = fs.statSync(sandbox);
  if (stat.uid !== 0 || (stat.mode & 0o4000) === 0) {
    throw new Error('original Chrome sandbox is not root-owned setuid; refusing to alter security settings');
  }
  return sandbox;
}

function patchArchive(buf) {
  const profile = profileForArchive(buf);
  if (buf.length < 16 || buf.readUInt32LE(0) !== 4) throw new Error('invalid ASAR header');
  const headerSize = buf.readUInt32LE(4), jsonSize = buf.readUInt32LE(12), base = 8 + headerSize;
  if (jsonSize > 4 * 1024 * 1024 || 16 + jsonSize > base || base > buf.length) {
    throw new Error('invalid ASAR header bounds');
  }
  const root = JSON.parse(buf.subarray(16, 16 + jsonSize).toString('utf8'));
  const item = root?.files?.out?.files?.main?.files?.['main.js'];
  if (!item || item.unpacked || item.link || !/^\d+$/.test(item.offset)) throw new Error('unexpected main.js entry');
  const offset = Number(item.offset), size = item.size;
  if (!Number.isSafeInteger(offset) || !Number.isSafeInteger(size) || offset < 0 || size <= 0 || base + offset + size > buf.length) {
    throw new Error('invalid main.js bounds');
  }
  const original = buf.subarray(base + offset, base + offset + size);
  if (item.integrity?.algorithm !== 'SHA256' || item.integrity.hash !== sha(original)) {
    throw new Error('main.js integrity mismatch');
  }
  // Refuse unknown, overlapping, out-of-bounds, or unpacked entries.
  const entries = [];
  function scan(node) {
    for (const value of Object.values(node.files || {})) {
      if (value.files) { scan(value); continue; }
      if (value.unpacked || value.link || !/^\d+$/.test(value.offset) || !Number.isSafeInteger(value.size)) {
        throw new Error('unsupported ASAR entry');
      }
      const a = Number(value.offset), z = a + value.size;
      if (!Number.isSafeInteger(a) || a < 0 || z > buf.length - base || z < a) throw new Error('invalid ASAR entry bounds');
      if (value.size) entries.push([a, z]);
    }
  }
  scan(root);
  entries.sort((a, b) => a[0] - b[0]);
  for (let i = 1; i < entries.length; i++) {
    if (entries[i][0] < entries[i - 1][1]) throw new Error('overlapping ASAR entries');
  }
  const text = original.toString('utf8'), first = text.indexOf(OLD);
  if (first < 0 || text.indexOf(OLD, first + 1) >= 0) throw new Error('Wayland branch mismatch');
  const patched = Buffer.from(text.slice(0, first) + NEW + text.slice(first + OLD.length));
  const delta = patched.length - size;
  // Preserve all bytes before and after main.js. Only packed entries following
  // its old end move. The whole source archive is fingerprint-checked above.
  function shiftOffsets(node) {
    for (const value of Object.values(node.files || {})) {
      if (value.files) shiftOffsets(value);
      else if (value !== item && Number(value.offset) >= offset + size) value.offset = String(Number(value.offset) + delta);
    }
  }
  shiftOffsets(root);
  item.size = patched.length;
  const blockSize = item.integrity.blockSize;
  if (!Number.isSafeInteger(blockSize) || blockSize <= 0) throw new Error('invalid ASAR block size');
  item.integrity.hash = sha(patched);
  item.integrity.blocks = [];
  for (let i = 0; i < patched.length; i += blockSize) item.integrity.blocks.push(sha(patched.subarray(i, i + blockSize)));
  const json = Buffer.from(JSON.stringify(root));
  const payload = (4 + json.length + 3) & ~3, header = Buffer.alloc(12 + payload);
  header.writeUInt32LE(4, 0);
  header.writeUInt32LE(4 + payload, 4);
  header.writeUInt32LE(payload, 8);
  header.writeUInt32LE(json.length, 12);
  json.copy(header, 16);
  const result = Buffer.concat([header, buf.subarray(base, base + offset), patched, buf.subarray(base + offset + size)]);
  if (profile.patchedASAR && sha(result) !== profile.patchedASAR) throw new Error('patch output fingerprint mismatch for ' + profile.version);
  return result;
}

function prepare(source, dest) {
  if (!path.isAbsolute(source) || !path.isAbsolute(dest)) throw new Error('source and destination must be absolute');
  const src = fs.realpathSync(source), parent = fs.realpathSync(path.dirname(dest));
  const target = path.join(parent, path.basename(dest));
  if (target === src || target.startsWith(src + path.sep) || src.startsWith(target + path.sep)) {
    throw new Error('destination must be separate from source');
  }
  if (fs.existsSync(target)) throw new Error('destination already exists; existing profiles are never replaced');
  const archive = fs.readFileSync(path.join(src, 'resources', 'app.asar'));
  const profile = profileForArchive(archive);
  const sandbox = checkBinaries(src, profile);
  const patched = patchArchive(archive);
  fs.mkdirSync(target, {mode: 0o700});
  try {
    const app = path.join(target, 'app');
    fs.cpSync(src, app, {
      recursive: true, errorOnExist: true, force: false,
      filter: file => file !== sandbox && file !== path.join(src, 'resources', 'app.asar'),
    });
    fs.symlinkSync(sandbox, path.join(app, 'chrome-sandbox'));
    fs.writeFileSync(path.join(app, 'resources', 'app.asar'), patched, {mode: 0o600, flag: 'wx'});
    fs.mkdirSync(path.join(target, 'profile'), {mode: 0o700});
    for (const name of ['config', 'data', 'cache']) fs.mkdirSync(path.join(target, 'profile', name), {mode: 0o700});
    fs.writeFileSync(path.join(target, 'manifest.json'), JSON.stringify({
      source: src, version: profile.version, diagnostic: false, connected: true,
      originalASAR: profile.asar, originalExecutable: profile.executable, originalNative: profile.native,
      patchedASAR: sha(patched), scope: 'experimental local copy; not verified for Work Diary',
    }, null, 2) + '\n', {mode: 0o600, flag: 'wx'});
  } catch (error) {
    console.error('Preparation failed; inspect only the newly created directory:', target);
    throw error;
  }
  console.error('Upwork ' + profile.version + ': ' + profile.validation);
  return target;
}

if (require.main === module) {
  try {
    if (process.argv.length < 4 || process.argv.length > 5 || (process.argv[4] && process.argv[4] !== '--connected')) {
      throw new Error('usage: node prepare.js /opt/Upwork /absolute/new-copy [--connected]');
    }
    console.log(prepare(process.argv[2], process.argv[3]));
  } catch (error) {
    console.error('upwork copy:', error.message);
    process.exitCode = 1;
  }
}
module.exports = {patchArchive, prepare, checkBinaries, profileForArchive, profiles, sha};
