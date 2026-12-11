// The vendored canonical-slugs lint (src/preset/remark/canonical-slugs.js)
// still lists `index.mdx` as a required page. This site has no home page: `/`
// redirects to the Install page (see astro.config.mjs). The preset cannot be
// edited, so this wrapper runs the same lint and drops that one violation.
// Remove it once the next theme copy stops requiring `index.mdx`.
import { existsSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { lintCanonicalSlugs } from '../preset/index.js';
import { formatLintFailure, listMdxPages } from '../preset/remark/shared.js';

const HOME = 'index.mdx';
let cached = null;

export const canonicalSlugsNoHome = function (options = {}) {
  const profile = options.profile ?? 'sdk';
  return (_tree, file) => {
    const docsRoot = join(file.cwd, 'src', 'content', 'docs');
    const key = `${profile}\0${docsRoot}`;
    if (!cached || cached.key !== key) {
      const pages = listMdxPages(docsRoot);
      const repoHasMigrationGuide = existsSync(join(dirname(file.cwd), 'MIGRATION.md'));
      const errs = lintCanonicalSlugs([HOME, ...pages], { profile, repoHasMigrationGuide }).filter(
        (e) => !(e.file === HOME && !pages.includes(HOME)),
      );
      cached = { key, pages: new Set(pages), errs };
    }
    const { pages, errs } = cached;
    const here = relative(docsRoot, file.path ?? '');
    const myErrs = errs.filter((e) => e.file === here || !pages.has(e.file));
    for (const e of myErrs) {
      file.message(`[${e.rule}] ${e.message}`, { line: e.line || 1, column: 1 });
    }
    if (myErrs.length > 0) {
      file.fail(
        new Error(
          formatLintFailure(`canonical-slugs: ${String(myErrs.length)} violation(s) at ${here}`, myErrs),
        ),
      );
    }
  };
};
