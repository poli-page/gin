// The pages show the Go code of example-app/, imported with "?raw".

/** The top-level function `name` of a gofmt-ed Go source; the build fails without it. */
export function goFunc(source, name) {
  const found = source.match(new RegExp(`^func ${name}\\([\\s\\S]*?^}$`, 'm'));
  if (!found) throw new Error(`no func ${name} in the embedded Go source`);
  return found[0];
}

/**
 * The top-level declaration `name`: a func or method without its body, a struct without its
 * unexported fields and their comments, or a one-line type, const or var. The build fails without it.
 */
export function goDecl(source, name) {
  const found = source.match(
    new RegExp(
      `^func (?:\\([^)]*\\) )?${name}\\(.*(?= \\{$)` +
        `|^type ${name} struct \\{$[\\s\\S]*?^}$` +
        `|^(?:type|const|var) ${name}\\b.*[^{(\\n]$`,
      'm',
    ),
  );
  if (!found) throw new Error(`no declaration ${name} in the embedded Go source`);
  return found[0].replace(/^(?:\t\/\/.*\n)*\t[a-z]\w* .*\n/gm, '').replace(/\n\n(?=})/, '\n');
}
