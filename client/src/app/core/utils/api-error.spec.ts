import { HttpErrorResponse } from '@angular/common/http';
import { extractApiError, extractApiErrorMessage } from './api-error';

describe('api-error', () => {
  it('maps error_codes when codeMapper returns a match', () => {
    const err = new HttpErrorResponse({
      status: 409,
      error: { error_codes: ['workout_already_exists'], errors: ['Raw message'] },
    });

    const msg = extractApiError(err, {
      codeMapper: (code) => (code === 'workout_already_exists' ? 'Duplicate workout' : null),
    });
    expect(msg).toBe('Duplicate workout');
  });

  it('falls back to error.errors[0] from HttpErrorResponse', () => {
    const err = new HttpErrorResponse({
      status: 400,
      error: { errors: ['Validation failed'] },
    });

    expect(extractApiError(err)).toBe('Validation failed');
  });

  it('extracts string error body and generic Error message', () => {
    const httpErr = new HttpErrorResponse({ status: 500, error: 'Server exploded' });
    expect(extractApiError(httpErr)).toBe('Server exploded');
    expect(extractApiError(new Error('Boom'))).toBe('Boom');
  });

  it('returns fallback via extractApiErrorMessage when error has no text', () => {
    expect(extractApiErrorMessage(null, 'Fallback message')).toBe('Fallback message');
  });
});
