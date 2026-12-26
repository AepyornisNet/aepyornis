import { HttpParams } from '@angular/common/http';

export const API_BASE_URL = '/api/v2';

export type HttpParamValue = string | number | boolean | null | undefined;

/**
 * Builds an Angular HttpParams instance from a record, omitting undefined/null/empty-string values
 * (unless `includeEmptyString` is explicitly enabled).
 */
export function buildHttpParams(
  params?: Record<string, HttpParamValue>,
  options?: { includeEmptyString?: boolean },
): HttpParams {
  let httpParams = new HttpParams();
  if (!params) {
    return httpParams;
  }

  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null) {
      continue;
    }
    if (value === '' && !options?.includeEmptyString) {
      continue;
    }
    httpParams = httpParams.set(key, String(value));
  }

  return httpParams;
}
