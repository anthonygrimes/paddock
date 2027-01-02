// @ts-check
import starlight from '@astrojs/starlight';
import tailwindcss from '@tailwindcss/vite';
import {defineConfig} from 'astro/config';
import starlightLinksValidator from 'starlight-links-validator';

export default defineConfig({
    site: 'https://anthonygrimes.github.io',
    base: '/paddock',
    integrations: [
        starlight({
            title: 'paddock',
            logo: {src: './public/favicon.svg', alt: ''},
            description: 'The quick, secure and easiest way to sandbox AI agent work on your machine. Keep your work local, isolated and away from agent mishaps with paddock.',
            social: [{icon: 'github', label: 'GitHub', href: 'https://github.com/anthonygrimes/paddock'}],
            editLink: {baseUrl: 'https://github.com/anthonygrimes/paddock/edit/main/docs/'},
            customCss: ['./src/styles/global.css'],
            // Code that scrolls sideways is harder to read on small screens, and becomes
            // a landmark without a name for screen readers.
            expressiveCode: {defaultProps: {frame: 'none', wrap: true}},
            plugins: [starlightLinksValidator()],
            sidebar: [
                {label: 'Start here', items: ['start/installation', 'start/quick-start']},
                {
                    label: 'Guides',
                    items: ['guides/creating', 'guides/reviewing', 'guides/scripting'],
                },
                {
                    label: 'Reference',
                    items: ['reference/instance', 'reference/project', 'reference/port', 'reference/preset', 'reference/other-commands', 'reference/errors'],
                },
            ],
        }),
    ],
    vite: {plugins: [tailwindcss()]},
});
