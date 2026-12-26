import { decodePolyline } from './polyline';

describe('decodePolyline', () => {
  it('returns empty array for empty string', () => {
    expect(decodePolyline('')).toEqual([]);
  });

  it('decodes standard Google encoded polyline into [lng, lat] GeoJSON coordinates', () => {
    // Classic Google documentation example:
    // (38.5, -120.2), (40.7, -120.95), (43.252, -126.453)
    const coords = decodePolyline('_p~iF~ps|U_ulLnnqC_mqNvxq`@');
    expect(coords.length).toBe(3);
    expect(coords[0][0]).toBeCloseTo(-120.2, 5);
    expect(coords[0][1]).toBeCloseTo(38.5, 5);
    expect(coords[1][0]).toBeCloseTo(-120.95, 5);
    expect(coords[1][1]).toBeCloseTo(40.7, 5);
    expect(coords[2][0]).toBeCloseTo(-126.453, 5);
    expect(coords[2][1]).toBeCloseTo(43.252, 5);
  });
});
