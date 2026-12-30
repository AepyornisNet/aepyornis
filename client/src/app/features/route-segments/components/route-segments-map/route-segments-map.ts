import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Router } from '@angular/router';
import { NgxMapLibreGLModule } from '@maplibre/ngx-maplibre-gl';
import { TranslatePipe } from '@ngx-translate/core';
import { GeoJSONSource, LngLatBounds, Map, MapLayerMouseEvent, Popup } from 'maplibre-gl';
import { catchError, debounceTime, of, Subject, switchMap, tap } from 'rxjs';
import { BaseMapComponent } from '../../../../core/components/base-map/base-map';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatElevationPipe } from '../../../../core/pipes/format-elevation.pipe';
import { Api } from '../../../../core/services/api';
import {
  RouteSegmentFilterParams,
  RouteSegmentGeoJSON,
  RouteSegmentGeoJSONFeature,
  RouteSegmentMapFeatureProperties,
} from '../../../../core/types/route-segment';
import { getSportLabel } from '../../../../core/i18n/sport-labels';

const POINTS_SOURCE_ID = 'route-segments-points';
const LINES_SOURCE_ID = 'route-segments-lines';
const CLUSTERS_LAYER_ID = 'route-segments-clusters';
const CLUSTER_COUNT_LAYER_ID = 'route-segments-cluster-count';
const UNCLUSTERED_LAYER_ID = 'route-segments-unclustered-point';
const LINES_CASING_LAYER_ID = 'route-segments-lines-casing';
const LINES_LAYER_ID = 'route-segments-lines';

const EMPTY_FEATURE_COLLECTION: RouteSegmentGeoJSON = {
  type: 'FeatureCollection',
  features: [],
};

@Component({
  selector: 'app-route-segments-map',
  imports: [NgxMapLibreGLModule, TranslatePipe],
  templateUrl: './route-segments-map.html',
  styleUrl: './route-segments-map.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RouteSegmentsMap extends BaseMapComponent {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly formatDistancePipe = inject(FormatDistancePipe);
  private readonly formatElevationPipe = inject(FormatElevationPipe);

  public readonly filters = input<RouteSegmentFilterParams>({});
  public readonly height = input<string>('540px');

  public readonly loading = signal(false);
  public readonly error = signal<string | null>(null);
  public readonly visibleCount = signal(0);
  public readonly zoomLevel = signal(3);

  private readonly refreshTrigger$ = new Subject<void>();
  private latestPointsData: RouteSegmentGeoJSON = EMPTY_FEATURE_COLLECTION;
  private latestLinesData: RouteSegmentGeoJSON = EMPTY_FEATURE_COLLECTION;
  private interactionsBound = false;
  private hasInitialFit = false;
  private activePopup?: Popup;

  public constructor() {
    super();

    this.refreshTrigger$
      .pipe(
        debounceTime(300),
        tap(() => {
          this.loading.set(true);
          this.error.set(null);
        }),
        switchMap(() => {
          if (!this.map) {
            return of(null);
          }
          const bounds = this.map.getBounds();
          const zoom = this.map.getZoom();
          this.zoomLevel.set(Math.round(zoom * 10) / 10);

          return this.api
            .getRouteSegmentsMap({
              ...this.filters(),
              min_lat: bounds.getSouth(),
              min_lng: bounds.getWest(),
              max_lat: bounds.getNorth(),
              max_lng: bounds.getEast(),
              zoom,
            })
            .pipe(
              catchError((err) => {
                this.error.set(err?.error?.errors?.[0] || 'Failed to load route segments map');
                return of(null);
              }),
            );
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((res) => {
        this.loading.set(false);
        if (!res?.results) {
          return;
        }
        this.applyFeatureCollection(res.results);
      });

    effect(() => {
      // Re-run whenever filters signal changes
      this.filters();
      if (this.map) {
        this.refreshTrigger$.next();
      }
    });

    effect(() => {
      // Resize MapLibre canvas when container height changes (e.g. split <-> map mode)
      this.height();
      if (this.map) {
        setTimeout(() => this.map?.resize(), 0);
      }
    });
  }

  public onMapLoad(map: Map): void {
    this.onMapLoadBase(map);
    this.ensureSourcesAndLayers();
    this.bindMapInteractions();
    this.refreshTrigger$.next();
  }

  protected override refreshAfterStyleChange(): void {
    if (!this.map) {
      return;
    }
    this.ensureSourcesAndLayers();
    this.syncSourcesData();
  }

  protected override onDestroy(): void {
    this.activePopup?.remove();
    if (this.map) {
      this.map.off('moveend', this.onViewportChanged);
      this.map.off('zoomend', this.onViewportChanged);
    }
  }

  private readonly onViewportChanged = (): void => {
    this.refreshTrigger$.next();
  };

  private bindMapInteractions(): void {
    if (!this.map || this.interactionsBound) {
      return;
    }
    this.interactionsBound = true;

    this.map.on('moveend', this.onViewportChanged);
    this.map.on('zoomend', this.onViewportChanged);

    this.map.on('click', CLUSTERS_LAYER_ID, (e: MapLayerMouseEvent) => {
      if (!this.map) {
        return;
      }
      const features = this.map.queryRenderedFeatures(e.point, {
        layers: [CLUSTERS_LAYER_ID],
      });
      const cluster = features[0];
      const clusterId = cluster?.properties?.['cluster_id'];
      if (clusterId === undefined) {
        return;
      }
      const source = this.map.getSource(POINTS_SOURCE_ID) as GeoJSONSource | undefined;
      if (!source || cluster.geometry.type !== 'Point') {
        return;
      }
      const coords = cluster.geometry.coordinates as [number, number];
      source.getClusterExpansionZoom(Number(clusterId)).then((zoom) => {
        this.map?.easeTo({
          center: coords,
          zoom: Math.max(zoom, 10.5),
        });
      });
    });

    this.map.on('click', UNCLUSTERED_LAYER_ID, (e: MapLayerMouseEvent) => {
      const feature = e.features?.[0];
      if (!feature || feature.geometry.type !== 'Point') {
        return;
      }
      const props = feature.properties as unknown as RouteSegmentMapFeatureProperties;
      const coords = feature.geometry.coordinates as [number, number];
      this.openSegmentPopup(coords, props);
    });

    this.map.on('click', LINES_LAYER_ID, (e: MapLayerMouseEvent) => {
      const feature = e.features?.[0];
      if (!feature) {
        return;
      }
      const props = feature.properties as unknown as RouteSegmentMapFeatureProperties;
      this.openSegmentPopup([e.lngLat.lng, e.lngLat.lat], props);
    });

    for (const layerId of [CLUSTERS_LAYER_ID, UNCLUSTERED_LAYER_ID, LINES_LAYER_ID]) {
      this.map.on('mouseenter', layerId, () => {
        if (this.map) {
          this.map.getCanvas().style.cursor = 'pointer';
        }
      });
      this.map.on('mouseleave', layerId, () => {
        if (this.map) {
          this.map.getCanvas().style.cursor = '';
        }
      });
    }
  }

  private ensureSourcesAndLayers(): void {
    if (!this.map) {
      return;
    }

    if (!this.map.getSource(POINTS_SOURCE_ID)) {
      this.map.addSource(POINTS_SOURCE_ID, {
        type: 'geojson',
        data: this.latestPointsData as unknown as GeoJSON.FeatureCollection,
        cluster: true,
        clusterMaxZoom: 9,
        clusterRadius: 48,
      });
    }

    if (!this.map.getSource(LINES_SOURCE_ID)) {
      this.map.addSource(LINES_SOURCE_ID, {
        type: 'geojson',
        data: this.latestLinesData as unknown as GeoJSON.FeatureCollection,
      });
    }

    if (!this.map.getLayer(CLUSTERS_LAYER_ID)) {
      this.map.addLayer({
        id: CLUSTERS_LAYER_ID,
        type: 'circle',
        source: POINTS_SOURCE_ID,
        filter: ['has', 'point_count'],
        paint: {
          'circle-color': ['step', ['get', 'point_count'], '#3b82f6', 15, '#f59e0b', 50, '#ef4444'],
          'circle-radius': ['step', ['get', 'point_count'], 18, 15, 24, 50, 30],
          'circle-stroke-width': 2,
          'circle-stroke-color': '#ffffff',
        },
      });
    }

    if (!this.map.getLayer(CLUSTER_COUNT_LAYER_ID)) {
      this.map.addLayer({
        id: CLUSTER_COUNT_LAYER_ID,
        type: 'symbol',
        source: POINTS_SOURCE_ID,
        filter: ['has', 'point_count'],
        layout: {
          'text-field': ['get', 'point_count_abbreviated'],
          'text-size': 12,
        },
        paint: {
          'text-color': '#ffffff',
        },
      });
    }

    if (!this.map.getLayer(UNCLUSTERED_LAYER_ID)) {
      this.map.addLayer({
        id: UNCLUSTERED_LAYER_ID,
        type: 'circle',
        source: POINTS_SOURCE_ID,
        filter: ['!', ['has', 'point_count']],
        paint: {
          'circle-color': [
            'match',
            ['get', 'difficulty'],
            'easy',
            '#10b981',
            'moderate',
            '#f59e0b',
            'difficult',
            '#ef4444',
            '#3b82f6',
          ],
          'circle-radius': 7,
          'circle-stroke-width': 2,
          'circle-stroke-color': '#ffffff',
        },
      });
    }

    if (!this.map.getLayer(LINES_CASING_LAYER_ID)) {
      this.map.addLayer({
        id: LINES_CASING_LAYER_ID,
        type: 'line',
        source: LINES_SOURCE_ID,
        layout: {
          'line-join': 'round',
          'line-cap': 'round',
        },
        paint: {
          'line-color': '#ffffff',
          'line-width': 6,
          'line-opacity': 0.85,
        },
      });
    }

    if (!this.map.getLayer(LINES_LAYER_ID)) {
      this.map.addLayer({
        id: LINES_LAYER_ID,
        type: 'line',
        source: LINES_SOURCE_ID,
        layout: {
          'line-join': 'round',
          'line-cap': 'round',
        },
        paint: {
          'line-color': [
            'match',
            ['get', 'difficulty'],
            'easy',
            '#10b981',
            'moderate',
            '#f59e0b',
            'difficult',
            '#ef4444',
            '#3b82f6',
          ],
          'line-width': 3.5,
          'line-opacity': 0.92,
        },
      });
    }
  }

  private applyFeatureCollection(fc: RouteSegmentGeoJSON): void {
    const pointFeatures: RouteSegmentGeoJSONFeature[] = [];
    const lineFeatures: RouteSegmentGeoJSONFeature[] = [];

    for (const feature of fc.features || []) {
      if (feature.geometry.type === 'Point') {
        pointFeatures.push(feature);
      } else if (feature.geometry.type === 'LineString') {
        lineFeatures.push(feature);
      }
    }

    this.latestPointsData = { type: 'FeatureCollection', features: pointFeatures };
    this.latestLinesData = { type: 'FeatureCollection', features: lineFeatures };
    this.visibleCount.set((fc.features || []).length);

    this.syncSourcesData();

    if (!this.hasInitialFit && this.map && fc.features && fc.features.length > 0) {
      this.hasInitialFit = true;
      const bounds = new LngLatBounds();
      for (const f of fc.features) {
        if (f.geometry.type === 'Point') {
          bounds.extend(f.geometry.coordinates);
        } else if (f.geometry.type === 'LineString') {
          for (const pt of f.geometry.coordinates) {
            bounds.extend(pt);
          }
        }
      }
      if (!bounds.isEmpty()) {
        this.map.fitBounds(bounds, { padding: 48, maxZoom: 13, duration: 500 });
      }
    }
  }

  private syncSourcesData(): void {
    if (!this.map) {
      return;
    }
    const pointsSource = this.map.getSource(POINTS_SOURCE_ID) as GeoJSONSource | undefined;
    pointsSource?.setData(this.latestPointsData as unknown as GeoJSON.FeatureCollection);

    const linesSource = this.map.getSource(LINES_SOURCE_ID) as GeoJSONSource | undefined;
    linesSource?.setData(this.latestLinesData as unknown as GeoJSON.FeatureCollection);
  }

  private openSegmentPopup(
    coords: [number, number],
    props: RouteSegmentMapFeatureProperties,
  ): void {
    if (!this.map) {
      return;
    }
    this.activePopup?.remove();

    const container = document.createElement('div');
    container.className = 'route-segment-popup';

    const titleLink = document.createElement('a');
    titleLink.href = `/route-segments/${props.id}`;
    titleLink.className = 'fw-semibold text-decoration-none d-block mb-1 pe-4';
    titleLink.textContent = props.name || `#${props.id}`;
    titleLink.addEventListener('click', (ev) => {
      ev.preventDefault();
      this.router.navigate(['/route-segments', props.id]);
    });
    container.appendChild(titleLink);

    if (props.address_string) {
      const addr = document.createElement('div');
      addr.className = 'small text-body-secondary mb-1';
      addr.textContent = props.address_string;
      container.appendChild(addr);
    }

    const meta = document.createElement('div');
    meta.className = 'small d-flex flex-wrap gap-2';
    const dist = this.formatDistancePipe.transform(Number(props.total_distance) || 0);
    const up = this.formatElevationPipe.transform(Number(props.total_up) || 0);
    const parts = [dist, `+${up}`];
    if (props.category) {
      parts.push(this.translate.instant(getSportLabel(props.category)));
    }
    if (props.difficulty) {
      parts.push(String(props.difficulty));
    }
    meta.textContent = parts.join(' • ');
    container.appendChild(meta);

    this.activePopup = new Popup({ closeButton: true, maxWidth: '280px' })
      .setLngLat(coords)
      .setDOMContent(container)
      .addTo(this.map);
  }
}
