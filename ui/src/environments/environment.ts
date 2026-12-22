export const environment = {
  production: true,
  /**
   * API host WITHOUT the /api/v1 suffix: the generated OpenAPI client already
   * prefixes every path with /api/v1. Empty = same origin: server.mjs forwards
   * /api to the backend.
   */
  apiUrl: '',
};
