'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {execFileSync, spawnSync} = require('node:child_process');
const guard = path.join(__dirname, 'check-public.js');

test('publication guard respects ignored data but rejects force-staged private profiles', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'wayup-public-test-'));
  try {
    execFileSync('git', ['init', '-q', dir]);
    fs.writeFileSync(path.join(dir, 'README.md'), '# Fixture\n');
    fs.writeFileSync(path.join(dir, '.gitignore'), '/.upwork-*/\n');
    fs.mkdirSync(path.join(dir, '.upwork-copy'));
    fs.writeFileSync(path.join(dir, '.upwork-copy', 'profile.json'), '{}');
    assert.equal(spawnSync(process.execPath, [guard], {cwd: dir}).status, 0);
    execFileSync('git', ['add', '-f', '.upwork-copy/profile.json'], {cwd: dir});
    const result = spawnSync(process.execPath, [guard], {cwd: dir, encoding: 'utf8'});
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, /must stay private/);
  } finally { fs.rmSync(dir, {recursive: true, force: true}); }
});

test('publication guard finds removed historical credentials without printing them', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'wayup-public-test-'));
  const fixtureToken = 'gh' + 'p_' + 'A'.repeat(36); // Not a real credential.
  try {
    execFileSync('git', ['init', '-q', dir]);
    fs.mkdirSync(path.join(dir, 'examples'));
    fs.writeFileSync(path.join(dir, 'README.md'), '# Fixture\n');
    fs.writeFileSync(path.join(dir, 'examples', 'config.toml'), `api_key = "${fixtureToken}"\n`);
    const dirty = spawnSync(process.execPath, [guard], {cwd: dir, encoding: 'utf8'});
    assert.notEqual(dirty.status, 0);
    assert(!dirty.stdout.includes(fixtureToken) && !dirty.stderr.includes(fixtureToken));
    execFileSync('git', ['add', '.'], {cwd: dir});
    execFileSync('git', ['-c', 'commit.gpgsign=false', '-c', 'core.hooksPath=/dev/null', '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '-qm', 'Fixture'], {cwd: dir});
    fs.writeFileSync(path.join(dir, 'examples', 'config.toml'), '# Removed fixture\n');
    assert.equal(spawnSync(process.execPath, [guard], {cwd: dir}).status, 0);
    const history = spawnSync(process.execPath, [guard, '--history'], {cwd: dir, encoding: 'utf8'});
    assert.notEqual(history.status, 0);
    assert.match(history.stderr, /token format/);
    assert(!history.stdout.includes(fixtureToken) && !history.stderr.includes(fixtureToken));
  } finally { fs.rmSync(dir, {recursive: true, force: true}); }
});
