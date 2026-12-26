import { computeVisiblePages } from './pagination';

describe('computeVisiblePages', () => {
  it('returns all pages when total <= maxVisible', () => {
    expect(computeVisiblePages(1, 5)).toEqual([1, 2, 3, 4, 5]);
    expect(computeVisiblePages(3, 7)).toEqual([1, 2, 3, 4, 5, 6, 7]);
  });

  it('adds trailing ellipsis when near start', () => {
    expect(computeVisiblePages(1, 12)).toEqual([1, 2, 3, 4, 5, -1, 12]);
  });

  it('adds both ellipses when in the middle', () => {
    expect(computeVisiblePages(6, 12)).toEqual([1, -1, 4, 5, 6, 7, 8, -1, 12]);
  });

  it('adds leading ellipsis when near end', () => {
    expect(computeVisiblePages(11, 12)).toEqual([1, -1, 8, 9, 10, 11, 12]);
  });
});
