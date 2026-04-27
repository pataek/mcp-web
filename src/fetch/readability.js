import { parseHTML } from 'linkedom';
import { Readability, isProbablyReaderable } from '@mozilla/readability';
import TurndownService from 'turndown';

const turndown = new TurndownService({
  headingStyle: 'atx',
  codeBlockStyle: 'fenced',
  bulletListMarker: '-',
});
turndown.remove(['script', 'style', 'noscript', 'iframe', 'svg']);

function truncateByParagraphs(text, maxLength) {
  if (text.length <= maxLength) return text;
  const paragraphs = text.split(/\n{2,}/);
  let out = '';
  for (const p of paragraphs) {
    if (out.length + p.length + 2 > maxLength) break;
    out += (out ? '\n\n' : '') + p;
  }
  if (!out) out = text.slice(0, maxLength);
  return out + '\n\n[…truncated]';
}

export function htmlToMarkdown(html, url, maxLength = 20000) {
  const { document } = parseHTML(html);

  if (!document?.documentElement) {
    const combined = `Source: ${url}\n\n\`\`\`\n${html.trim()}\n\`\`\``;
    return truncateByParagraphs(combined, maxLength);
  }

  let title = '';
  let contentHtml = '';

  try {
    if (isProbablyReaderable(document)) {
      const article = new Readability(document, { charThreshold: 300 }).parse();
      if (article) {
        title = article.title || '';
        contentHtml = article.content || '';
      }
    }
  } catch {
    // Readability choked on the DOM — fall through to body innerHTML.
  }

  if (!contentHtml) {
    title = document.querySelector('title')?.textContent?.trim() || '';
    contentHtml = document.body?.innerHTML || html;
  }

  const markdown = turndown.turndown(contentHtml).trim();
  const header = [title && `# ${title}`, url && `Source: ${url}`].filter(Boolean).join('\n');
  const combined = header ? `${header}\n\n${markdown}` : markdown;

  return truncateByParagraphs(combined, maxLength);
}
