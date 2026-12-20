// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';

import { CODE_PLACEHOLDER_CLASS, decodeBase64Utf8, render } from './render';

describe('render', () => {
  it('renders heading anchors with duplicate GitHub-style ids', (): void => {
    const html = render('# Title\n\n## Title', { routePath: '/markdown-test' });

    expect(html).toContain('<h1 id="title" class="markdown-heading">');
    expect(html).toContain(
      '<a class="heading-anchor" href="#/markdown-test?md-anchor=title"'
    );
    expect(html).toContain('<h2 id="title-1" class="markdown-heading">');
    expect(html).toContain(
      '<a class="heading-anchor" href="#/markdown-test?md-anchor=title-1"'
    );
  });

  it('renders common GFM blocks and inline extensions', (): void => {
    const html = render(`
| Feature | Status |
| ------- | ------ |
| Tables | yes |

- [x] checked
- [ ] unchecked

~~removed~~
https://example.com
`);

    expect(html).toContain('<table>');
    expect(html).toContain('<th>Feature</th>');
    expect(html).toMatch(/<input[^>]*checked[^>]*>/);
    expect(html).toContain('type="checkbox"');
    expect(html).toContain('<del>removed</del>');
    expect(html).toContain('<a href="https://example.com"');
  });

  it('renders GitHub alert and footnote extensions', (): void => {
    const html = render(`
> [!NOTE]
> Useful context.

Footnote reference[^one].

[^one]: Footnote body.
`);

    expect(html).toContain('markdown-alert markdown-alert-note');
    expect(html).toContain('markdown-alert-title');
    expect(html).toContain('data-footnote-ref');
    expect(html).toContain('class="footnotes"');
    expect(html).toContain('Footnote body.');
  });

  it('sanitizes unsafe links and annotates external links', (): void => {
    const html = render(
      '[bad](javascript:alert(1)) [ok](https://example.com "Example")'
    );

    expect(html).not.toContain('javascript:');
    expect(html).toContain('bad');
    expect(html).toContain(
      '<a href="https://example.com" title="Example" target="_blank" rel="noopener noreferrer">ok</a>'
    );
  });

  it('escapes GFM disallowed raw HTML tags', (): void => {
    const html = render("<script>alert('xss')</script>");

    expect(html).toContain("&lt;script>alert('xss')&lt;/script>");
    expect(html).not.toContain("<script>alert('xss')</script>");
  });

  it('emits UTF-8-safe code placeholders for Svelte mounting', (): void => {
    const html = render('```ts copy\nconsole.log("sparkles ✨");\n```');
    const codeAttr = html.match(/data-md-code="([^"]+)"/)?.[1];

    expect(html).toContain(`class="${CODE_PLACEHOLDER_CLASS}"`);
    expect(html).toContain('data-md-lang="ts"');
    expect(codeAttr).toBeDefined();
    expect(decodeBase64Utf8(codeAttr ?? '')).toBe(
      'console.log("sparkles ✨");'
    );
  });

  it('rewrites in-document fragments for SPA hash routing', (): void => {
    const html = render('[Tables](#tables) [Route](#/settings)', {
      routePath: 'markdown-test'
    });

    expect(html).toContain('href="#/markdown-test?md-anchor=tables"');
    expect(html).toContain('href="#/settings"');
  });

  it.each([
    '<img src="x" onerror="alert(1)">',
    '<svg onload="alert(1)"></svg>',
    '<details open ontoggle="alert(1)">x</details>',
    '<svg><animate onbegin="alert(1)" attributeName="x"></animate></svg>',
    '<math><mtext><img src="x" onerror="alert(1)"></mtext></math>',
    'inline <b onmouseover="alert(1)">text</b>'
  ])('removes event handlers from raw HTML: %s', (source): void => {
    expect(render(source)).not.toMatch(/<[^>]*\son[a-z]+\s*=/i);
  });

  it.each([
    '<a href="javascript:alert(1)">click</a>',
    '<a href="java&#10;script:alert(1)">click</a>',
    '<a href="data:text/html,<b>x</b>">click</a>',
    '<svg><a xlink:href="javascript:alert(1)"><text>click</text></a></svg>'
  ])('removes unsafe URLs from raw HTML: %s', (source): void => {
    const html = render(source);

    expect(html).toContain('click');
    expect(html).not.toMatch(/href\s*=/i);
  });

  it('removes forms and embedded documents from raw HTML', (): void => {
    const html = render(
      '<form action="/v1/api"><button>send</button></form>' +
        '<object data="x"></object><embed src="x"><base href="//example.com">'
    );

    expect(html).not.toMatch(/<(form|button|object|embed|base)/i);
  });

  it('keeps benign raw HTML', (): void => {
    const html = render(
      '<details open><summary>more</summary><kbd>Ctrl</kbd></details>\n\n' +
        '<p align="center"><img src="logo.png" alt="Logo" width="100"></p>'
    );

    expect(html).toContain('<details open="">');
    expect(html).toContain('<summary>more</summary>');
    expect(html).toContain('<kbd>Ctrl</kbd>');
    expect(html).toContain('<p align="center">');
    expect(html).toContain('<img src="logo.png" alt="Logo" width="100">');
  });

  it('keeps every link scheme allowed in markdown links', (): void => {
    const urls = [
      'https://example.com',
      'mailto:a@example.com',
      'tel:+123',
      'ftp://example.com',
      'sftp://example.com',
      'ssh://git@example.com/repo',
      'git://example.com/repo',
      './docs/usage.md'
    ];

    for (const url of urls) {
      expect(render(`[link](${url})`)).toContain(`<a href="${url}"`);
    }
  });

  it('keeps heading ids that match DOM property names', (): void => {
    const html = render('# Location\n\n## Links');

    expect(html).toContain('<h1 id="location"');
    expect(html).toContain('<h2 id="links"');
  });

  it('removes name attributes, which can shadow document properties', (): void => {
    expect(render('<img src="x" name="cookie">')).toBe('<img src="x">');
  });

  it('isolates raw HTML links that open another window', (): void => {
    const html = render('<a href="https://example.com" target="w">x</a>');

    expect(html).toContain('target="w" rel="noopener noreferrer"');
  });
});
