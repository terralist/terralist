import type { Theme } from '@/context';

const MERMAID_URL = 'https://cdn.jsdelivr.net/npm/mermaid@10.9.8/+esm';

/** Sent to the frame to draw, or redraw, its diagram. */
export type MermaidFrameRequest = { text: string; theme: Theme };

/** Sent by the frame. Its content is untrusted, so check it before use. */
export type MermaidFrameEvent =
  | { type: 'ready' }
  | { type: 'rendered'; height: number }
  | { type: 'failed' };

const createNonce = (): string =>
  Array.from(crypto.getRandomValues(new Uint8Array(16)), byte =>
    byte.toString(16).padStart(2, '0')
  ).join('');

const FRAME_STYLE = `
  body { margin: 0; display: flex; justify-content: center; }
  svg { max-width: 100%; height: auto; }
`;

const FRAME_SCRIPT = `
  const send = event => parent.postMessage(event, '*');
  const sendHeight = () =>
    send({
      type: 'rendered',
      height: document.body.getBoundingClientRect().height
    });

  // A link would load its target inside the frame.
  const disableLinks = () => {
    for (const link of document.querySelectorAll('a')) {
      link.removeAttribute('href');
      link.removeAttribute('xlink:href');
    }
  };

  try {
    const { default: mermaid } = await import('${MERMAID_URL}');
    let observer = null;

    addEventListener('message', async event => {
      if (event.source !== parent) return;
      const { text, theme } = event.data;
      try {
        // Must match the iframe element's scheme, or the browser gives the
        // frame an opaque background.
        document.documentElement.style.colorScheme = theme;
        mermaid.initialize({
          startOnLoad: false,
          securityLevel: 'strict',
          theme: theme === 'dark' ? 'dark' : 'default'
        });
        const { svg } = await mermaid.render('diagram', text);
        document.body.innerHTML = svg;
        disableLinks();
        sendHeight();
        if (!observer) {
          observer = new ResizeObserver(sendHeight);
          observer.observe(document.body);
        }
      } catch (err) {
        console.error('Failed to render mermaid diagram:', err);
        send({ type: 'failed' });
      }
    });
    send({ type: 'ready' });
  } catch (err) {
    console.error('Failed to load mermaid from CDN:', err);
    send({ type: 'failed' });
  }
`;

/**
 * Build the document that draws a Mermaid diagram. Use it as the `srcdoc` of
 * an iframe with `sandbox="allow-scripts"`. Never add `allow-same-origin`:
 * without it, the diagram has no access to the page or the viewer's session.
 *
 * The policy blocks inline event handlers and requests other than images, so
 * markup that gets past Mermaid's own sanitizer stays inert.
 */
export const buildMermaidFrame = (): string => {
  const nonce = createNonce();
  const policy = [
    "default-src 'none'",
    `script-src 'nonce-${nonce}' https://cdn.jsdelivr.net/npm/`,
    "style-src 'unsafe-inline'",
    'img-src https: data:'
  ].join('; ');

  return (
    '<!doctype html><html><head><meta charset="utf-8">' +
    `<meta http-equiv="Content-Security-Policy" content="${policy}">` +
    `<style>${FRAME_STYLE}</style></head><body>` +
    `<script type="module" nonce="${nonce}">${FRAME_SCRIPT}</script>` +
    '</body></html>'
  );
};
