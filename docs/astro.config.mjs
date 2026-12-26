// @ts-check
import starlight from '@astrojs/starlight';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'astro/config';
import starlightLinksValidator from 'starlight-links-validator';

export default defineConfig({
  // GitHub Pages serves the site from https://<owner>.github.io/<repo>/.
  // Astro does not add the base to links in Markdown: write it out, as in
  // /paddock/guides/projects/. The build fails if a link between pages is broken.
  site: 'https://anthonygrimes.github.io',
  base: '/paddock',
  integrations: [
    starlight({
      title: 'paddock',
      description: 'Run projects in Lima VMs, away from your Mac, and review the commits before they reach your repository.',
      social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/anthonygrimes/paddock' }],
      editLink: { baseUrl: 'https://github.com/anthonygrimes/paddock/edit/main/docs/' },
      customCss: ['./src/styles/global.css'],
      // Code that scrolls sideways is harder to read on small screens, and becomes
      // a landmark without a name for screen readers.
      expressiveCode: { defaultProps: { frame: 'none', wrap: true } },
      plugins: [starlightLinksValidator()],
      sidebar: [
        { label: 'Start here', items: ['start/installation', 'start/quick-start'] },
        {
          label: 'Guides',
          items: ['guides/projects', 'guides/reviewing', 'guides/instances', 'guides/scripting'],
        },
        {
          label: 'Reference',
          items: ['reference/instance', 'reference/project', 'reference/port', 'reference/other-commands', 'reference/errors'],
        },
      ],
    }),
  ],
  vite: { plugins: [tailwindcss()] },
});
