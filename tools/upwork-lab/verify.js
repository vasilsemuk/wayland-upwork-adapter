// Fail closed if the source, experimental executable, or patched ASAR changes.
'use strict';
const fs = require('fs');
const path = require('path');
const {patchArchive, checkBinaries, profileForArchive, sha} = require('./prepare.js');

try {
  if (process.argv.length !== 3 || !path.isAbsolute(process.argv[2])) throw new Error('usage: node verify.js /absolute/copy-directory');
  const supplied = fs.lstatSync(process.argv[2]);
  if (!supplied.isDirectory() || supplied.isSymbolicLink() || supplied.uid !== process.getuid() || (supplied.mode & 0o077) !== 0) {
    throw new Error('copy directory must be private and user-owned');
  }
  const copy = fs.realpathSync(process.argv[2]), profileStat = fs.lstatSync(path.join(copy, 'profile'));
  if (!profileStat.isDirectory() || profileStat.isSymbolicLink() || profileStat.uid !== process.getuid() || (profileStat.mode & 0o077) !== 0) {
    throw new Error('copy profile must be private and user-owned');
  }
  const source = '/opt/Upwork', app = path.join(copy, 'app');
  const archive = fs.readFileSync(path.join(source, 'resources', 'app.asar'));
  const profile = profileForArchive(archive);
  const manifest = JSON.parse(fs.readFileSync(path.join(copy, 'manifest.json')));
  if (manifest.originalASAR !== profile.asar || (manifest.version !== undefined && manifest.version !== profile.version)) {
    throw new Error('source/copy version mismatch; prepare a separate copy directory for ' + profile.version + '; existing profiles are never migrated automatically');
  }
  const sandbox = checkBinaries(source, profile);
  checkBinaries(app, profile);
  if (fs.realpathSync(path.join(app, 'chrome-sandbox')) !== sandbox) throw new Error('sandbox helper path mismatch');
  if (manifest.connected !== true || manifest.diagnostic !== false) throw new Error('requires a connected copy without diagnostic hooks');
  const expected = sha(patchArchive(archive));
  if (sha(fs.readFileSync(path.join(app, 'resources', 'app.asar'))) !== expected) throw new Error('experimental ASAR fingerprint mismatch');
  console.log('verified experimental copy and original ' + profile.version + ' fingerprints; ' + profile.validation);
} catch (error) {
  console.error('upwork copy:', error.message);
  process.exitCode = 1;
}
