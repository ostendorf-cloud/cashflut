// SPDX-License-Identifier: Elastic-2.0

import { buildVersion } from '../../packages/version'

export default defineNuxtConfig({
  compatibilityDate: '2026-12-01',
  runtimeConfig: { public: { version: buildVersion(process.env.VERSION) } },
  ssr: false,
  devtools: { enabled: false },
  telemetry: false,

  // The shared UI library.
  extends: ['@ostendorf-cloud/ui'],

  modules: ['@nuxt/eslint', '@nuxtjs/i18n', '@pinia/nuxt'],

  // The tokens of the product, loaded after the layer. They override the defaults of the library.
  css: ['vue-sonner/style.css', '@cashflut/theme/tokens.css'],

  // Nuxt would reload the page by itself when a new version is there, and take away what somebody
  // is typing. The plugin 02.update.client.ts says it instead.
  experimental: { emitRouteChunkError: 'manual' },

  typescript: {
    strict: true,
    typeCheck: false,
  },

  devServer: {
    host: '127.0.0.1',
    port: 3000,
  },

  // static-server compresses nothing when a request arrives. The build writes .gz and .br files
  // next to its text files, and the server serves them to a client that accepts them.
  // In development the server on this machine answers on the origin of the app.
  nitro: {
    compressPublicAssets: true,
    devProxy: { '/v1': { target: 'http://127.0.0.1:8080/v1', changeOrigin: false } },
  },

  // The API address is not part of the build. The app loads /config.json at start.
  app: {
    head: {
      htmlAttrs: { lang: 'en-US' },
      meta: [
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
        // The app is not for search engines. The server (static-server) sends the same as a header.
        { name: 'robots', content: 'noindex, nofollow' },
      ],
    },
  },

  i18n: {
    strategy: 'prefix',
    defaultLocale: 'en-US',
    locales: [
      { code: 'en-US', language: 'en-US', name: 'English', file: 'en-US.json' },
      { code: 'de-DE', language: 'de-DE', name: 'Deutsch', file: 'de-DE.json' },
    ],
    // No cookie: the path carries the language, and a choice is in the local storage. The route
    // middleware sends `/` to a language.
    detectBrowserLanguage: false,
  },
})
