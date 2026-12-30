import { ChangeDetectionStrategy, Component, computed, effect, input, model } from '@angular/core';
import { RouterLink } from '@angular/router';
import { NgxMapLibreGLModule } from '@maplibre/ngx-maplibre-gl';
import { TranslatePipe } from '@ngx-translate/core';
import { GeoJSONSource, Map as MapLibreMap } from 'maplibre-gl';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { BaseMapComponent } from '../../../../core/components/base-map/base-map';
import { getMetricDef } from '../../../../core/config/metrics';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { getAverageSpeedLabel } from '../../../../core/i18n/statistics-labels';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { FormatElevationPipe } from '../../../../core/pipes/format-elevation.pipe';
import { FormatSpeedPipe } from '../../../../core/pipes/format-speed.pipe';
import { FormatTimePipe } from '../../../../core/pipes/format-time.pipe';
import { WorkoutPreview } from '../../../../core/types/workout';

const ROUTE_SOURCE_ID = 'preview-route-source';
const ROUTE_CASING_LAYER_ID = 'preview-route-casing';
const ROUTE_LINE_LAYER_ID = 'preview-route-line';
const MARKERS_SOURCE_ID = 'preview-markers-source';
const MARKERS_LAYER_ID = 'preview-markers-layer';

@Component({
  selector: 'app-workout-route-preview',
  imports: [
    AppIcon,
    FormatDatePipe,
    FormatDistancePipe,
    FormatDurationPipe,
    FormatElevationPipe,
    FormatSpeedPipe,
    FormatTimePipe,
    NgxMapLibreGLModule,
    RouterLink,
    TranslatePipe,
  ],
  templateUrl: './workout-route-preview.html',
  styleUrl: './workout-route-preview.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutRoutePreviewComponent extends BaseMapComponent {
  public readonly previews = input<WorkoutPreview[]>([]);
  public readonly loading = input<boolean>(false);
  public readonly error = input<string | null>(null);
  public readonly selectedIndex = model<number>(0);

  public readonly activePreview = computed<WorkoutPreview | null>(() => {
    const list = this.previews();
    if (list.length === 0) {
      return null;
    }
    const idx = this.selectedIndex();
    if (idx >= 0 && idx < list.length) {
      return list[idx];
    }
    return list[0];
  });

  public readonly sportLabel = getSportLabel;
  public readonly averageSpeedLabel = getAverageSpeedLabel;
  public readonly getMetricDef = getMetricDef;

  public cadenceUnit(workoutType: string | undefined): string {
    return workoutType === 'cycling' || workoutType === 'e_biking' || workoutType === 'grinding'
      ? 'rpm'
      : 'spm';
  }

  public hasSecondaryStats(preview: WorkoutPreview): boolean {
    return Boolean(
      preview.total_down > 0 ||
      (preview.max_elevation &&
        preview.min_elevation !== undefined &&
        preview.max_elevation > preview.min_elevation) ||
      preview.max_speed ||
      preview.max_heart_rate ||
      preview.max_power ||
      preview.pause_duration,
    );
  }

  public constructor() {
    super();
    effect(() => {
      const preview = this.activePreview();
      if (!this.map || !preview?.has_gps) {
        return;
      }
      this.scheduleRenderAfterStyleLoad(() => this.renderRoute(preview));
    });
  }

  public onMapLoad(map: MapLibreMap): void {
    this.onMapLoadBase(map);
    const preview = this.activePreview();
    if (preview?.has_gps) {
      this.scheduleRenderAfterStyleLoad(() => this.renderRoute(preview));
    }
  }

  public selectPreview(index: number): void {
    this.selectedIndex.set(index);
  }

  protected override refreshAfterStyleChange(): void {
    const preview = this.activePreview();
    if (preview?.has_gps) {
      this.scheduleRenderAfterStyleLoad(() => this.renderRoute(preview));
    }
  }

  private renderRoute(preview: WorkoutPreview): void {
    if (!this.map || !preview.coordinates || preview.coordinates.length === 0) {
      return;
    }

    const coords = preview.coordinates;
    const routeData: GeoJSON.Feature<GeoJSON.LineString> = {
      type: 'Feature',
      geometry: {
        type: 'LineString',
        coordinates: coords,
      },
      properties: {},
    };

    const existingRouteSource = this.map.getSource(ROUTE_SOURCE_ID) as GeoJSONSource | undefined;
    if (existingRouteSource) {
      existingRouteSource.setData(routeData);
    } else {
      this.map.addSource(ROUTE_SOURCE_ID, {
        type: 'geojson',
        data: routeData,
      });

      this.map.addLayer({
        id: ROUTE_CASING_LAYER_ID,
        type: 'line',
        source: ROUTE_SOURCE_ID,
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

      this.map.addLayer({
        id: ROUTE_LINE_LAYER_ID,
        type: 'line',
        source: ROUTE_SOURCE_ID,
        layout: {
          'line-join': 'round',
          'line-cap': 'round',
        },
        paint: {
          'line-color': '#fa7a1c',
          'line-width': 3.5,
        },
      });
    }

    const markersFeatures: GeoJSON.Feature<GeoJSON.Point>[] = [
      {
        type: 'Feature',
        geometry: { type: 'Point', coordinates: coords[0] },
        properties: { role: 'start', color: '#16a34a' },
      },
    ];
    if (coords.length > 1) {
      markersFeatures.push({
        type: 'Feature',
        geometry: { type: 'Point', coordinates: coords[coords.length - 1] },
        properties: { role: 'end', color: '#dc2626' },
      });
    }

    const markersData: GeoJSON.FeatureCollection<GeoJSON.Point> = {
      type: 'FeatureCollection',
      features: markersFeatures,
    };

    const existingMarkersSource = this.map.getSource(MARKERS_SOURCE_ID) as
      GeoJSONSource | undefined;
    if (existingMarkersSource) {
      existingMarkersSource.setData(markersData);
    } else {
      this.map.addSource(MARKERS_SOURCE_ID, {
        type: 'geojson',
        data: markersData,
      });

      this.map.addLayer({
        id: MARKERS_LAYER_ID,
        type: 'circle',
        source: MARKERS_SOURCE_ID,
        paint: {
          'circle-radius': 6,
          'circle-color': ['get', 'color'],
          'circle-stroke-color': '#ffffff',
          'circle-stroke-width': 2,
        },
      });
    }

    this.fitBoundsToCoordinates(coords, { padding: 36, animate: true, maxZoom: 15 });
  }
}
