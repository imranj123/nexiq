// Which direct dependencies resolve to a prerelease (a version with a "-",
// like 58.0.0-preview.7 or 0.88.0-rc.1). Used by check-prerelease.mjs.

/**
 * @param {{dependencies?: Record<string,string>, devDependencies?: Record<string,string>}} pkg package.json
 * @param {{packages?: Record<string,{version?: string}>}} lock package-lock.json (lockfile v2+)
 * @returns {{name: string, version: string}[]} sorted by name
 */
export function prereleases(pkg, lock) {
  const names = Object.keys({ ...pkg.devDependencies, ...pkg.dependencies });
  const found = [];
  for (const name of names) {
    const version = lock.packages?.[`node_modules/${name}`]?.version;
    if (version && version.includes("-")) found.push({ name, version });
  }
  return found.sort((a, b) => a.name.localeCompare(b.name));
}
