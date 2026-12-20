#!/usr/bin/env node
// A narrow publication guard, not an exhaustive secret scanner. Never prints
// matched values. It reads Git candidates/history, never ignored profile data.
'use strict';
const fs = require('fs');
const path = require('path');
const {execFileSync} = require('child_process');

const publicDocs = new Set([
  'docs/architecture.md', 'docs/compatibility.md', 'docs/manual-validation.md',
  'docs/privacy.md', 'docs/publication.md', 'docs/technical-debt.md', 'docs/troubleshooting.md',
]);
const rootFiles = new Set([
  '.gitignore', '.gitattributes', 'LICENSE', 'Makefile', 'PKGBUILD', 'README.md',
  'CONTRIBUTING.md', 'SECURITY.md', 'THIRD_PARTY_NOTICES.md', 'go.mod', 'go.sum',
]);
const git = args => execFileSync('git', args, {encoding: 'utf8', maxBuffer: 32 * 1024 * 1024});
const root = git(['rev-parse', '--show-toplevel']).trim();
process.chdir(root);
const candidates = [...new Set(git(['ls-files', '-z', '--cached', '--others', '--exclude-standard']).split('\0').filter(Boolean))];
let failures = 0, warnings = 0;
function report(level, file, reason) {
  if (level === 'FAIL') failures++; else warnings++;
  console.error(`${level}: ${JSON.stringify(file)}: ${reason}`);
}
function pathProblem(file) {
  if (/(^|\/)\.upwork-[^/]*(\/|$)|(^|\/)profile(\/|$)/.test(file)) return 'application copy/profile must stay private';
  if (/(^|\/)(active-desktop|login-handler|browser-return-status)\.json$/.test(file)) return 'private runtime/recovery state';
  if (/(^|\/)\.env(?:\.|$)|\.(log|sock|asar|deb|rpm|pem|key|png|jpe?g|webp|so|node|exe)(?:\.|$)/i.test(file)) return 'private data, key, image or upstream/binary artifact';
  if (rootFiles.has(file) || publicDocs.has(file)) return null;
  if (/^(cmd|internal)\/.*\.go$/.test(file)) return null;
  if (/^tools\/.*\.(js|sh|lua)$/.test(file) || ['tools/wayup-upwork', 'tools/upwork-lab/xdg-open'].includes(file)) return null;
  if (/^LICENSES\/[^/]+\.txt$/.test(file) || /^examples\/[^/]+\.toml$/.test(file)) return null;
  if (/^\.github\/.*\.(yml|yaml|md)$/.test(file)) return null;
  return 'not in the reviewed public-source allowlist';
}
const secrets = [
  ['private key', /-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----/],
  ['GitHub token format', /\b(?:gh[pousr]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{30,})\b/],
  ['AWS access-key format', /\bAKIA[0-9A-Z]{16}\b/],
  ['API-key format', /\bsk-[A-Za-z0-9_-]{24,}\b/],
  ['credential assignment', /(?:api[_-]?key|access[_-]?token|password|client[_-]?secret)\s*[:=]\s*["'][^"'\s]{16,}/i],
];
const localPath = /\/(?:home|Users)\/[A-Za-z0-9_.-]+\//;
function scan(file, data, historical) {
  if (data.includes(0)) { report('FAIL', file, 'binary content'); return; }
  const lines = data.toString('utf8').split('\n');
  lines.forEach((line, index) => {
    for (const [label, pattern] of secrets) if (pattern.test(line)) report('FAIL', `${file}:${index + 1}`, label);
    if (localPath.test(line) || /\.codex\/attachments\//.test(line)) report(historical ? 'WARN' : 'FAIL', `${file}:${index + 1}`, 'developer-specific local path');
  });
}
for (const file of candidates) {
  const reason = pathProblem(file);
  if (reason) { report('FAIL', file, reason); continue; }
  const info = fs.lstatSync(file);
  if (!info.isFile() || info.isSymbolicLink() || info.size > 1024 * 1024) { report('FAIL', file, 'expected a small regular source file'); continue; }
  scan(file, fs.readFileSync(file), false);
}
const candidateSet = new Set(candidates);
for (const file of candidates.filter(f => f.endsWith('.md') && !pathProblem(f))) {
  const text = fs.readFileSync(file, 'utf8');
  for (const [, target] of text.matchAll(/\]\(([^)]+)\)/g)) {
    if (/^[a-z][a-z0-9+.-]*:/i.test(target) || target.startsWith('#')) continue;
    const relative = path.posix.normalize(path.posix.join(path.posix.dirname(file), target.split('#')[0]));
    if (!candidateSet.has(relative)) report('FAIL', file, `link target is not public source: ${JSON.stringify(relative)}`);
  }
}
if (process.argv.includes('--history')) {
  const seen = new Set();
  for (const commit of git(['rev-list', '--all']).trim().split('\n').filter(Boolean)) {
    for (const item of git(['ls-tree', '-rz', '--full-tree', commit]).split('\0').filter(Boolean)) {
      const [meta, file] = item.split('\t');
      const [mode, type, object] = meta.split(' ');
      if (type !== 'blob') continue;
      const label = `${commit.slice(0, 12)}:${file}`;
      const reason = pathProblem(file);
      if (reason || mode === '120000') report('FAIL', label, reason || 'historical symlink');
      if (seen.has(object)) continue;
      seen.add(object);
      const size = Number(git(['cat-file', '-s', object]).trim());
      if (size > 1024 * 1024) { report('FAIL', label, 'large historical object requires manual review'); continue; }
      scan(label, execFileSync('git', ['cat-file', 'blob', object]), true);
    }
  }
}
console.log(`Public-source guard: ${candidates.length} candidate files; ${failures} failure(s), ${warnings} warning(s). Matched values are never printed.`);
console.log('This checks a limited allowlist/pattern set. Review Git history, commit identity and provider secret scanning separately.');
process.exitCode = failures ? 1 : 0;
