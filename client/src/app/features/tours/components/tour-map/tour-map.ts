import { ChangeDetectionStrategy, Component, effect, inject, input } from '@angular/core';
import { Router } from '@angular/router';
import { NgxMapLibreGLModule } from '@maplibre/ngx-maplibre-gl';
import {
  type ExpressionSpecification,
  GeoJSONSource,
  LngLatBounds,
  MapLayerMouseEvent,
  Map as MapLibreMap,
  Popup,
} from 'maplibre-gl';
import { BaseMapComponent } from '../../../../core/components/base-map/base-map';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { UnitFormatterService } from '../../../../core/services/unit-formatter';
import { HeatmapTrack } from '../../../../core/types/statistics';
import { trackColor } from '../../../../core/utils/colors';
import { formatCompactDuration, formatDate } from '../../../../core/utils/formatters';
import { decodePolyline } from '../../../../core/utils/polyline';

const TRACKS_SOURCE_ID = 'tour-tracks-source';
const TRACKS_CASING_LAYER_ID = 'tour-tracks-casing';
const TRACKS_LINE_LAYER_ID = 'tour-tracks-line';
const TRACKS_COLOR_LAYER_ID = 'tour-tracks-color';
const MARKERS_SOURCE_ID = 'tour-markers-source';
const MARKERS_LAYER_ID = 'tour-markers-layer';
const END_MARKERS_SOURCE_ID = 'tour-end-markers-source';
const END_MARKERS_LAYER_ID = 'tour-end-markers-layer';

type TrackFeatureProperties = {
  color: string;
  id: number;
  name: string;
  date: string;
  type: string;
};

@Component({
  selector: 'app-tour-map',
  imports: [NgxMapLibreGLModule],
  template: `
    <div class="tour-map">
      <mgl-map
        class="map-container"
        [center]="[0, 20]"
        [mapStyle]="mapStyle()"
        [zoom]="3"
        (mapLoad)="onMapLoad($event)"
      />
    </div>
  `,
  styles: [
    `
      .tour-map {
        position: relative;
        width: 100%;
        height: 100%;
        min-height: 540px;
      }
      mgl-map {
        position: absolute;
        inset: 0;
      }
    `,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TourMapComponent extends BaseMapComponent {
  private readonly router = inject(Router);
  private readonly unitFormatter = inject(UnitFormatterService);

  private activePopup?: Popup;
  private interactionsBound = false;

  public readonly tracks = input<HeatmapTrack[]>([]);

  public constructor() {
    super();
    effect(() => {
      const tracks = this.tracks();
      if (!this.map || tracks.length === 0) {
        return;
      }
      this.scheduleRenderAfterStyleLoad(() => this.renderTracks(tracks));
    });
  }

  public onMapLoad(map: MapLibreMap): void {
    this.onMapLoadBase(map);
    this.bindMapInteractions();
    const tracks = this.tracks();
    if (tracks.length > 0) {
      this.scheduleRenderAfterStyleLoad(() => this.renderTracks(tracks));
    }
  }

  protected override onDestroy(): void {
    this.activePopup?.remove();
  }

  protected override refreshAfterStyleChange(): void {
    this.activePopup?.remove();
    const tracks = this.tracks();
    if (tracks.length > 0) {
      this.scheduleRenderAfterStyleLoad(() => this.renderTracks(tracks));
    }
  }

  private renderTracks(tracks: HeatmapTrack[]): void {
    if (!this.map) {
      return;
    }

    const features: GeoJSON.Feature<GeoJSON.LineString, TrackFeatureProperties>[] = [];
    const startMarkers: GeoJSON.Feature<GeoJSON.Point, { color: string; type: 'start' }>[] = [];
    const endMarkers: GeoJSON.Feature<GeoJSON.Point, { color: string; type: 'end' }>[] = [];
    const bounds = new LngLatBounds();

    tracks.forEach((track, index) => {
      const coordinates = decodePolyline(track.polyline);
      if (coordinates.length < 2) {
        return;
      }

      const color = trackColor(index);

      for (const coord of coordinates) {
        bounds.extend(coord);
      }

      features.push({
        type: 'Feature',
        geometry: {
          type: 'LineString',
          coordinates,
        },
        properties: {
          color,
          id: track.id,
          name: track.name,
          date: track.date,
          type: track.type,
        },
      });

      startMarkers.push({
        type: 'Feature',
        geometry: { type: 'Point', coordinates: coordinates[0] },
        properties: { color, type: 'start' },
      });

      endMarkers.push({
        type: 'Feature',
        geometry: { type: 'Point', coordinates: coordinates[coordinates.length - 1] },
        properties: { color, type: 'end' },
      });
    });

    const colorExpression: ExpressionSpecification = ['get', 'color'];

    const tracksData: GeoJSON.FeatureCollection<GeoJSON.LineString, TrackFeatureProperties> = {
      type: 'FeatureCollection',
      features,
    };

    const existingSource = this.map.getSource(TRACKS_SOURCE_ID) as GeoJSONSource | undefined;
    if (existingSource) {
      existingSource.setData(tracksData);
    } else {
      this.map.addSource(TRACKS_SOURCE_ID, {
        type: 'geojson',
        data: tracksData,
      });

      this.map.addLayer({
        id: TRACKS_CASING_LAYER_ID,
        type: 'line',
        source: TRACKS_SOURCE_ID,
        layout: {
          'line-join': 'round',
          'line-cap': 'round',
        },
        paint: {
          'line-color': '#ffffff',
          'line-width': 6,
          'line-opacity': 0.7,
        },
      });

      this.map.addLayer({
        id: TRACKS_LINE_LAYER_ID,
        type: 'line',
        source: TRACKS_SOURCE_ID,
        layout: {
          'line-join': 'round',
          'line-cap': 'round',
        },
        paint: {
          'line-width': 3.5,
          'line-opacity': 0.9,
          'line-color': colorExpression,
        },
      });

      this.map.addLayer({
        id: TRACKS_COLOR_LAYER_ID,
        type: 'line',
        source: TRACKS_SOURCE_ID,
        layout: {
          'line-join': 'round',
          'line-cap': 'round',
        },
        paint: {
          'line-width': 1.5,
          'line-opacity': 0.5,
          'line-color': colorExpression,
        },
      });
    }

    const markersData: GeoJSON.FeatureCollection<GeoJSON.Point, { color: string; type: 'start' }> =
      {
        type: 'FeatureCollection',
        features: startMarkers,
      };

    const endMarkersData: GeoJSON.FeatureCollection<GeoJSON.Point, { color: string; type: 'end' }> =
      {
        type: 'FeatureCollection',
        features: endMarkers,
      };

    const existingEndMarkers = this.map.getSource(END_MARKERS_SOURCE_ID) as
      GeoJSONSource | undefined;
    if (existingEndMarkers) {
      existingEndMarkers.setData(endMarkersData);
    } else {
      this.map.addSource(END_MARKERS_SOURCE_ID, {
        type: 'geojson',
        data: endMarkersData,
      });

      this.map.addLayer({
        id: END_MARKERS_LAYER_ID,
        type: 'circle',
        source: END_MARKERS_SOURCE_ID,
        paint: {
          'circle-radius': 6,
          'circle-color': ['get', 'color'],
          'circle-stroke-color': '#000000',
          'circle-stroke-width': 2,
        },
      });
    }

    const existingMarkers = this.map.getSource(MARKERS_SOURCE_ID) as GeoJSONSource | undefined;
    if (existingMarkers) {
      existingMarkers.setData(markersData);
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

    if (!bounds.isEmpty()) {
      this.map.fitBounds(bounds, {
        padding: { top: 48, right: 48, bottom: 48, left: 48 },
        maxZoom: 15,
        animate: true,
      });
    }
  }

  private bindMapInteractions(): void {
    if (!this.map || this.interactionsBound) {
      return;
    }
    this.interactionsBound = true;

    const openPopupFromEvent = (e: MapLayerMouseEvent): void => {
      const feature = e.features?.[0];
      if (!feature) {
        return;
      }
      this.openTrackPopup(e.lngLat, feature.properties as unknown as TrackFeatureProperties);
    };

    const setPointerCursor = (): void => {
      if (this.map) {
        this.map.getCanvas().style.cursor = 'pointer';
      }
    };
    const resetCursor = (): void => {
      if (this.map) {
        this.map.getCanvas().style.cursor = '';
      }
    };

    this.map.on('click', TRACKS_LINE_LAYER_ID, openPopupFromEvent);
    this.map.on('click', TRACKS_COLOR_LAYER_ID, openPopupFromEvent);
    this.map.on('click', MARKERS_LAYER_ID, openPopupFromEvent);
    this.map.on('click', END_MARKERS_LAYER_ID, openPopupFromEvent);

    for (const layerId of [TRACKS_LINE_LAYER_ID, TRACKS_COLOR_LAYER_ID]) {
      this.map.on('mouseenter', layerId, setPointerCursor);
      this.map.on('mouseleave', layerId, resetCursor);
    }
  }

  private openTrackPopup(
    lngLat: { lng: number; lat: number },
    props: TrackFeatureProperties,
  ): void {
    if (!this.map) {
      return;
    }
    this.activePopup?.remove();

    const container = document.createElement('div');
    container.className = 'tour-track-popup';

    const titleLink = document.createElement('a');
    titleLink.href = `/workouts/${props.id}`;
    titleLink.className = 'fw-semibold text-decoration-none d-block mb-1 pe-4';
    titleLink.textContent = props.name || `#${props.id}`;
    titleLink.addEventListener('click', (ev) => {
      ev.preventDefault();
      this.router.navigate(['/workouts', props.id]);
    });
    container.appendChild(titleLink);

    const meta = document.createElement('div');
    meta.className = 'small d-flex flex-wrap gap-2 text-body-secondary';

    const sport = this.translate.instant(getSportLabel(props.type) || props.type);
    if (sport) {
      const sportEl = document.createElement('span');
      sportEl.textContent = sport;
      meta.appendChild(sportEl);
    }

    const date = document.createElement('span');
    date.textContent = formatDate(props.date);
    meta.appendChild(date);

    const track = this.tracks().find((t) => t.id === props.id);
    if (track?.total_distance) {
      const distance = document.createElement('span');
      distance.textContent = this.unitFormatter.formatDistance(track.total_distance);
      meta.appendChild(distance);
    }
    if (track?.total_duration) {
      const duration = document.createElement('span');
      duration.textContent = formatCompactDuration(track.total_duration);
      meta.appendChild(duration);
    }

    container.appendChild(meta);

    this.activePopup = new Popup({ closeButton: true, maxWidth: '280px' })
      .setLngLat([lngLat.lng, lngLat.lat])
      .setDOMContent(container)
      .addTo(this.map);
  }
}
