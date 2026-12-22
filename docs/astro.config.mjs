import { defineConfig } from 'astro/config';
import { fileURLToPath } from 'node:url';
import mdx from '@astrojs/mdx';
import starlight from '@astrojs/starlight';
import { unified } from '@astrojs/markdown-remark';

import {
  polipagePreset,
  enforcePageShape,
} from './src/preset/index.js';
import { canonicalSlugsNoHome } from './src/lint/canonical-slugs-no-home.js';
import { withTheme } from './src/preset/theme/with-theme.js';
import { rehypeInlineCodeBreaks } from './src/preset/theme/inline-code-breaks.js';

// The preset lives at docs/src/preset/. It's vendored from the
// sdk-docs-preset reference repo; see docs/src/preset/README.md.
// The `@preset` alias is what every MDX file uses to import shared
// components (e.g. `@preset/components/ApiKeyCallout.astro`). The shared
// stylesheet is the theme's `@preset/theme/poli-page.css`: `withTheme`
// replaces the preset's own `styles/poli-page.css` with it.
const presetRoot = fileURLToPath(new URL('./src/preset', import.meta.url));

// The page-set lint, with the integration profile (the preset's canonical-slugs
// lint minus its `index.mdx` requirement: the site has no home page). It goes in
// `markdown.processor` only: it lints `.md` pages, and `mdx()` inherits it for
// `.mdx` pages (`remarkPlugins` on `mdx()` is deprecated since @astrojs/mdx 8).
const lint = [enforcePageShape, [canonicalSlugsNoHome, { profile: 'integration' }]];

// Run `astro build` from this folder (`npm run build` in docs/): the preset
// and the lint read the pages from the working directory.
export default defineConfig({
  site: 'https://poli-page.github.io',
  base: '/gin',
  // The site has no home page: its root opens the Install page.
  redirects: { '/': '/gin/getting-started/install/' },
  vite: {
    resolve: {
      alias: { '@preset': presetRoot },
    },
  },
  markdown: {
    // The theme's rehype plugin keeps inline code chips whole and wraps tables.
    // Like the lint, it goes here only and `mdx()` inherits it: `rehypePlugins`
    // on `mdx()` would replace the inherited list, dropping Starlight's own
    // plugins (heading anchor links among them).
    processor: unified({ remarkPlugins: lint, rehypePlugins: [rehypeInlineCodeBreaks] }),
  },
  integrations: [
    starlight(
      withTheme(
        polipagePreset({
          profile: 'integration',
          framework: 'Gin',
          repo: 'poli-page/gin',
        }),
      ),
    ),
    // After starlight(), so Starlight uses this mdx() instead of its own.
    // gfm: true keeps GFM (tables) on for .mdx pages explicitly: Astro 6 stopped
    // turning it on for a standalone mdx(); with @astrojs/mdx 8 the tables render
    // either way, so this only pins it.
    mdx({ optimize: true, gfm: true }),
  ],
});
