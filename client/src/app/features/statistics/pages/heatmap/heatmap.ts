import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { faSolidCrosshairs, faSolidGear } from '@ng-icons/font-awesome/solid';
import { NgxMapLibreGLModule } from '@maplibre/ngx-maplibre-gl';
import { _, TranslatePipe } from '@ngx-translate/core';
import {
  ExpressionSpecification,
  GeoJSONSource,
  IControl,
  LngLatBounds,
  Map as MapLibreMap,
  MapMouseEvent,
} from 'maplibre-gl';
import { firstValueFrom } from 'rxjs';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { BaseMapComponent } from '../../../../core/components/base-map/base-map';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { StatisticsApi, WorkoutsApi } from '../../../../core/services/api';
import { HeatmapTrack } from '../../../../core/types/statistics';
import { decodePolyline } from '../../../../core/utils/polyline';
import { HeatmapRouteInspector } from '../../components/heatmap-route-inspector/heatmap-route-inspector';

export type HeatmapColorMode = 'fire' | 'ocean' | 'sport';

type TrackProperties = {
  id: number;
  type: string;
};

const TRACKS_SOURCE_ID = 'heatmap-tracks-source';
const TRACKS_GLOW_LAYER_ID = 'heatmap-tracks-glow';
const TRACKS_CORE_LAYER_ID = 'heatmap-tracks-core';
const TRACKS_HIGHLIGHT_CASING_LAYER_ID = 'heatmap-tracks-highlight-casing';
const TRACKS_HIGHLIGHT_LAYER_ID = 'heatmap-tracks-highlight';
const START_POINTS_SOURCE_ID = 'heatmap-start-points-source';
const START_POINTS_LAYER_ID = 'heatmap-start-points-layer';
const CLICK_HIT_RADIUS_PX = 8;

const SPORT_COLOR_EXPRESSION: ExpressionSpecification = [
  'match',
  ['get', 'type'],
  ['running', 'ultra', 'obstacle'],
  '#fa7a1c',
  ['cycling', 'e_biking', 'indoor_hand_cycling'],
  '#3b82f6',
  ['hiking', 'walking', 'mountaineering', 'expedition', 'snowshoeing'],
  '#10b981',
  [
    'swimming',
    'kayaking',
    'rowing',
    'paddling',
    'canoeing',
    'sailing',
    'stand_up_paddleboarding',
    'surfing',
  ],
  '#06b6d4',
  ['alpine_skiing', 'cross_country_skiing', 'snowboarding', 'winter_sport'],
  '#a855f7',
  '#ec4899',
];

@Component({
  selector: 'app-heatmap',
  imports: [AppIcon, FormsModule, HeatmapRouteInspector, NgxMapLibreGLModule, TranslatePipe],
  templateUrl: './heatmap.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrls: ['./heatmap.scss'],
})
export class Heatmap extends BaseMapComponent {
  private readonly statisticsApi = inject(StatisticsApi);
  private readonly workoutsApi = inject(WorkoutsApi);

  private tracksById = new globalThis.Map<number, HeatmapTrack>();
  private trackFeatures: GeoJSON.Feature<GeoJSON.LineString, TrackProperties>[] = [];
  private startPointFeatures: GeoJSON.Feature<GeoJSON.Point, TrackProperties>[] = [];
  private tracksBounds: LngLatBounds | null = null;
  private interactionsBound = false;
  private loadVersion = 0;

  private settingsButton?: HTMLButtonElement;
  private settingsControl?: IControl;
  private fitBoundsControl?: IControl;

  public readonly loading = signal(true);
  public readonly error = signal<string | null>(null);

  // Filters
  public readonly selectedType = signal<string>('');
  public readonly selectedSubType = signal<string>('');
  public readonly selectedSince = signal<string>('forever');
  public readonly includeIndoor = signal(false);
  public readonly availableTypes = signal<string[]>([]);
  public readonly subTypesByType = signal<Record<string, string[]>>({});
  public readonly availableSubTypes = computed(() => {
    const t = this.selectedType();
    return t ? this.subTypesByType()[t] || [] : [];
  });

  // Display controls
  public readonly colorMode = signal<HeatmapColorMode>('fire');
  public readonly intensity = signal<number>(0.6);
  public readonly showStartPoints = signal<boolean>(false);
  public readonly showSettings = signal<boolean>(false);

  // Summary state & route inspection
  public readonly trackCount = signal<number>(0);
  public readonly inspectedTracks = signal<HeatmapTrack[]>([]);
  public readonly highlightedTrackId = signal<number | null>(null);

  public readonly sportLabel = getSportLabel;
  public readonly colorModes: { value: HeatmapColorMode; label: string }[] = [
    { value: 'fire', label: _('Fire') },
    { value: 'ocean', label: _('Ocean') },
    { value: 'sport', label: _('By Sport') },
  ];
  public readonly sinceOptions = [
    { value: 'forever', label: _('forever') },
    { value: '7 days', label: _('7 days') },
    { value: '15 days', label: _('15 days') },
    { value: '1 month', label: _('1 month') },
    { value: '3 months', label: _('3 months') },
    { value: '6 months', label: _('6 months') },
    { value: '1 year', label: _('1 year') },
    { value: '2 years', label: _('2 years') },
    { value: '5 years', label: _('5 years') },
    { value: '10 years', label: _('10 years') },
  ];

  public formatSubType(subType: string): string {
    if (!subType) {
      return '';
    }
    return subType
      .split('_')
      .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
      .join(' ');
  }

  protected override onDestroy(): void {
    this.map?.off('click', this.onMapClick);
    this.map?.off('mousemove', this.onMapMouseMove);
    if (this.map && this.settingsControl) {
      this.map.removeControl(this.settingsControl);
    }
    if (this.map && this.fitBoundsControl) {
      this.map.removeControl(this.fitBoundsControl);
    }
  }

  public async onMapLoad(map: MapLibreMap): Promise<void> {
    this.onMapLoadBase(map);
    this.addFitBoundsControl();
    this.addSettingsControl();
    this.bindTrackInteractions();
    this.refreshAfterStyleChange();
    await this.loadInitialData();
  }

  public onSportTypeChange(type: string): void {
    this.selectedType.set(type);
    this.selectedSubType.set('');
    void this.loadTracks(true);
  }

  public onFilterChange(): void {
    void this.loadTracks(true);
  }

  public setColorMode(mode: HeatmapColorMode): void {
    this.colorMode.set(mode);
    this.updateTrackPaint();
  }

  public onDisplaySettingsChange(): void {
    this.updateTrackPaint();
    this.updateStartPointsVisibility();
  }

  public fitToTracks(animate = true): void {
    if (!this.map || !this.tracksBounds || this.tracksBounds.isEmpty()) {
      return;
    }
    this.map.fitBounds(this.tracksBounds, {
      padding: { top: 84, right: 60, bottom: 48, left: 48 },
      maxZoom: 15,
      animate,
    });
  }

  public onInspectorClose(): void {
    this.inspectedTracks.set([]);
    this.setHighlightedTrack(null);
  }

  public setHighlightedTrack(trackId: number | null): void {
    this.highlightedTrackId.set(trackId);
    this.updateHighlightFilter();
  }

  protected refreshAfterStyleChange(): void {
    this.scheduleRenderAfterStyleLoad(() => this.renderTracksOnMap());
  }

  private async loadInitialData(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const filterOptionsResponse = await firstValueFrom(
        this.workoutsApi.getWorkoutFilterOptions(),
      );
      if (filterOptionsResponse?.results) {
        this.availableTypes.set(filterOptionsResponse.results.types || []);
        this.subTypesByType.set(filterOptionsResponse.results.sub_types_by_type || {});
      }
      await this.loadTracks(true);
    } catch (err) {
      console.error('Failed to load heatmap data:', err);
      this.error.set(this.translate.instant('Failed to load heatmap data. Please try again.'));
      this.loading.set(false);
    }
  }

  private async loadTracks(fitBounds: boolean): Promise<void> {
    const version = ++this.loadVersion;
    this.loading.set(true);
    this.error.set(null);
    this.onInspectorClose();

    try {
      const type = this.selectedType() || undefined;
      const sub_type = this.selectedSubType() || undefined;
      const since = this.selectedSince() !== 'forever' ? this.selectedSince() : undefined;
      const include_indoor = this.includeIndoor();

      const response = await firstValueFrom(
        this.statisticsApi.getWorkoutTracks({ type, sub_type, since, include_indoor }),
      );
      if (version !== this.loadVersion) {
        return;
      }

      const tracks = response?.results ?? [];
      this.buildTrackDatasets(tracks);
      this.renderTracksOnMap();

      if (fitBounds) {
        this.fitToTracks(false);
      }
    } catch (err) {
      if (version !== this.loadVersion) {
        return;
      }
      console.error('Failed to load heatmap tracks:', err);
      this.error.set(this.translate.instant('Failed to load heatmap data. Please try again.'));
    } finally {
      if (version === this.loadVersion) {
        this.loading.set(false);
      }
    }
  }

  private buildTrackDatasets(tracks: HeatmapTrack[]): void {
    const byId = new globalThis.Map<number, HeatmapTrack>();
    const lineFeatures: GeoJSON.Feature<GeoJSON.LineString, TrackProperties>[] = [];
    const startFeatures: GeoJSON.Feature<GeoJSON.Point, TrackProperties>[] = [];
    const bounds = new LngLatBounds();

    for (const track of tracks) {
      const coordinates = decodePolyline(track.polyline);
      if (coordinates.length < 2) {
        continue;
      }

      byId.set(track.id, track);

      for (const coord of coordinates) {
        bounds.extend(coord);
      }

      const properties: TrackProperties = {
        id: track.id,
        type: track.type,
      };

      lineFeatures.push({
        type: 'Feature',
        geometry: {
          type: 'LineString',
          coordinates,
        },
        properties,
      });

      startFeatures.push({
        type: 'Feature',
        geometry: {
          type: 'Point',
          coordinates: coordinates[0],
        },
        properties,
      });
    }

    this.tracksById = byId;
    this.trackFeatures = lineFeatures;
    this.startPointFeatures = startFeatures;
    this.tracksBounds = bounds.isEmpty() ? null : bounds;
    this.trackCount.set(lineFeatures.length);
  }

  private renderTracksOnMap(): void {
    if (!this.map) {
      return;
    }

    this.upsertTracksSource();
    this.upsertStartPointsSource();
    this.upsertLayers();
    this.updateTrackPaint();
    this.updateHighlightFilter();
    this.updateStartPointsVisibility();
  }

  private upsertTracksSource(): void {
    if (!this.map) {
      return;
    }

    const data: GeoJSON.FeatureCollection<GeoJSON.LineString, TrackProperties> = {
      type: 'FeatureCollection',
      features: this.trackFeatures,
    };

    const existing = this.map.getSource(TRACKS_SOURCE_ID) as GeoJSONSource | undefined;
    if (existing) {
      existing.setData(data);
      return;
    }

    this.map.addSource(TRACKS_SOURCE_ID, {
      type: 'geojson',
      data,
    });
  }

  private upsertStartPointsSource(): void {
    if (!this.map) {
      return;
    }

    const data: GeoJSON.FeatureCollection<GeoJSON.Point, TrackProperties> = {
      type: 'FeatureCollection',
      features: this.startPointFeatures,
    };

    const existing = this.map.getSource(START_POINTS_SOURCE_ID) as GeoJSONSource | undefined;
    if (existing) {
      existing.setData(data);
      return;
    }

    this.map.addSource(START_POINTS_SOURCE_ID, {
      type: 'geojson',
      data,
    });
  }

  private upsertLayers(): void {
    if (!this.map) {
      return;
    }

    if (!this.map.getLayer(TRACKS_GLOW_LAYER_ID)) {
      this.map.addLayer({
        id: TRACKS_GLOW_LAYER_ID,
        type: 'line',
        source: TRACKS_SOURCE_ID,
        layout: {
          'line-cap': 'round',
          'line-join': 'round',
        },
        paint: {
          'line-width': ['interpolate', ['linear'], ['zoom'], 3, 2.5, 10, 5.5, 15, 9, 18, 12],
          'line-blur': ['interpolate', ['linear'], ['zoom'], 3, 1.5, 12, 3, 17, 4],
          'line-color': '#fa7a1c',
          'line-opacity': 0.18,
        },
      });
    }

    if (!this.map.getLayer(TRACKS_CORE_LAYER_ID)) {
      this.map.addLayer({
        id: TRACKS_CORE_LAYER_ID,
        type: 'line',
        source: TRACKS_SOURCE_ID,
        layout: {
          'line-cap': 'round',
          'line-join': 'round',
        },
        paint: {
          'line-width': ['interpolate', ['linear'], ['zoom'], 3, 1.1, 10, 1.8, 15, 2.8, 18, 4],
          'line-color': '#fb923c',
          'line-opacity': 0.45,
        },
      });
    }

    if (!this.map.getLayer(START_POINTS_LAYER_ID)) {
      this.map.addLayer({
        id: START_POINTS_LAYER_ID,
        type: 'circle',
        source: START_POINTS_SOURCE_ID,
        layout: {
          visibility: 'none',
        },
        paint: {
          'circle-radius': ['interpolate', ['linear'], ['zoom'], 4, 2.5, 12, 4, 16, 5.5],
          'circle-color': '#fa7a1c',
          'circle-stroke-width': 1.25,
          'circle-stroke-color': '#ffffff',
          'circle-opacity': 0.85,
        },
      });
    }

    if (!this.map.getLayer(TRACKS_HIGHLIGHT_CASING_LAYER_ID)) {
      this.map.addLayer({
        id: TRACKS_HIGHLIGHT_CASING_LAYER_ID,
        type: 'line',
        source: TRACKS_SOURCE_ID,
        filter: ['==', ['get', 'id'], -1],
        layout: {
          'line-cap': 'round',
          'line-join': 'round',
        },
        paint: {
          'line-width': ['interpolate', ['linear'], ['zoom'], 4, 5.5, 14, 8],
          'line-color': 'rgba(15, 23, 42, 0.8)',
          'line-opacity': 0.9,
        },
      });
    }

    if (!this.map.getLayer(TRACKS_HIGHLIGHT_LAYER_ID)) {
      this.map.addLayer({
        id: TRACKS_HIGHLIGHT_LAYER_ID,
        type: 'line',
        source: TRACKS_SOURCE_ID,
        filter: ['==', ['get', 'id'], -1],
        layout: {
          'line-cap': 'round',
          'line-join': 'round',
        },
        paint: {
          'line-width': ['interpolate', ['linear'], ['zoom'], 4, 2.8, 14, 4.2],
          'line-color': '#ffffff',
          'line-opacity': 1,
        },
      });
    }
  }

  private isDarkBasemap(): boolean {
    if (this.baseLayer() === 'aerial') {
      return true;
    }
    return document.documentElement.getAttribute('data-bs-theme') === 'dark';
  }

  private updateTrackPaint(): void {
    if (!this.map || !this.map.getLayer(TRACKS_CORE_LAYER_ID)) {
      return;
    }

    const dark = this.isDarkBasemap();
    const mode = this.colorMode();
    const intensity = Math.max(0.2, Math.min(1, this.intensity()));

    const glowOpacity = dark ? 0.08 + intensity * 0.2 : 0.06 + intensity * 0.16;
    const coreOpacity = dark ? 0.22 + intensity * 0.52 : 0.28 + intensity * 0.52;

    let glowColor: string | ExpressionSpecification;
    let coreColor: string | ExpressionSpecification;
    let startPointColor: string | ExpressionSpecification;

    if (mode === 'sport') {
      glowColor = SPORT_COLOR_EXPRESSION;
      coreColor = SPORT_COLOR_EXPRESSION;
      startPointColor = SPORT_COLOR_EXPRESSION;
    } else if (mode === 'ocean') {
      glowColor = dark ? '#0ea5e9' : '#0284c7';
      coreColor = dark ? '#67e8f9' : '#0369a1';
      startPointColor = dark ? '#38bdf8' : '#0284c7';
    } else {
      // Fire (default Aepyornis signature palette)
      glowColor = dark ? '#f97316' : '#ea580c';
      coreColor = dark ? '#fdba74' : '#c2410c';
      startPointColor = '#fa7a1c';
    }

    this.map.setPaintProperty(TRACKS_GLOW_LAYER_ID, 'line-color', glowColor);
    this.map.setPaintProperty(TRACKS_GLOW_LAYER_ID, 'line-opacity', glowOpacity);

    this.map.setPaintProperty(TRACKS_CORE_LAYER_ID, 'line-color', coreColor);
    this.map.setPaintProperty(TRACKS_CORE_LAYER_ID, 'line-opacity', coreOpacity);

    if (this.map.getLayer(START_POINTS_LAYER_ID)) {
      this.map.setPaintProperty(START_POINTS_LAYER_ID, 'circle-color', startPointColor);
      this.map.setPaintProperty(
        START_POINTS_LAYER_ID,
        'circle-stroke-color',
        dark ? '#0b0f19' : '#ffffff',
      );
    }

    if (this.map.getLayer(TRACKS_HIGHLIGHT_LAYER_ID)) {
      this.map.setPaintProperty(
        TRACKS_HIGHLIGHT_CASING_LAYER_ID,
        'line-color',
        dark ? 'rgba(15, 23, 42, 0.85)' : 'rgba(255, 255, 255, 0.92)',
      );
      this.map.setPaintProperty(
        TRACKS_HIGHLIGHT_LAYER_ID,
        'line-color',
        dark ? '#ffffff' : '#0f172a',
      );
    }
  }

  private updateHighlightFilter(): void {
    if (!this.map) {
      return;
    }

    const id = this.highlightedTrackId() ?? -1;
    const filter: ExpressionSpecification = ['==', ['get', 'id'], id];
    if (this.map.getLayer(TRACKS_HIGHLIGHT_CASING_LAYER_ID)) {
      this.map.setFilter(TRACKS_HIGHLIGHT_CASING_LAYER_ID, filter);
    }
    if (this.map.getLayer(TRACKS_HIGHLIGHT_LAYER_ID)) {
      this.map.setFilter(TRACKS_HIGHLIGHT_LAYER_ID, filter);
    }
  }

  private updateStartPointsVisibility(): void {
    if (!this.map || !this.map.getLayer(START_POINTS_LAYER_ID)) {
      return;
    }

    this.map.setLayoutProperty(
      START_POINTS_LAYER_ID,
      'visibility',
      this.showStartPoints() ? 'visible' : 'none',
    );
  }

  private bindTrackInteractions(): void {
    if (!this.map || this.interactionsBound) {
      return;
    }
    this.interactionsBound = true;

    this.map.on('click', this.onMapClick);
    this.map.on('mousemove', this.onMapMouseMove);
  }

  private readonly onMapClick = (event: MapMouseEvent): void => {
    if (!this.map) {
      return;
    }

    const hitLayers = [TRACKS_CORE_LAYER_ID, TRACKS_GLOW_LAYER_ID].filter((id) =>
      Boolean(this.map?.getLayer(id)),
    );
    if (hitLayers.length === 0) {
      return;
    }

    const { x, y } = event.point;
    const features = this.map.queryRenderedFeatures(
      [
        [x - CLICK_HIT_RADIUS_PX, y - CLICK_HIT_RADIUS_PX],
        [x + CLICK_HIT_RADIUS_PX, y + CLICK_HIT_RADIUS_PX],
      ],
      { layers: hitLayers },
    );

    if (features.length === 0) {
      this.onInspectorClose();
      return;
    }

    const seenIds = new Set<number>();
    const matched: HeatmapTrack[] = [];
    for (const feature of features) {
      const id = Number(feature.properties?.['id']);
      if (!Number.isFinite(id) || seenIds.has(id)) {
        continue;
      }
      seenIds.add(id);
      const track = this.tracksById.get(id);
      if (track) {
        matched.push(track);
      }
    }

    matched.sort((a, b) => new Date(b.date).getTime() - new Date(a.date).getTime());
    this.inspectedTracks.set(matched);
    this.setHighlightedTrack(matched.length === 1 ? matched[0].id : null);
  };

  private readonly onMapMouseMove = (event: MapMouseEvent): void => {
    if (!this.map) {
      return;
    }

    const hitLayers = [TRACKS_CORE_LAYER_ID, TRACKS_GLOW_LAYER_ID].filter((id) =>
      Boolean(this.map?.getLayer(id)),
    );
    if (hitLayers.length === 0) {
      return;
    }

    const { x, y } = event.point;
    const features = this.map.queryRenderedFeatures(
      [
        [x - 4, y - 4],
        [x + 4, y + 4],
      ],
      { layers: hitLayers },
    );
    this.map.getCanvas().style.cursor = features.length > 0 ? 'pointer' : '';
  };

  private addFitBoundsControl(): void {
    if (!this.map) {
      return;
    }

    const container = document.createElement('div');
    container.className = 'maplibregl-ctrl maplibregl-ctrl-group wt-map-control';

    const button = this.createControlButton(faSolidCrosshairs, _('Fit to tracks'), () =>
      this.fitToTracks(true),
    );
    container.append(button);

    this.fitBoundsControl = {
      onAdd: (): HTMLElement => container,
      onRemove: (): void => {
        container.remove();
      },
      getDefaultPosition: () => 'top-right' as const,
    };

    this.map.addControl(this.fitBoundsControl, 'top-right');
  }

  private addSettingsControl(): void {
    if (!this.map) {
      return;
    }

    const container = document.createElement('div');
    container.className = 'maplibregl-ctrl maplibregl-ctrl-group wt-map-control';

    const settingsButton = this.createControlButton(faSolidGear, _('Display settings'), () => {
      this.showSettings.set(!this.showSettings());
      this.updateSettingsControlState();
    });
    this.settingsButton = settingsButton;
    container.append(settingsButton);

    this.settingsControl = {
      onAdd: (): HTMLElement => container,
      onRemove: (): void => {
        container.remove();
      },
      getDefaultPosition: () => 'top-right' as const,
    };

    this.map.addControl(this.settingsControl, 'top-right');
    this.updateSettingsControlState();
  }

  private updateSettingsControlState(): void {
    if (!this.settingsButton) {
      return;
    }
    const active = this.showSettings();
    this.settingsButton.classList.toggle('is-active', active);
    this.settingsButton.setAttribute('aria-pressed', String(active));
  }
}
