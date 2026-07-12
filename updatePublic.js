const fs = require('fs');
const path = require('path');

const sourceRoot = __dirname;
const targetRoot = path.resolve(sourceRoot, '..', 'GoBots-publiczne');
const gitignorePath = path.join(sourceRoot, '.gitignore');
const preservedTargetEntries = new Set(['.git', '.gitignore', '.ide', 'GoBots-publiczne.iml']);
const skippedSourceEntries = new Set(['.gitignore']);
const redactedTargets = [
  'Extractor/pc',
  'Extractor/api',
  'api/examples/joiningbot/chunk_handler.go',
  'api/examples/joiningbot/joiningbot.go',
  'api/protocol',
  'api/client.go',
  'api/LinkNicks.json',
  'functions/checkLicence.go',
  'nicki.txt',
  'pass.txt',
  'proxy.txt',
];
const allowedInsideRedactedDirs = new Set(['api/protocol/translate.go']);

function readIgnoredEntries(filePath) {
  if (!fs.existsSync(filePath)) return [];

  return fs
    .readFileSync(filePath, 'utf8')
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith('#'))
    .map((line) => line.replace(/^\.\//, ''));
}

function shouldIgnore(relPath, ignoredEntries) {
  const normalized = relPath.split(path.sep).join('/');
  const baseName = path.basename(relPath);

  return ignoredEntries.some((entry) => {
    if (entry.endsWith('/')) {
      const dir = entry.slice(0, -1);
      return normalized === dir || normalized.startsWith(`${dir}/`);
    }

    return normalized === entry || baseName === entry;
  });
}

function shouldRedact(relPath, redactedEntries) {
  const normalized = relPath.split(path.sep).join('/');

  if (allowedInsideRedactedDirs.has(normalized)) return false;

  return redactedEntries.some((entry) => normalized === entry || normalized.startsWith(`${entry}/`));
}

function buildRedactedContent(sourceText) {
  const lineCount = sourceText.length === 0 ? 0 : sourceText.split(/\r?\n/).length;
  const charCount = sourceText.length;

  return [
    'ten plik nie jest udostępniany. EZ',
    'dlaczego?',
    'a bo za dużo czasu poświęciłem robiąc to więc tylko część jest open source masz w "main.go" najważniejszą logike bota',
    'a w functions/createBot.go mózg bota',
    '',
    `Ten kod miał ${lineCount} linijek i ${charCount} znaków`,
    '',
  ].join('\n');
}

function ensureCleanTarget(rootDir) {
  fs.mkdirSync(rootDir, { recursive: true });

  for (const entry of fs.readdirSync(rootDir, { withFileTypes: true })) {
    if (preservedTargetEntries.has(entry.name)) continue;
    fs.rmSync(path.join(rootDir, entry.name), { recursive: true, force: true });
  }
}

function copyTree(srcDir, dstDir, ignoredEntries, relDir = '') {
  for (const entry of fs.readdirSync(srcDir, { withFileTypes: true })) {
    if (entry.name === '.git' || skippedSourceEntries.has(entry.name)) continue;

    const relPath = relDir ? path.join(relDir, entry.name) : entry.name;
    if (shouldIgnore(relPath, ignoredEntries)) continue;

    const srcPath = path.join(srcDir, entry.name);
    const dstPath = path.join(dstDir, entry.name);

    if (entry.isDirectory()) {
      fs.mkdirSync(dstPath, { recursive: true });
      copyTree(srcPath, dstPath, ignoredEntries, relPath);
      continue;
    }

    if (entry.isSymbolicLink()) {
      const linkTarget = fs.readlinkSync(srcPath);
      try {
        fs.symlinkSync(linkTarget, dstPath);
      } catch {
        fs.copyFileSync(srcPath, dstPath);
      }
      continue;
    }

    if (shouldRedact(relPath, redactedTargets)) {
      const sourceText = fs.readFileSync(srcPath, 'utf8');
      fs.writeFileSync(dstPath, buildRedactedContent(sourceText), 'utf8');
      continue;
    }

    fs.copyFileSync(srcPath, dstPath);
  }
}

function main() {
  const ignoredEntries = readIgnoredEntries(gitignorePath);

  ensureCleanTarget(targetRoot);
  copyTree(sourceRoot, targetRoot, ignoredEntries);

  console.log(`Public sync complete: ${targetRoot}`);
}

main();
