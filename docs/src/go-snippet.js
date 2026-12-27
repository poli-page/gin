// The pages show the Go code of example-app/, imported with "?raw".

/** The top-level function `name` of a gofmt-ed Go source; the build fails without it. */
export function goFunc(source, name) {
  const found = source.match(new RegExp(`^func ${name}\\([\\s\\S]*?^}$`, 'm'));
  if (!found) throw new Error(`no func ${name} in the embedded Go source`);
  return found[0];
}
