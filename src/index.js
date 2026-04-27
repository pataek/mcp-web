import { createHttpServer } from './http/server.js';
import { PORT, PROXY } from './config.js';

const httpServer = createHttpServer();
httpServer.listen(PORT, () => {
  console.log(`mcp-web listening on port ${PORT}`);
  console.log(`  Proxy: ${PROXY || 'none'}`);
});
