import { HttpErrorResponse } from '@angular/common/http';

export type ApiErrorOptions = {
  codeMapper?: (code: string) => string | null;
};

/**
 * Extracts a human-readable error message from an Angular HttpErrorResponse or Error.
 * Returns `null` when no meaningful message can be extracted.
 */
export function extractApiError(err: unknown, options?: ApiErrorOptions): string | null {
  if (err instanceof HttpErrorResponse) {
    const apiErrorCodes = err.error?.error_codes;
    if (options?.codeMapper && Array.isArray(apiErrorCodes) && apiErrorCodes.length > 0) {
      const mapped = options.codeMapper(apiErrorCodes[0]);
      if (mapped) {
        return mapped;
      }
    }

    const apiErrors = err.error?.errors;
    if (Array.isArray(apiErrors) && apiErrors.length > 0 && typeof apiErrors[0] === 'string') {
      return apiErrors[0];
    }

    if (typeof err.error === 'string' && err.error.trim().length > 0) {
      return err.error.trim();
    }

    if (typeof err.message === 'string' && err.message.trim().length > 0) {
      return err.message.trim();
    }

    return null;
  }

  if (err instanceof Error && err.message.trim().length > 0) {
    return err.message.trim();
  }

  if (typeof err === 'object' && err !== null) {
    const maybeErr = err as { error?: { errors?: unknown[] }; message?: unknown };
    if (
      Array.isArray(maybeErr.error?.errors) &&
      maybeErr.error.errors.length > 0 &&
      typeof maybeErr.error.errors[0] === 'string'
    ) {
      return maybeErr.error.errors[0];
    }
    if (typeof maybeErr.message === 'string' && maybeErr.message.trim().length > 0) {
      return maybeErr.message.trim();
    }
  }

  return null;
}

/**
 * Extracts a human-readable error message, falling back to `fallback` if unavailable.
 */
export function extractApiErrorMessage(
  err: unknown,
  fallback: string,
  options?: ApiErrorOptions,
): string {
  return extractApiError(err, options) || fallback;
}
