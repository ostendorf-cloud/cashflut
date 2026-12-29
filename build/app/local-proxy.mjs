// SPDX-License-Identifier: Elastic-2.0

// The one origin of the local environment: /v1 goes to the server, the rest to the web app. An
// installation does this in its Ingress or its proxy.
import { createServer, request } from 'node:http'

createServer((incoming, outgoing) => {
  const upstream = request(
    {
      hostname: incoming.url.startsWith('/v1/') ? 'api' : 'app',
      port: 8080,
      method: incoming.method,
      path: incoming.url,
      headers: incoming.headers,
    },
    (answer) => {
      outgoing.writeHead(answer.statusCode, answer.headers)
      answer.pipe(outgoing)
    },
  )
  upstream.on('error', () => (outgoing.headersSent ? outgoing.destroy() : outgoing.writeHead(502).end()))
  // An event stream that the browser leaves ends at the server too.
  outgoing.on('close', () => upstream.destroy())
  incoming.pipe(upstream)
}).listen(3000)
