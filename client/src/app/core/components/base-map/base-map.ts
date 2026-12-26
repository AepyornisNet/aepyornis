import { Directive, inject, OnDestroy, signal } from '@angular/core';
import { faMap } from '@ng-icons/font-awesome/regular';
import { faSolidGlobe } from '@ng-icons/font-awesome/solid';
import { _, TranslateService } from '@ngx-translate/core';
import {
  FitBoundsOptions,
  IControl,
  LngLatBounds,
  Map,
  NavigationControl,
  StyleSpecification,
} from 'maplibre-gl';
import { ThemeService } from '../../services/theme';

export const AERIAL_STYLE: StyleSpecification = {
  version: 8,
  sources: {
    aerial: {
      type: 'raster',
      tiles: [
        'https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}',
      ],
      tileSize: 256,
      attribution: 'Powered by Esri',
    },
  },
  layers: [{ id: 'aerial-layer', type: 'raster', source: 'aerial' }],
};

@Directive()
export abstract class BaseMapComponent implements OnDestroy {
  protected readonly translate = inject(TranslateService);
  protected readonly themeService = inject(ThemeService);

  protected map?: Map;
  protected navigationControl?: NavigationControl;
  protected baseLayerControl?: IControl;
  protected readonly baseLayerButtons: Partial<Record<'streets' | 'aerial', HTMLButtonElement>> =
    {};
  protected themeObserver?: MutationObserver;
  protected styleRefreshVersion = 0;
  private styleRefreshTimer?: ReturnType<typeof setTimeout>;

  public readonly mapStyle = signal<string | StyleSpecification>(this.getStreetStyleUrl());
  public readonly baseLayer = signal<'streets' | 'aerial'>('streets');

  public ngOnDestroy(): void {
    this.clearStyleRefreshTimer();
    this.themeObserver?.disconnect();
    this.map?.off('style.load', this.onMapStyleLoad);
    this.onDestroy();
  }

  private clearStyleRefreshTimer(): void {
    if (this.styleRefreshTimer !== undefined) {
      clearTimeout(this.styleRefreshTimer);
      this.styleRefreshTimer = undefined;
    }
  }

  protected scheduleRenderAfterStyleLoad(renderFn: () => void): void {
    if (!this.map) {
      return;
    }

    this.clearStyleRefreshTimer();
    const version = ++this.styleRefreshVersion;

    const tryRender = (): void => {
      if (!this.map || version !== this.styleRefreshVersion) {
        return;
      }
      if (this.map.isStyleLoaded()) {
        this.styleRefreshTimer = undefined;
        renderFn();
        return;
      }
      this.styleRefreshTimer = setTimeout(tryRender, 50);
    };

    this.styleRefreshTimer = setTimeout(tryRender, 0);
  }

  protected fitBoundsToCoordinates(
    coords: [number, number][],
    options?: { padding?: number; animate?: boolean; maxZoom?: number; duration?: number },
  ): void {
    if (!this.map || coords.length === 0) {
      return;
    }

    const bounds = new LngLatBounds(coords[0], coords[0]);
    for (const coord of coords) {
      bounds.extend(coord);
    }

    if (!bounds.isEmpty()) {
      const fitOptions: FitBoundsOptions = {
        padding: options?.padding ?? 40,
      };
      if (options?.animate !== undefined) {
        fitOptions.animate = options.animate;
      }
      if (options?.maxZoom !== undefined) {
        fitOptions.maxZoom = options.maxZoom;
      }
      if (options?.duration !== undefined) {
        fitOptions.duration = options.duration;
      }
      this.map.fitBounds(bounds, fitOptions);
    }
  }

  protected onDestroy(): void {
    // Override in child classes for additional cleanup
  }

  protected onMapLoadBase(map: Map): void {
    this.map = map;
    this.themeObserver = new MutationObserver(() => this.onSystemThemeChanged());
    this.themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['data-bs-theme'],
    });
    this.map.on('style.load', this.onMapStyleLoad);
    this.addMapControls();
  }

  public setBaseLayer(layer: 'streets' | 'aerial'): void {
    this.baseLayer.set(layer);
    this.updateBaseLayerControlState();
    this.mapStyle.set(layer === 'streets' ? this.getStreetStyleUrl() : AERIAL_STYLE);
    this.refreshAfterStyleChange();
  }

  protected readonly onSystemThemeChanged = (): void => {
    if (this.baseLayer() !== 'streets') {
      return;
    }

    this.mapStyle.set(this.getStreetStyleUrl());
  };

  protected readonly onMapStyleLoad = (): void => {
    this.refreshAfterStyleChange();
  };

  protected abstract refreshAfterStyleChange(): void;

  protected getStreetStyleUrl(): string {
    return this.themeService.getStreetStyleUrl();
  }

  protected addMapControls(): void {
    if (!this.map) {
      return;
    }

    if (!this.navigationControl) {
      this.navigationControl = new NavigationControl({
        visualizePitch: true,
        visualizeRoll: true,
        showZoom: true,
        showCompass: true,
      });
      this.map.addControl(this.navigationControl, 'top-right');
    }

    if (!this.baseLayerControl) {
      this.baseLayerControl = this.createBaseLayerControl();
      this.map.addControl(this.baseLayerControl, 'top-right');
    }

    this.updateBaseLayerControlState();
  }

  protected createBaseLayerControl(): IControl {
    const container = document.createElement('div');
    container.className = 'maplibregl-ctrl maplibregl-ctrl-group wt-map-control';

    const streetsButton = this.createControlButton(faMap, _('Streets'), () =>
      this.setBaseLayer('streets'),
    );
    const aerialButton = this.createControlButton(faSolidGlobe, _('Aerial'), () =>
      this.setBaseLayer('aerial'),
    );
    this.baseLayerButtons.streets = streetsButton;
    this.baseLayerButtons.aerial = aerialButton;
    container.append(streetsButton, aerialButton);

    return {
      onAdd: (): HTMLElement => container,
      onRemove: (): void => {
        container.remove();
      },
      getDefaultPosition: () => 'top-right' as const,
    };
  }

  protected createControlButton(
    icon: string,
    title: string,
    onClick: () => void,
  ): HTMLButtonElement {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'wt-map-control-button';
    button.setHTMLUnsafe(icon);
    const translatedTitle = this.translate.instant(title);
    button.title = translatedTitle;
    button.setAttribute('aria-label', translatedTitle);
    button.addEventListener('click', onClick);
    return button;
  }

  protected updateBaseLayerControlState(): void {
    const activeLayer = this.baseLayer();
    for (const [layer, button] of Object.entries(this.baseLayerButtons) as [
      'streets' | 'aerial',
      HTMLButtonElement | undefined,
    ][]) {
      if (!button) {
        continue;
      }
      button.classList.toggle('is-active', layer === activeLayer);
      button.setAttribute('aria-pressed', String(layer === activeLayer));
    }
  }
}
