package mcpserver

// instructions is the McpServer.instructions text: a short guide on when to call
// which tool. Kept verbatim-style close to the previous Node version.
const instructions = `This server provides two web tools.

web_search — search the internet (via SearXNG) and get back a ranked list of
  results (title, url, description), plus resource links you can fetch. Use it
  first to find current information, docs, or articles. Do NOT guess URLs.

web_fetch — download a single page and return its main content as markdown (via
  Readability). Prefer this after web_search when you need to read a specific
  result, or when the user gives you a URL directly. Private, loopback, and
  link-local addresses are refused.

Both tools are read-only and do not modify external state. They can be called
repeatedly for the same task: search first, then fetch the one or two most
relevant URLs.`
