import {
  convertDistance,
  convertElevation,
  formatCadence,
  formatCompactDuration,
  formatDate,
  formatDistance,
  formatDuration,
  formatElevation,
  formatSlope,
  formatSpeed,
  formatWeight,
  getCadenceUnit,
} from './formatters';

describe('formatters', () => {
  describe('formatDate', () => {
    it('returns empty string for nullish values', () => {
      expect(formatDate(null)).toBe('');
      expect(formatDate(undefined)).toBe('');
      expect(formatDate('')).toBe('');
    });

    it('formats valid dates', () => {
      const result = formatDate('2026-06-15T10:00:00Z');
      expect(result.length).toBeGreaterThan(0);
    });
  });

  describe('distance formatting', () => {
    it('converts and formats kilometers and miles', () => {
      expect(convertDistance(10000, 'km')).toBe(10);
      expect(formatDistance(10000, 'km')).toBe('10.00 km');
      expect(formatDistance(1609.344, 'mi')).toBe('1.00 mi');
    });

    it('handles missing values', () => {
      expect(convertDistance(null)).toBeNull();
      expect(formatDistance(undefined)).toBe('—');
    });
  });

  describe('elevation formatting', () => {
    it('formats meters and feet', () => {
      expect(convertElevation(100, 'm')).toBe(100);
      expect(formatElevation(100, 'm')).toBe('100 m');
      expect(formatElevation(100, 'ft')).toBe('328 ft');
      expect(formatElevation(null, 'm', '—')).toBe('—');
    });
  });

  describe('duration formatting', () => {
    it('formats HH:MM:SS and MM:SS', () => {
      expect(formatDuration(0)).toBe('0:00');
      expect(formatDuration(125)).toBe('2:05');
      expect(formatDuration(3661)).toBe('1:01:01');
    });

    it('formats compact durations', () => {
      expect(formatCompactDuration(3660)).toBe('1h 1m');
      expect(formatCompactDuration(900)).toBe('15m');
      expect(formatCompactDuration(45, { showSecondsWhenShort: true })).toBe('45s');
      expect(formatCompactDuration(undefined)).toBe('—');
    });
  });

  describe('speed & pace formatting', () => {
    it('formats speed in km/h and mph', () => {
      expect(formatSpeed(10, 'km/h', 'cycling')).toBe('36.00 km/h');
      expect(formatSpeed(10, 'mph', 'cycling')).toBe('22.37 mph');
      expect(formatSpeed(null)).toBe('-');
    });

    it('formats pace for running and carries 60 seconds cleanly', () => {
      expect(formatSpeed(1000 / 300, 'km/h', 'running')).toBe('5:00 /km');
      expect(formatSpeed(1000 / 299.9, 'km/h', 'running')).toBe('5:00 /km');
    });
  });

  describe('weight & slope formatting', () => {
    it('formats weight and slope', () => {
      expect(formatWeight(72.34)).toBe('72.3');
      expect(formatWeight(null)).toBe('—');
      expect(formatSlope(0.075)).toBe('7.5%');
      expect(formatSlope(undefined)).toBe('—');
    });
  });

  describe('cadence formatting', () => {
    it('uses rpm for cycling sports and spm for running and others', () => {
      expect(getCadenceUnit('cycling')).toBe('rpm');
      expect(getCadenceUnit('e_biking')).toBe('rpm');
      expect(getCadenceUnit('running')).toBe('spm');
      expect(getCadenceUnit('walking')).toBe('spm');
      expect(getCadenceUnit(undefined)).toBe('spm');
    });

    it('formats cadence values with appropriate units', () => {
      expect(formatCadence(90.4, 'cycling')).toBe('90 rpm');
      expect(formatCadence(178.6, 'running')).toBe('179 spm');
      expect(formatCadence(null, 'running')).toBe('-');
      expect(formatCadence(undefined, 'cycling', '—')).toBe('—');
    });
  });
});
