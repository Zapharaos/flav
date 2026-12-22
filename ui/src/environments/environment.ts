export const environment = {
  production: true,
  /**
   * API host WITHOUT the /api/v1 suffix: the generated OpenAPI client already
   * prefixes every path with /api/v1. Empty = same origin: the
   * backend also serves the web app.
   */
  apiUrl: '',
};
