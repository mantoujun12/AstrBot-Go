#!/usr/bin/env node
// Updates every embedded version for the selected release line and promotes
// changelogs/unreleased.md to changelogs/v<version>.md.
//
// Usage:
//   node scripts/bump-version.mjs --version 1.0.0 --target main [--root <dir>]

import fs from "node:fs";
import path from "node:path";

const LEGACY_MANIFEST_URL =
  "https://github.com/mantoujun12/AstrBot-Go/releases/download/legacy-updater/legacy-latest.json";
const MAIN_MANIFEST_URL =
  "https://github.com/mantoujun12/AstrBot-Go/releases/latest/download/latest.json";

function fail(message) {
  console.error(`::error::${message}`);
  process.exit(1);
}

function parseArgs(argv) {
  const args = {};
  for (let index = 0; index < argv.length; index += 1) {
    const arg = argv[index];
    if (!arg.startsWith("--")) {
      fail(`unknown argument: ${arg}`);
    }
    const separator = arg.indexOf("=");
    if (separator !== -1) {
      args[arg.slice(2, separator)] = arg.slice(separator + 1);
      continue;
    }
    const value = argv[index + 1];
    if (value === undefined || value.startsWith("--")) {
      fail(`missing value for ${arg}`);
    }
    args[arg.slice(2)] = value;
    index += 1;
  }
  return args;
}

const args = parseArgs(process.argv.slice(2));
const version = args.version ?? process.env.VERSION;
const target = args.target ?? process.env.TARGET;
const root = path.resolve(args.root ?? process.env.REPO_ROOT ?? process.cwd());

if (!version) fail("version is required");
if (!target) fail("target is required (main or legacy)");
if (target !== "main" && target !== "legacy") {
  fail(`target must be main or legacy, got: ${target}`);
}

function parseVersion(value, label) {
  const match = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/.exec(value);
  if (!match) {
    fail(`${label} must be a semantic version without a leading v: ${value}`);
  }
  return [Number(match[1]), Number(match[2]), Number(match[3])];
}

function compareVersions(left, right) {
  for (let index = 0; index < 3; index += 1) {
    if (left[index] !== right[index]) return left[index] - right[index];
  }
  return 0;
}

const versionParts = parseVersion(version, "version");
if (target === "main" && versionParts[0] !== 1) {
  fail(`main line requires a v1.x.y version (v1.0.0 line), got ${version}`);
}
if (target === "legacy" && !(versionParts[0] === 0 && versionParts[1] === 7)) {
  fail(`legacy line requires a v0.7.x version, got ${version}`);
}

const relPath = (relative) => path.join(root, relative);
const stagedFiles = new Map();
const originalFiles = new Map();
const updated = [];

const readFile = (relative) => {
  if (stagedFiles.has(relative)) return stagedFiles.get(relative);
  const full = relPath(relative);
  if (!fs.existsSync(full)) fail(`required file not found: ${relative}`);
  return fs.readFileSync(full, "utf8");
};
const writeFile = (relative, content) => fs.writeFileSync(relPath(relative), content);

let currentPackage;
try {
  currentPackage = JSON.parse(readFile("package.json"));
} catch (error) {
  fail(`package.json is not valid JSON: ${error.message}`);
}
const currentVersionParts = parseVersion(currentPackage.version ?? "", "package.json version");
if (compareVersions(versionParts, currentVersionParts) <= 0) {
  fail(`new version ${version} must be greater than current version ${currentPackage.version}`);
}

if (target === "main" && !fs.existsSync(relPath("build/config.yml"))) {
  fail("target main requires Wails build/config.yml; check out the main branch");
}
if (target === "legacy" && !fs.existsSync(relPath("src-tauri/tauri.conf.json"))) {
  fail("target legacy requires src-tauri/tauri.conf.json; check out the legacy branch");
}

const draftPath = "changelogs/unreleased.md";
const versionChangelogPath = `changelogs/v${version}.md`;
if (fs.existsSync(relPath(versionChangelogPath))) {
  fail(`${versionChangelogPath} already exists`);
}
const draftContent = readFile(draftPath);

function update(relative, transform) {
  const before = readFile(relative);
  const after = transform(before);
  if (after === before) fail(`no version change applied to ${relative}`);
  if (!originalFiles.has(relative)) originalFiles.set(relative, before);
  stagedFiles.set(relative, after);
  updated.push(relative);
}

function applyStagedChanges() {
  const touched = [];
  let current = null;
  try {
    for (const [relative, content] of stagedFiles) {
      current = relative;
      touched.push(relative);
      writeFile(relative, content);
    }
  } catch (error) {
    for (const relative of touched.reverse()) {
      try {
        if (originalFiles.has(relative)) {
          writeFile(relative, originalFiles.get(relative));
        } else {
          fs.rmSync(relPath(relative), { force: true });
        }
      } catch (rollbackError) {
        console.error(
          `::warning::failed to roll back ${relative}: ${rollbackError.message}`
        );
      }
    }
    fail(`failed to write ${current}: ${error.message}`);
  }
}

function replaceOnce(content, pattern, replacement, label) {
  let matches = 0;
  const result = content.replace(pattern, (...matchArgs) => {
    matches += 1;
    return replacement(...matchArgs);
  });
  if (matches !== 1) fail(`expected exactly one match in ${label}, found ${matches}`);
  return result;
}

function replaceAllCount(content, pattern, replacement, label, expected) {
  let matches = 0;
  const result = content.replace(pattern, (...matchArgs) => {
    matches += 1;
    return replacement(...matchArgs);
  });
  if (matches !== expected) {
    fail(`expected ${expected} matches in ${label}, found ${matches}`);
  }
  return result;
}

function mapLines(content, mapper) {
  const eol = content.includes("\r\n") ? "\r\n" : "\n";
  const trailing = content.endsWith(eol);
  const lines = content.split(eol);
  if (trailing) lines.pop();
  return (trailing ? [...lines.map(mapper), ""] : lines.map(mapper)).join(eol);
}

function updatePackageJson() {
  update("package.json", (content) =>
    replaceOnce(
      content,
      /^(\s*"version"\s*:\s*")[^"]+(")/m,
      (match, prefix, suffix) => `${prefix}${version}${suffix}`,
      "package.json"
    )
  );
}

function configInfoVersion(content) {
  let inInfo = false;
  let found = null;
  for (const line of content.split(/\r?\n/)) {
    if (/^info:\s*$/.test(line)) {
      inInfo = true;
      continue;
    }
    if (inInfo && /^\S/.test(line)) break;
    if (!inInfo) continue;
    const match = line.match(/^\s+version:\s*["']?([^"'#\s]+)["']?/);
    if (match) {
      found = match[1];
      break;
    }
  }
  return found;
}

function cargoPackageVersion(content) {
  let inPackage = false;
  for (const line of content.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (trimmed.startsWith("[") && trimmed.endsWith("]")) {
      inPackage = trimmed === "[package]";
      continue;
    }
    if (!inPackage) continue;
    const match = line.match(/^\s*version\s*=\s*"([^"]+)"/);
    if (match) return match[1];
  }
  return null;
}

function cargoLockVersion(content) {
  return (
    content.match(
      /\[\[package\]\]\r?\nname = "astrbot-go"\r?\nversion = "([^"]+)"/
    )?.[1] ?? null
  );
}

function plistValue(content, key) {
  return (
    content.match(new RegExp(`<key>${key}</key>\\s*<string>([^<]*)</string>`))?.[1].trim() ??
    null
  );
}

function mainVersionErrors() {
  const errors = [];
  const expect = (label, actual) => {
    if (actual !== version) errors.push(`${label} (${actual ?? "missing"})`);
  };

  try {
    expect("package.json", JSON.parse(readFile("package.json")).version);
  } catch (error) {
    errors.push(`package.json (${error.message})`);
  }
  expect("build/config.yml", configInfoVersion(readFile("build/config.yml")));

  try {
    const winInfo = JSON.parse(readFile("build/windows/info.json"));
    expect("build/windows/info.json fixed.file_version", winInfo.fixed?.file_version);
    expect("build/windows/info.json fixed.product_version", winInfo.fixed?.product_version);
    for (const [locale, values] of Object.entries(winInfo.info || {})) {
      expect(`build/windows/info.json ${locale}.FileVersion`, values?.FileVersion);
      expect(`build/windows/info.json ${locale}.ProductVersion`, values?.ProductVersion);
    }
  } catch (error) {
    errors.push(`build/windows/info.json (${error.message})`);
  }

  expect(
    "build/windows/nsis/wails_tools.nsh",
    readFile("build/windows/nsis/wails_tools.nsh").match(
      /!define\s+INFO_PRODUCTVERSION\s+"([^"]+)"/
    )?.[1] ?? null
  );
  expect(
    "build/linux/nfpm/nfpm.yaml",
    readFile("build/linux/nfpm/nfpm.yaml").match(
      /^version:\s*["']?([^"'#\s]+)["']?/m
    )?.[1] ?? null
  );

  const plist = readFile("build/darwin/Info.plist");
  expect("build/darwin/Info.plist CFBundleVersion", plistValue(plist, "CFBundleVersion"));
  expect(
    "build/darwin/Info.plist CFBundleShortVersionString",
    plistValue(plist, "CFBundleShortVersionString")
  );

  expect(
    "build/windows/wails.exe.manifest",
    readFile("build/windows/wails.exe.manifest").match(
      /<assemblyIdentity\b[^>]*\bname="com\.github\.mantoujun12\.astrbot-go"[^>]*\bversion="([^"]+)"/
    )?.[1] ?? null
  );
  expect(
    "internal/launcher/updater/updater.go",
    readFile("internal/launcher/updater/updater.go").match(
      /^var Version = "([^"]+)"/m
    )?.[1] ?? null
  );
  expect(
    "internal/launcher/diagnostics/diagnostics.go",
    readFile("internal/launcher/diagnostics/diagnostics.go").match(
      /AppVersion:\s*"([^"]+)"/
    )?.[1] ?? null
  );
  expect(
    "internal/launcher/dashboard/chat.go",
    readFile("internal/launcher/dashboard/chat.go").match(
      /userAgent\s*=\s*"astrbot-go\/([^"\s]+)/
    )?.[1] ?? null
  );
  expect(
    "internal/launcher/net/client.go",
    readFile("internal/launcher/net/client.go").match(
      /const UserAgent = "astrbot-go\/([^"\s]+)/
    )?.[1] ?? null
  );

  return errors;
}

function legacyVersionErrors() {
  const errors = [];
  const expect = (label, actual) => {
    if (actual !== version) errors.push(`${label} (${actual ?? "missing"})`);
  };

  try {
    expect("package.json", JSON.parse(readFile("package.json")).version);
  } catch (error) {
    errors.push(`package.json (${error.message})`);
  }
  expect("src-tauri/Cargo.toml", cargoPackageVersion(readFile("src-tauri/Cargo.toml")));
  expect("src-tauri/Cargo.lock", cargoLockVersion(readFile("src-tauri/Cargo.lock")));

  try {
    const conf = JSON.parse(readFile("src-tauri/tauri.conf.json"));
    expect("src-tauri/tauri.conf.json", conf.version);
    const endpoints = conf.plugins?.updater?.endpoints;
    if (!Array.isArray(endpoints) || !endpoints.includes(LEGACY_MANIFEST_URL)) {
      errors.push("src-tauri/tauri.conf.json updater endpoints (legacy channel missing)");
    } else if (endpoints.includes(MAIN_MANIFEST_URL)) {
      errors.push("src-tauri/tauri.conf.json updater endpoints (still points at main latest.json)");
    }
  } catch (error) {
    errors.push(`src-tauri/tauri.conf.json (${error.message})`);
  }

  return errors;
}

function updateMainVersionFiles() {
  updatePackageJson();

  update("build/config.yml", (content) => {
    let inInfo = false;
    let changed = false;
    const result = mapLines(content, (line) => {
      if (/^info:\s*$/.test(line)) {
        inInfo = true;
        return line;
      }
      if (inInfo && /^\S/.test(line)) {
        inInfo = false;
        return line;
      }
      if (!inInfo) return line;
      return line.replace(
        /^(\s+version:\s*)(["']?)[^"'#\s]+(["']?)/,
        (match, prefix, open, close) => {
          changed = true;
          return `${prefix}${open}${version}${close}`;
        }
      );
    });
    if (!changed) fail("could not find info.version in build/config.yml");
    return result;
  });

  update("build/windows/info.json", (content) => {
    const result = replaceAllCount(
      content,
      /("(?:file_version|product_version|FileVersion|ProductVersion)"\s*:\s*")[^"]+(")/g,
      (match, prefix, suffix) => `${prefix}${version}${suffix}`,
      "build/windows/info.json",
      4
    );
    JSON.parse(result);
    return result;
  });

  update("build/windows/nsis/wails_tools.nsh", (content) =>
    replaceOnce(
      content,
      /^(\s*!define\s+INFO_PRODUCTVERSION\s+")[^"]+(")/m,
      (match, prefix, suffix) => `${prefix}${version}${suffix}`,
      "build/windows/nsis/wails_tools.nsh"
    )
  );

  update("build/linux/nfpm/nfpm.yaml", (content) =>
    replaceOnce(
      content,
      /^(version:\s*)(["']?)[^"'#\s]+(["']?)/m,
      (match, prefix, open, close) => `${prefix}${open}${version}${close}`,
      "build/linux/nfpm/nfpm.yaml"
    )
  );

  update("build/darwin/Info.plist", (content) => {
    let result = content;
    for (const key of ["CFBundleVersion", "CFBundleShortVersionString"]) {
      const pattern = new RegExp(`(<key>${key}</key>\\s*<string>)[^<]*(</string>)`);
      result = replaceOnce(
        result,
        pattern,
        (match, prefix, suffix) => `${prefix}${version}${suffix}`,
        `build/darwin/Info.plist ${key}`
      );
    }
    return result;
  });

  update("build/windows/wails.exe.manifest", (content) =>
    replaceOnce(
      content,
      /(<assemblyIdentity\b[^>]*\bname="com\.github\.mantoujun12\.astrbot-go"[^>]*\bversion=")[^"]+(")/,
      (match, prefix, suffix) => `${prefix}${version}${suffix}`,
      "build/windows/wails.exe.manifest"
    )
  );

  update("internal/launcher/updater/updater.go", (content) =>
    replaceOnce(
      content,
      /^(\s*var Version = ")[^"]+(")/m,
      (match, prefix, suffix) => `${prefix}${version}${suffix}`,
      "internal/launcher/updater/updater.go"
    )
  );

  update("internal/launcher/diagnostics/diagnostics.go", (content) =>
    replaceOnce(
      content,
      /^(\s*AppVersion:\s*")[^"]+(")/m,
      (match, prefix, suffix) => `${prefix}${version}${suffix}`,
      "internal/launcher/diagnostics/diagnostics.go"
    )
  );

  update("internal/launcher/dashboard/chat.go", (content) =>
    replaceOnce(
      content,
      /^(\s*userAgent\s*=\s*"astrbot-go\/)[^"\s]+([^"]*")/m,
      (match, prefix, suffix) => `${prefix}${version}${suffix}`,
      "internal/launcher/dashboard/chat.go"
    )
  );

  update("internal/launcher/net/client.go", (content) =>
    replaceOnce(
      content,
      /^(\s*const UserAgent = "astrbot-go\/)[^"\s]+([^"]*")/m,
      (match, prefix, suffix) => `${prefix}${version}${suffix}`,
      "internal/launcher/net/client.go"
    )
  );

  const errors = mainVersionErrors();
  if (errors.length > 0) {
    fail(`main version verification failed: ${errors.join(", ")}`);
  }
}

function updateLegacyVersionFiles() {
  updatePackageJson();

  update("src-tauri/Cargo.toml", (content) => {
    let inPackage = false;
    let changed = false;
    const result = mapLines(content, (line) => {
      const trimmed = line.trim();
      if (trimmed.startsWith("[") && trimmed.endsWith("]")) {
        inPackage = trimmed === "[package]";
        return line;
      }
      if (!inPackage) return line;
      return line.replace(/^(\s*version\s*=\s*")[^"]+(")/, (match, prefix, suffix) => {
        changed = true;
        return `${prefix}${version}${suffix}`;
      });
    });
    if (!changed) fail("could not find [package] version in src-tauri/Cargo.toml");
    return result;
  });

  update("src-tauri/tauri.conf.json", (content) => {
    let result = replaceOnce(
      content,
      /^(\s*"version"\s*:\s*")[^"]+(")/m,
      (match, prefix, suffix) => `${prefix}${version}${suffix}`,
      "src-tauri/tauri.conf.json version"
    );
    if (!result.includes(LEGACY_MANIFEST_URL)) {
      if (!result.includes(MAIN_MANIFEST_URL)) {
        fail(
          "src-tauri/tauri.conf.json updater endpoints must contain the shared or legacy manifest URL"
        );
      }
      result = result.split(MAIN_MANIFEST_URL).join(LEGACY_MANIFEST_URL);
    }
    const conf = JSON.parse(result);
    if (conf.version !== version) fail("src-tauri/tauri.conf.json version update failed");
    const endpoints = conf.plugins?.updater?.endpoints;
    if (!Array.isArray(endpoints) || !endpoints.includes(LEGACY_MANIFEST_URL)) {
      fail("src-tauri/tauri.conf.json updater endpoints must use the legacy channel");
    }
    if (endpoints.includes(MAIN_MANIFEST_URL)) {
      fail("src-tauri/tauri.conf.json updater endpoints must not point at main latest.json");
    }
    return result;
  });

  update("src-tauri/Cargo.lock", (content) =>
    replaceOnce(
      content,
      /(\[\[package\]\]\r?\nname = "astrbot-go"\r?\nversion = ")[^"]+(")/,
      (match, prefix, suffix) => `${prefix}${version}${suffix}`,
      "src-tauri/Cargo.lock astrbot-go"
    )
  );

  const errors = legacyVersionErrors();
  if (errors.length > 0) {
    fail(`legacy version verification failed: ${errors.join(", ")}`);
  }
}

if (target === "main") {
  updateMainVersionFiles();
} else {
  updateLegacyVersionFiles();
}

if (draftContent.trim() === "") {
  console.warn(
    `::warning::${draftPath} is empty; the release workflow will skip until entries are added`
  );
}
originalFiles.set(draftPath, draftContent);
stagedFiles.set(versionChangelogPath, draftContent);
stagedFiles.set(draftPath, "");
updated.push(versionChangelogPath, draftPath);
applyStagedChanges();

console.log(`Updated ${updated.length} files for ${target} v${version}:`);
for (const relative of updated) {
  console.log(`- ${relative}`);
}
