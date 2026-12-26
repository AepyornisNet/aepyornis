import { buildHttpParams } from './api-http';

describe('buildHttpParams', () => {
  it('omits undefined, null, and empty strings by default', () => {
    const params = buildHttpParams({
      page: 2,
      per_page: 20,
      q: '',
      active: true,
      missing: undefined,
      empty: null,
    });

    expect(params.get('page')).toBe('2');
    expect(params.get('per_page')).toBe('20');
    expect(params.get('active')).toBe('true');
    expect(params.has('q')).toBe(false);
    expect(params.has('missing')).toBe(false);
    expect(params.has('empty')).toBe(false);
  });

  it('retains empty strings when includeEmptyString is true', () => {
    const params = buildHttpParams({ q: '' }, { includeEmptyString: true });
    expect(params.has('q')).toBe(true);
    expect(params.get('q')).toBe('');
  });
});
