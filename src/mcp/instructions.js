export const INSTRUCTIONS = `Two tools are exposed: web_search and web_fetch.

- Use web_search to find information on the open web. It returns a list of
  results (title, url, description) from SearXNG. It does NOT read page
  contents — only summaries. Use when the user asks a question that may
  require current information, documentation, articles, or references.
- Use web_fetch to download a single public URL and return its main
  content as markdown (via Readability). Prefer this after web_search
  when you need to read a specific result, or when the user gives you a
  URL directly. Private, loopback, and link-local addresses are refused.

Both tools are read-only and do not modify external state. They can be
called repeatedly for the same task: search first, then fetch the one
or two most relevant URLs.`;
