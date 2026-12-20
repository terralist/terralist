import DOMPurify, { type Config } from 'dompurify';

/**
 * DOMPurify's default URL allowlist, limited to the schemes that markdown
 * links accept. Values without a scheme (relative paths, fragments) pass.
 */
const ALLOWED_URI_REGEXP =
  /^(?:(?:https?|mailto|tel|ftp|sftp|ssh|git):|[^a-z]|[a-z+.-]+(?:[^a-z+.\-:]|$))/i;

const CONFIG: Config = {
  USE_PROFILES: { html: true, svg: true },
  ALLOWED_URI_REGEXP,
  ADD_ATTR: ['target'],
  // A form could submit same-origin requests with the viewer's session.
  FORBID_TAGS: ['form', 'button', 'select', 'style'],
  // `name` can shadow built-in document properties, e.g. `document.cookie`.
  FORBID_ATTR: ['name'],
  // Keep ids such as `location` or `links`, which headings commonly produce.
  // Without `name` and forms, an id cannot shadow a built-in property.
  SANITIZE_DOM: false
};

const purifier = DOMPurify();

if (purifier.isSupported) {
  purifier.addHook('afterSanitizeAttributes', element => {
    if (element.hasAttribute('target')) {
      element.setAttribute('rel', 'noopener noreferrer');
    }
  });
}

/**
 * Remove everything that can run script from rendered Markdown, while keeping
 * the HTML and SVG that the renderer and READMEs use. The result must go to
 * the DOM as is: editing the string afterwards can make it unsafe again.
 */
export const sanitizeHtml = (html: string): string => {
  if (!purifier.isSupported) {
    throw new Error('Markdown cannot be sanitized without a DOM');
  }
  return purifier.sanitize(html, CONFIG);
};
